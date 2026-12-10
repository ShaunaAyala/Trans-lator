package main

// The overlay's minimise button shrinks it to a small round
// bubble. Click the bubble to bring the overlay back; drag it to move it.
//
// The bubble is a per-pixel-alpha layered window drawn with GDI+, so its
// edge is smooth over anything behind it. It pops in, breathes softly while
// idle, grows a little under the mouse, and shows a pink dot (with a little
// bounce) when new chat arrives while the overlay is minimised.

import (
	"math"
	"syscall"
	"time"
	"unsafe"
)

var (
	pSetCaptureB          = user32.NewProc("SetCapture")
	pReleaseCaptureB      = user32.NewProc("ReleaseCapture")
	pUpdateLayeredWindowB = user32.NewProc("UpdateLayeredWindow")

	pGdipCreateBitmapFromScan0   = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	pGdipGetImageGraphicsContext = gdiplus.NewProc("GdipGetImageGraphicsContext")
	pGdipDisposeImage            = gdiplus.NewProc("GdipDisposeImage")
	pGdipGraphicsClear           = gdiplus.NewProc("GdipGraphicsClear")
	pGdipFillEllipse             = gdiplus.NewProc("GdipFillEllipse")
	pGdipDrawEllipse             = gdiplus.NewProc("GdipDrawEllipse")
	pGdipCreateLineBrush         = gdiplus.NewProc("GdipCreateLineBrush")
	pGdipAddPathArc              = gdiplus.NewProc("GdipAddPathArc")
	pGdipAddPathLine             = gdiplus.NewProc("GdipAddPathLine")

	bubbleHwnd             uintptr
	bubbleDown, bubbleOrig POINT
	bubbleDragging         bool
	bubbleMoved            bool
	bubblePlaced           bool
	bubbleShown            time.Time
	bubbleHover            float64 // 0..1, eased toward hovering
	bubbleHovering         bool
	bubbleTracking         bool
	bubbleSeen             int // messages on screen when the overlay was minimised
	bubbleBadgeAt          time.Time
	bubbleCanvas           = struct {
		dc, bmp, old uintptr
		bits         uintptr
		w            int32
	}{}
)

const bubbleTimerID = 77

func bubbleBase() int32 { return sc(44) } // circle diameter
func bubblePad() int32  { return sc(10) } // room for glow, shadow and hover growth
func bubbleDim() int32  { return bubbleBase() + 2*bubblePad() }

func createBubble() {
	cls := u16("TranslatorBubble")
	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, IDC_HAND)
	wc := WNDCLASSEX{LpfnWndProc: syscall.NewCallback(bubbleProc), HInstance: inst, HCursor: cur,
		LpszClassName: cls, HIcon: app.icon, HIconSm: app.iconSmall}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	d := bubbleDim()
	bubbleHwnd, _, _ = pCreateWindowExW.Call(WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_LAYERED,
		uintptr(unsafe.Pointer(cls)), u16p(appName), WS_POPUP, 0, 0, uintptr(d), uintptr(d), 0, 0, inst, 0)
}

// showBubble shows the bubble where the overlay's top-left corner is (or
// where the user last dragged it). Call it before hiding the overlay.
func showBubble() {
	if bubbleHwnd == 0 {
		createBubble()
	}
	if !bubblePlaced {
		r := windowRect(app.overlay)
		bubbleOrig = POINT{r.Left - bubblePad() + sc(6), r.Top - bubblePad() + sc(6)}
	}
	app.mu.Lock()
	bubbleSeen = len(app.entries)
	app.mu.Unlock()
	bubbleShown, bubbleHover, bubbleHovering, bubbleBadgeAt = time.Now(), 0, false, time.Time{}
	d := bubbleDim()
	pSetWindowPos.Call(bubbleHwnd, ^uintptr(0) /*HWND_TOPMOST*/, uintptr(bubbleOrig.X), uintptr(bubbleOrig.Y),
		uintptr(d), uintptr(d), SWP_NOACTIVATE)
	renderBubble()
	pShowWindow.Call(bubbleHwnd, SW_SHOWNOACTIVATE)
	pSetTimer.Call(bubbleHwnd, bubbleTimerID, 33, 0)
}

func hideBubble() {
	if bubbleHwnd != 0 {
		pKillTimer.Call(bubbleHwnd, bubbleTimerID)
		pShowWindow.Call(bubbleHwnd, SW_HIDE)
	}
}

func easeOutBack(t float64) float64 {
	if t >= 1 {
		return 1
	}
	const c1 = 1.70158
	const c3 = c1 + 1
	return 1 + c3*math.Pow(t-1, 3) + c1*math.Pow(t-1, 2)
}

type pointF struct{ X, Y float32 }

func gpLineBrush(x1, y1, x2, y2 float32, c1, c2 uintptr) uintptr {
	p1, p2 := pointF{x1, y1}, pointF{x2, y2}
	var b uintptr
	pGdipCreateLineBrush.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), c1, c2, 0, uintptr(unsafe.Pointer(&b)))
	return b
}

func gpFillEllipse(g, brush uintptr, cx, cy, r float32) {
	pGdipFillEllipse.Call(g, brush, f32(cx-r), f32(cy-r), f32(2*r), f32(2*r))
}

// gpBubblePath is a speech bubble: rounded box with a little tail at the
// bottom (left or right).
func gpBubblePath(x, y, w, h, rad float32, tailLeft bool) uintptr {
	var p uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&p)))
	d := rad * 2
	arc := func(ax, ay, start float32) {
		pGdipAddPathArc.Call(p, f32(ax), f32(ay), f32(d), f32(d), f32(start), f32(90))
	}
	arc(x, y, 180)
	arc(x+w-d, y, 270)
	arc(x+w-d, y+h-d, 0)
	tw := h * 0.32
	if tailLeft {
		pGdipAddPathLine.Call(p, f32(x+w*0.42), f32(y+h), f32(x+w*0.18), f32(y+h+tw))
		pGdipAddPathLine.Call(p, f32(x+w*0.18), f32(y+h+tw), f32(x+w*0.2), f32(y+h))
	} else {
		pGdipAddPathLine.Call(p, f32(x+w*0.8), f32(y+h), f32(x+w*0.82), f32(y+h+tw))
		pGdipAddPathLine.Call(p, f32(x+w*0.82), f32(y+h+tw), f32(x+w*0.58), f32(y+h))
	}
	arc(x, y+h-d, 90)
	pGdipClosePathFigure.Call(p)
	return p
}

func ensureBubbleCanvas() bool {
	d := bubbleDim()
	if bubbleCanvas.dc != 0 && bubbleCanvas.w == d {
		return true
	}
	if bubbleCanvas.dc != 0 {
		pSelectObject.Call(bubbleCanvas.dc, bubbleCanvas.old)
		pDeleteObject.Call(bubbleCanvas.bmp)
		pDeleteDC.Call(bubbleCanvas.dc)
		bubbleCanvas.dc = 0
	}
	screen, _, _ := pGetDC.Call(0)
	dc, _, _ := pCreateCompatibleDC.Call(screen)
	pReleaseDC.Call(0, screen)
	bi := BITMAPINFOHEADER{BiSize: 40, BiWidth: d, BiHeight: -d, BiPlanes: 1, BiBitCount: 32}
	var bits uintptr
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == 0 {
		pDeleteDC.Call(dc)
		return false
	}
	old, _, _ := pSelectObject.Call(dc, bmp)
	bubbleCanvas.dc, bubbleCanvas.bmp, bubbleCanvas.old, bubbleCanvas.bits, bubbleCanvas.w = dc, bmp, old, bits, d
	return true
}

func renderBubble() {
	if bubbleHwnd == 0 || !gpStart() || !ensureBubbleCanvas() {
		return
	}
	d := bubbleDim()
	var img, g uintptr
	if r, _, _ := pGdipCreateBitmapFromScan0.Call(uintptr(d), uintptr(d), uintptr(d*4), 0xE200B, /*32bppPARGB*/
		bubbleCanvas.bits, uintptr(unsafe.Pointer(&img))); r != 0 {
		return
	}
	pGdipGetImageGraphicsContext.Call(img, uintptr(unsafe.Pointer(&g)))
	pGdipSetSmoothingMode.Call(g, 4)
	pGdipSetPixelOffsetMode.Call(g, 4)
	pGdipGraphicsClear.Call(g, 0)

	now := time.Now()
	appear := easeOutBack(math.Min(1, float64(now.Sub(bubbleShown))/float64(260*time.Millisecond)))
	alpha := math.Min(1, float64(now.Sub(bubbleShown))/float64(160*time.Millisecond))
	breath := 0.5 + 0.5*math.Sin(float64(now.UnixMilli()%2600)/2600*2*math.Pi)
	scale := float32(appear * (1 + 0.08*bubbleHover))
	a := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v*alpha))) }

	cx, cy := float32(d)/2, float32(d)/2
	R := float32(bubbleBase()) / 2 * scale
	if R < 1 {
		R = 1
	}
	blue, pink, white := rgb(91, 206, 250), rgb(245, 169, 184), rgb(255, 255, 255)

	// soft glow that breathes, stronger on hover
	glow := 40 + 50*breath + 90*bubbleHover
	for i := 5; i >= 1; i-- {
		f := float32(i)
		b := x0solid(argb(blue, a(glow/float64(i+1))))
		gpFillEllipse(g, b, cx, cy, R+f*float32(sc(1)))
		pGdipDeleteBrush.Call(b)
	}
	// drop shadow
	sh := x0solid(argb(rgb(0, 0, 0), a(90)))
	gpFillEllipse(g, sh, cx, cy+float32(sc(2)), R)
	pGdipDeleteBrush.Call(sh)
	// disc
	disc := gpLineBrush(cx, cy-R, cx, cy+R, argb(rgb(40, 40, 48), a(250)), argb(rgb(14, 14, 18), a(250)))
	gpFillEllipse(g, disc, cx, cy, R)
	pGdipDeleteBrush.Call(disc)
	// trans-flag gradient ring: blue top-left -> pink -> white glint
	ringW := float32(sc(2)) + float32(bubbleHover)*float32(sc(1))
	ring := gpLineBrush(cx-R, cy-R, cx+R, cy+R, argb(blue, a(255)), argb(pink, a(255)))
	var pen uintptr
	pGdipCreatePen2.Call(ring, f32(ringW), 2, uintptr(unsafe.Pointer(&pen)))
	rr := R - ringW/2
	pGdipDrawEllipse.Call(g, pen, f32(cx-rr), f32(cy-rr), f32(2*rr), f32(2*rr))
	pGdipDeletePen.Call(pen)
	pGdipDeleteBrush.Call(ring)
	// thin white highlight on the upper edge
	hl := gpLineBrush(cx, cy-R, cx, cy, argb(white, a(70)), argb(white, 0))
	gpFillEllipse(g, hl, cx, cy-R*0.18, R*0.78)
	pGdipDeleteBrush.Call(hl)

	// glyph: pink bubble behind, blue bubble in front with three dots
	u := R / 22
	back := gpBubblePath(cx-15*u, cy-12*u, 18*u, 13*u, 4*u, true)
	bb := gpLineBrush(cx, cy-12*u, cx, cy+3*u, argb(white, a(255)), argb(pink, a(255)))
	pGdipFillPath.Call(g, bb, back)
	pGdipDeleteBrush.Call(bb)
	pGdipDeletePath.Call(back)
	front := gpBubblePath(cx-6*u, cy-4*u, 21*u, 14*u, 4.5*u, false)
	fb := gpLineBrush(cx, cy-4*u, cx, cy+12*u, argb(rgb(130, 220, 255), a(255)), argb(blue, a(255)))
	pGdipFillPath.Call(g, fb, front)
	pGdipDeleteBrush.Call(fb)
	pGdipDeletePath.Call(front)
	dot := x0solid(argb(white, a(255)))
	for i := 0; i < 3; i++ {
		// the dots ripple when the mouse is over the bubble
		lift := float32(0)
		if bubbleHover > 0.05 {
			ph := float64(now.UnixMilli()%900)/900*2*math.Pi - float64(i)*0.9
			lift = float32(math.Max(0, math.Sin(ph))) * 1.6 * u * float32(bubbleHover)
		}
		gpFillEllipse(g, dot, cx-0.5*u+float32(i)*5.5*u, cy+3*u-lift, 1.6*u)
	}
	pGdipDeleteBrush.Call(dot)

	// new-message badge with a little bounce
	if !bubbleBadgeAt.IsZero() {
		t := math.Min(1, float64(now.Sub(bubbleBadgeAt))/float64(450*time.Millisecond))
		bs := float32(easeOutBack(t)) * 5.5 * u
		bx, by := cx+R*0.68, cy-R*0.68
		ring := x0solid(argb(rgb(18, 18, 22), a(255)))
		gpFillEllipse(g, ring, bx, by, bs+1.4*u)
		pGdipDeleteBrush.Call(ring)
		pb := x0solid(argb(pink, a(255)))
		gpFillEllipse(g, pb, bx, by, bs)
		pGdipDeleteBrush.Call(pb)
	}

	pGdipDeleteGraphics.Call(g)
	pGdipDisposeImage.Call(img)

	size := [2]int32{d, d}
	src := POINT{}
	blend := uint32(0) | 0<<8 | 255<<16 | 1<<24 // AC_SRC_OVER, 0, 255, AC_SRC_ALPHA
	screen, _, _ := pGetDC.Call(0)
	pUpdateLayeredWindowB.Call(bubbleHwnd, screen, 0, uintptr(unsafe.Pointer(&size)), bubbleCanvas.dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2 /*ULW_ALPHA*/)
	pReleaseDC.Call(0, screen)
}

func x0solid(c uintptr) uintptr {
	var b uintptr
	pGdipCreateSolidFill.Call(c, uintptr(unsafe.Pointer(&b)))
	return b
}

func bubbleTick() {
	target := 0.0
	if bubbleHovering {
		target = 1
	}
	bubbleHover += (target - bubbleHover) * 0.25
	if bubbleBadgeAt.IsZero() {
		app.mu.Lock()
		n := 0
		for _, e := range app.entries[min(bubbleSeen, len(app.entries)):] {
			if !e.Own {
				n++
			}
		}
		app.mu.Unlock()
		if n > 0 {
			bubbleBadgeAt = time.Now()
		}
	}
	renderBubble()
}

func bubbleProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case WM_TIMER:
		if wp == bubbleTimerID {
			bubbleTick()
		}
		return 0
	case WM_LBUTTONDOWN:
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&bubbleDown)))
		r := windowRect(h)
		bubbleOrig = POINT{r.Left, r.Top}
		bubbleDragging, bubbleMoved = true, false
		pSetCaptureB.Call(h)
		return 0
	case WM_MOUSEMOVE:
		if !bubbleTracking {
			tme := TRACKMOUSEEVENT{DwFlags: 2 /*TME_LEAVE*/, HwndTrack: h}
			tme.CbSize = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			bubbleTracking = true
		}
		bubbleHovering = true
		if bubbleDragging {
			var pt POINT
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			dx, dy := pt.X-bubbleDown.X, pt.Y-bubbleDown.Y
			if dx*dx+dy*dy > 16 {
				bubbleMoved = true
			}
			if bubbleMoved {
				pSetWindowPos.Call(h, ^uintptr(0), uintptr(bubbleOrig.X+dx), uintptr(bubbleOrig.Y+dy), 0, 0, SWP_NOSIZE|SWP_NOACTIVATE)
			}
		}
		return 0
	case WM_MOUSELEAVE:
		bubbleTracking, bubbleHovering = false, false
		return 0
	case WM_LBUTTONUP:
		if !bubbleDragging {
			return 0
		}
		bubbleDragging = false
		pReleaseCaptureB.Call()
		r := windowRect(h)
		bubbleOrig = POINT{r.Left, r.Top}
		if bubbleMoved {
			bubblePlaced = true
			return 0
		}
		showOverlay(true, false) // hides the bubble too
		return 0
	case WM_CLOSE:
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}
