package main

// The "Trans-lator" title. "Trans" fades through the trans
// flag colours (light blue, pink, white, pink, light blue), then the blue
// fades into the light grey of "-lator". Drawn as thin vertical slices, each
// clipped and painted in its own colour.

var (
	pSaveDC    = gdi32.NewProc("SaveDC")
	pRestoreDC = gdi32.NewProc("RestoreDC")
)

type rgbStop struct {
	at      float64 // position in pixels from the left of the title
	r, g, b float64
}

func lerpColor(stops []rgbStop, x float64) uintptr {
	if x <= stops[0].at {
		s := stops[0]
		return rgb(uint8(s.r), uint8(s.g), uint8(s.b))
	}
	for i := 1; i < len(stops); i++ {
		a, b := stops[i-1], stops[i]
		if x <= b.at {
			t := 0.0
			if b.at > a.at {
				t = (x - a.at) / (b.at - a.at)
			}
			mix := func(p, q float64) uint8 { return uint8(p + (q-p)*t + 0.5) }
			return rgb(mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b))
		}
	}
	s := stops[len(stops)-1]
	return rgb(uint8(s.r), uint8(s.g), uint8(s.b))
}

// drawBrandTitle draws appName with the gradient starting at r.Left, with the
// font already selected; flags are the vertical alignment flags.
func drawBrandTitle(mem uintptr, r RECT, flags uintptr) {
	wTrans := float64(textWidth(mem, "Trans"))
	wDash := float64(textWidth(mem, "Trans-")) - wTrans
	total := textWidth(mem, appName)
	stops := []rgbStop{
		{0, 91, 206, 250},               // blue
		{wTrans * 0.25, 245, 169, 184},  // pink
		{wTrans * 0.5, 255, 255, 255},   // white
		{wTrans * 0.75, 245, 169, 184},  // pink
		{wTrans, 91, 206, 250},          // blue
		{wTrans + wDash, 180, 180, 180}, // grey "-lator"
	}
	full := RECT{r.Left, r.Top, r.Left + total + 2, r.Bottom}
	for x := int32(0); x <= total+1; x++ {
		pSaveDC.Call(mem)
		pIntersectClipRect.Call(mem, uintptr(full.Left+x), uintptr(full.Top), uintptr(full.Left+x+1), uintptr(full.Bottom))
		pSetTextColor.Call(mem, lerpColor(stops, float64(x)+0.5))
		fr := full
		drawText(mem, appName, &fr, DT_SINGLELINE|DT_NOPREFIX|flags)
		pRestoreDC.Call(mem, ^uintptr(0)) // -1: the state saved just above
	}
}
