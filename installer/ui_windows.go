package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed logo.png
var logoPNG []byte

type setupMode int

const (
	modeInstall setupMode = iota
	modeUninstall
)

type page int

const (
	pgWelcome page = iota
	pgProgress
	pgDone
	pgError
	pgUninstall
	pgRemoved
)

const (
	wmApp       = 0x8000
	wmWorkDone  = wmApp + 1
	timerAnim   = 1
	baseW       = 760
	baseH       = 480
	sideW       = 260
	contentLeft = sideW + 44
)

// colours (0xRRGGBB)
const (
	cBg     = 0x15121e
	cSideA  = 0x272040
	cSideB  = 0x100e18
	cCard   = 0x1d1929
	cLine   = 0x2e2840
	cText   = 0xf2f0f7
	cDim    = 0xa39fb3
	cFaint  = 0x6f6a80
	cBlue   = 0x5bcefa
	cPink   = 0xf5a9b8
	cRed    = 0xe5484d
	cOnGrad = 0x15121e
)

type hit struct {
	id         string
	l, t, w, h int
}

type ui struct {
	mu   sync.Mutex
	hwnd uintptr
	s    float32
	mode setupMode
	pg   page

	opts       options
	update     bool
	wowFound   []string
	launch     bool
	steps      []string
	step       int
	shownProg  float32
	err        string
	res        installResult
	anim       float32 // 0..1, done-page check mark
	t0         time.Time
	hover      string
	down       string
	hits       []hit
	logo       *bitmap
	fTitle     gdiFont
	fBody      gdiFont
	fSmall     gdiFont
	fSmallBold gdiFont
	fButton    gdiFont
	tracking   bool
}

var (
	mainHwnd uintptr
	theUI    *ui
)

func (u *ui) d(v int) int { return int(float32(v)*u.s + 0.5) }

func runUI(mode setupMode) {
	pSetDpiAwareness.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	if !gdipStart() {
		// no GDI+: fall back to plain message boxes
		fallbackUI(mode)
		return
	}
	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		if v, _, _ := pGetDpiForSystem.Call(); v > 0 {
			dpi = v
		}
	}
	u := &ui{mode: mode, s: float32(dpi) / 96, t0: time.Now(), launch: true}
	theUI = u
	u.logo = loadPNG(logoPNG)
	u.fTitle = makeFont(u.d(26), 600)
	u.fBody = makeFont(u.d(15), 400)
	u.fSmall = makeFont(u.d(13), 400)
	u.fSmallBold = makeFont(u.d(13), 600)
	u.fButton = makeFont(u.d(14), 600)

	if mode == modeUninstall {
		u.pg = pgUninstall
	} else {
		u.update = isInstalled()
		u.wowFound = wowFlavorsFound()
		u.opts = options{addon: len(u.wowFound) > 0, desktop: !u.update || exists(desktopLnk()), autostart: u.update && startsWithWindows()}
	}

	inst, _, _ := pGetModuleHandleW.Call(0)
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	icon, _, _ := pLoadImageW.Call(inst, 1, 1, 0, 0, 0x40) // IMAGE_ICON, LR_DEFAULTSIZE
	iconSm, _, _ := pLoadImageW.Call(inst, 1, 1, 16, 16, 0)
	cls := u16("TranslatorSetup")
	wc := struct {
		Size, Style            uint32
		WndProc                uintptr
		ClsExtra, WndExtra     int32
		Instance, Icon, Cursor uintptr
		Background             uintptr
		MenuName, ClassName    uintptr
		IconSm                 uintptr
	}{Style: 0x20000 | 0x3, WndProc: syscall.NewCallback(wndProc), Instance: inst, Icon: icon, Cursor: cursor, ClassName: cls, IconSm: iconSm}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	w, h := u.d(baseW), u.d(baseH)
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int(sw)-w)/2, (int(sh)-h)/2
	const wsPopup, wsSysMenu, wsMinBox, wsExAppWindow = 0x80000000, 0x80000, 0x20000, 0x40000
	hwnd, _, _ := pCreateWindowExW.Call(wsExAppWindow, cls, u16(T("Trans-lator Setup")), wsPopup|wsSysMenu|wsMinBox,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, inst, 0)
	if hwnd == 0 {
		fallbackUI(mode)
		return
	}
	u.hwnd, mainHwnd = hwnd, hwnd
	corner := int32(2) // DWMWCP_ROUND
	pDwmSetAttr.Call(hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
	pShowWindow.Call(hwnd, 5)
	pSetForeground.Call(hwnd)
	pSetTimer.Call(hwnd, timerAnim, 16, 0)

	var m struct {
		Hwnd    uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      [2]int32
		_       uint32
	}
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if u.pg == pgDone && u.launch {
		launchApp()
	}
}

// fallbackUI is the message-box version, for systems without GDI+.
func fallbackUI(mode setupMode) {
	if mode == modeUninstall {
		if box(T("Uninstall Trans-lator")+"?", mbYesNo|mbQuestion) != idYes {
			return
		}
		if err := runUninstall(options{}, func(int) {}); err != nil {
			box(err.Error(), mbOK|mbWarn)
			return
		}
		box(T("Trans-lator has been removed."), mbOK|mbInfo)
		return
	}
	if box(T("Install Trans-lator")+" "+version+"?", mbYesNo|mbQuestion) != idYes {
		return
	}
	o := options{addon: true, desktop: true}
	if _, err := runInstall(o, isInstalled(), func(int) {}); err != nil {
		box(err.Error(), mbOK|mbWarn)
		return
	}
	box(fmt.Sprintf(T("Trans-lator %s is installed."), version), mbOK|mbInfo)
	launchApp()
}

var flavorNames = map[string]string{
	"_retail_": "Retail", "_classic_era_": "Classic Era", "_anniversary_": "Anniversary",
	"_classic_": "Mists of Pandaria Classic", "_classic_beta_": "Beta", "_forever_": "Forever",
}

func flavorName(dir string) string {
	if n, ok := flavorNames[strings.ToLower(filepath.Base(dir))]; ok {
		return n
	}
	return filepath.Base(dir)
}

// wowFlavorsFound names the WoW versions installed on this PC.
func wowFlavorsFound() []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range wowFolders() {
		k := strings.ToLower(w)
		if seen[k] {
			continue
		}
		seen[k] = true
		if st, err := os.Stat(w); err == nil && st.IsDir() {
			n := flavorName(w)
			if !seen["name:"+n] {
				seen["name:"+n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- actions

func (u *ui) start() {
	u.mu.Lock()
	u.pg = pgProgress
	u.step = 0
	u.shownProg = 0
	if u.mode == modeUninstall {
		u.steps = uninstallSteps
	} else {
		u.steps = installSteps
	}
	o, update, mode := u.opts, u.update, u.mode
	u.mu.Unlock()
	go func() {
		set := func(i int) {
			u.mu.Lock()
			u.step = i
			u.mu.Unlock()
			pInvalidateRect.Call(u.hwnd, 0, 0)
		}
		var err error
		if mode == modeUninstall {
			err = runUninstall(o, set)
			time.Sleep(400 * time.Millisecond)
		} else {
			var res installResult
			res, err = runInstall(o, update, set)
			u.mu.Lock()
			u.res = res
			u.mu.Unlock()
		}
		u.mu.Lock()
		u.step = len(u.steps)
		if err != nil {
			u.err = err.Error()
		}
		u.mu.Unlock()
		pPostMessage.Call(u.hwnd, wmWorkDone, 0, 0)
	}()
}

func (u *ui) workDone() {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.err != "":
		u.pg = pgError
	case u.mode == modeUninstall:
		u.pg = pgRemoved
	default:
		u.pg = pgDone
	}
	u.anim = 0
}

func (u *ui) click(id string) {
	switch id {
	case "close", "cancel", "finish":
		if id == "close" && u.pg == pgProgress {
			return
		}
		if id != "finish" {
			u.launch = false
		}
		pDestroyWindow.Call(u.hwnd)
	case "min":
		pShowWindow.Call(u.hwnd, 6)
	case "install", "uninstall":
		u.start()
	case "opt.addon":
		if len(u.wowFound) > 0 {
			u.opts.addon = !u.opts.addon
		}
	case "opt.desktop":
		u.opts.desktop = !u.opts.desktop
	case "opt.autostart":
		u.opts.autostart = !u.opts.autostart
	case "opt.launch":
		u.launch = !u.launch
	case "opt.wipe":
		u.opts.wipeData = !u.opts.wipeData
	case "opt.removeAddon":
		u.opts.removeAddon = !u.opts.removeAddon
	}
	pInvalidateRect.Call(u.hwnd, 0, 0)
}

// primary is the action for Enter.
func (u *ui) primary() string {
	switch u.pg {
	case pgWelcome:
		return "install"
	case pgUninstall:
		return "uninstall"
	case pgDone, pgError, pgRemoved:
		return "finish"
	}
	return ""
}

// ---------------------------------------------------------------- window procedure

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	u := theUI
	switch msg {
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x000F: // WM_PAINT
		u.paint()
		return 0
	case 0x0084: // WM_NCHITTEST: drag the window by any empty spot
		x, y := int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff))
		var r rect
		getWindowRect(hwnd, &r)
		if u.hitAt(x-int(r.L), y-int(r.T)) == "" {
			return 2 // HTCAPTION
		}
		return 1 // HTCLIENT
	case 0x0200: // WM_MOUSEMOVE
		if !u.tracking {
			tme := struct {
				Size, Flags uint32
				Hwnd        uintptr
				Hover       uint32
				_           uint32
			}{Flags: 2, Hwnd: hwnd} // TME_LEAVE
			tme.Size = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			u.tracking = true
		}
		id := u.hitAt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
		if id != u.hover {
			u.hover = id
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		u.tracking = false
		if u.hover != "" {
			u.hover = ""
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case 0x0020: // WM_SETCURSOR
		if u.hover != "" {
			c, _, _ := pLoadCursorW.Call(0, 32649) // hand
			pSetCursor.Call(c)
			return 1
		}
	case 0x0201: // WM_LBUTTONDOWN
		u.down = u.hitAt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
		pInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case 0x0202: // WM_LBUTTONUP
		id := u.hitAt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
		d := u.down
		u.down = ""
		if id != "" && id == d {
			u.click(id)
		} else {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case 0x0100: // WM_KEYDOWN
		switch wp {
		case 0x0D: // Enter
			if a := u.primary(); a != "" {
				u.click(a)
			}
		case 0x1B: // Esc
			if u.pg != pgProgress {
				u.click("cancel")
			}
		}
		return 0
	case 0x0113: // WM_TIMER
		u.tick()
		return 0
	case wmWorkDone:
		u.workDone()
		pInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case 0x0010: // WM_CLOSE
		if u.pg == pgProgress {
			return 0
		}
		u.launch = false
		pDestroyWindow.Call(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		pKillTimer.Call(hwnd, timerAnim)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

var pGetWindowRect = user32.NewProc("GetWindowRect")

func getWindowRect(h uintptr, r *rect) { pGetWindowRect.Call(h, uintptr(unsafe.Pointer(r))) }

func (u *ui) hitAt(x, y int) string {
	for i := len(u.hits) - 1; i >= 0; i-- {
		h := u.hits[i]
		if x >= h.l && x < h.l+h.w && y >= h.t && y < h.t+h.h {
			return h.id
		}
	}
	return ""
}

func (u *ui) tick() {
	u.mu.Lock()
	redraw := false
	if u.pg == pgProgress {
		target := (float32(u.step) + 0.45) / float32(len(u.steps))
		if target > 1 {
			target = 1
		}
		u.shownProg += (target - u.shownProg) * 0.12
		redraw = true
	}
	if (u.pg == pgDone || u.pg == pgRemoved) && u.anim < 1 {
		u.anim += 0.045
		if u.anim > 1 {
			u.anim = 1
		}
		redraw = true
	}
	u.mu.Unlock()
	if redraw {
		pInvalidateRect.Call(u.hwnd, 0, 0)
	}
}

// ---------------------------------------------------------------- painting

func (u *ui) paint() {
	var ps struct {
		Hdc       uintptr
		Erase     int32
		Paint     rect
		Restore   int32
		IncUpdate int32
		Reserved  [32]byte
		_         [4]byte
	}
	hdc, _, _ := pBeginPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	var cr rect
	pGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&cr)))
	w, h := int(cr.R), int(cr.B)
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := pSelectObject.Call(mem, bmp)

	u.mu.Lock()
	u.hits = u.hits[:0]
	g := newGfx(mem)
	if g != nil {
		u.draw(g, mem, w, h)
		g.close()
	}
	u.mu.Unlock()

	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020)
	pSelectObject.Call(mem, oldBmp)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
}

func (u *ui) addHit(id string, l, t, w, h int) { u.hits = append(u.hits, hit{id, l, t, w, h}) }

func (u *ui) draw(g *gfx, hdc uintptr, w, h int) {
	bg := solid(argb(cBg, 255))
	g.fillRect(bg, 0, 0, w, h)
	pGdipDeleteBrush.Call(bg)
	u.drawSide(g, hdc, h)
	u.drawWindowButtons(g, w)

	x0 := u.d(contentLeft)
	cw := w - x0 - u.d(44)
	switch u.pg {
	case pgWelcome:
		u.drawWelcome(g, hdc, x0, cw, w, h)
	case pgProgress:
		u.drawProgress(g, hdc, x0, cw)
	case pgDone:
		u.drawDone(g, hdc, x0, cw, w, h)
	case pgError:
		u.drawError(g, hdc, x0, cw, w, h)
	case pgUninstall:
		u.drawUninstall(g, hdc, x0, cw, w, h)
	case pgRemoved:
		u.drawRemoved(g, hdc, x0, cw, w, h)
	}
}

func (u *ui) drawSide(g *gfx, hdc uintptr, h int) {
	sw := u.d(sideW)
	br := lineBrush(0, 0, 0, h, argb(cSideA, 255), argb(cSideB, 255))
	g.fillRect(br, 0, 0, sw, h)
	pGdipDeleteBrush.Call(br)
	edge := solid(argb(cLine, 255))
	g.fillRect(edge, sw-1, 0, 1, h)
	pGdipDeleteBrush.Call(edge)

	ls := u.d(120)
	g.image(u.logo, (sw-ls)/2, u.d(92), ls, ls)

	f := newFont("Segoe UI", float32(u.d(30)), true)
	w1, w2 := g.measure("Trans", f), g.measure("-lator", f)
	tx := (float32(sw) - w1 - w2) / 2
	ty := float32(u.d(232))
	grad := lineBrush(int(tx), 0, int(tx+w1), 0, argb(cBlue, 255), argb(cPink, 255))
	g.text("Trans", f, grad, tx, ty)
	pGdipDeleteBrush.Call(grad)
	gray := solid(argb(0xb4b4b4, 255))
	g.text("-lator", f, gray, tx+w1, ty)
	pGdipDeleteBrush.Call(gray)
	f.free()

	drawText(hdc, fmt.Sprintf(T("Version %s"), version), u.fSmall, cFaint,
		rect{0, int32(u.d(278)), int32(sw), int32(u.d(300))}, dtCenter|dtSingleLine)

	// flag stripe
	cols := []uint32{cBlue, cPink, 0xffffff, cPink, cBlue}
	seg, gap := u.d(14), u.d(4)
	total := len(cols)*seg + (len(cols)-1)*gap
	x := (sw - total) / 2
	for _, c := range cols {
		b := solid(argb(c, 230))
		g.fillRound(b, x, h-u.d(40), seg, u.d(4), u.d(2))
		pGdipDeleteBrush.Call(b)
		x += seg + gap
	}
}

func (u *ui) drawWindowButtons(g *gfx, w int) {
	bw, bh := u.d(46), u.d(36)
	for i, id := range []string{"min", "close"} {
		l := w - bw*(2-i)
		if u.pg == pgProgress && id == "close" {
			continue
		}
		u.addHit(id, l, 0, bw, bh)
		if u.hover == id {
			c := uint32(0x2a2438)
			if id == "close" {
				c = 0xc42b1c
			}
			b := solid(argb(c, 255))
			g.fillRect(b, l, 0, bw, bh)
			pGdipDeleteBrush.Call(b)
		}
		p := pen(argb(cDim, 255), float32(u.d(1))+0.2)
		cx, cy, r := l+bw/2, bh/2, u.d(5)
		if id == "min" {
			g.polyline(p, [2]int{cx - r, cy}, [2]int{cx + r, cy})
		} else {
			g.polyline(p, [2]int{cx - r, cy - r}, [2]int{cx + r, cy + r})
			g.polyline(p, [2]int{cx + r, cy - r}, [2]int{cx - r, cy + r})
		}
		pGdipDeletePen.Call(p)
	}
}

// ---------------------------------------------------------------- widgets

func (u *ui) title(hdc uintptr, s string, x0, y, cw int) {
	drawText(hdc, s, u.fTitle, cText, rect{int32(x0), int32(y), int32(x0 + cw), int32(y + u.d(40))}, dtSingleLine|dtEndEllip)
}

func (u *ui) para(hdc uintptr, s string, f gdiFont, color uint32, x0, y, cw int) int {
	hgt := textHeight(hdc, s, f, cw)
	drawText(hdc, s, f, color, rect{int32(x0), int32(y), int32(x0 + cw), int32(y + hgt)}, dtWordBreak)
	return hgt
}

// button draws a pill button whose right edge is at r; returns its left edge.
func (u *ui) button(g *gfx, hdc uintptr, id, label string, r, y int, kind string) int {
	fw := u.d(118)
	if tw := textWidth(hdc, label, u.fButton) + u.d(44); tw > fw {
		fw = tw
	}
	bh := u.d(40)
	l := r - fw
	u.addHit(id, l, y, fw, bh)
	hov, pressed := u.hover == id, u.down == id && u.hover == id
	textColor := uint32(cText)
	switch kind {
	case "primary":
		a, b := argb(cBlue, 255), argb(cPink, 255)
		br := lineBrush(l, 0, l+fw, 0, a, b)
		g.fillRound(br, l, y, fw, bh, bh/2)
		pGdipDeleteBrush.Call(br)
		if hov || pressed {
			alpha := uint8(36)
			if pressed {
				alpha = 0
			}
			ov := solid(argb(0xffffff, alpha))
			if pressed {
				ov = solid(argb(0x000000, 30))
			}
			g.fillRound(ov, l, y, fw, bh, bh/2)
			pGdipDeleteBrush.Call(ov)
		}
		textColor = cOnGrad
	case "danger":
		c := uint32(cRed)
		if hov {
			c = 0xf06368
		}
		br := solid(argb(c, 255))
		g.fillRound(br, l, y, fw, bh, bh/2)
		pGdipDeleteBrush.Call(br)
		textColor = 0xffffff
	default:
		c := uint32(cCard)
		if hov {
			c = 0x262136
		}
		br := solid(argb(c, 255))
		g.fillRound(br, l, y, fw, bh, bh/2)
		pGdipDeleteBrush.Call(br)
		p := pen(argb(cLine, 255), float32(u.d(1)))
		g.strokeRound(p, l, y, fw, bh, bh/2)
		pGdipDeletePen.Call(p)
	}
	drawText(hdc, label, u.fButton, textColor, rect{int32(l), int32(y), int32(l + fw), int32(y + bh)}, dtCenter|dtVCenter|dtSingleLine)
	return l
}

var pGetTextExtent = gdi32.NewProc("GetTextExtentPoint32W")

func textWidth(hdc uintptr, s string, f gdiFont) int {
	old, _, _ := pSelectObject.Call(hdc, uintptr(f))
	w, _ := syscall.UTF16FromString(s)
	var sz [2]int32
	pGetTextExtent.Call(hdc, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&sz)))
	pSelectObject.Call(hdc, old)
	return int(sz[0])
}

// checkbox draws a check row; returns its height.
func (u *ui) checkbox(g *gfx, hdc uintptr, id, label, note string, on, enabled bool, x0, y, cw int) int {
	bs := u.d(20)
	rowH := u.d(30)
	nh := 0
	if note != "" {
		nh = textHeight(hdc, note, u.fSmall, cw-bs-u.d(12))
		rowH = u.d(26) + nh + u.d(6)
	}
	if enabled {
		u.addHit(id, x0, y, cw, rowH)
	}
	hov := u.hover == id
	if on && enabled {
		br := lineBrush(x0, y, x0+bs, y+bs, argb(cBlue, 255), argb(cPink, 255))
		g.fillRound(br, x0, y+u.d(2), bs, bs, u.d(6))
		pGdipDeleteBrush.Call(br)
		p := pen(argb(cOnGrad, 255), float32(u.d(2))+0.4)
		cx, cy := x0, y+u.d(2)
		g.polyline(p, [2]int{cx + u.d(5), cy + u.d(10)}, [2]int{cx + u.d(9), cy + u.d(14)}, [2]int{cx + u.d(15), cy + u.d(6)})
		pGdipDeletePen.Call(p)
	} else {
		c := uint32(0x4a4360)
		if hov {
			c = 0x6e6690
		}
		if !enabled {
			c = 0x332d45
		}
		p := pen(argb(c, 255), float32(u.d(1))+0.5)
		g.strokeRound(p, x0, y+u.d(2), bs, bs, u.d(6))
		pGdipDeletePen.Call(p)
	}
	tc := uint32(cText)
	if !enabled {
		tc = cFaint
	}
	lx := x0 + bs + u.d(12)
	drawText(hdc, label, u.fBody, tc, rect{int32(lx), int32(y), int32(x0 + cw), int32(y + u.d(24))}, dtSingleLine|dtVCenter|dtEndEllip)
	if note != "" {
		drawText(hdc, note, u.fSmall, cFaint, rect{int32(lx), int32(y + u.d(25)), int32(x0 + cw), int32(y + u.d(25) + nh)}, dtWordBreak)
	}
	return rowH
}

func (u *ui) bigBadge(g *gfx, cx, cy, r int, ok bool, t float32) {
	if ok {
		br := lineBrush(cx-r, cy-r, cx+r, cy+r, argb(cBlue, 255), argb(cPink, 255))
		g.fillCircle(br, cx, cy, r)
		pGdipDeleteBrush.Call(br)
		// check mark drawn in as t goes 0..1
		p := pen(argb(cOnGrad, 255), float32(r)/6)
		a := [2]float32{float32(cx) - float32(r)*0.42, float32(cy) + float32(r)*0.02}
		b := [2]float32{float32(cx) - float32(r)*0.12, float32(cy) + float32(r)*0.32}
		c := [2]float32{float32(cx) + float32(r)*0.45, float32(cy) - float32(r)*0.3}
		e := easeOut(t)
		if e < 0.4 {
			k := e / 0.4
			g.polyline(p, ip(a), ip(lerp(a, b, k)))
		} else {
			k := (e - 0.4) / 0.6
			g.polyline(p, ip(a), ip(b), ip(lerp(b, c, k)))
		}
		pGdipDeletePen.Call(p)
		return
	}
	br := solid(argb(cRed, 255))
	g.fillCircle(br, cx, cy, r)
	pGdipDeleteBrush.Call(br)
	p := pen(argb(0xffffff, 255), float32(r)/6)
	g.polyline(p, [2]int{cx, cy - r*4/10}, [2]int{cx, cy + r/10})
	pGdipDeletePen.Call(p)
	dot := solid(argb(0xffffff, 255))
	g.fillCircle(dot, cx, cy+r*36/100, r/11+1)
	pGdipDeleteBrush.Call(dot)
}

func easeOut(t float32) float32 { return 1 - (1-t)*(1-t)*(1-t) }

func lerp(a, b [2]float32, k float32) [2]float32 {
	return [2]float32{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k}
}

func ip(p [2]float32) [2]int { return [2]int{int(p[0] + 0.5), int(p[1] + 0.5)} }

func (u *ui) footerNote(hdc uintptr, s string, x0, y, maxW int) {
	drawText(hdc, s, u.fSmall, cFaint, rect{int32(x0), int32(y), int32(x0 + maxW), int32(y + u.d(40))}, dtSingleLine|dtVCenter|dtEndEllip)
}

// ---------------------------------------------------------------- pages

func (u *ui) drawWelcome(g *gfx, hdc uintptr, x0, cw, w, h int) {
	t := T("Install Trans-lator")
	if u.update {
		t = T("Update Trans-lator")
	}
	u.title(hdc, t, x0, u.d(56), cw)
	y := u.d(100)
	y += u.para(hdc, T("Live World of Warcraft chat translation, offline on your PC."), u.fBody, cDim, x0, y, cw)

	y += u.d(22)
	drawText(hdc, T("Install location"), u.fSmallBold, cFaint, rect{int32(x0), int32(y), int32(x0 + cw), int32(y + u.d(18))}, dtSingleLine)
	y += u.d(22)
	box := solid(argb(cCard, 255))
	g.fillRound(box, x0, y, cw, u.d(38), u.d(8))
	pGdipDeleteBrush.Call(box)
	p := pen(argb(cLine, 255), float32(u.d(1)))
	g.strokeRound(p, x0, y, cw, u.d(38), u.d(8))
	pGdipDeletePen.Call(p)
	drawText(hdc, installDir(), u.fSmall, cDim, rect{int32(x0 + u.d(14)), int32(y), int32(x0 + cw - u.d(14)), int32(y + u.d(38))}, dtSingleLine|dtVCenter|dtPathEllip)
	y += u.d(38) + u.d(24)

	note := fmt.Sprintf(T("Found: %s"), strings.Join(u.wowFound, ", "))
	if len(u.wowFound) == 0 {
		note = T("WoW wasn't found. You can install the addon later from Trans-lator's settings.")
	}
	y += u.checkbox(g, hdc, "opt.addon", T("Install the World of Warcraft addon"), note, u.opts.addon, len(u.wowFound) > 0, x0, y, cw) + u.d(8)
	y += u.checkbox(g, hdc, "opt.desktop", T("Create a desktop shortcut"), "", u.opts.desktop, true, x0, y, cw) + u.d(4)
	if !u.update {
		u.checkbox(g, hdc, "opt.autostart", T("Start with Windows"), "", u.opts.autostart, true, x0, y, cw)
	}

	by := h - u.d(64)
	label := T("Install")
	if u.update {
		label = T("Update")
	}
	l := u.button(g, hdc, "install", label, w-u.d(44), by, "primary")
	l = u.button(g, hdc, "cancel", T("Cancel"), l-u.d(10), by, "")
	n := T("No administrator rights needed.")
	if u.update {
		n = T("Your settings are kept.")
	}
	u.footerNote(hdc, n, x0, by, l-x0-u.d(12))
}

func (u *ui) drawProgress(g *gfx, hdc uintptr, x0, cw int) {
	t := T("Installing Trans-lator")
	switch {
	case u.mode == modeUninstall:
		t = T("Uninstalling")
	case u.update:
		t = T("Updating Trans-lator")
	}
	u.title(hdc, t, x0, u.d(56), cw)
	cur := ""
	if u.step < len(u.steps) {
		cur = T(u.steps[u.step]) + "…"
	}
	drawText(hdc, cur, u.fBody, cDim, rect{int32(x0), int32(u.d(100)), int32(x0 + cw), int32(u.d(124))}, dtSingleLine|dtEndEllip)

	// bar
	by, bh := u.d(144), u.d(8)
	track := solid(argb(0x2a2438, 255))
	g.fillRound(track, x0, by, cw, bh, bh/2)
	pGdipDeleteBrush.Call(track)
	fw := int(float32(cw) * u.shownProg)
	if fw > bh {
		shift := int(time.Since(u.t0).Milliseconds()/5) % (cw * 2)
		br := lineBrush(x0+shift, 0, x0+shift+cw, 0, argb(cBlue, 255), argb(cPink, 255))
		pGdipSetLineWrapMode.Call(br, 1) // mirrored tiles: the gradient slides with no seam
		g.fillRound(br, x0, by, fw, bh, bh/2)
		pGdipDeleteBrush.Call(br)
	}

	// steps
	y := u.d(184)
	for i, s := range u.steps {
		cx, cy, r := x0+u.d(10), y+u.d(11), u.d(10)
		switch {
		case i < u.step:
			br := lineBrush(cx-r, cy-r, cx+r, cy+r, argb(cBlue, 255), argb(cPink, 255))
			g.fillCircle(br, cx, cy, r)
			pGdipDeleteBrush.Call(br)
			p := pen(argb(cOnGrad, 255), float32(u.d(2)))
			g.polyline(p, [2]int{cx - u.d(4), cy}, [2]int{cx - u.d(1), cy + u.d(3)}, [2]int{cx + u.d(5), cy - u.d(3)})
			pGdipDeletePen.Call(p)
		case i == u.step:
			track := pen(argb(0x2a2438, 255), float32(u.d(2)))
			g.strokeCircle(track, cx, cy, r-u.d(1))
			pGdipDeletePen.Call(track)
			p := pen(argb(cBlue, 255), float32(u.d(2)))
			start := float32(time.Since(u.t0).Milliseconds()%1000) * 0.36
			pGdipDrawArcI.Call(g.g, p, uintptr(cx-r+u.d(1)), uintptr(cy-r+u.d(1)), uintptr(2*r-u.d(2)), uintptr(2*r-u.d(2)), f32(start), f32(110))
			pGdipDeletePen.Call(p)
		default:
			p := pen(argb(0x3a3450, 255), float32(u.d(1))+0.5)
			g.strokeCircle(p, cx, cy, r-u.d(1))
			pGdipDeletePen.Call(p)
		}
		c := uint32(cFaint)
		if i <= u.step {
			c = cText
		}
		drawText(hdc, T(s), u.fBody, c, rect{int32(x0 + u.d(34)), int32(y), int32(x0 + cw), int32(y + u.d(22))}, dtSingleLine|dtVCenter)
		y += u.d(36)
	}
}

var (
	pGdipDrawArcI        = gdiplus.NewProc("GdipDrawArcI")
	pGdipSetLineWrapMode = gdiplus.NewProc("GdipSetLineWrapMode")
)

func (u *ui) drawDone(g *gfx, hdc uintptr, x0, cw, w, h int) {
	u.bigBadge(g, x0+u.d(30), u.d(86), u.d(30), true, u.anim)
	u.title(hdc, T("All set"), x0, u.d(130), cw)
	u.para(hdc, fmt.Sprintf(T("Trans-lator %s is installed."), version), u.fBody, cDim, x0, u.d(172), cw)

	// summary card
	addon := T("Not installed")
	if len(u.res.addonDirs) > 0 {
		var names []string
		seen := map[string]bool{}
		for _, d := range u.res.addonDirs {
			n := flavorName(filepath.Dir(filepath.Dir(filepath.Dir(d))))
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
		addon = strings.Join(names, ", ")
	}
	langs := T("Not installed")
	if len(u.res.langs) > 0 {
		langs = langNames(u.res.langs)
	}
	rows := [][2]string{{T("WoW addon"), addon}, {T("Offline languages"), langs}, {T("Next step"), T("In WoW, type /tl test")}}
	cy := u.d(214)
	rowH := u.d(30)
	ch := rowH*len(rows) + u.d(16)
	card := solid(argb(cCard, 255))
	g.fillRound(card, x0, cy, cw, ch, u.d(10))
	pGdipDeleteBrush.Call(card)
	p := pen(argb(cLine, 255), float32(u.d(1)))
	g.strokeRound(p, x0, cy, cw, ch, u.d(10))
	pGdipDeletePen.Call(p)
	lw := 0
	for _, r := range rows {
		if tw := textWidth(hdc, r[0], u.fSmall); tw > lw {
			lw = tw
		}
	}
	lw += u.d(16) + u.d(22)
	for i, r := range rows {
		ry := cy + u.d(8) + i*rowH
		drawText(hdc, r[0], u.fSmall, cFaint, rect{int32(x0 + u.d(16)), int32(ry), int32(x0 + lw), int32(ry + rowH)}, dtSingleLine|dtVCenter)
		drawText(hdc, r[1], u.fSmallBold, cText, rect{int32(x0 + lw), int32(ry), int32(x0 + cw - u.d(14)), int32(ry + rowH)}, dtSingleLine|dtVCenter|dtEndEllip)
	}
	if len(u.res.addonDirs) > 0 {
		u.para(hdc, T("If WoW is open, restart it to load the addon."), u.fSmall, cFaint, x0, cy+ch+u.d(12), cw)
	}

	by := h - u.d(64)
	u.button(g, hdc, "finish", T("Finish"), w-u.d(44), by, "primary")
	u.checkbox(g, hdc, "opt.launch", T("Open Trans-lator now"), "", u.launch, true, x0, by+u.d(8), u.d(230))
}

func langNames(pairs []string) string {
	names := map[string]string{"en": T("English"), "es": T("Spanish"), "pt": T("Portuguese"), "ru": T("Russian"), "de": T("German"), "fr": T("French"), "it": T("Italian")}
	var out []string
	seen := map[string]bool{}
	for _, p := range pairs {
		for _, code := range strings.Split(p, "-") {
			n := names[code]
			if n == "" {
				n = strings.ToUpper(code)
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return strings.Join(out, ", ")
}

func (u *ui) drawError(g *gfx, hdc uintptr, x0, cw, w, h int) {
	u.bigBadge(g, x0+u.d(30), u.d(86), u.d(30), false, 1)
	u.title(hdc, T("Something went wrong"), x0, u.d(130), cw)
	u.para(hdc, u.err, u.fBody, cDim, x0, u.d(172), cw)
	u.button(g, hdc, "finish", T("Close"), w-u.d(44), h-u.d(64), "")
	u.launch = false
}

func (u *ui) drawUninstall(g *gfx, hdc uintptr, x0, cw, w, h int) {
	u.title(hdc, T("Uninstall Trans-lator"), x0, u.d(56), cw)
	y := u.d(100)
	y += u.para(hdc, T("Trans-lator will be removed from this PC."), u.fBody, cDim, x0, y, cw) + u.d(28)
	y += u.checkbox(g, hdc, "opt.wipe", T("Also delete my settings, languages and history"), "", u.opts.wipeData, true, x0, y, cw) + u.d(4)
	u.checkbox(g, hdc, "opt.removeAddon", T("Also remove the WoW addon"), "", u.opts.removeAddon, true, x0, y, cw)
	by := h - u.d(64)
	l := u.button(g, hdc, "uninstall", T("Uninstall"), w-u.d(44), by, "danger")
	u.button(g, hdc, "cancel", T("Cancel"), l-u.d(10), by, "")
}

func (u *ui) drawRemoved(g *gfx, hdc uintptr, x0, cw, w, h int) {
	u.bigBadge(g, x0+u.d(30), u.d(86), u.d(30), true, u.anim)
	u.title(hdc, T("Trans-lator has been removed."), x0, u.d(130), cw)
	u.button(g, hdc, "finish", T("Close"), w-u.d(44), h-u.d(64), "")
	u.launch = false
}
