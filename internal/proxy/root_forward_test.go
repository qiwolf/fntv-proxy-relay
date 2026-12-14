package proxy

import (
	"errors"
	"fntv-proxy/internal/config"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const rootForwardTestHTML = `<html><head><script type="module" src="/v/assets/app.js"></script></head><body>video-home</body></html>`

// Exercise both the unified Handler composition and the legacy listener lifecycle.
func rootForwardFront(t *testing.T, cfg *config.Config, entry string) string {
	t.Helper()
	s := directServer(t, cfg)
	if entry == "handler" {
		front := httptest.NewServer(s.Handler())
		t.Cleanup(front.Close)
		return front.URL
	}
	cfg.ListenAddr = directFreeAddr(t)
	done := make(chan error, 1)
	go func() { done <- s.Start() }()
	t.Cleanup(func() {
		_ = s.Stop()
		select {
		case err := <-done:
			if !errors.Is(err, http.ErrServerClosed) {
				t.Errorf("proxy exit: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("proxy did not stop")
		}
	})
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", cfg.ListenAddr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return "http://" + cfg.ListenAddr
		}
		if time.Now().After(deadline) {
			t.Fatal("proxy listener did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func rootForwardClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestRootPageInternallyForwardsToVideo(t *testing.T) {
	for _, entry := range []string{"handler", "start"} {
		t.Run(entry, func(t *testing.T) {
			for _, tc := range []struct {
				name, method, path, upstreamPath string
				enabled                          bool
				status                           int
			}{
				{"default preserves redirect", "GET", "/", "/", false, 301},
				{"root GET", "GET", "/", "/v", true, 200},
				{"root HEAD", "HEAD", "/", "/v", true, 200},
				{"root query", "GET", "/?next=%2Fv&x=1", "/v?next=%2Fv&x=1", true, 200},
				{"video page", "GET", "/v", "/v", true, 200},
				{"encoded path", "GET", "/%2e", "/%2e", true, 200},
				{"asset", "GET", "/v/assets/app.js", "/v/assets/app.js", true, 200},
				{"API POST", "POST", "/v/api/v1/login", "/v/api/v1/login", true, 200},
				{"root POST unchanged", "POST", "/", "/", true, 301},
				{"root OPTIONS unchanged", "OPTIONS", "/", "/", true, 301},
				{"other redirect unchanged", "GET", "/another", "/another", true, 301},
			} {
				t.Run(tc.name, func(t *testing.T) {
					origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.RequestURI != tc.upstreamPath || r.Method != tc.method {
							t.Errorf("upstream got %s %s; want %s %s", r.Method, r.RequestURI, tc.method, tc.upstreamPath)
						}
						if r.Header.Get("Authorization") != "Bearer test" || r.Header.Get("Cookie") != "session=test" {
							t.Error("authentication headers were changed")
						}
						body, _ := io.ReadAll(r.Body)
						if r.Method == "POST" && string(body) != "payload" {
							t.Error("POST body was changed")
						}
						if r.URL.Path == "/" || r.URL.Path == "/another" {
							w.Header().Set("Location", "/v")
							w.WriteHeader(http.StatusMovedPermanently)
							return
						}
						w.Header().Set("Content-Type", "text/html")
						_, _ = io.WriteString(w, rootForwardTestHTML)
					}))
					t.Cleanup(origin.Close)
					cfg := directConfig(t, origin.URL)
					cfg.RootForwardToVideo = tc.enabled
					front := rootForwardFront(t, cfg, entry)
					req, _ := http.NewRequest(tc.method, front+tc.path, strings.NewReader("payload"))
					req.Header.Set("Cookie", "session=test")
					req.Header.Set("Authorization", "Bearer test")
					resp, err := rootForwardClient().Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer resp.Body.Close()
					body, err := io.ReadAll(resp.Body)
					if err != nil {
						t.Fatal(err)
					}
					if resp.StatusCode != tc.status {
						t.Fatalf("status=%d want=%d", resp.StatusCode, tc.status)
					}
					if tc.status == 301 && resp.Header.Get("Location") != "/v" {
						t.Fatal("original redirect was changed")
					}
					if tc.status == 200 && resp.Header.Get("Location") != "" {
						t.Fatal("internal forwarding returned a redirect")
					}
					if tc.method == "HEAD" && len(body) != 0 {
						t.Fatal("HEAD returned a body")
					}
					if tc.status == 200 && tc.method != "HEAD" {
						if tc.enabled && strings.HasPrefix(tc.name, "root") {
							bootstrap, module := strings.Index(string(body), "history.replaceState"), strings.Index(string(body), `type="module"`)
							if bootstrap < 0 || bootstrap > module {
								t.Fatal("browser path must normalize before application modules")
							}
						} else if string(body) != rootForwardTestHTML {
							t.Fatal("non-root response was changed")
						}
					}
				})
			}
		})
	}
}

func TestRootForwardHEADMatchesGETRepresentation(t *testing.T) {
	for _, entry := range []string{"handler", "start"} {
		t.Run(entry, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("Content-Length", strconv.Itoa(len(rootForwardTestHTML)))
				if r.Method != http.MethodHead {
					_, _ = io.WriteString(w, rootForwardTestHTML)
				}
			}))
			t.Cleanup(origin.Close)
			cfg := directConfig(t, origin.URL)
			cfg.RootForwardToVideo = true
			front := rootForwardFront(t, cfg, entry)
			get, err := rootForwardClient().Get(front + "/")
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(get.Body)
			_ = get.Body.Close()
			if err != nil || get.StatusCode != http.StatusOK {
				t.Fatalf("GET failed: status=%d err=%v", get.StatusCode, err)
			}
			head, err := rootForwardClient().Head(front + "/")
			if err != nil {
				t.Fatal(err)
			}
			defer head.Body.Close()
			headBody, err := io.ReadAll(head.Body)
			if err != nil || len(headBody) != 0 || head.StatusCode != http.StatusOK || head.ContentLength != int64(len(body)) || head.Header.Get("Content-Length") != get.Header.Get("Content-Length") {
				t.Fatalf("HEAD does not describe GET representation: status=%d length=%d GET bytes=%d HEAD bytes=%d err=%v", head.StatusCode, head.ContentLength, len(body), len(headBody), err)
			}
		})
	}
}
