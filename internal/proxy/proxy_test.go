package proxy

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	for _, valid := range []string{"socks5://localhost", "socks5h://user:pw@localhost:1080", "http://proxy:3128", "https://proxy"} {
		if _, err := New(valid); err != nil {
			t.Errorf("%v: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "localhost:1080", "ftp://localhost", "socks5://", "http://user:secret@host:port"} {
		_, err := New(invalid)
		if err == nil {
			t.Errorf("Expected an error for %q", invalid)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("The error shows the password: %v", err)
		}
	}
}

// serve handles a single connection to a fake proxy
func serve(t *testing.T, handle func(net.Conn, *bufio.Reader)) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		handle(conn, bufio.NewReader(conn))
	}()
	return listener.Addr().String()
}

func dial(t *testing.T, proxyURL string) (string, error) {
	t.Helper()
	p, err := New(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := p.DialContext(t.Context(), "tcp4", "whois.invalid:43")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	got, err := io.ReadAll(conn)
	return string(got), err
}

func TestDialHTTP(t *testing.T) {
	address := serve(t, func(conn net.Conn, r *bufio.Reader) {
		req, err := http.ReadRequest(r)
		if err != nil {
			return
		}
		if req.Method != "CONNECT" || req.Host != "whois.invalid:43" || req.Header.Get("Proxy-Authorization") != "Basic dXNlcjpwdw==" {
			io.WriteString(conn, "HTTP/1.1 400 Bad Request\r\n\r\n")
			return
		}
		// The server's data arrives together with the proxy's reply
		io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\nhello")
	})
	if got, err := dial(t, "http://user:pw@"+address); got != "hello" || err != nil {
		t.Errorf("Unexpected result %q, %v", got, err)
	}
}

func TestDialHTTPRefused(t *testing.T) {
	address := serve(t, func(conn net.Conn, r *bufio.Reader) {
		http.ReadRequest(r)
		io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\n\r\n")
	})
	if _, err := dial(t, "http://"+address); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("Expected a 403 error, got %v", err)
	}
}

func TestDialSOCKS(t *testing.T) {
	address := serve(t, func(conn net.Conn, r *bufio.Reader) {
		io.ReadFull(r, make([]byte, 3))
		conn.Write([]byte{5, 0})
		request := make([]byte, 5+len("whois.invalid")+2)
		io.ReadFull(r, request)
		// Address type 3 is a name, so that the proxy resolves it
		if request[3] != 3 || string(request[5:18]) != "whois.invalid" {
			return
		}
		conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		io.WriteString(conn, "hello")
	})
	if got, err := dial(t, "socks5://"+address); got != "hello" || err != nil {
		t.Errorf("Unexpected result %q, %v", got, err)
	}
}

func TestDialCancelled(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	for _, scheme := range []string{"http", "socks5"} {
		p, _ := New(scheme + "://" + serve(t, func(net.Conn, *bufio.Reader) { <-release }))
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		start := time.Now()
		if _, err := p.DialContext(ctx, "tcp4", "whois.invalid:43"); err == nil {
			t.Errorf("%v: expected an error when cancelled", scheme)
		}
		cancel()
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("%v: cancelling took %v", scheme, elapsed)
		}
	}
}
