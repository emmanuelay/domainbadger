// Package whois performs lookups using the WHOIS protocol.
package whois

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	dialTimeout  = 5 * time.Second
	queryTimeout = 5 * time.Second
)

// DialFunc connects to an address, as net.Dialer.DialContext does
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// Lookup queries a whois-server (host:port) for a domain
func Lookup(ctx context.Context, address, domain string) ([]byte, error) {
	return LookupVia(ctx, new(net.Dialer).DialContext, address, domain)
}

// LookupVia is like Lookup, but connects with the given function
func LookupVia(ctx context.Context, dial DialFunc, address, domain string) ([]byte, error) {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, err := dial(dialCtx, "tcp4", address)
	if err != nil {
		return nil, fmt.Errorf("failed connecting to whois server: %w", err)
	}
	defer conn.Close()

	// Abort reads and writes when the context is cancelled
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	if err := conn.SetDeadline(time.Now().Add(queryTimeout)); err != nil {
		return nil, fmt.Errorf("failed setting deadline: %w", err)
	}

	if _, err := conn.Write([]byte(domain + "\r\n")); err != nil {
		return nil, fmt.Errorf("failed requesting domain: %w", err)
	}

	result, err := io.ReadAll(conn)
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, errors.New("request timed out")
		}
		return nil, fmt.Errorf("failed reading response: %w", err)
	}

	return result, nil
}
