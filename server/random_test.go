package main

import (
	"bytes"
	"encoding/json"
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

	requireCode(t, invoke(h, "GET", "/random", "", nil), 404)
	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, 200)
	cookie := w.Result().Cookies()[0]

	requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"wallpaper"}`, cookie), 200)
	requireCode(t, invoke(h, "POST", "/api/tags", `{"name":"cover"}`, cookie), 200)
	plainKey, _ := uploadNamedPNG(t, h, cookie, "plain.png", "", color.White)
	taggedKey, _ := uploadNamedPNG(t, h, cookie, "tagged.png", `["wallpaper"]`, color.Black)
	bothKey, _ := uploadNamedPNG(t, h, cookie, "both.png", `["wallpaper","cover"]`, color.RGBA{R: 20, G: 40, B: 60, A: 255})
	plain := invoke(h, "GET", "/"+plainKey, "", nil).Body.Bytes()
	tagged := invoke(h, "GET", "/"+taggedKey, "", nil).Body.Bytes()
	both := invoke(h, "GET", "/"+bothKey, "", nil).Body.Bytes()

	requireRandomImage(t, invoke(h, "GET", "/random", "", nil), plain, tagged, both)

	req := httptest.NewRequest(http.MethodHead, "/random", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	requireCode(t, rec, 200)
	if rec.Body.Len() != 0 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("random HEAD headers: %v", rec.Header())
	}

	for i := 0; i < 12; i++ {
		requireRandomImage(t, invoke(h, "GET", "/random?tags=wallpaper", "", nil), tagged, both)
	}

	requireRandomImage(t, invoke(h, "GET", "/random?tag=wallpaper&tag=cover&tagMode=and", "", nil), both)
	requireRandomImage(t, invoke(h, "GET", "/random?untagged=1", "", nil), plain)

	requireCode(t, invoke(h, "GET", "/random?tags=missing", "", nil), 404)
	requireCode(t, invoke(h, "GET", "/random?tagMode=xor", "", nil), 400)
	requireCode(t, invoke(h, "GET", "/random?tags=wallpaper&untagged=1", "", nil), 400)

	requireCode(t, invoke(h, "DELETE", "/api/images?key="+taggedKey, "", cookie), 200)
	requireCode(t, invoke(h, "DELETE", "/api/images?key="+bothKey, "", cookie), 200)
	requireCode(t, invoke(h, "DELETE", "/api/images?key="+plainKey, "", cookie), 200)
	requireCode(t, invoke(h, "GET", "/random", "", nil), 404)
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
