package main

// Player names in their class colour (the addon sends the class).

import "strings"

var classColors = map[string]uintptr{
	"WARRIOR": rgb(198, 155, 109), "PALADIN": rgb(244, 140, 186), "HUNTER": rgb(170, 211, 114),
	"ROGUE": rgb(255, 244, 104), "PRIEST": rgb(255, 255, 255), "DEATHKNIGHT": rgb(196, 30, 58),
	"SHAMAN": rgb(0, 112, 221), "MAGE": rgb(63, 199, 235), "WARLOCK": rgb(135, 136, 238),
	"MONK": rgb(0, 255, 152), "DRUID": rgb(255, 124, 10), "DEMONHUNTER": rgb(163, 48, 201),
	"EVOKER": rgb(51, 147, 127),
}

func textWidth(mem uintptr, s string) int32 {
	r := RECT{}
	drawText(mem, s, &r, DT_SINGLELINE|DT_CALCRECT|DT_NOPREFIX)
	return r.Right - r.Left
}

// drawClassHead draws "[Party] Name · EN" with the name in its class colour.
// It returns false (caller draws the plain header) when there's no class or
// the header wouldn't fit on one line.
func drawClassHead(mem uintptr, e *Entry, head string, headCol uintptr, r RECT) bool {
	col, ok := classColors[strings.ToUpper(e.Msg.Class)]
	if !ok || e.Own {
		return false
	}
	name := shortName(e.Msg.Sender)
	i := strings.Index(head, "] "+name)
	if name == "" || i < 0 {
		return false
	}
	i += 2
	pre, mid, post := head[:i], head[i:i+len(name)], head[i+len(name):]
	wPre, wMid, wPost := textWidth(mem, pre), textWidth(mem, mid), textWidth(mem, post)
	if wPre+wMid+wPost > r.Right-r.Left {
		return false
	}
	x := r.Left
	for _, part := range []struct {
		s   string
		w   int32
		col uintptr
	}{{pre, wPre, headCol}, {mid, wMid, col}, {post, wPost, headCol}} {
		if part.s == "" {
			continue
		}
		pSetTextColor.Call(mem, part.col)
		pr := RECT{x, r.Top, x + part.w + 1, r.Bottom}
		drawText(mem, part.s, &pr, DT_SINGLELINE|DT_NOPREFIX)
		x += part.w
	}
	return true
}
