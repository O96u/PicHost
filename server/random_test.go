package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func uploadNamedPNG(t *testing.T, h http.Handler, cookie *http.Cookie, name, tags string, fill color.Color) (string, []byte) {
	t.Helper()
	raw := fixturePNG(t, fill)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("files", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(raw); err != nil {
		t.Fatal(err)
	}
	if tags != "" {
		_ = mw.WriteField("tagNames", tags)
	}
	if err = mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/images/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	requireCode(t, w, 200)
	var result struct {
		Items []struct{ Key string }
	}
	if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Items) != 1 {
		t.Fatalf("upload response: %s", w.Body.String())
	}
	return result.Items[0].Key, raw
}

func requireRandomImage(t *testing.T, w *httptest.ResponseRecorder, allowed ...[]byte) {
	t.Helper()
	requireCode(t, w, 200)
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "image/") {
		t.Fatalf("random response is not an image: %s", w.Header().Get("Content-Type"))
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("random image must not be cached: %s", w.Header().Get("Cache-Control"))
	}
	for _, raw := range allowed {
		if bytes.Equal(w.Body.Bytes(), raw) {
			return
		}
	}
	t.Fatalf("random image bytes did not match the expected pool")
}

func TestRandomImageLink(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "")
	t.Setenv("SITE_BASE_URL", "")
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, 200)
	cookie := w.Result().Cookies()[0]
	for _, name := range []string{"wallpaper", "cover", "nsfw"} {
		requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"`+name+`"}`, cookie), 200)
	}
	plainKey, _ := uploadNamedPNG(t, h, cookie, "plain.png", "", color.White)
	allowedKey, _ := uploadNamedPNG(t, h, cookie, "tagged.png", `["wallpaper"]`, color.Black)
	bothKey, _ := uploadNamedPNG(t, h, cookie, "both.png", `["wallpaper","cover"]`, color.RGBA{R: 20, G: 40, B: 60, A: 255})
	_, _ = uploadNamedPNG(t, h, cookie, "excluded.png", `["wallpaper","cover","nsfw"]`, color.RGBA{R: 200, G: 40, B: 60, A: 255})
	plain := invoke(h, "GET", "/"+plainKey, "", nil).Body.Bytes()
	allowed := invoke(h, "GET", "/"+allowedKey, "", nil).Body.Bytes()
	both := invoke(h, "GET", "/"+bothKey, "", nil).Body.Bytes()
	api := "/api/admin/random-routes"
	var wall, cover, deny int64
	for name, target := range map[string]*int64{"wallpaper": &wall, "cover": &cover, "nsfw": &deny} {
		if err = a.db.QueryRow("SELECT id FROM tags WHERE name=?", name).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	body := func(path, mode string, enabled, all bool) string {
		v, _ := json.Marshal(randomRoute{Name: "test", Path: path, Enabled: enabled, AllImages: all, TagMode: mode, AllowTagIDs: func() []int64 {
			if all {
				return nil
			}
			return []int64{wall, cover}
		}(), DenyTagIDs: []int64{deny}})
		return string(v)
	}
	requireCode(t, invoke(h, "GET", api, "", nil), 401)
	requireCode(t, invoke(h, "POST", api, body("settings", "or", true, false), cookie), 400)
	requireCode(t, invoke(h, "POST", api, body("cover", "or", true, false), cookie), 200)
	requireCode(t, invoke(h, "POST", api, body("cover", "or", true, false), cookie), 409)
	requireCode(t, invoke(h, "GET", "/cover", "", nil), 404)
	requireCode(t, invoke(h, "PATCH", api, `{"enabled":true}`, cookie), 200)
	requireCode(t, invoke(h, "GET", "/random", "", nil), 404)
	for _, url := range []string{"/cover", "/cover?tags=nsfw", "/cover?tagMode=xor", "/cover?untagged=1", "/cover?tag=nsfw"} {
		for i := 0; i < 5; i++ {
			requireRandomImage(t, invoke(h, "GET", url, "", nil), allowed, both)
		}
	}
	requireCode(t, invoke(h, "POST", api, body("all", "or", true, true), cookie), 200)
	for i := 0; i < 8; i++ {
		requireRandomImage(t, invoke(h, "GET", "/all", "", nil), plain, allowed, both)
	}
	requireCode(t, invoke(h, "PATCH", api+"/1", body("cover", "and", true, false), cookie), 200)
	requireRandomImage(t, invoke(h, "GET", "/cover", "", nil), both)
	req := httptest.NewRequest(http.MethodHead, "/cover", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	requireCode(t, rec, 200)
	if rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invalid HEAD response")
	}
	requireCode(t, invoke(h, "PATCH", api, `{"enabled":false}`, cookie), 200)
	requireCode(t, invoke(h, "GET", "/cover", "", nil), 404)
	requireCode(t, invoke(h, "PATCH", api, `{"enabled":true}`, cookie), 200)
	requireRandomImage(t, invoke(h, "GET", "/cover", "", nil), both)
	requireCode(t, invoke(h, "DELETE", "/api/images?key="+bothKey, "", cookie), 200)
	requireCode(t, invoke(h, "GET", "/cover", "", nil), 404)
	// Deleting an exclusion must suspend every affected rule, not widen its pool.
	requireCode(t, invoke(h, "DELETE", fmt.Sprintf("/api/tags/%d", deny), "", cookie), 200)
	requireCode(t, invoke(h, "GET", "/all", "", nil), 404)
	requireCode(t, invoke(h, "GET", api, "", cookie), 200)
	requireCode(t, invoke(h, "DELETE", api+"/1", "", cookie), 200)
	requireCode(t, invoke(h, "GET", "/cover", "", nil), 404)
}

func TestRandomImageDomainAndReferer(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, 200)
	cookie := w.Result().Cookies()[0]
	requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"cover"}`, cookie), 200)
	key, _ := uploadNamedPNG(t, h, cookie, "random.png", `["cover"]`, color.White)
	raw := invoke(h, "GET", "/"+key, "", nil).Body.Bytes()
	requireCode(t, invoke(h, "POST", "/api/admin/random-routes", `{"name":"cover","path":"random","enabled":true,"allImages":true,"tagMode":"or"}`, cookie), 200)
	requireCode(t, invoke(h, "PATCH", "/api/admin/random-routes", `{"enabled":true}`, cookie), 200)

	if err = a.applyConfig(M{"siteBaseUrl": "https://admin.example", "imageBaseUrl": "https://img.example", "domainSeparation": true, "allowedRefererHosts": "blog.example"}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "https://admin.example/random", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	requireCode(t, rec, 404)

	req = httptest.NewRequest(http.MethodGet, "https://img.example/random", nil)
	req.Header.Set("Referer", "https://evil.example/")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	requireCode(t, rec, 403)

	req = httptest.NewRequest(http.MethodGet, "https://img.example/random?tags=cover", nil)
	req.Header.Set("Referer", "https://blog.example/")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	requireRandomImage(t, rec, raw)
}

func TestRandomRuleOwnerIsolation(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, 200)
	admin := w.Result().Cookies()[0]
	requireCode(t, invoke(h, "POST", "/api/admin/users", `{"username":"ordinary","password":"test-password","role":"user"}`, admin), 200)
	var uid int64
	if err = a.db.QueryRow("SELECT id FROM users WHERE username='ordinary'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err = a.createSession(rec, httptest.NewRequest("GET", "/", nil), &user{ID: uid, Username: "ordinary", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	ordinary := rec.Result().Cookies()[0]
	api := "/api/admin/random-routes"
	requireCode(t, invoke(h, "GET", api, "", ordinary), 403)
	requireCode(t, invoke(h, "PATCH", api, `{"enabled":true}`, ordinary), 403)
	requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"cover"}`, admin), 200)
	requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"cover"}`, ordinary), 200)
	adminKey, _ := uploadNamedPNG(t, h, admin, "admin.png", `["cover"]`, color.White)
	otherKey, _ := uploadNamedPNG(t, h, ordinary, "other.png", `["cover"]`, color.Black)
	var adminTag int64
	if err = a.db.QueryRow("SELECT id FROM tags WHERE user_id<>? AND name='cover'", uid).Scan(&adminTag); err != nil {
		t.Fatal(err)
	}
	requireCode(t, invoke(h, "POST", api, fmt.Sprintf(`{"name":"tag","path":"tag","enabled":true,"tagMode":"or","allowTagIds":[%d]}`, adminTag), admin), 200)
	requireCode(t, invoke(h, "POST", api, fmt.Sprintf(`{"name":"owner","path":"owner","enabled":true,"allImages":true,"tagMode":"or","userId":%d}`, uid), admin), 200)
	requireCode(t, invoke(h, "POST", api, `{"name":"empty","path":"empty","enabled":true,"tagMode":"or"}`, admin), 400)
	requireCode(t, invoke(h, "PATCH", api, `{"enabled":true}`, admin), 200)
	for i := 0; i < 10; i++ {
		requireRandomImage(t, invoke(h, "GET", "/tag?tag=cover", "", nil), invoke(h, "GET", "/"+adminKey, "", nil).Body.Bytes())
		requireRandomImage(t, invoke(h, "GET", "/owner", "", nil), invoke(h, "GET", "/"+otherKey, "", nil).Body.Bytes())
	}
	requireCode(t, invoke(h, "PATCH", api+"/2", fmt.Sprintf(`{"name":"owner","path":"owner","enabled":false,"allImages":true,"tagMode":"or","userId":%d}`, uid), admin), 200)
	requireCode(t, invoke(h, "GET", "/owner", "", nil), 404)
	requireRandomImage(t, invoke(h, "GET", "/tag", "", nil), invoke(h, "GET", "/"+adminKey, "", nil).Body.Bytes())
}
