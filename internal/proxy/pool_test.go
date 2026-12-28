package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestParseList(t *testing.T) {
	proxies, err := parseList(strings.NewReader("8.8.8.8:80\r\n\n127.0.0.1:80\n10.0.0.1:80\n169.254.1.1:80\n[::ffff:192.168.0.1]:80\nexample.com:80\n8.8.4.4\n8.8.4.4:0\n1.1.1.1:3128"))
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 2 || proxies[0].url.String() != "http://8.8.8.8:80" || proxies[1].url.String() != "http://1.1.1.1:3128" {
		t.Errorf("Unexpected proxies %v", proxies)
	}
}

func TestDownloadPool(t *testing.T) {
	status, body := http.StatusOK, "8.8.8.8:80\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	defer server.Close()

	if pool, err := downloadPool(t.Context(), server.URL); err != nil || pool.Len() != 1 {
		t.Errorf("Unexpected result %v, %v", pool, err)
	}
	body = "<html>"
	if _, err := downloadPool(t.Context(), server.URL); err == nil {
		t.Error("Expected an error for a list without proxies")
	}
	status = http.StatusNotFound
	if _, err := downloadPool(t.Context(), server.URL); err == nil {
		t.Error("Expected an error for a missing list")
	}
}

func TestReadPool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxies.txt")
	write := func(content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("# mine\n\nsocks5://user:pw@localhost:1080\r\n 10.0.0.1:3128 \nsocks4://8.8.8.8:1080\n")
	pool, skipped, err := ReadPool(path)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Len() != 2 || skipped != 1 || pool.proxies[1].url.String() != "http://10.0.0.1:3128" {
		t.Errorf("Unexpected result %v, %d skipped", pool.proxies, skipped)
	}

	write("# nothing\n")
	if _, _, err := ReadPool(path); err == nil {
		t.Error("Expected an error for a file without proxies")
	}
	if _, _, err := ReadPool(path + ".missing"); err == nil {
		t.Error("Expected an error for a missing file")
	}
}

func newProxies(count int) []*Proxy {
	proxies := make([]*Proxy, count)
	for i := range proxies {
		proxies[i] = &Proxy{url: &url.URL{Host: strconv.Itoa(i)}}
	}
	return proxies
}

func TestPoolPrefersWorking(t *testing.T) {
	pool := NewPool(newProxies(enoughWorking + 5))
	working := map[*Proxy]bool{}
	for range enoughWorking {
		p, _ := pool.Pick("a", false)
		if working[p] {
			t.Fatal("Expected an untried proxy")
		}
		working[p] = true
		pool.Answered("a", p)
		if p, _ := pool.Pick("a", true); !working[p] {
			t.Fatal("Expected a working proxy when asked for")
		}
	}
	for range 100 {
		if p, _ := pool.Pick("a", false); !working[p] {
			t.Fatal("Expected only working proxies when there are enough")
		}
	}
}

func TestPoolRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := NewPool(newProxies(1))
		for i := range maxFailures {
			p, _ := pool.Pick("a", false)
			if p == nil {
				t.Fatalf("Expected a proxy after %d failures", i)
			}
			sent := time.Now()
			time.Sleep(time.Second)
			pool.Failed("a", p, sent)
			pool.Failed("a", p, sent) // concurrent request, not a new failure

			p, rest := pool.Pick("a", false)
			expected := initialRest << i
			if i == maxFailures-1 {
				expected = 0 // given up on
			}
			if p != nil || rest != expected {
				t.Fatalf("Expected a rest of %v, got %v, %v", expected, p, rest)
			}
			time.Sleep(rest)
		}
		if p, _ := pool.Pick("b", false); p == nil {
			t.Error("A failure for one server should not affect others")
		}
	})
}
