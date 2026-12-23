package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

func randomRequest(r *http.Request) bool {
	return (r.Method == "GET" || r.Method == "HEAD") && r.URL.Path == "/random"
}

func parseRandomTags(q url.Values) ([]string, string, bool, error) {
	untagged := q.Get("untagged") == "1" || q.Get("untagged") == "true"
	mode := strings.ToLower(strings.TrimSpace(q.Get("tagMode")))
	if mode == "" {
		mode = "or"
	}
	if mode != "or" && mode != "and" {
		return nil, "", false, errInvalidRandom("Invalid tag mode")
	}
	raw := append([]string{}, q["tag"]...)
	raw = append(raw, q["tags"]...)
	names := []string{}
	seen := map[string]bool{}
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			if utf8.RuneCountInString(name) > 64 {
				return nil, "", false, errInvalidRandom("Invalid tag name")
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) > 50 {
		return nil, "", false, errInvalidRandom("Too many tags")
	}
	if untagged && len(names) > 0 {
		return nil, "", false, errInvalidRandom("Conflicting tag filters")
	}
	return names, mode, untagged, nil
}

type randomError string

func (e randomError) Error() string { return string(e) }

func errInvalidRandom(msg string) error { return randomError(msg) }

func (a *app) pickRandomImage(names []string, mode string, untagged bool) (string, error) {
	conds := []string{"NOT EXISTS(SELECT 1 FROM image_trash tr WHERE tr.image_key=i.key)"}
	args := []any{}
	if untagged {
		conds = append(conds, "NOT EXISTS(SELECT 1 FROM image_tags it WHERE it.image_key=i.key)")
	} else if len(names) > 0 {
		placeholders := strings.Repeat("?,", len(names))
		placeholders = placeholders[:len(placeholders)-1]
		if mode == "and" {
			conds = append(conds, "(SELECT COUNT(DISTINCT t.name) FROM image_tags it JOIN tags t ON t.id=it.tag_id WHERE it.image_key=i.key AND t.name IN ("+placeholders+"))=?")
			for _, name := range names {
				args = append(args, name)
			}
			args = append(args, len(names))
		} else {
			conds = append(conds, "EXISTS(SELECT 1 FROM image_tags it JOIN tags t ON t.id=it.tag_id WHERE it.image_key=i.key AND t.name IN ("+placeholders+"))")
			for _, name := range names {
				args = append(args, name)
			}
		}
	}
	var key string
	err := a.db.QueryRow("SELECT i.key FROM images i WHERE "+strings.Join(conds, " AND ")+" ORDER BY RANDOM() LIMIT 1", args...).Scan(&key)
	return key, err
}

func (a *app) randomImage(w http.ResponseWriter, r *http.Request) {
	if !a.allowImage(w, r) {
		return
	}
	if !a.rate("random:"+a.ip(r), 120, time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many requests")
		return
	}
	names, mode, untagged, err := parseRandomTags(r.URL.Query())
	if err != nil {
		bad(w, err.Error())
		return
	}
	key, err := a.pickRandomImage(names, mode, untagged)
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
	a.serveImage(&noStoreWriter{ResponseWriter: w}, clone)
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
