package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var (
	playbackPath  = regexp.MustCompile(`(?i)^/emby/items/([0-9a-f]{32})/playbackinfo$`)
	videoPath     = regexp.MustCompile(`(?i)^/(?:emby/){0,2}videos/([0-9a-f]{32})/stream(?:\.[a-z0-9]{1,10})?$`)
	fnID          = regexp.MustCompile(`(?i)^[0-9a-f]{32}$`)
	containerName = regexp.MustCompile(`^[a-z0-9]{1,10}$`)
)

type playbackUser struct {
	ID     string
	Policy struct {
		EnableMediaPlayback bool
		IsDisabled          *bool
	}
}
type fnSource struct {
	ID                                                            string `json:"Id"`
	Path, Protocol, Type, DisplayTitle                            string
	RunTimeTicks                                                  int64
	MediaStreams                                                  json.RawMessage
	SupportsProbing                                               bool
	Container                                                     string
	SupportsDirectPlay, SupportsDirectStream, SupportsTranscoding bool
	DirectStreamUrl                                               string
	AddApiKeyToDirectStreamUrl                                    bool
}
type fnItem struct {
	ID, Path, MediaType, PlayAccess, Type string
	MediaSources                          []fnSource
}

// Query only the configured fnOS server, using the caller's Emby session.
// Never follow a redirect with credentials or use a service account.
func (s *Server) fnLookup(ctx context.Context, caller *http.Request, path string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.config.GetTargetAddr(), "/")+"/emby/"+path, nil)
	if err != nil {
		return false
	}
	for _, name := range []string{"X-Emby-Authorization", "X-Emby-Token", "Authorization", "X-MediaBrowser-Token", "X-Emby-Device-Id", "User-Agent"} {
		if v := caller.Header.Get(name); v != "" {
			req.Header.Set(name, v)
		}
	}
	if req.Header.Get("X-Emby-Authorization") == "" && strings.HasPrefix(strings.ToLower(req.Header.Get("Authorization")), "mediabrowser ") {
		req.Header.Set("X-Emby-Authorization", req.Header.Get("Authorization"))
	}
	if req.Header.Get("X-Emby-Token") == "" {
		if token := caller.URL.Query().Get("api_key"); token != "" {
			req.Header.Set("X-Emby-Token", token)
		}
	}
	if req.Header.Get("X-Emby-Authorization") == "" && req.Header.Get("Authorization") == "" && req.Header.Get("X-Emby-Token") == "" && req.Header.Get("X-MediaBrowser-Token") == "" {
		return false
	}
	client := http.Client{Transport: s.proxy.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Do(req)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return false
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	return err == nil && len(data) <= limit && json.Unmarshal(data, out) == nil
}

func (s *Server) recoverPlayback(resp *http.Response) bool {
	r := resp.Request
	if resp.StatusCode != 400 || resp.ContentLength != 0 || r.Method != "POST" || os.Getenv("FNTV_STRM_099") != "1" || s.config.GetDeliveryMode() != "direct" || r.URL.RawPath != "" {
		return false
	}
	m := playbackPath.FindStringSubmatch(r.URL.Path)
	q, err := url.ParseQuery(r.URL.RawQuery)
	if m == nil || err != nil || len(q["UserId"]) != 1 || !fnID.MatchString(q.Get("UserId")) || !strings.EqualFold(q.Get("IsPlayback"), "true") {
		return false
	}
	uid, id := q.Get("UserId"), m[1]
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var user playbackUser
	if !s.fnLookup(ctx, r, "Users/Me", &user) || user.ID != uid || !user.Policy.EnableMediaPlayback || user.Policy.IsDisabled == nil || *user.Policy.IsDisabled {
		return false
	}
	var item fnItem
	if !s.fnLookup(ctx, r, "Users/"+uid+"/Items/"+id+"?Fields=Path,MediaSources,MediaStreams", &item) || item.ID != id || item.MediaType != "Video" || (item.PlayAccess != "" && item.PlayAccess != "Full") || len(item.MediaSources) != 1 {
		return false
	}
	src := item.MediaSources[0]
	// fnOS may omit the top-level Path for episodes with a single source.
	pathMatches := src.Path != "" && (item.Path == src.Path || (item.Type == "Episode" && item.Path == ""))
	if !fnID.MatchString(src.ID) || src.Protocol != "File" || !pathMatches || (q.Get("MediaSourceId") != "" && q.Get("MediaSourceId") != src.ID) {
		return false
	}
	ticket, ext, err := s.streamHandler.STRMTicket(src.Path)
	if err != nil || ticket == "" || !containerName.MatchString(ext) {
		return false
	}
	// A random play-session capability also supports players that construct
	// /Videos/{id}/stream themselves. Never populate the ID-only legacy cache.
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return false
	}
	sid := "fr8" + hex.EncodeToString(nonce[:])
	src.Container = ext
	src.Path = ticket
	src.Protocol = "Http"
	src.SupportsDirectPlay = true
	src.SupportsDirectStream = true
	// VidHub prepends its Emby base. Accept older URLs in sessionStream too.
	src.DirectStreamUrl = "/videos/" + id + "/stream." + ext + "?Static=true&MediaSourceId=" + src.ID + "&PlaySessionId=" + sid
	body, err := json.Marshal(map[string]any{"MediaSources": []fnSource{src}, "PlaySessionId": sid})
	if err != nil {
		return false
	}
	s.cache.SetStreamURL("play:"+sid+":"+id+":"+src.ID, ticket)
	resp.Body.Close()
	resp.StatusCode = http.StatusOK
	resp.Status = "200 OK"
	resp.Header = make(http.Header)
	resp.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp.Header.Set("Cache-Control", "private, no-store")
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.TransferEncoding = nil
	return true
}

func (s *Server) sessionStream(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	m := videoPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return false
	}
	q := r.URL.Query()
	sid := q.Get("PlaySessionId")
	if os.Getenv("FNTV_STRM_099") != "1" || len(sid) != 35 || !strings.HasPrefix(sid, "fr8") || !fnID.MatchString(sid[3:]) {
		return false
	}
	entry, ok := s.cache.GetStreamURL("play:" + sid + ":" + m[1] + ":" + q.Get("MediaSourceId"))
	w.Header().Set("Cache-Control", "private, no-store")
	if !ok {
		http.Error(w, "play session unavailable", http.StatusGone)
		return true
	}
	w.Header().Set("Location", entry.URL)
	w.WriteHeader(http.StatusFound)
	return true
}
