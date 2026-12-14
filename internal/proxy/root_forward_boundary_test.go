package proxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRootForwardPreservesOtherRepresentations(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		status                  int
	}{
		{"non HTML", "application/json", `{"result":"ok"}`, 200},
		{"upstream unauthorized", "text/html", "login required", 401},
		{"upstream redirect", "text/html", "redirect", 302},
		{"upstream partial response", "text/html", "fragment", 206},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				if tc.status == 302 {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(origin.Close)
			cfg := directConfig(t, origin.URL)
			cfg.RootForwardToVideo = true
			front := rootForwardFront(t, cfg, "handler")
			r, err := rootForwardClient().Get(front + "/")
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			body, err := io.ReadAll(r.Body)
			if err != nil || r.StatusCode != tc.status || string(body) != tc.body || r.Header.Get("Content-Type") != tc.contentType {
				t.Fatalf("upstream representation changed: status=%d body=%q content-type=%q err=%v", r.StatusCode, body, r.Header.Get("Content-Type"), err)
			}
			if tc.status == 302 && r.Header.Get("Location") != "/login" {
				t.Fatal("upstream redirect target changed")
			}
		})
	}
}

func TestRootForwardRevalidatesChangedHTMLRepresentation(t *testing.T) {
	for _, path := range []string{"/", "/v"} {
		t.Run(path, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for _, name := range []string{"If-None-Match", "If-Modified-Since", "Range", "If-Range"} {
					if path == "/" && r.Header.Get(name) != "" {
						t.Errorf("root request retained %s from a different representation", name)
					}
					if path == "/v" && r.Header.Get(name) == "" {
						t.Errorf("non-root request lost %s", name)
					}
				}
				if path == "/" && r.Header.Get("Accept-Encoding") != "identity" {
					t.Error("root HTML did not request an identity representation")
				}
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("ETag", `"original-page"`)
				w.Header().Set("Last-Modified", "Fri, 25 Sep 2026 14:12:59 GMT")
				w.Header().Set("Cache-Control", "public, max-age=60")
				_, _ = io.WriteString(w, rootForwardTestHTML)
			}))
			t.Cleanup(origin.Close)
			cfg := directConfig(t, origin.URL)
			cfg.RootForwardToVideo = true
			front := rootForwardFront(t, cfg, "handler")
			req, _ := http.NewRequest(http.MethodGet, front+path, nil)
			req.Header.Set("If-None-Match", `"original-page"`)
			req.Header.Set("If-Modified-Since", "Fri, 25 Sep 2026 14:12:59 GMT")
			req.Header.Set("Range", "bytes=0-4")
			req.Header.Set("If-Range", `"original-page"`)
			req.Header.Set("Accept-Encoding", "gzip")
			r, err := rootForwardClient().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			body, err := io.ReadAll(r.Body)
			if err != nil || r.StatusCode != 200 {
				t.Fatalf("GET failed: status=%d err=%v", r.StatusCode, err)
			}
			if path == "/" {
				if r.Header.Get("ETag") != "" || r.Header.Get("Last-Modified") != "" || r.Header.Get("Cache-Control") != "private, no-store" || !strings.Contains(string(body), "history.replaceState") {
					t.Fatal("rewritten HTML retained stale cache metadata or omitted browser path normalization")
				}
			} else if r.Header.Get("ETag") != `"original-page"` || r.Header.Get("Cache-Control") != "public, max-age=60" || string(body) != rootForwardTestHTML {
				t.Fatal("original /v representation was changed")
			}
		})
	}
}

func TestRootForwardRejectsUnsupportedHTMLRepresentations(t *testing.T) {
	for _, tc := range []struct {
		name, encoding, body string
	}{
		{"upstream ignores identity", "gzip", "compressed body must not be modified"},
		{"oversized root HTML", "", strings.Repeat("x", (1<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(origin.Close)
			cfg := directConfig(t, origin.URL)
			cfg.RootForwardToVideo = true
			front := rootForwardFront(t, cfg, "handler")
			r, err := rootForwardClient().Get(front + "/")
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			if r.StatusCode != http.StatusBadGateway {
				t.Fatalf("untransformable HTML status=%d; want 502", r.StatusCode)
			}
		})
	}
}

type rootHTMLReadError struct{ err error }

func (r rootHTMLReadError) Read([]byte) (int, error) { return 0, r.err }
func (rootHTMLReadError) Close() error               { return nil }

func TestRootForwardPropagatesHTMLReadFailure(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://proxy.example/", nil)
	prepareRootForward(req)
	want := errors.New("upstream read failed")
	resp := &http.Response{StatusCode: 200, Request: req, Header: http.Header{"Content-Type": {"text/html"}}, Body: rootHTMLReadError{err: want}}
	if err := normalizeRootPage(resp); !errors.Is(err, want) {
		t.Fatalf("read failure was not preserved: %v", err)
	}
}

func TestRootForwardDoesNotPrecedeMetaCSP(t *testing.T) {
	for _, markup := range []string{
		`<meta http-equiv="Content-Security-Policy" content="script-src 'self'">`,
		`<META HTTP-EQUIV='content-security-&#80;olicy' CONTENT="script-src 'none'">`,
	} {
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html><head>"+markup+"</head><body>video</body></html>")
		}))
		cfg := directConfig(t, origin.URL)
		cfg.RootForwardToVideo = true
		front := rootForwardFront(t, cfg, "handler")
		r, err := rootForwardClient().Get(front + "/")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusBadGateway {
			t.Errorf("root transformation bypassed a meta CSP: status=%d", r.StatusCode)
		}
		origin.Close()
	}
}
