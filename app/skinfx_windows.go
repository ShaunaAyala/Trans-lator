package main

// Whole-window effects for skins that need more than colours: the Terminal
// skin turns the finished overlay into a green phosphor screen (every colour
// becomes a shade of green by brightness, plus scanlines and a soft vignette).

import "unsafe"

var (
	pGetDIBits = gdi32.NewProc("GetDIBits")
	pSetDIBits = gdi32.NewProc("SetDIBits")
	crtRamp    [256][3]uint8
)

func init() {
	// dark green-black -> phosphor green -> pale green highlights
	stops := []struct {
		t       float64
		r, g, b float64
	}{{0, 3, 12, 6}, {0.35, 10, 92, 46}, {0.75, 26, 235, 118}, {1, 190, 255, 214}}
	for i := 0; i < 256; i++ {
		t := float64(i) / 255
		j := 1
		for j < len(stops)-1 && t > stops[j].t {
			j++
		}
		a, b := stops[j-1], stops[j]
		k := (t - a.t) / (b.t - a.t)
		crtRamp[i] = [3]uint8{uint8(a.r + (b.r-a.r)*k), uint8(a.g + (b.g-a.g)*k), uint8(a.b + (b.b-a.b)*k)}
	}
}

// applySkinEffect post-processes the overlay picture before it's shown.
// bmp must not be selected into dc.
func applySkinEffect(dc, bmp uintptr, w, h int32) {
	if skin.Effect != "crt" || w <= 0 || h <= 0 {
		return
	}
	bi := BITMAPINFOHEADER{BiSize: 40, BiWidth: w, BiHeight: -h, BiPlanes: 1, BiBitCount: 32}
	px := make([]byte, int(w)*int(h)*4)
	if r, _, _ := pGetDIBits.Call(dc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&bi)), 0); r == 0 {
		return
	}
	line := int(sc(3))
	if line < 2 {
		line = 2
	}
	cx, cy := float64(w)/2, float64(h)/2
	for y := int32(0); y < h; y++ {
		dim := 1.0
		if int(y)%line == line-1 {
			dim = 0.72 // scanline
		}
		dy := (float64(y) - cy) / cy
		row := int(y) * int(w) * 4
		for x := int32(0); x < w; x++ {
			i := row + int(x)*4
			b, g, r := float64(px[i]), float64(px[i+1]), float64(px[i+2])
			lum := 0.30*r + 0.59*g + 0.11*b
			dx := (float64(x) - cx) / cx
			v := 1 - 0.18*(dx*dx+dy*dy) // vignette
			l := lum * 1.3 * dim * v
			if l > 255 {
				l = 255
			}
			c := crtRamp[int(l)]
			px[i], px[i+1], px[i+2] = c[2], c[1], c[0]
		}
	}
	pSetDIBits.Call(dc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&bi)), 0)
}

// fillSkinBackground paints the overlay background: flat, or a vertical
// gradient when the skin has BgTop.
func fillSkinBackground(hdc uintptr, r RECT) {
	if skin.BgTop == 0 {
		fillRect(hdc, r, colBg)
		return
	}
	g := newGfx(hdc)
	if g == nil {
		fillRect(hdc, r, colBg)
		return
	}
	g.fillRound(r, 0, argb(skin.BgTop, 255), argb(colBg, 255))
	g.Close()
}
