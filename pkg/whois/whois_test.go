package whois

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"
)

// serve starts a local server handling a single connection
func serve(t *testing.T, handle func(net.Conn)) string {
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
		handle(conn)
	}()
	return listener.Addr().String()
}

func TestLookup(t *testing.T) {
	address := serve(t, func(conn net.Conn) {
		query, _ := bufio.NewReader(conn).ReadString('\n')
		conn.Write([]byte("query: " + query))
	})

	got, err := Lookup(context.Background(), address, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "query: example.com\r\n" {
		t.Errorf("Unexpected response %q", got)
	}
}

func TestLookupCancelled(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	address := serve(t, func(net.Conn) { <-release })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	if _, err := Lookup(ctx, address, "example.com"); err == nil {
		t.Error("Expected an error when cancelled")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Cancelling took %v", elapsed)
	}
}
