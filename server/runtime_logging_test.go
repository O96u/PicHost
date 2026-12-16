package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRuntimeAccessLogging(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	cfg := runtimeLogConfig{access: true}
	for _, tc := range []struct {
		path string
		status int
		logged bool
	}{
		{"/api/auth/login?token=secret-query", 200, true},
		{"/api/health", 200, false},
		{"/api/health", 503, true},
		{"/_nuxt/secret-file.js", 200, false},
		{"/images/secret-file.webp", 200, false},
		{"/images/secret-file.webp", 404, true},
		{"/api/unknown/secret-path", 403, true},
		{"/api/images/upload", 500, true},
		{"/api/images", 302, true},
	} {
		buf.Reset()
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("Authorization", "secret-header")
		rec := httptest.NewRecorder()
		h := runtimeAccessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte("abc"))
		}), cfg, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status || rec.Body.String() != "abc" {
			t.Fatalf("%s: response changed", tc.path)
		}
		got := buf.String()
		if (got != "") != tc.logged || strings.Contains(got, "secret-") {
			t.Fatalf("%s: unexpected log %q", tc.path, got)
		}
		if tc.logged && (!strings.Contains(got, "duration_ms") || !strings.Contains(got, `"bytes":3`)) {
			t.Fatalf("missing access fields: %s", got)
		}
	}
}

func TestAccessResponseImplicitStatusAndFlush(t *testing.T) {
	rec := httptest.NewRecorder()
	w := &accessResponse{ResponseWriter: rec}
	w.Flush()
	_, _ = w.Write([]byte("abc"))
	w.WriteHeader(500)
	if !rec.Flushed || w.status != 200 || w.bytes != 3 || rec.Code != 200 {
		t.Fatalf("incorrect response accounting: %+v", w)
	}
}

func TestRuntimeLogFilters(t *testing.T) {
	if (runtimeLogConfig{}).enabled("api", 500) {
		t.Fatal("disabled access log emitted a request")
	}
	cfg := runtimeLogConfig{access: true, health: true, static: true, images: true}
	for _, kind := range []string{"health", "static", "image", "asset-or-image", "api"} {
		if !cfg.enabled(kind, 200) {
			t.Fatalf("enabled category suppressed: %s", kind)
		}
	}
}
