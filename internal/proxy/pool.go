package proxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// Only the HTTP proxies are used. When tested, most SOCKS5 proxies on the
	// list intercepted TLS, and the HTTPS ones had no valid certificates.
	listURL     = "https://raw.githubusercontent.com/iplocate/free-proxy-list/main/protocols/http.txt"
	listTimeout = 20 * time.Second
	maxListSize = 10 << 20

	// enoughWorking is the number of working proxies to find before sticking to them
	enoughWorking = 30

	// A failing proxy rests, twice as long each time, and is finally given up on
	initialRest = 10 * time.Second
	maxFailures = 5
)

// Pool hands out random proxies. It remembers how well they work for each
// server, since a server may refuse proxies that others accept.
type Pool struct {
	proxies []*Proxy
	rest    time.Duration
	mu      sync.Mutex // guards hosts and their entries
	hosts   map[string][]*entry
}

type entry struct {
	proxy     *Proxy
	tried     bool
	works     bool // gave an answer the last time
	failures  int  // since the last answer
	failedAt  time.Time
	restUntil time.Time
}

// NewPool returns a pool of the given proxies
func NewPool(proxies []*Proxy) *Pool {
	return &Pool{proxies: proxies, rest: initialRest, hosts: map[string][]*entry{}}
}

// ReadPool returns a pool of the proxies in a file, one per line, as URLs or as
// host:port for HTTP proxies. Empty lines and lines starting with # are ignored.
// It also returns the number of lines skipped since they can't be used.
func ReadPool(path string) (_ *Pool, skipped int, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("failed reading the proxy list: %w", err)
	}
	defer file.Close()

	var proxies []*Proxy
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, "://") {
			line = "http://" + line
		}
		p, err := New(line)
		if err != nil {
			skipped++
			continue
		}
		proxies = append(proxies, p)
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, fmt.Errorf("failed reading the proxy list: %w", err)
	}
	if len(proxies) == 0 {
		return nil, 0, fmt.Errorf("no usable proxies in %v", path)
	}
	return NewPool(proxies), skipped, nil
}

// DownloadPool returns a pool of public proxies from github.com/iplocate/free-proxy-list
func DownloadPool(ctx context.Context) (*Pool, error) {
	return downloadPool(ctx, listURL)
}

func downloadPool(ctx context.Context, address string) (*Pool, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("failed downloading the proxy list: %w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed downloading the proxy list: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed downloading the proxy list: %v", res.Status)
	}
	proxies, err := parseList(io.LimitReader(res.Body, maxListSize))
	if err != nil {
		return nil, fmt.Errorf("failed downloading the proxy list: %w", err)
	}
	if len(proxies) == 0 {
		return nil, errors.New("the proxy list has no usable proxies")
	}
	return NewPool(proxies), nil
}

// parseList reads HTTP proxies, one ip:port per line. Anything else is skipped,
// as are local addresses, so that the list can't point at the user's network.
func parseList(r io.Reader) ([]*Proxy, error) {
	var proxies []*Proxy
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		address, err := netip.ParseAddrPort(strings.TrimSpace(scanner.Text()))
		if err != nil || address.Port() == 0 {
			continue
		}
		if ip := address.Addr().Unmap(); !ip.IsGlobalUnicast() || ip.IsPrivate() {
			continue
		}
		proxies = append(proxies, &Proxy{url: &url.URL{Scheme: "http", Host: address.String()}})
	}
	return proxies, scanner.Err()
}

// Len returns the number of proxies in the pool
func (p *Pool) Len() int { return len(p.proxies) }

// host returns the entries of a server. The caller must hold the lock.
func (p *Pool) host(name string) []*entry {
	entries, ok := p.hosts[name]
	if !ok {
		for _, proxy := range p.proxies {
			entries = append(entries, &entry{proxy: proxy})
		}
		p.hosts[name] = entries
	}
	return entries
}

// Pick returns a random proxy to contact a server with. Untried proxies come
// first, until enough working ones are found or if preferWorking is set. If all
// proxies are resting, it returns nil and the time until one is ready. The time
// is zero if they have all been given up on.
func (p *Pool) Pick(host string, preferWorking bool) (*Proxy, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	var untried, working, rested []*entry
	var wait time.Duration
	for _, e := range p.host(host) {
		switch {
		case !e.tried:
			untried = append(untried, e)
		case e.failures >= maxFailures:
		case e.restUntil.After(now):
			if left := e.restUntil.Sub(now); wait == 0 || left < wait {
				wait = left
			}
		case e.works:
			working = append(working, e)
		default:
			rested = append(rested, e)
		}
	}

	order := [][]*entry{untried, working, rested}
	if preferWorking || len(working) >= enoughWorking {
		order = [][]*entry{working, untried, rested}
	}
	for _, entries := range order {
		if len(entries) > 0 {
			e := entries[rand.IntN(len(entries))]
			e.tried = true
			return e.proxy, 0
		}
	}
	return nil, wait
}

// Answered registers that a server gave a usable answer through a proxy
func (p *Pool) Answered(host string, proxy *Proxy) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.find(host, proxy); e != nil {
		e.works = true
		e.failures = 0
	}
}

// Failed registers that a request sent at the given time failed, or that the
// server throttled it
func (p *Pool) Failed(host string, proxy *Proxy, sent time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.find(host, proxy)
	if e == nil || !sent.After(e.failedAt) {
		// Sent before the last failure, so it's not a new one
		return
	}
	e.works = false
	e.failedAt = time.Now()
	e.restUntil = e.failedAt.Add(p.rest << e.failures)
	e.failures++
}

func (p *Pool) find(host string, proxy *Proxy) *entry {
	for _, e := range p.host(host) {
		if e.proxy == proxy {
			return e
		}
	}
	return nil
}
