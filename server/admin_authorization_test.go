package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Discover the registered administrator routes rather than maintaining a
// second, easily outdated list. Non-admin-prefix compatibility routes must
// also be covered; a removed or renamed alias must be reviewed explicitly.
func adminRoutePatterns(t *testing.T) []string {
	t.Helper()
	aliases := map[string]bool{
		"GET /api/settings":                        false,
		"PATCH /api/settings":                      false,
		"POST /api/settings/api-token/regenerate":  false,
		"GET /api/version/latest":                  false,
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	patterns := make(map[string]bool)
	adminCount := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "HandleFunc" && sel.Sel.Name != "Handle") {
				return true
			}
			if len(call.Args) == 0 {
				t.Fatalf("cannot inspect route at %s", fset.Position(call.Pos()))
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Fatalf("non-literal route at %s: update administrator coverage", fset.Position(call.Pos()))
			}
			pattern, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			_, path, hasMethod := strings.Cut(pattern, " ")
			if !hasMethod {
				path = pattern
			}
			if strings.HasPrefix(path, "/api/admin/") || path == "/api/admin" {
				if !hasMethod {
					t.Fatalf("administrator route has no explicit method: %s", pattern)
				}
				adminCount++
				patterns[pattern] = true
			}
			if _, ok := aliases[pattern]; ok {
				aliases[pattern] = true
				patterns[pattern] = true
			}
			return true
		})
	}
	if adminCount == 0 {
		t.Fatal("no administrator routes discovered")
	}
	for alias, found := range aliases {
		if !found {
			t.Fatalf("administrator alias not registered: %s", alias)
		}
	}
	var routes []string
	for pattern := range patterns {
		routes = append(routes, pattern)
		// Go's ServeMux also dispatches HEAD to a GET registration.
		if strings.HasPrefix(pattern, "GET ") {
			head := "HEAD " + strings.TrimPrefix(pattern, "GET ")
			if !patterns[head] {
				routes = append(routes, head)
			}
		}
	}
	sort.Strings(routes)
	return routes
}

func TestAdministratorRouteAuthorization(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "")
	t.Setenv("SITE_BASE_URL", "")
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.stopJobs()
	h := a.handler()

	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, http.StatusOK)
	admin := w.Result().Cookies()[0]
	requireCode(t, invoke(h, "POST", "/api/admin/users", `{"username":"ordinary","password":"test-password","role":"user"}`, admin), http.StatusOK)
	var id int64
	if err := a.db.QueryRow("SELECT id FROM users WHERE username='ordinary'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	session := httptest.NewRecorder()
	if err := a.createSession(session, httptest.NewRequest("GET", "/", nil), &user{ID: id, Username: "ordinary", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	ordinary := session.Result().Cookies()[0]
	requireCode(t, invoke(h, "GET", "/api/auth/me", "", ordinary), http.StatusOK)
	requireCode(t, invoke(h, "GET", "/api/user/settings", "", ordinary), http.StatusOK)

	// Positive controls: legitimate administrator sessions still work.
	// These reads do not start jobs, contact external providers or modify data.
	for _, path := range []string{
		"/api/admin/users",
		"/api/settings",
		"/api/admin/storage",
		"/api/admin/storage/templates",
		"/api/admin/backup/jobs",
	} {
		t.Run("admin_allowed"+path, func(t *testing.T) {
			requireCode(t, invoke(h, "GET", path, "", admin), http.StatusOK)
		})
	}

	routes := adminRoutePatterns(t)
	t.Logf("checking %d administrator method/path combinations (including HEAD)", len(routes))
	type credential struct {
		name string
		cookie *http.Cookie
		rawToken string
		want int
	}
	check := func(t *testing.T, cred credential) {
		t.Helper()
		for _, pattern := range routes {
			t.Run(pattern, func(t *testing.T) {
				method, path, _ := strings.Cut(pattern, " ")
				switch {
				case strings.HasPrefix(path, "/api/admin/users/"):
					path = strings.ReplaceAll(path, "{id}", strconv.FormatInt(id, 10))
				case strings.HasPrefix(path, "/api/admin/storage/"):
					path = strings.ReplaceAll(path, "{id}", "local")
				default:
					path = strings.ReplaceAll(path, "{id}", "rbac-test-job")
				}
				path = strings.ReplaceAll(path, "{name}", "rbac-test.tar.gz")
				if strings.ContainsAny(path, "{}") {
					t.Fatalf("unhandled route parameter in %s", pattern)
				}
				body := ""
				if method == "POST" || method == "PATCH" || method == "PUT" || method == "DELETE" {
					body = "{}"
				}
				// Exercise meaningful privilege-escalation and configuration writes,
				// not only malformed requests.
				switch pattern {
				case "POST /api/admin/users":
					body = `{"username":"unauthorized","password":"test-password","role":"admin"}`
				case "PATCH /api/admin/users/{id}":
					body = `{"role":"admin"}`
				case "PATCH /api/settings":
					body = `{"siteName":"Unauthorized","allowRegistration":true}`
				case "POST /api/settings/api-token/regenerate":
					body = `{"scope":"manage"}`
				}
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				if cred.cookie != nil {
					req.AddCookie(cred.cookie)
				}
				if cred.rawToken != "" {
					req.Header.Set("Auth-Token", cred.rawToken)
				}
				res := httptest.NewRecorder()
				h.ServeHTTP(res, req)
				requireCode(t, res, cred.want)
				if method == "HEAD" {
					return
				}
				var denied struct {
					Success bool
					Error struct {
						Code string
						Message string
					}
				}
				if err := json.Unmarshal(res.Body.Bytes(), &denied); err != nil {
					t.Fatalf("invalid authorization response: %v", err)
				}
				wantCode, wantMessage := "UNAUTHORIZED", "Authentication required"
				if cred.want == http.StatusForbidden {
					wantCode, wantMessage = "FORBIDDEN", "Administrator required"
				}
				if denied.Success || denied.Error.Code != wantCode || denied.Error.Message != wantMessage {
					t.Fatalf("expected administrator authorization denial %s: %s", wantCode, res.Body.String())
				}
			})
		}
	}

	for _, cred := range []credential{
		{name: "anonymous", want: http.StatusUnauthorized},
		{name: "ordinary_session", cookie: ordinary, want: http.StatusForbidden},
	} {
		t.Run(cred.name, func(t *testing.T) { check(t, cred) })
	}

	// Generate genuine tokens through the application. Both scopes are checked
	// separately because regeneration revokes the previous token.
	generate := func(t *testing.T, cookie *http.Cookie, scope string) string {
		t.Helper()
		res := invoke(h, "POST", "/api/user/api-token/regenerate", `{"scope":"`+scope+`"}`, cookie)
		requireCode(t, res, http.StatusOK)
		var payload struct{ APIUploadToken string }
		if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil || payload.APIUploadToken == "" {
			t.Fatal("token generation failed")
		}
		if u := a.token(payload.APIUploadToken, true); u == nil || u.Role != "user" {
			t.Fatal("valid token must have ordinary-user permissions")
		}
		return payload.APIUploadToken
	}
	for _, scope := range []string{"upload", "manage"} {
		t.Run(scope, func(t *testing.T) {
			userToken := generate(t, ordinary, scope)
			adminToken := generate(t, admin, scope)
			for _, cred := range []credential{
				{name: "ordinary_token", rawToken: userToken, want: http.StatusUnauthorized},
				{name: "admin_token", rawToken: adminToken, want: http.StatusUnauthorized},
				{name: "ordinary_session_with_admin_token", cookie: ordinary, rawToken: adminToken, want: http.StatusForbidden},
			} {
				t.Run(cred.name, func(t *testing.T) { check(t, cred) })
			}
		})
	}

	var role string
	var count int
	if err := a.db.QueryRow("SELECT role FROM users WHERE id=?", id).Scan(&role); err != nil || role != "user" {
		t.Fatal("ordinary user role changed")
	}
	if err := a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil || count != 2 {
		t.Fatal("unexpected account changes")
	}
	if a.setting("allow_registration", "false") != "false" || a.setting("siteName", "PicHost") != "PicHost" {
		t.Fatal("unauthorized global settings change")
	}
	if err := a.db.QueryRow("SELECT COUNT(*) FROM backup_jobs").Scan(&count); err != nil || count != 0 {
		t.Fatal("unauthorized job creation")
	}
}
