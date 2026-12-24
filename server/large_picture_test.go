package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLargeOriginalUpload(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	setup := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, setup, 200)
	cookie := setup.Result().Cookies()[0]
	if err = a.applyConfig(M{"compressionMode": "webp", "webpQuality": float64(80)}); err != nil {
		t.Fatal(err)
	}
	// Reproduce the exact dimensions from Issue #9, preserving the encoded original.
	const width, height = 6700, 4466
	img := image.NewGray(image.Rect(0, 0, width, height))
	for _, format := range []string{"jpeg", "png"} {
		t.Run(format, func(t *testing.T) {
			var raw bytes.Buffer
			if format == "jpeg" {
				err = jpeg.Encode(&raw, img, &jpeg.Options{Quality: 90})
			} else {
				err = png.Encode(&raw, img)
			}
			if err != nil {
				t.Fatal(err)
			}
			var body bytes.Buffer
			mw := multipart.NewWriter(&body)
			part, err := mw.CreateFormFile("files", "large."+format)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = part.Write(raw.Bytes()); err != nil {
				t.Fatal(err)
			}
			if err = mw.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/api/images/upload", &body)
			req.Header.Set("Content-Type", mw.FormDataContentType())
			req.AddCookie(cookie)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			requireCode(t, rec, 200)
			var result struct {
				Items []struct {
					Key, URL, ThumbnailURL, ContentType string
					Width, Height                       int
				}
			}
			if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil || len(result.Items) != 1 {
				t.Fatalf("upload result: %s", rec.Body.String())
			}
			v := result.Items[0]
			if v.Width != width || v.Height != height || v.ContentType != "image/"+format || v.ThumbnailURL != v.URL {
				t.Fatalf("original metadata not preserved: %+v", v)
			}
			original := invoke(h, "GET", "/"+v.Key, "", nil)
			requireCode(t, original, 200)
			if !bytes.Equal(original.Body.Bytes(), raw.Bytes()) {
				t.Fatal("original bytes modified")
			}
			thumb := invoke(h, "GET", "/thumb/"+v.Key, "", nil)
			requireCode(t, thumb, http.StatusTemporaryRedirect)
			if thumb.Header().Get("Location") != "/"+v.Key || thumb.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unsafe thumbnail fallback")
			}
			requireCode(t, invoke(h, "DELETE", "/api/images?key="+v.Key, "", cookie), 200)
			trashed := invoke(h, "GET", "/api/images/trash/preview?key="+v.Key+"&size=thumb", "", cookie)
			requireCode(t, trashed, 200)
			if !bytes.Equal(trashed.Body.Bytes(), raw.Bytes()) {
				t.Fatal("trash preview did not preserve original")
			}
			requireCode(t, invoke(h, "GET", "/api/images/trash/preview?key="+v.Key+"&size=thumb", "", nil), 401)
		})
	}
}

func TestRasterDecodeBudgetAndCorruptHeader(t *testing.T) {
	// Test memory-budget rejection before allocating any pixel buffers.
	data := fixturePNG(t, color.Black)
	binary.BigEndian.PutUint32(data[16:20], 100000)
	binary.BigEndian.PutUint32(data[20:24], 100000)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if _, _, _, err := validatePicture(data); !errors.Is(err, errRasterValidationBudget) {
		t.Fatalf("expected resource budget rejection; got %v", err)
	}
	// Within-budget headers still require full image decoding, not just metadata.
	binary.BigEndian.PutUint32(data[16:20], 6700)
	binary.BigEndian.PutUint32(data[20:24], 4466)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if _, _, _, err := validatePicture(data); err == nil || errors.Is(err, errRasterValidationBudget) {
		t.Fatalf("expected corrupt image data rejection; got %v", err)
	}
	// The issue dimensions are within the validation budget for each raster format.
	for _, format := range []string{"jpeg", "png", "gif", "webp"} {
		if err := validateRasterBudget(image.Config{Width: 6700, Height: 4466}, format); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
	}
}
