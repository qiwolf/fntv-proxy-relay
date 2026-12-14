package handler

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// RestoreSTRMDirect handles the file-only response from fnOS 0.9.9. The
// filename must come from the authenticated upstream, never the request.
func (h *StreamHandler) RestoreSTRMDirect(body []byte) ([]byte, int, error) {
	if h.mode != "relay" || h.directURL == nil {
		return body, 0, nil
	}
	var root map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if dec.Decode(&root) != nil || root["code"] != json.Number("0") || root["msg"] != "" {
		return body, 0, nil
	}
	data, _ := root["data"].(map[string]any)
	f, _ := data["file_stream"].(map[string]any)
	cloud, hasCloud := data["cloud_storage_info"]
	if len(data) != 2 || !hasCloud || cloud != nil || f["can_play"] != json.Number("1") || f["play_error"] != "" || f["type"] != json.Number("1") {
		return body, 0, nil
	}
	path, _ := f["path"].(string)
	ticket, _, err := h.STRMTicket(path)
	if err != nil {
		return nil, 0, err
	}
	if ticket == "" {
		return body, 0, nil
	}
	data["cloud_storage_info"] = map[string]any{
		"cloud_storage_type": 9001, "valid": true, "disabled": false,
		"cloud_nick_name": "STRM", "dav_username": "", "is_vip": false,
	}
	data["direct_link_qualities"] = []any{map[string]any{
		"url": ticket, "is_m3u8": false, "bitrate": 0, "progressive": false, "resolution": "原画",
	}}
	out, err := json.Marshal(root)
	return out, 1, err
}

// STRMTicket accepts a path obtained from the authorized upstream response.
// Never use a client-provided path. No source URL is returned to the caller.
func (h *StreamHandler) STRMTicket(path string) (string, string, error) {
	if h.mode != "relay" || h.directURL == nil {
		return "", "", nil
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.Contains(path, "\\") || !strings.EqualFold(filepath.Ext(path), ".strm") {
		return "", "", nil
	}
	// Resolve only within configured mounts, and only read small regular files.
	path, err := h.resolveStrmPath(path, true)
	if err != nil {
		return "", "", nil
	}
	stat, err := os.Stat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > 65536 {
		return "", "", nil
	}
	raw, err := ReadStrmFile(path)
	if err != nil || strings.ContainsAny(raw, "\r\n") {
		return "", "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || !h.isAllowedURL(u) || !strings.HasPrefix(u.Path, "/dav/") {
		return "", "", nil
	}
	ticket, err := h.directURL(raw)
	if err != nil || ticket == "" {
		return "", "", errors.New("STRM ticket unavailable")
	}
	return ticket, strings.ToLower(strings.TrimPrefix(filepath.Ext(u.Path), ".")), nil
}
