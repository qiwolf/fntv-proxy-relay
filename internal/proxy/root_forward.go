package proxy

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
)

type rootForwardKey struct{}

// fnOS mounts its browser router at /v. Normalize the browser location before
// its module scripts execute, without issuing an HTTP redirect to the CDN.
const rootPathBootstrap = `<script>if(location.pathname==="/"){history.replaceState(history.state,"","/v"+location.search+location.hash)}</script>`

func prepareRootForward(req *http.Request) {
	if (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.URL.Path != "/" || req.URL.RawPath != "" {
		return
	}
	*req = *req.WithContext(context.WithValue(req.Context(), rootForwardKey{}, true))
	req.URL.Path = "/v"
	req.Header.Set("Accept-Encoding", "identity")
	// The root page has a different representation from the original /v page.
	for _, name := range []string{"If-None-Match", "If-Modified-Since", "Range", "If-Range"} {
		req.Header.Del(name)
	}
}

func normalizeRootPage(resp *http.Response) error {
	if resp.Request == nil || resp.Request.Context().Value(rootForwardKey{}) != true || resp.StatusCode != http.StatusOK || !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return nil
	}
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
		return fmt.Errorf("root page requires an uncompressed HTML response")
	}
	if resp.Request.Method == http.MethodHead {
		if resp.ContentLength >= 0 {
			resp.ContentLength += int64(len(rootPathBootstrap))
		}
	} else {
		const maxRootHTMLBytes = 1 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxRootHTMLBytes+1))
		_ = resp.Body.Close()
		if err != nil {
			return err
		}
		if len(body) > maxRootHTMLBytes {
			return fmt.Errorf("root HTML exceeds size limit")
		}
		// A meta CSP only applies after its element is parsed. Never inject a
		// synchronous script ahead of such a policy. Conservatively reject the
		// marker anywhere in the bounded HTML, including entity-encoded values.
		if strings.Contains(strings.ToLower(html.UnescapeString(string(body))), "content-security-policy") {
			return fmt.Errorf("root HTML contains a CSP marker; refusing inline injection")
		}
		insertion := bytes.Index(bytes.ToLower(body), []byte("<head>"))
		if insertion >= 0 {
			insertion += len("<head>")
		} else {
			insertion = 0
		}
		page := make([]byte, 0, len(body)+len(rootPathBootstrap))
		page = append(page, body[:insertion]...)
		page = append(page, rootPathBootstrap...)
		page = append(page, body[insertion:]...)
		resp.Body = io.NopCloser(bytes.NewReader(page))
		resp.ContentLength = int64(len(page))
	}
	if resp.ContentLength >= 0 {
		resp.Header.Set("Content-Length", fmt.Sprint(resp.ContentLength))
	}
	resp.Header.Set("Cache-Control", "private, no-store")
	for _, name := range []string{"ETag", "Last-Modified", "Content-MD5", "Accept-Ranges", "Content-Encoding"} {
		resp.Header.Del(name)
	}
	return nil
}
