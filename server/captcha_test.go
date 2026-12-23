package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"strings"
	"testing"
)

func TestPuzzleCaptchaIssueAndConfirm(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h, "GET", "/api/auth/captcha", "", nil)
	requireCode(t, w, 200)
	if strings.Contains(w.Body.String(), `"target"`) || strings.Contains(w.Body.String(), `"svg"`) {
		t.Fatalf("captcha leaked solution: %s", w.Body.String())
	}
	var data struct {
		ID             string
		Background     string
		Piece          string
		BackgroundDark string
		PieceDark      string
		Width          int
		Height         int
		PieceY         int
		PieceWidth     int
		PieceHeight    int
	}
	if err = json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data.ID == "" || data.Width != captchaCanvasW || data.Height != captchaCanvasH {
		t.Fatalf("unexpected captcha payload: %+v", data)
	}
	if data.PieceWidth < 1 || data.PieceHeight < 1 || data.PieceY < 0 || data.PieceY+data.PieceHeight > data.Height {
		t.Fatalf("piece geometry out of range: %+v", data)
	}
	decode := func(value string) {
		t.Helper()
		raw, ok := strings.CutPrefix(value, "data:image/png;base64,")
		if !ok {
			t.Fatal("captcha image is not a PNG data URL")
		}
		bin, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(bin))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() < 1 || img.Bounds().Dy() < 1 {
			t.Fatal("empty captcha image")
		}
	}
	decode(data.Background)
	decode(data.Piece)
	decode(data.BackgroundDark)
	decode(data.PieceDark)

	target := float64(a.captchas[data.ID].target)
	if target < captchaTargetMin || target >= captchaTargetMin+captchaTargetSpan {
		t.Fatalf("target out of range: %v", target)
	}
	requireCode(t, invoke(h, "POST", "/api/auth/captcha/confirm", `{"id":"`+data.ID+`","captchaPosition":0}`, nil), 400)
	if _, ok := a.captchas[data.ID]; ok {
		t.Fatal("failed confirm kept the challenge")
	}

	w = invoke(h, "GET", "/api/auth/captcha", "", nil)
	requireCode(t, w, 200)
	if err = json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	target = float64(a.captchas[data.ID].target)
	body := `{"id":"` + data.ID + `","captchaPosition":` + strings.TrimRight(strings.TrimRight(jsonNumber(target), "0"), ".") + `}`
	requireCode(t, invoke(h, "POST", "/api/auth/captcha/confirm", body, nil), 200)
	if !a.checkCaptcha(data.ID, target, true) || a.checkCaptcha(data.ID, target, true) {
		t.Fatal("captcha replay")
	}
}

func jsonNumber(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
