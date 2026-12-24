package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var randomPathPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func validRandomPath(path string) bool {
	if !randomPathPattern.MatchString(path) || spaRoute("/"+path) {
		return false
	}
	switch path {
	case "api", "images", "thumb", "_nuxt", "_pichost", "cap", "account", "assets", "favicon", "robots", "sitemap":
		return false
	}
	// Do not let a rule shadow an embedded static file or directory.
	if f, err := webFS.Open("web/" + path); err == nil {
		f.Close()
		return false
	}
	return true
}

func (a *app) randomRequest(r *http.Request) bool {
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if !validRandomPath(path) {
		return false
	}
	var exists bool
	if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM random_routes WHERE path=?)", path).Scan(&exists); err != nil {
		return false
	}
	return exists
}

// One statement evaluates the service switch, route scope, allow rules and deny rules
// against the same SQLite snapshot, with no request-supplied filter.
func (a *app) pickRandomImage(path string) (string, error) {
	var key string
	err := a.db.QueryRow(`SELECT i.key FROM random_routes r JOIN images i
 ON (r.user_id=0 OR i.user_id=r.user_id)
 WHERE r.path=? AND r.enabled=1 AND r.invalid=0
 AND EXISTS(SELECT 1 FROM settings WHERE key='randomEnabled' AND value='true')
 AND NOT EXISTS(SELECT 1 FROM image_trash tr WHERE tr.image_key=i.key)
 AND NOT EXISTS(SELECT 1 FROM random_route_tags rt JOIN image_tags it ON it.tag_id=rt.tag_id WHERE rt.route_id=r.id AND rt.mode='deny' AND it.image_key=i.key)
 AND (r.all_images=1 OR (
 EXISTS(SELECT 1 FROM random_route_tags WHERE route_id=r.id AND mode='allow')
 AND ((r.tag_mode='or' AND EXISTS(SELECT 1 FROM random_route_tags rt JOIN image_tags it ON it.tag_id=rt.tag_id WHERE rt.route_id=r.id AND rt.mode='allow' AND it.image_key=i.key))
 OR (r.tag_mode='and' AND NOT EXISTS(SELECT 1 FROM random_route_tags rt WHERE rt.route_id=r.id AND rt.mode='allow' AND NOT EXISTS(SELECT 1 FROM image_tags it WHERE it.tag_id=rt.tag_id AND it.image_key=i.key))))
 ))
 ORDER BY RANDOM() LIMIT 1`, path).Scan(&key)
	return key, err
}

func (a *app) randomImage(w http.ResponseWriter, r *http.Request) {
	w = &noStoreWriter{ResponseWriter: w}
	if a.setting("randomEnabled", "false") != "true" {
		fail(w, 404, "NOT_FOUND", "Random images unavailable")
		return
	}
	if !a.allowImage(w, r) {
		return
	}
	if !a.rate("random:"+a.ip(r), 120, time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many requests")
		return
	}
	key, err := a.pickRandomImage(strings.TrimPrefix(r.URL.Path, "/"))
	if err == sql.ErrNoRows {
		fail(w, 404, "IMAGE_NOT_FOUND", "No images available")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	clone := r.Clone(r.Context())
	clone.URL.Path = "/" + key
	clone.URL.RawPath = ""
	clone.URL.RawQuery = ""
	// Conditional requests for previous random results must not produce stale 304s.
	for _, h := range []string{"If-None-Match", "If-Modified-Since", "If-Match", "If-Unmodified-Since", "If-Range", "Range"} {
		clone.Header.Del(h)
	}
	a.serveImage(w, clone)
}

type noStoreWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *noStoreWriter) prepare() {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cloudflare-CDN-Cache-Control", "no-store")
	w.Header().Del("ETag")
}

func (w *noStoreWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.prepare()
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *noStoreWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}
