package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// Blizzard's own icons, if the player downloaded them to
// %APPDATA%\Trans-lator\raidicons\1.png … 8.png (never shipped with the app).
// Without them the window draws its own shapes.
var (
	pGdipCreateBitmapFromFile = gdiplus.NewProc("GdipCreateBitmapFromFile")
	pGdipDrawImageRectI       = gdiplus.NewProc("GdipDrawImageRectI")
	pGdipSetInterpolationMode = gdiplus.NewProc("GdipSetInterpolationMode")

	raidImgOnce sync.Once
	raidImgs    [9]uintptr
)

func loadRaidImages() {
	if !gpStart() {
		return
	}
	dir := filepath.Join(configDir(), "raidicons")
	for i := 1; i <= 8; i++ {
		path := filepath.Join(dir, fmt.Sprintf("%d.png", i))
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		_, err = png.DecodeConfig(f) // only real PNGs go to GDI+
		f.Close()
		if err != nil {
			continue
		}
		w, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		var img uintptr
		if r, _, _ := pGdipCreateBitmapFromFile.Call(uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(&img))); r == 0 {
			raidImgs[i] = img
		}
	}
}

// Colours close to WoW's raid targets.
var raidIconColors = [9]uintptr{0,
	rgb(255, 222, 0), rgb(255, 135, 20), rgb(205, 85, 255), rgb(60, 220, 60),
	rgb(205, 225, 250), rgb(40, 150, 255), rgb(255, 60, 40), rgb(245, 245, 240),
}

// raidSegs splits text into plain pieces and icon pieces.
func raidSegs(text string, col uintptr) []wseg {
	locs := raidIconRe.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return []wseg{{s: text, col: col}}
	}
	var out []wseg
	last := 0
	for _, l := range locs {
		if l[0] > last {
			out = append(out, wseg{s: text[last:l[0]], col: col})
		}
		out = append(out, wseg{icon: raidIcon(text[l[0]:l[1]]), col: col})
		last = l[1]
	}
	if last < len(text) {
		out = append(out, wseg{s: text[last:], col: col})
	}
	return out
}

func polyPath(pts [][2]float32) uintptr {
	var p uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&p)))
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		pGdipAddPathLine.Call(p, f32(a[0]), f32(a[1]), f32(b[0]), f32(b[1]))
	}
	pGdipClosePathFigure.Call(p)
	return p
}

func (x *gfx) fillPoly(pts [][2]float32, c uintptr) {
	p := polyPath(pts)
	b := x.solid(argb(c, 255))
	pGdipFillPath.Call(x.g, b, p)
	pen := x.pen(argb(rgb(20, 20, 20), 200), 1)
	pGdipDrawPath.Call(x.g, pen, p)
	pGdipDeletePen.Call(pen)
	pGdipDeleteBrush.Call(b)
	pGdipDeletePath.Call(p)
}

// drawRaidIcon paints icon n (1-8) centred in r.
func drawRaidIcon(hdc uintptr, n int, r RECT) {
	if n < 1 || n > 8 {
		return
	}
	x := newGfx(hdc)
	if x == nil {
		return
	}
	defer x.Close()
	raidImgOnce.Do(loadRaidImages)
	if img := raidImgs[n]; img != 0 {
		sz := (r.Bottom - r.Top) * 85 / 100
		ix := (r.Left+r.Right)/2 - sz/2
		iy := r.Top + (r.Bottom-r.Top-sz)/2
		pGdipSetInterpolationMode.Call(x.g, 7) // high-quality bicubic
		pGdipDrawImageRectI.Call(x.g, img, uintptr(ix), uintptr(iy), uintptr(sz), uintptr(sz))
		return
	}
	h := float32(r.Bottom - r.Top)
	s := h * 0.78 // icon size
	cx := float32(r.Left+r.Right) / 2
	cy := float32(r.Top) + h/2
	rad := s / 2
	c := raidIconColors[n]
	dark := argb(rgb(20, 20, 20), 200)
	box := RECT{int32(cx - rad), int32(cy - rad), int32(cx + rad), int32(cy + rad)}
	switch n {
	case 1: // star
		var pts [][2]float32
		for i := 0; i < 10; i++ {
			rr := rad
			if i%2 == 1 {
				rr = rad * 0.45
			}
			a := -math.Pi/2 + float64(i)*math.Pi/5
			pts = append(pts, [2]float32{cx + rr*float32(math.Cos(a)), cy + rr*float32(math.Sin(a))})
		}
		x.fillPoly(pts, c)
	case 2: // circle
		x.fillEllipse(box, argb(rgb(255, 180, 70), 255), argb(c, 255))
		x.strokeEllipse(box, dark, dark, 1)
	case 3: // diamond
		x.fillPoly([][2]float32{{cx, cy - rad}, {cx + rad*0.75, cy}, {cx, cy + rad}, {cx - rad*0.75, cy}}, c)
	case 4: // triangle
		x.fillPoly([][2]float32{{cx, cy - rad}, {cx + rad, cy + rad*0.8}, {cx - rad, cy + rad*0.8}}, c)
	case 5: // moon: an outer arc and an inner arc back
		var pts [][2]float32
		for i := 0; i <= 16; i++ {
			a := math.Pi/2 + float64(i)*math.Pi/16 // left half, bottom to top
			pts = append(pts, [2]float32{cx + rad*float32(math.Cos(a)), cy + rad*float32(math.Sin(a))})
		}
		for i := 16; i >= 0; i-- {
			a := math.Pi/2 + float64(i)*math.Pi/16
			pts = append(pts, [2]float32{cx + rad*0.25 + rad*0.55*float32(math.Cos(a)), cy + rad*0.95*float32(math.Sin(a))})
		}
		x.fillPoly(pts, c)
	case 6: // square
		q := rad * 0.8
		x.fillPoly([][2]float32{{cx - q, cy - q}, {cx + q, cy - q}, {cx + q, cy + q}, {cx - q, cy + q}}, c)
	case 7: // cross
		w := rad * 0.32
		d := rad * 0.8
		x.line(int32(cx-d), int32(cy-d), int32(cx+d), int32(cy+d), dark, w*2+2)
		x.line(int32(cx+d), int32(cy-d), int32(cx-d), int32(cy+d), dark, w*2+2)
		x.line(int32(cx-d), int32(cy-d), int32(cx+d), int32(cy+d), argb(c, 255), w*2)
		x.line(int32(cx+d), int32(cy-d), int32(cx-d), int32(cy+d), argb(c, 255), w*2)
	case 8: // skull: head, jaw, eyes
		head := RECT{int32(cx - rad*0.85), int32(cy - rad), int32(cx + rad*0.85), int32(cy + rad*0.55)}
		x.fillEllipse(head, argb(c, 255), argb(c, 255))
		x.fillPoly([][2]float32{{cx - rad*0.45, cy + rad*0.2}, {cx + rad*0.45, cy + rad*0.2}, {cx + rad*0.4, cy + rad}, {cx - rad*0.4, cy + rad}}, c)
		e := int32(rad * 0.32)
		x.fillEllipse(RECT{int32(cx-rad*0.5) - 1, int32(cy - rad*0.25), int32(cx-rad*0.5) + e, int32(cy-rad*0.25) + e}, dark, dark)
		x.fillEllipse(RECT{int32(cx+rad*0.5) - e + 1, int32(cy - rad*0.25), int32(cx+rad*0.5) + 1, int32(cy-rad*0.25) + e}, dark, dark)
	}
}
