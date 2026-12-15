package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFnPlaybackCompatibility(t *testing.T) {
	uid, id, src := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	path := "/emby/Items/" + id + "/PlaybackInfo"
	for _, scenario := range []string{"ok", "episode", "missing-movie-path", "episode-conflict", "off", "not-playing", "nonempty", "unauthorized", "forbidden", "wrong-user", "disabled", "policy", "redirect", "wrong-item", "denied", "wrong-source", "multi", "no-auth", "not-strm", "outside", "bad-host", "normal"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("FNTV_STRM_099", "1")
			if scenario == "off" {
				t.Setenv("FNTV_STRM_099", "0")
			}
			root := t.TempDir()
			file := filepath.Join(root, "movie.strm")
			if scenario == "not-strm" {
				file += ".mkv"
			}
			if scenario == "outside" {
				file = filepath.Join(t.TempDir(), "external.strm")
			}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case path:
					switch scenario {
					case "unauthorized":
						w.WriteHeader(401)
					case "forbidden":
						w.WriteHeader(403)
					case "normal":
						fmt.Fprint(w, `{"MediaSources":[]}`)
					case "nonempty":
						http.Error(w, "failure", 400)
					default:
						w.WriteHeader(400)
					}
				case "/emby/Users/Me":
					if r.Header.Get("X-Emby-Authorization") != "session" {
						t.Error("wrong session")
					}
					if scenario == "redirect" {
						http.Redirect(w, r, "/elsewhere", 302)
						return
					}
					user := uid
					if scenario == "wrong-user" {
						user = src
					}
					fmt.Fprintf(w, `{"Id":%q,"Policy":{"IsDisabled":%t,"EnableMediaPlayback":%t}}`, user, scenario == "disabled", scenario != "policy")
				case "/emby/Users/" + uid + "/Items/" + id:
					item := id
					if scenario == "wrong-item" {
						item = src
					}
					access := "Full"
					if scenario == "denied" {
						access = "None"
					}
					ms := fmt.Sprintf(`{"Id":%q,"Protocol":"File","Path":%q}`, src, file)
					if scenario == "multi" {
						ms += "," + ms
					}
					kind, top := "Movie", file
					switch scenario {
					case "episode":
						kind, top = "Episode", ""
					case "missing-movie-path":
						top = ""
					case "episode-conflict":
						kind, top = "Episode", file+".other"
					}
					fmt.Fprintf(w, `{"Id":%q,"Type":%q,"MediaType":"Video","Path":%q,"PlayAccess":%q,"MediaSources":[%s]}`, item, kind, top, access, ms)
				default:
					t.Errorf("unexpected upstream request %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer upstream.Close()
			cfg := directConfig(t, upstream.URL)
			cfg.AllowedStrmRoots = []string{root}
			s := directServer(t, cfg)
			host := strings.TrimPrefix(upstream.URL, "http://")
			if scenario == "bad-host" {
				host = "elsewhere.invalid"
			}
			if err := os.WriteFile(file, []byte("http://u:private@"+host+"/dav/a.mkv"), 0600); err != nil {
				t.Fatal(err)
			}
			query := "?UserId=" + uid + "&IsPlayback=true"
			if scenario == "not-playing" {
				query = "?UserId=" + uid
			}
			if scenario == "wrong-source" {
				query += "&MediaSourceId=" + id
			}
			req := httptest.NewRequest("POST", path+query, nil)
			if scenario != "no-auth" {
				req.Header.Set("X-Emby-Authorization", "session")
			}
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)
			if scenario != "ok" && scenario != "episode" {
				code := map[string]int{"unauthorized": 401, "forbidden": 403, "normal": 200}[scenario]
				if code == 0 {
					code = 400
				}
				if w.Code != code || (scenario == "nonempty" && w.Body.String() != "failure\n") || (scenario == "normal" && w.Body.String() != `{"MediaSources":[]}`) {
					t.Fatalf("unexpected response %d", w.Code)
				}
				return
			}
			var p struct {
				MediaSources  []fnSource
				PlaySessionId string
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.MediaSources) != 1 || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), file) {
				t.Fatalf("invalid fallback %d", w.Code)
			}
			m := p.MediaSources[0]
			if m.Container != "mkv" || !strings.HasPrefix(m.Path, "http://media.example/") || !strings.Contains(m.DirectStreamUrl, p.PlaySessionId) {
				t.Fatal("missing ticket")
			}
			if _, ok := s.cache.Get(src); ok {
				t.Fatal("leaked to shared cache")
			}
			u, _ := url.Parse(m.DirectStreamUrl)
			if !strings.HasPrefix(u.Path, "/videos/") {
				t.Fatal("client will prepend its own Emby base")
			}
			for _, prefix := range []string{"", "/emby", "/emby/emby"} {
				for _, method := range []string{"HEAD", "GET"} {
					req = httptest.NewRequest(method, prefix+u.String(), nil)
					req.Header.Set("Range", "bytes=0-")
					w = httptest.NewRecorder()
					s.Handler().ServeHTTP(w, req)
					if w.Code != 302 || w.Header().Get("Location") != m.Path {
						t.Fatalf("%s %s stream redirect failed", method, prefix)
					}
				}
			}
			for _, v := range []string{src, id} {
				w = httptest.NewRecorder()
				s.Handler().ServeHTTP(w, httptest.NewRequest("GET", strings.Replace(u.String(), v, uid, 1), nil))
				if w.Code != 410 {
					t.Fatal("session not bound")
				}
			}
		})
	}
}
