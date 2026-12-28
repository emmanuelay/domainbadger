package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/emmanuelay/domainbadger/internal/proxy"
	"github.com/emmanuelay/whois"
)

func poolClient(t *testing.T, size int, query func(p *proxy.Proxy, attempt int) error) (*client, *int) {
	t.Helper()
	proxies := make([]*proxy.Proxy, size)
	for i := range proxies {
		p, err := proxy.New("http://192.0.2.1:80")
		if err != nil {
			t.Fatal(err)
		}
		proxies[i] = p
	}
	attempts := 0
	c := newClient(0, false)
	c.usePool(proxy.NewPool(proxies))
	c.queryVia = func(_ context.Context, p *proxy.Proxy, _, _, domain string) DomainLookupResult {
		attempts++
		err := query(p, attempts)
		return DomainLookupResult{Domain: domain, Available: err == nil, Error: err}
	}
	return c, &attempts
}

func TestPoolRetry(t *testing.T) {
	seen := map[*proxy.Proxy]bool{}
	c, attempts := poolClient(t, 10, func(p *proxy.Proxy, attempt int) error {
		if seen[p] {
			t.Error("A failing proxy was used again")
		}
		seen[p] = true
		switch attempt {
		case 1:
			return errors.New("proxy down")
		case 2:
			return whois.ErrThrottled
		}
		return nil
	})
	if result := c.lookup(t.Context(), "example.com"); !result.Available || result.Error != nil {
		t.Errorf("Unexpected result %+v", result)
	}
	if *attempts != 3 {
		t.Errorf("Expected 3 attempts, got %d", *attempts)
	}
}

func TestPoolFail(t *testing.T) {
	down := func(*proxy.Proxy, int) error { return errors.New("proxy down") }

	c, attempts := poolClient(t, 100, down)
	if result := c.lookup(t.Context(), "example.com"); result.Error == nil || result.Available {
		t.Errorf("Expected an error, got %+v", result)
	}
	if *attempts != maxProxyAttempts {
		t.Errorf("Expected %d attempts, got %d", maxProxyAttempts, *attempts)
	}

	// A single proxy rests between the attempts, and is then given up on
	synctest.Test(t, func(t *testing.T) {
		c, _ := poolClient(t, 1, func(*proxy.Proxy, int) error {
			time.Sleep(time.Second)
			return errors.New("proxy down")
		})
		for range 2 {
			if result := c.lookup(t.Context(), "example.com"); !errors.Is(result.Error, errNoProxies) {
				t.Errorf("Expected no proxies left, got %+v", result)
			}
		}
	})
}

func TestPoolCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c, attempts := poolClient(t, 10, func(*proxy.Proxy, int) error {
		cancel()
		return context.Canceled
	})
	if result := c.lookup(ctx, "example.com"); result.Error == nil || *attempts != 1 {
		t.Errorf("Expected a single failed attempt, got %d, %+v", *attempts, result)
	}
}

func TestIsWebPage(t *testing.T) {
	for _, page := range []string{"HTTP/1.1 404 Not Found\r\n", "\n<html>Not found", "<!DOCTYPE html>"} {
		if !isWebPage(page) {
			t.Errorf("Expected %q to be a web page", page)
		}
	}
	if isWebPage("No match for \"EXAMPLE.COM\".\r\n") {
		t.Error("A whois reply is not a web page")
	}
}
