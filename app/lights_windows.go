package main

// macOS-style window buttons for the macOS skin. Red and yellow minimise the
// overlay to its bubble, like the hide button.

var lightsRect RECT

func lightsArea() RECT {
	d := sc(12)
	top := (sc(skin.HeaderH) - d) / 2
	return RECT{sc(12), top, sc(12) + 3*d + 2*sc(8), top + d}
}

func drawLights(hdc uintptr) {
	g := newGfx(hdc)
	if g == nil {
		return
	}
	defer g.Close()
	a := lightsArea()
	d := a.Bottom - a.Top
	cols := [][2]uintptr{{rgb(255, 95, 87), rgb(224, 68, 62)}, {rgb(254, 188, 46), rgb(222, 161, 35)}, {rgb(40, 200, 64), rgb(29, 173, 43)}}
	for i, c := range cols {
		x := a.Left + int32(i)*(d+sc(8))
		r := RECT{x, a.Top, x + d, a.Bottom}
		g.fillRound(r, d/2, argb(c[0], 255), argb(c[0], 255))
		g.strokeRound(r, d/2, argb(c[1], 255), 0, 1)
	}
	lightsRect = RECT{a.Left - sc(4), 0, a.Left + 2*d + sc(8) + sc(4), sc(skin.HeaderH)}
}
