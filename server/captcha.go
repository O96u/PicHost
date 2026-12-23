package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
	"net/http"
	"time"
)

const (
	captchaScale      = 2
	captchaCanvasW    = 320 * captchaScale
	captchaCanvasH    = 160 * captchaScale
	captchaPieceBody  = 42 * captchaScale
	captchaPieceKnob  = 8 * captchaScale
	captchaPiecePad   = 4 * captchaScale
	captchaTolerance  = 5.0
	captchaTargetMin  = 22
	captchaTargetSpan = 57
)

type captchaChallenge struct {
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
	Target         int
}

type captchaTheme struct {
	base      [2]color.RGBA
	blobs     [3]color.RGBA
	accent    color.RGBA
	band      color.RGBA
	pieceEdge color.RGBA
	holeFill  color.RGBA
	holeEdge  color.RGBA
}

type captchaBlob struct {
	cx, cy, r, tone int
	alpha           float64
}

type captchaLayout struct {
	blobs     []captchaBlob
	bandShift int
	noise     [1024]byte
}

var captchaThemeLight = captchaTheme{
	base:      [2]color.RGBA{{241, 245, 249, 255}, {226, 232, 240, 255}},
	blobs:     [3]color.RGBA{{203, 213, 225, 255}, {148, 163, 184, 255}, {100, 116, 139, 255}},
	accent:    color.RGBA{34, 197, 94, 255},
	band:      color.RGBA{148, 163, 184, 255},
	pieceEdge: color.RGBA{255, 255, 255, 255},
	holeFill:  color.RGBA{51, 65, 85, 255},
	holeEdge:  color.RGBA{248, 250, 252, 255},
}

var captchaThemeDark = captchaTheme{
	base:      [2]color.RGBA{{30, 41, 59, 255}, {15, 23, 42, 255}},
	blobs:     [3]color.RGBA{{51, 65, 85, 255}, {71, 85, 105, 255}, {148, 163, 184, 255}},
	accent:    color.RGBA{34, 197, 94, 255},
	band:      color.RGBA{100, 116, 139, 255},
	pieceEdge: color.RGBA{226, 232, 240, 255},
	holeFill:  color.RGBA{2, 6, 23, 255},
	holeEdge:  color.RGBA{148, 163, 184, 255},
}

func (a *app) captcha(w http.ResponseWriter, r *http.Request) {
	if !a.rate("captcha:"+a.ip(r), 60, time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many attempts")
		return
	}
	issued, err := renderCaptcha()
	if err != nil {
		internal(w, err)
		return
	}
	a.mu.Lock()
	now := time.Now()
	for id, item := range a.captchas {
		if !item.until.After(now) {
			delete(a.captchas, id)
		}
	}
	if len(a.captchas) >= 2048 {
		a.mu.Unlock()
		fail(w, 429, "RATE_LIMIT", "Captcha capacity exceeded")
		return
	}
	a.captchas[issued.ID] = challenge{target: issued.Target, until: now.Add(5 * time.Minute)}
	a.mu.Unlock()
	jsonOut(w, 200, M{
		"id":             issued.ID,
		"background":     issued.Background,
		"piece":          issued.Piece,
		"backgroundDark": issued.BackgroundDark,
		"pieceDark":      issued.PieceDark,
		"width":          issued.Width,
		"height":         issued.Height,
		"pieceY":         issued.PieceY,
		"pieceWidth":     issued.PieceWidth,
		"pieceHeight":    issued.PieceHeight,
	})
}

func renderCaptcha() (captchaChallenge, error) {
	targetN, err := rand.Int(rand.Reader, big.NewInt(captchaTargetSpan))
	if err != nil {
		return captchaChallenge{}, err
	}
	target := captchaTargetMin + int(targetN.Int64())
	pieceW := captchaPiecePad + captchaPieceBody + captchaPieceKnob + captchaPiecePad
	pieceH := captchaPiecePad + captchaPieceKnob + captchaPieceBody + captchaPiecePad
	maxY := captchaCanvasH - pieceH
	if maxY < 1 {
		maxY = 1
	}
	pieceYN, err := rand.Int(rand.Reader, big.NewInt(int64(maxY)))
	if err != nil {
		return captchaChallenge{}, err
	}
	pieceY := int(pieceYN.Int64())
	travel := captchaCanvasW - pieceW
	pieceX := int(math.Round(float64(target) / 100 * float64(travel)))

	layout, err := makeCaptchaLayout()
	if err != nil {
		return captchaChallenge{}, err
	}
	lightBG, lightPiece, err := renderCaptchaTheme(layout, captchaThemeLight, pieceX, pieceY, pieceW, pieceH)
	if err != nil {
		return captchaChallenge{}, err
	}
	darkBG, darkPiece, err := renderCaptchaTheme(layout, captchaThemeDark, pieceX, pieceY, pieceW, pieceH)
	if err != nil {
		return captchaChallenge{}, err
	}
	return captchaChallenge{
		ID:             randomToken(16),
		Background:     lightBG,
		Piece:          lightPiece,
		BackgroundDark: darkBG,
		PieceDark:      darkPiece,
		Width:          captchaCanvasW,
		Height:         captchaCanvasH,
		PieceY:         pieceY,
		PieceWidth:     pieceW,
		PieceHeight:    pieceH,
		Target:         target,
	}, nil
}

func renderCaptchaTheme(layout captchaLayout, theme captchaTheme, pieceX, pieceY, pieceW, pieceH int) (string, string, error) {
	background := image.NewRGBA(image.Rect(0, 0, captchaCanvasW, captchaCanvasH))
	paintCaptchaBackground(background, layout, theme)
	piece := image.NewRGBA(image.Rect(0, 0, pieceW, pieceH))
	cutPuzzlePiece(background, piece, pieceX, pieceY, theme)
	bgPNG, err := encodePNG(background)
	if err != nil {
		return "", "", err
	}
	piecePNG, err := encodePNG(piece)
	if err != nil {
		return "", "", err
	}
	return "data:image/png;base64," + bgPNG, "data:image/png;base64," + piecePNG, nil
}

func encodePNG(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func makeCaptchaLayout() (captchaLayout, error) {
	layout := captchaLayout{blobs: make([]captchaBlob, 0, 10)}
	for i := 0; i < 9; i++ {
		cx, err := rand.Int(rand.Reader, big.NewInt(captchaCanvasW))
		if err != nil {
			return captchaLayout{}, err
		}
		cy, err := rand.Int(rand.Reader, big.NewInt(captchaCanvasH))
		if err != nil {
			return captchaLayout{}, err
		}
		rN, err := rand.Int(rand.Reader, big.NewInt(28))
		if err != nil {
			return captchaLayout{}, err
		}
		tone, err := rand.Int(rand.Reader, big.NewInt(4))
		if err != nil {
			return captchaLayout{}, err
		}
		layout.blobs = append(layout.blobs, captchaBlob{
			cx:    int(cx.Int64()),
			cy:    int(cy.Int64()),
			r:     18 + int(rN.Int64()) + i,
			tone:  int(tone.Int64()),
			alpha: 0.16 + float64(i%4)*0.03,
		})
	}
	shift, err := rand.Int(rand.Reader, big.NewInt(48))
	if err != nil {
		return captchaLayout{}, err
	}
	layout.bandShift = int(shift.Int64())
	if _, err := rand.Read(layout.noise[:]); err != nil {
		return captchaLayout{}, err
	}
	return layout, nil
}

func paintCaptchaBackground(img *image.RGBA, layout captchaLayout, theme captchaTheme) {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			tx := float64(x) / float64(bounds.Dx()-1)
			ty := float64(y) / float64(bounds.Dy()-1)
			img.SetRGBA(x, y, mixRGBA(theme.base[0], theme.base[1], 0.35*tx+0.65*ty))
		}
	}
	for _, blob := range layout.blobs {
		fill := theme.blobs[blob.tone%len(theme.blobs)]
		painted := blob
		if blob.tone == 3 {
			fill = theme.accent
			painted.alpha *= 0.45
		}
		paintCaptchaBlob(img, painted, fill)
	}
	paintCaptchaBands(img, layout.bandShift, theme.band)
	sprinkleCaptchaNoise(img, layout.noise)
}

func paintCaptchaBlob(img *image.RGBA, blob captchaBlob, fill color.RGBA) {
	bounds := img.Bounds()
	minX, maxX := max(bounds.Min.X, blob.cx-blob.r-1), min(bounds.Max.X, blob.cx+blob.r+2)
	minY, maxY := max(bounds.Min.Y, blob.cy-blob.r-1), min(bounds.Max.Y, blob.cy+blob.r+2)
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			d := math.Hypot(float64(x-blob.cx), float64(y-blob.cy)) - float64(blob.r)
			cover := clamp01(0.5 - d)
			if cover <= 0 {
				continue
			}
			img.SetRGBA(x, y, mixRGBA(img.RGBAAt(x, y), fill, cover*blob.alpha))
		}
	}
}

func paintCaptchaBands(img *image.RGBA, shift int, fill color.RGBA) {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			wave := math.Sin(float64(x+shift)/28) * 10
			if math.Abs(float64(y)-float64(bounds.Dy())*0.35-wave) < 1.4 || math.Abs(float64(y)-float64(bounds.Dy())*0.68+wave) < 1.2 {
				img.SetRGBA(x, y, mixRGBA(img.RGBAAt(x, y), fill, 0.18))
			}
		}
	}
}

func sprinkleCaptchaNoise(img *image.RGBA, noise [1024]byte) {
	bounds := img.Bounds()
	i := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 2 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 2 {
			n := int(noise[i%len(noise)]) - 128
			i++
			delta := n / 28
			c := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{
				R: clampByte(int(c.R) + delta),
				G: clampByte(int(c.G) + delta),
				B: clampByte(int(c.B) + delta),
				A: 255,
			})
		}
	}
}

func cutPuzzlePiece(background, piece *image.RGBA, pieceX, pieceY int, theme captchaTheme) {
	bodyX := pieceX + captchaPiecePad
	bodyY := pieceY + captchaPiecePad + captchaPieceKnob
	pieceBounds := piece.Bounds()
	for y := pieceBounds.Min.Y; y < pieceBounds.Max.Y; y++ {
		for x := pieceBounds.Min.X; x < pieceBounds.Max.X; x++ {
			lx := float64(x - captchaPiecePad)
			ly := float64(y - captchaPiecePad - captchaPieceKnob)
			cover := puzzleCoverage(lx, ly)
			if cover <= 0 {
				continue
			}
			sx, sy := bodyX+int(math.Round(lx)), bodyY+int(math.Round(ly))
			src := sampleRGBA(background, sx, sy)
			edge := puzzleEdge(lx, ly)
			if edge > 0 {
				src = mixRGBA(src, theme.pieceEdge, edge*0.78)
			}
			src.A = uint8(math.Round(cover * 255))
			piece.SetRGBA(x, y, src)
		}
	}
	bgBounds := background.Bounds()
	for y := bgBounds.Min.Y; y < bgBounds.Max.Y; y++ {
		for x := bgBounds.Min.X; x < bgBounds.Max.X; x++ {
			lx := float64(x - bodyX)
			ly := float64(y - bodyY)
			cover := puzzleCoverage(lx, ly)
			if cover <= 0 {
				continue
			}
			dst := background.RGBAAt(x, y)
			shadow := puzzleCoverage(lx+1.4, ly+1.6)
			hole := mixRGBA(dst, theme.holeFill, cover*0.42)
			if shadow > cover {
				hole = mixRGBA(hole, theme.holeFill, (shadow-cover)*0.24)
			}
			edge := puzzleEdge(lx, ly)
			if edge > 0 {
				hole = mixRGBA(hole, theme.holeEdge, edge*0.4)
			}
			background.SetRGBA(x, y, hole)
		}
	}
}

func puzzleCoverage(x, y float64) float64 {
	return clamp01(0.55 - puzzleSDF(x, y))
}

func puzzleEdge(x, y float64) float64 {
	d := math.Abs(puzzleSDF(x, y))
	if d > 1.35 {
		return 0
	}
	return 1 - d/1.35
}

func puzzleSDF(x, y float64) float64 {
	size := float64(captchaPieceBody)
	knob := float64(captchaPieceKnob)
	d := sdBox(x, y, 0, 0, size, size)
	d = math.Min(d, sdCircle(x, y, size/2, 0, knob))
	d = math.Min(d, sdCircle(x, y, size, size/2, knob))
	d = math.Max(d, -sdCircle(x, y, size/2, size, knob*0.92))
	d = math.Max(d, -sdCircle(x, y, 0, size/2, knob*0.92))
	return d
}

func sdCircle(px, py, cx, cy, r float64) float64 {
	return math.Hypot(px-cx, py-cy) - r
}

func sdBox(px, py, x0, y0, x1, y1 float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2, (y1-y0)/2
	dx, dy := math.Abs(px-cx)-hx, math.Abs(py-cy)-hy
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0)
}

func sampleRGBA(img *image.RGBA, x, y int) color.RGBA {
	b := img.Bounds()
	if x < b.Min.X {
		x = b.Min.X
	}
	if y < b.Min.Y {
		y = b.Min.Y
	}
	if x >= b.Max.X {
		x = b.Max.X - 1
	}
	if y >= b.Max.Y {
		y = b.Max.Y - 1
	}
	return img.RGBAAt(x, y)
}

func mixRGBA(a, b color.RGBA, t float64) color.RGBA {
	t = clamp01(t)
	u := 1 - t
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*u + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*u + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*u + float64(b.B)*t)),
		A: 255,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
