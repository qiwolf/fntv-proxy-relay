package handler

import (
	"errors"
	"fmt"
	"fntv-proxy/internal/config"
	"os"
	"strings"
	"testing"
)

func TestSTRM099(t *testing.T) {
	root := t.TempDir()
	path := root + "/movie.strm"
	const raw = "http://u:private@source:9876/dav/movie.mkv"
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(raw)
	h := NewStreamHandler(nil, nil, "relay", []string{"source:9876"}, []string{root})
	h.SetDirectRelay(func(s string) (string, error) {
		if s != raw {
			t.Fatal("unexpected input")
		}
		return "https://gateway/ticket", nil
	})
	body := fmt.Sprintf(`{"code":0,"msg":"","data":{"cloud_storage_info":null,"file_stream":{"type":1,"path":%q,"can_play":1,"play_error":""}}}`, path)
	out, n, err := h.RestoreSTRMDirect([]byte(body))
	if err != nil || n != 1 || !strings.Contains(string(out), "https://gateway/ticket") || !strings.Contains(string(out), `"valid":true`) || !strings.Contains(string(out), `"cloud_storage_type":9001`) || strings.Contains(string(out), "private") {
		t.Fatal("missing or unsafe ticket")
	}
	h.SetSTRMDirectoryMap([]config.STRMDirectoryMapping{{Source: "/remote", Local: root}})
	mapped := strings.Replace(body, path, "/remote/movie.strm", 1)
	if _, n, e := h.RestoreSTRMDirect([]byte(mapped)); e != nil || n != 1 {
		t.Fatal("mapped ticket missing")
	}
	if _, n, e := h.RestoreSTRMDirect([]byte(body)); e != nil || n != 0 {
		t.Fatal("unmapped path accepted")
	}
	h.SetSTRMDirectoryMap(nil)
	unchanged := func(b string) {
		t.Helper()
		o, n, e := h.RestoreSTRMDirect([]byte(b))
		if e != nil || n != 0 || string(o) != b {
			t.Fatal("unexpected rewrite")
		}
	}
	for _, pair := range [][2]string{{"play\":1", "play\":0"}, {"code\":0", "code\":1"}, {"error\":\"\"", "error\":\"denied\""}, {"null", "{}"}, {"null", "null,\"direct_link_qualities\":[]"}} {
		unchanged(strings.Replace(body, pair[0], pair[1], 1))
	}
	outside := t.TempDir() + "/outside.strm"
	if err := os.WriteFile(outside, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	unchanged(strings.Replace(body, path, outside, 1))
	if err := os.Symlink(outside, root+"/link.strm"); err != nil {
		t.Fatal(err)
	}
	unchanged(strings.Replace(body, path, root+"/link.strm", 1))
	write("http://elsewhere/dav/test")
	unchanged(body)
	write(raw)
	h.SetDirectRelay(func(string) (string, error) { return "", errors.New(raw) })
	if o, _, e := h.RestoreSTRMDirect([]byte(body)); o != nil || e == nil || strings.Contains(e.Error(), "private") {
		t.Fatal("issuer failure")
	}
}
