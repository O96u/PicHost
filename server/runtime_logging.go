package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type runtimeLogConfig struct {
	access, health, static, images bool
}

func logBool(name string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		slog.Warn("invalid log setting; using default", "setting", name)
		return fallback
	}
	return v
}

func configureRuntimeLogging(output io.Writer) runtimeLogConfig {
	var level slog.Level
	raw := strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	if raw != "" && level.UnmarshalText([]byte(raw)) != nil {
		level = slog.LevelInfo
		slog.Warn("invalid LOG_LEVEL; using INFO")
	}
	opts := &slog.HandlerOptions{Level: level}
	format := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_FORMAT")))
	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(output, opts)
	} else {
		handler = slog.NewTextHandler(output, opts)
	}
	slog.SetDefault(slog.New(handler))
	if format != "" && format != "text" && format != "json" {
		slog.Warn("invalid LOG_FORMAT; using text")
	}
	return runtimeLogConfig{
		access: logBool("ACCESS_LOG", true),
		health: logBool("LOG_HEALTHCHECK", false),
		static: logBool("LOG_STATIC", false),
		images: logBool("LOG_IMAGE_ACCESS", false),
	}
}

// Preserve streaming and ResponseController access without buffering bodies.
type accessResponse struct {
	http.ResponseWriter
	status int
	bytes int64
}

func (w *accessResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *accessResponse) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.ResponseWriter.WriteHeader(code)
	if code >= 200 || code == http.StatusSwitchingProtocols {
		w.status = code
	}
}

func (w *accessResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

func (w *accessResponse) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *accessResponse) Flush() { _ = w.FlushError() }

// Never log query strings, headers or arbitrary path segments. Only known
// API routes and document categories are retained; image keys are redacted.
func accessLogRoute(path string) (route, kind string) {
	switch path {
	case "/api/health", "/api/startup", "/_pichost/cdn-probe":
		return path, "health"
	case "/", "/api", "/api/":
		return path, "document"
	}
	if path == "/random" {
		return "/random", "image"
	}
	if strings.HasPrefix(path, "/images/") || strings.HasPrefix(path, "/thumb/") {
		return "/images/{key}", "image"
	}
	if strings.HasPrefix(path, "/_nuxt/") || path == "/favicon.png" || path == "/robots.txt" {
		return "/{asset}", "static"
	}
	if strings.HasPrefix(path, "/api/") {
		switch path {
		case "/api/auth/status", "/api/auth/config", "/api/auth/me", "/api/auth/login", "/api/auth/logout", "/api/auth/register", "/api/auth/password", "/api/auth/account", "/api/auth/captcha", "/api/auth/captcha/confirm",
			"/api/setup", "/api/images", "/api/images/upload", "/api/index.php", "/api/images/trash", "/api/images/trash/restore", "/api/images/search", "/api/images/count", "/api/images/details", "/api/images/replace", "/api/images/batch-delete",
			"/api/settings", "/api/logs", "/api/stats", "/api/storage-backends", "/api/admin/storage", "/api/admin/users", "/api/admin/runtime", "/api/tags", "/api/user/settings", "/api/user/api-token", "/api/user/api-token/reveal", "/api/user/api-token/regenerate", "/api/user/quota", "/api/user/upload-policy":
			return path, "api"
		default:
			return "/api/{route}", "api"
		}
	}
	// Legacy image URLs and arbitrary unknown paths must not expose filenames.
	if strings.Contains(path, ".") {
		return "/{asset-or-image}", "asset-or-image"
	}
	return "/{page}", "document"
}

func (c runtimeLogConfig) enabled(kind string, status int) bool {
	if !c.access {
		return false
	}
	// Always retain failures, even on otherwise quiet routes.
	if status >= 400 {
		return true
	}
	switch kind {
	case "health":
		return c.health
	case "static":
		return c.static
	case "image":
		return c.images
	case "asset-or-image":
		return c.static || c.images
	default:
		return true
	}
}

func safeLogMethod(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
		return method
	default:
		return "OTHER"
	}
}

func runtimeAccessLog(next http.Handler, config runtimeLogConfig, clientIP func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		route, kind := accessLogRoute(r.URL.Path)
		out := &accessResponse{ResponseWriter: w}
		defer func() {
			p := recover()
			status := out.status
			if status == 0 {
				status = http.StatusOK
			}
			if p != nil {
				// Preserve net/http panic recovery and connection-abort semantics.
				// Do not log panic values: they can contain credentials.
				if p != http.ErrAbortHandler {
					slog.Error("HTTP handler panic", "method", safeLogMethod(r.Method), "route", route, "status", status)
				}
				panic(p)
			}
			if !config.enabled(kind, status) {
				return
			}
			level := slog.LevelInfo
			if status >= 500 {
				level = slog.LevelError
			} else if status >= 400 {
				level = slog.LevelWarn
			}
			if !slog.Default().Enabled(context.Background(), level) {
				return
			}
			ip := peerIP(r)
			if clientIP != nil {
				ip = net.ParseIP(clientIP(r))
			}
			slog.Log(context.Background(), level, "HTTP request",
				"method", safeLogMethod(r.Method), "route", route, "status", status,
				"duration_ms", float64(time.Since(start).Microseconds())/1000,
				"bytes", out.bytes, "client_ip", ip.String())
		}()
		next.ServeHTTP(out, r)
	})
}
