package main

// Two chat styles and options for the overlay's messages.
//
//   - "wow" (default): one line per message like WoW's own chat,
//     "12:34 [Party] [Name]: text", in the channel's colour with the name in
//     its class colour.
//   - "cards": a header line, then the text.
//
// The original (untranslated) text can show below the translation, on
// mouse-over (as a tooltip), or not at all; the source-language tag ("EN")
// can be turned off.

import (
	"strings"
	"unicode/utf8"
)

type chatOpts struct {
	style   string // "wow" or "cards"
	orig    string // "below", "hover" or "off"
	langTag bool
	me      string // your character's name
}

func (a *App) chatOptsLocked() chatOpts {
	o := chatOpts{style: "wow", orig: "hover", langTag: a.cfg.LangTag != "off", me: a.cfg.CharName}
	if a.cfg.ChatStyle == "cards" {
		o.style = "cards"
	}
	switch a.cfg.OrigMode {
	case "below", "hover", "off":
		o.orig = a.cfg.OrigMode
	}
	return o
}

// WoW's default chat colours.
var wowChanColors = map[string]uintptr{
	"W": rgb(255, 128, 255), "B": rgb(0, 250, 246), "S": rgb(255, 255, 255),
	"Y": rgb(255, 64, 64), "E": rgb(255, 128, 64), "P": rgb(170, 170, 255),
	"R": rgb(255, 127, 0), "G": rgb(64, 255, 64), "O": rgb(64, 192, 64),
	"C": rgb(255, 192, 192), "I": rgb(255, 127, 0),
}

type wseg struct {
	s    string
	col  uintptr
	w    int32
	icon int // raid target icon 1-8 instead of text
}

type wline struct{ segs []wseg }

// wrapSegs lays coloured text out in lines no wider than maxW. Lines break
// only after spaces, except a piece too wide for a line on its own (CJK, long
// links), which breaks between characters.
func wrapSegs(mem, font uintptr, segs []wseg, maxW int32, width func(string) int32) []wline {
	// units: runs of segments between break opportunities
	var units [][]wseg
	var cur []wseg
	flush := func() {
		if len(cur) > 0 {
			units = append(units, cur)
			cur = nil
		}
	}
	for _, sg := range segs {
		if sg.icon > 0 {
			cur = append(cur, sg)
			continue
		}
		rest := sg.s
		for rest != "" {
			i := strings.IndexByte(rest, ' ')
			if i < 0 {
				cur = append(cur, wseg{s: rest, col: sg.col})
				break
			}
			j := i
			for j < len(rest) && rest[j] == ' ' {
				j++
			}
			cur = append(cur, wseg{s: rest[:j], col: sg.col})
			flush()
			rest = rest[j:]
		}
	}
	flush()

	iconW := width("MW") // a raid icon is about two letters wide
	segW := func(sg wseg) int32 {
		if sg.icon > 0 {
			return iconW
		}
		return width(sg.s)
	}
	var lines []wline
	var line wline
	x := int32(0)
	place := func(u []wseg) {
		uw := int32(0)
		for k := range u {
			u[k].w = segW(u[k])
			uw += u[k].w
		}
		trail := int32(0) // trailing spaces may hang past the edge
		if last := u[len(u)-1].s; u[len(u)-1].icon == 0 && strings.HasSuffix(last, " ") {
			trail = u[len(u)-1].w - width(strings.TrimRight(last, " "))
		}
		if x > 0 && x+uw-trail > maxW {
			lines = append(lines, line)
			line, x = wline{}, 0
		}
		line.segs = append(line.segs, u...)
		x += uw
	}
	for _, u := range units {
		uw := int32(0)
		for _, sg := range u {
			uw += segW(sg)
		}
		if uw <= maxW {
			place(u)
			continue
		}
		// too wide for any line: one character at a time
		for _, sg := range u {
			if sg.icon > 0 {
				place([]wseg{sg})
				continue
			}
			for _, r := range sg.s {
				place([]wseg{{s: string(r), col: sg.col}})
			}
		}
	}
	if len(line.segs) > 0 {
		lines = append(lines, line)
	}
	return lines
}

// wowSegs builds the coloured pieces of one message in WoW style.
func wowSegs(e *Entry, body string, bodyCol uintptr, o chatOpts) []wseg {
	ch := wowChanColors[e.Msg.Type]
	if ch == 0 {
		ch = colText
	}
	dim := colDim
	segs := []wseg{{s: e.At.Format("15:04") + " ", col: dim}}
	tag := ""
	if !(e.Own && (e.Msg.Type == "W" || e.Msg.Type == "B")) {
		tag = entryTag(e)
	}
	if tag != "" && tag != e.Msg.Type {
		segs = append(segs, wseg{s: "[" + tag + "] ", col: ch})
	}
	switch {
	case e.Own && (e.Msg.Type == "W" || e.Msg.Type == "B"):
		segs = append(segs, wseg{s: "[" + Tf("You → %s", shortName(e.Msg.Sender)) + "]: ", col: ch})
	case e.Own:
		me := o.me
		if me == "" {
			me = "→"
		}
		segs = append(segs, wseg{s: "[", col: ch}, wseg{s: me, col: colAccent}, wseg{s: "]: ", col: ch})
	default:
		nameCol := ch
		if c, ok := classColors[strings.ToUpper(e.Msg.Class)]; ok {
			nameCol = c
		}
		name := shortName(e.Msg.Sender)
		if name == "" {
			name = "?"
		}
		segs = append(segs, wseg{s: "[", col: ch}, wseg{s: name, col: nameCol}, wseg{s: "]: ", col: ch})
	}
	if bodyCol != colText {
		ch = bodyCol // pending or error lines stay dim
	}
	segs = append(segs, linkSegs(body, ch, e.Msg.Links)...)
	if o.langTag && e.Detected != "" && !e.Plain && e.State == stateDone {
		segs = append(segs, wseg{s: "  " + e.Detected, col: dim})
	}
	return segs
}

// drawWowLines paints laid-out lines starting at (left, top).
func drawWowLines(mem uintptr, lines []wline, left, top, lh int32) {
	y := top
	for _, ln := range lines {
		x := left
		for _, sg := range ln.segs {
			if sg.icon > 0 {
				drawRaidIcon(mem, sg.icon, RECT{x, y, x + sg.w, y + lh})
				x += sg.w
				continue
			}
			pSetTextColor.Call(mem, sg.col)
			r := RECT{x, y, x + sg.w + 2, y + lh}
			drawText(mem, sg.s, &r, DT_SINGLELINE|DT_NOPREFIX)
			x += sg.w
		}
		y += lh
	}
}

// entrySub is the small grey text under a message: the original (per the
// setting), the read-back check of your own replies, or the glossary.
func entrySub(e *Entry, o chatOpts) (string, uintptr) {
	sub, col := "", colDim
	switch e.State {
	case stateError:
		return e.Err, colErr
	case stateDone:
		if (o.orig == "below" || e.Own) && !e.Plain {
			sub = e.Msg.Text
			if e.Own && o.style == "wow" {
				sub = "✎ " + sub
			}
		}
		if e.Own && e.Back != "" {
			if sub != "" {
				sub += "\n"
			}
			if sameMeaning(e.Back, e.Msg.Text) {
				sub += T("Reads back the same.")
			} else {
				sub += Tf("Reads back as: %s", e.Back)
			}
		}
		if len(e.Gloss) > 0 {
			if sub != "" {
				sub += "\n"
			}
			sub += T("Terms:") + " " + strings.Join(e.Gloss, " · ")
		}
	}
	return sub, col
}

// origTip is the mouse-over text for a message when the original shows on hover.
func origTip(e *Entry) string {
	if e == nil || e.Own || e.Plain || e.State != stateDone || sameText(e.Translated, e.Msg.Text) {
		return ""
	}
	return e.Msg.Text
}

func lineHeight(measure func(uintptr, string) int32, font uintptr) int32 {
	return measure(font, "Ag")
}

var _ = utf8.RuneLen
