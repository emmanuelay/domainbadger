// Package proxy connects to servers through a SOCKS5 or HTTP proxy
package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/proxy"
)

// Proxy is a proxy server. It resolves the names of the servers it connects to.
type Proxy struct {
	url *url.URL
}

// New takes a URL of the form scheme://[user:password@]host[:port], where
// scheme is socks5, socks5h, http or https
func New(rawURL string) (*Proxy, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		// The parse error repeats the URL, which may hold a password
		return nil, errors.New("malformed proxy URL")
	}
	switch u.Scheme {
	case "socks5", "socks5h", "http", "https":
	default:
		return nil, errors.New("the proxy URL must start with socks5://, http:// or https://")
	}
	if u.Hostname() == "" {
		return nil, errors.New("the proxy URL has no host")
	}
	return &Proxy{url: u}, nil
}

// HTTPClient returns a client that sends all requests through the proxy
func (p *Proxy) HTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(p.url)
	return &http.Client{Timeout: timeout, Transport: transport}
}

// DialContext connects to an address (host:port) through the proxy
func (p *Proxy) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if p.url.Scheme == "http" || p.url.Scheme == "https" {
		return p.dialHTTP(ctx, address)
	}

	var auth *proxy.Auth
	if p.url.User != nil {
		password, _ := p.url.User.Password()
		auth = &proxy.Auth{User: p.url.User.Username(), Password: password}
	}
	dialer, err := proxy.SOCKS5("tcp", p.address("1080"), auth, &net.Dialer{})
	if err != nil {
		return nil, err
	}
	return dialer.(proxy.ContextDialer).DialContext(ctx, "tcp", address)
}

func (p *Proxy) address(defaultPort string) string {
	port := p.url.Port()
	if port == "" {
		port = defaultPort
	}
	return net.JoinHostPort(p.url.Hostname(), port)
}

// dialHTTP opens a tunnel with the CONNECT method
func (p *Proxy) dialHTTP(ctx context.Context, address string) (_ net.Conn, err error) {
	var conn net.Conn
	if p.url.Scheme == "https" {
		conn, err = (&tls.Dialer{}).DialContext(ctx, "tcp", p.address("443"))
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", p.address("80"))
	}
	if err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	defer func() {
		if err != nil {
			conn.Close()
		}
	}()
	// Abort the handshake when the context is done
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: http.Header{}}
	if p.url.User != nil {
		password, _ := p.url.User.Password()
		credentials := base64.StdEncoding.EncodeToString([]byte(p.url.User.Username() + ":" + password))
		req.Header.Set("Proxy-Authorization", "Basic "+credentials)
	}
	if err := req.Write(conn); err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	reader := bufio.NewReader(conn)
	res, err := http.ReadResponse(reader, req)
	if err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxy refused to connect to %v: %v", address, res.Status)
	}
	if !stop() {
		return nil, ctx.Err()
	}
	return &bufferedConn{conn, reader}, nil
}

// bufferedConn reads through a buffer, which may already hold data that the
// server sent along with the proxy's reply
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
