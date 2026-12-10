package main

// Win32 and GDI+ calls for the setup window. Floats are passed as their bit
// patterns: Go's Windows call path copies the first four arguments into the
// XMM registers too, and later ones go on the stack, as GDI+ expects.

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"syscall"
	"unsafe"
)

var (
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	gdiplus = syscall.NewLazyDLL("gdiplus.dll")
	dwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	kernel  = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pSetCursor          = user32.NewProc("SetCursor")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pSetDpiAwareness    = user32.NewProc("SetProcessDpiAwarenessContext")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pLoadImageW         = user32.NewProc("LoadImageW")
	pDrawTextW          = user32.NewProc("DrawTextW")
	pSetForeground      = user32.NewProc("SetForegroundWindow")
	pGetModuleHandleW   = kernel.NewProc("GetModuleHandleW")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pDwmSetAttr         = dwmapi.NewProc("DwmSetWindowAttribute")

	pGdiplusStartup         = gdiplus.NewProc("GdiplusStartup")
	pGdipCreateFromHDC      = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics     = gdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode   = gdiplus.NewProc("GdipSetSmoothingMode")
	pGdipSetPixelOffsetMode = gdiplus.NewProc("GdipSetPixelOffsetMode")
	pGdipSetInterpolation   = gdiplus.NewProc("GdipSetInterpolationMode")
	pGdipSetTextRendering   = gdiplus.NewProc("GdipSetTextRenderingHint")
	pGdipCreateSolidFill    = gdiplus.NewProc("GdipCreateSolidFill")
	pGdipCreateLineBrushI   = gdiplus.NewProc("GdipCreateLineBrushI")
	pGdipDeleteBrush        = gdiplus.NewProc("GdipDeleteBrush")
	pGdipCreatePen1         = gdiplus.NewProc("GdipCreatePen1")
	pGdipDeletePen          = gdiplus.NewProc("GdipDeletePen")
	pGdipSetPenLineCap      = gdiplus.NewProc("GdipSetPenLineCap197819")
	pGdipSetPenLineJoin     = gdiplus.NewProc("GdipSetPenLineJoin")
	pGdipCreatePath         = gdiplus.NewProc("GdipCreatePath")
	pGdipDeletePath         = gdiplus.NewProc("GdipDeletePath")
	pGdipAddPathArcI        = gdiplus.NewProc("GdipAddPathArcI")
	pGdipAddPathLineI       = gdiplus.NewProc("GdipAddPathLineI")
	pGdipClosePathFigure    = gdiplus.NewProc("GdipClosePathFigure")
	pGdipFillPath           = gdiplus.NewProc("GdipFillPath")
	pGdipDrawPath           = gdiplus.NewProc("GdipDrawPath")
	pGdipFillEllipseI       = gdiplus.NewProc("GdipFillEllipseI")
	pGdipDrawEllipseI       = gdiplus.NewProc("GdipDrawEllipseI")
	pGdipDrawLineI          = gdiplus.NewProc("GdipDrawLineI")
	pGdipDrawLinesI         = gdiplus.NewProc("GdipDrawLinesI")
	pGdipFillRectangleI     = gdiplus.NewProc("GdipFillRectangleI")
	pGdipCreateBitmapScan0  = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	pGdipDrawImageRectI     = gdiplus.NewProc("GdipDrawImageRectI")
	pGdipDisposeImage       = gdiplus.NewProc("GdipDisposeImage")
	pGdipCreateFontFamily   = gdiplus.NewProc("GdipCreateFontFamilyFromName")
	pGdipCreateFont         = gdiplus.NewProc("GdipCreateFont")
	pGdipDeleteFont         = gdiplus.NewProc("GdipDeleteFont")
	pGdipDeleteFontFamily   = gdiplus.NewProc("GdipDeleteFontFamily")
	pGdipDrawString         = gdiplus.NewProc("GdipDrawString")
	pGdipMeasureString      = gdiplus.NewProc("GdipMeasureString")
	pGdipStringFormatTypo   = gdiplus.NewProc("GdipStringFormatGetGenericTypographic")
)

func f32(v float32) uintptr { return uintptr(math.Float32bits(v)) }

func gdipStart() bool {
	if pGdiplusStartup.Find() != nil {
		return false
	}
	in := struct {
		Version  uint32
		_        uint32
		Callback uintptr
		NoThread int32
		NoCodecs int32
	}{Version: 1}
	var token uintptr
	r, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&in)), 0)
	return r == 0
}

// rgb is 0xRRGGBB; argb adds alpha for GDI+.
func argb(rgb uint32, a uint8) uintptr { return uintptr(uint32(a)<<24 | rgb&0xffffff) }

// colorref turns 0xRRGGBB into a GDI COLORREF.
func colorref(rgb uint32) uintptr {
	return uintptr((rgb>>16)&0xff | (rgb & 0xff00) | (rgb&0xff)<<16)
}

type gfx struct{ g uintptr }

func newGfx(hdc uintptr) *gfx {
	var g uintptr
	if r, _, _ := pGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g))); r != 0 {
		return nil
	}
	pGdipSetSmoothingMode.Call(g, 4)   // anti-alias
	pGdipSetPixelOffsetMode.Call(g, 4) // half
	pGdipSetInterpolation.Call(g, 7)   // high-quality bicubic
	pGdipSetTextRendering.Call(g, 4)   // anti-alias grid fit
	return &gfx{g}
}

func (x *gfx) close() { pGdipDeleteGraphics.Call(x.g) }

func solid(c uintptr) uintptr {
	var b uintptr
	pGdipCreateSolidFill.Call(c, uintptr(unsafe.Pointer(&b)))
	return b
}

// lineBrush is a gradient from (x0,y0) colour a to (x1,y1) colour b.
func lineBrush(x0, y0, x1, y1 int, a, b uintptr) uintptr {
	p := [4]int32{int32(x0), int32(y0), int32(x1), int32(y1)}
	var br uintptr
	pGdipCreateLineBrushI.Call(uintptr(unsafe.Pointer(&p[0])), uintptr(unsafe.Pointer(&p[2])), a, b, 0, uintptr(unsafe.Pointer(&br)))
	return br
}

func pen(c uintptr, w float32) uintptr {
	var p uintptr
	pGdipCreatePen1.Call(c, f32(w), 2, uintptr(unsafe.Pointer(&p)))
	pGdipSetPenLineCap.Call(p, 2, 2, 0) // round caps
	pGdipSetPenLineJoin.Call(p, 2)      // round joins
	return p
}

func roundPath(x, y, w, h, r int) uintptr {
	var p uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&p)))
	if r*2 > h {
		r = h / 2
	}
	if r*2 > w {
		r = w / 2
	}
	d := r * 2
	if d <= 0 {
		pGdipAddPathLineI.Call(p, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y))
		pGdipAddPathLineI.Call(p, uintptr(x+w), uintptr(y), uintptr(x+w), uintptr(y+h))
		pGdipAddPathLineI.Call(p, uintptr(x+w), uintptr(y+h), uintptr(x), uintptr(y+h))
	} else {
		pGdipAddPathArcI.Call(p, uintptr(x), uintptr(y), uintptr(d), uintptr(d), f32(180), f32(90))
		pGdipAddPathArcI.Call(p, uintptr(x+w-d), uintptr(y), uintptr(d), uintptr(d), f32(270), f32(90))
		pGdipAddPathArcI.Call(p, uintptr(x+w-d), uintptr(y+h-d), uintptr(d), uintptr(d), f32(0), f32(90))
		pGdipAddPathArcI.Call(p, uintptr(x), uintptr(y+h-d), uintptr(d), uintptr(d), f32(90), f32(90))
	}
	pGdipClosePathFigure.Call(p)
	return p
}

func (x *gfx) fillRound(br uintptr, l, t, w, h, r int) {
	p := roundPath(l, t, w, h, r)
	pGdipFillPath.Call(x.g, br, p)
	pGdipDeletePath.Call(p)
}

func (x *gfx) strokeRound(pn uintptr, l, t, w, h, r int) {
	p := roundPath(l, t, w, h, r)
	pGdipDrawPath.Call(x.g, pn, p)
	pGdipDeletePath.Call(p)
}

func (x *gfx) fillRect(br uintptr, l, t, w, h int) {
	pGdipFillRectangleI.Call(x.g, br, uintptr(l), uintptr(t), uintptr(w), uintptr(h))
}

func (x *gfx) fillCircle(br uintptr, cx, cy, r int) {
	pGdipFillEllipseI.Call(x.g, br, uintptr(cx-r), uintptr(cy-r), uintptr(2*r), uintptr(2*r))
}

func (x *gfx) strokeCircle(pn uintptr, cx, cy, r int) {
	pGdipDrawEllipseI.Call(x.g, pn, uintptr(cx-r), uintptr(cy-r), uintptr(2*r), uintptr(2*r))
}

func (x *gfx) polyline(pn uintptr, pts ...[2]int) {
	buf := make([]int32, 0, len(pts)*2)
	for _, p := range pts {
		buf = append(buf, int32(p[0]), int32(p[1]))
	}
	pGdipDrawLinesI.Call(x.g, pn, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(pts)))
}

// ---------------------------------------------------------------- images

type bitmap struct {
	h    uintptr
	w, y int
	pix  []byte // kept alive: GDI+ reads it when drawing
}

// loadPNG decodes a PNG into a GDI+ bitmap (32bpp ARGB).
func loadPNG(b []byte) *bitmap {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	r := img.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), img, r.Min, draw.Src)
	pix := make([]byte, len(nrgba.Pix))
	for i := 0; i < len(pix); i += 4 { // RGBA -> BGRA
		pix[i], pix[i+1], pix[i+2], pix[i+3] = nrgba.Pix[i+2], nrgba.Pix[i+1], nrgba.Pix[i], nrgba.Pix[i+3]
	}
	var h uintptr
	const pixelFormat32bppARGB = 0x26200A
	if r, _, _ := pGdipCreateBitmapScan0.Call(uintptr(r.Dx()), uintptr(r.Dy()), uintptr(r.Dx()*4), pixelFormat32bppARGB,
		uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil
	}
	return &bitmap{h: h, w: r.Dx(), y: r.Dy(), pix: pix}
}

func (x *gfx) image(b *bitmap, l, t, w, h int) {
	if b != nil {
		pGdipDrawImageRectI.Call(x.g, b.h, uintptr(l), uintptr(t), uintptr(w), uintptr(h))
	}
}

// ---------------------------------------------------------------- text

type rectF struct{ X, Y, W, H float32 }

type gpFont struct{ fam, font uintptr }

func newFont(name string, px float32, bold bool) gpFont {
	var f gpFont
	pGdipCreateFontFamily.Call(u16(name), 0, uintptr(unsafe.Pointer(&f.fam)))
	style := uintptr(0)
	if bold {
		style = 1
	}
	pGdipCreateFont.Call(f.fam, f32(px), style, 2 /*pixel*/, uintptr(unsafe.Pointer(&f.font)))
	return f
}

func (f gpFont) free() {
	pGdipDeleteFont.Call(f.font)
	pGdipDeleteFontFamily.Call(f.fam)
}

func typographic() uintptr {
	var sf uintptr
	pGdipStringFormatTypo.Call(uintptr(unsafe.Pointer(&sf)))
	return sf
}

func (x *gfx) measure(s string, f gpFont) float32 {
	w, _ := syscall.UTF16FromString(s)
	in := rectF{0, 0, 10000, 1000}
	var out rectF
	pGdipMeasureString.Call(x.g, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), f.font,
		uintptr(unsafe.Pointer(&in)), typographic(), uintptr(unsafe.Pointer(&out)), 0, 0)
	return out.W
}

func (x *gfx) text(s string, f gpFont, br uintptr, l, t float32) {
	w, _ := syscall.UTF16FromString(s)
	r := rectF{l, t, 10000, 1000}
	pGdipDrawString.Call(x.g, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), f.font,
		uintptr(unsafe.Pointer(&r)), typographic(), br)
}

// ---------------------------------------------------------------- GDI text (ClearType, word wrap)

type gdiFont uintptr

func makeFont(px int, weight int) gdiFont {
	h, _, _ := pCreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0,
		5 /*CLEARTYPE_QUALITY*/, 0, u16("Segoe UI"))
	return gdiFont(h)
}

const (
	dtLeft       = 0x0
	dtCenter     = 0x1
	dtRight      = 0x2
	dtVCenter    = 0x4
	dtWordBreak  = 0x10
	dtSingleLine = 0x20
	dtNoPrefix   = 0x800
	dtEndEllip   = 0x8000
	dtCalcRect   = 0x400
	dtPathEllip  = 0x4000
)

type rect struct{ L, T, R, B int32 }

func drawText(hdc uintptr, s string, f gdiFont, color uint32, r rect, flags uintptr) int {
	old, _, _ := pSelectObject.Call(hdc, uintptr(f))
	pSetTextColor.Call(hdc, colorref(color))
	pSetBkMode.Call(hdc, 1) // transparent
	w, _ := syscall.UTF16FromString(s)
	h, _, _ := pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&r)), flags|dtNoPrefix)
	pSelectObject.Call(hdc, old)
	return int(int32(h))
}

// textHeight measures wrapped text in a box of the given width.
func textHeight(hdc uintptr, s string, f gdiFont, width int) int {
	old, _, _ := pSelectObject.Call(hdc, uintptr(f))
	w, _ := syscall.UTF16FromString(s)
	r := rect{0, 0, int32(width), 0}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&r)), dtWordBreak|dtCalcRect|dtNoPrefix)
	pSelectObject.Call(hdc, old)
	return int(r.B)
}
