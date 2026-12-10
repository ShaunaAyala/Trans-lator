//go:build windows

package main

import "testing"

func TestParseSlash(t *testing.T) {
	cases := []struct {
		in, typ, ch, who, rest string
		reply, ok              bool
	}{
		{"/g hola a todos", "G", "", "", "hola a todos", false, true},
		{"/guild ", "G", "", "", "", false, true},
		{"/P ya voy", "P", "", "", "ya voy", false, true},
		{"/2 wts lino", "C", "2", "", "wts lino", false, true},
		{"/w Smash hola", "W", "", "Smash", "hola", false, true},
		{"/w ", "", "", "", "/w ", false, false},
		{"/r gracias", "", "", "", "gracias", true, true},
		{"/dance", "", "", "", "/dance", false, false},
		{"hola", "", "", "", "hola", false, false},
	}
	for _, c := range cases {
		tg, rest, reply, ok := parseSlash(c.in)
		if tg.Type != c.typ || tg.ChanNum != c.ch || tg.Sender != c.who || rest != c.rest || reply != c.reply || ok != c.ok {
			t.Errorf("%q: got %+v rest=%q reply=%v ok=%v", c.in, tg, rest, reply, ok)
		}
	}
}

func TestWrapSegs(t *testing.T) {
	width := func(s string) int32 { return int32(len([]rune(s))) } // one unit per character
	segs := []wseg{{s: "[", col: 1}, {s: "Doreen", col: 2}, {s: "]: ", col: 1}, {s: "what level is horde?", col: 1}}
	lines := wrapSegs(0, 0, segs, 14, width)
	got := []string{}
	for _, ln := range lines {
		s := ""
		for _, sg := range ln.segs {
			s += sg.s
		}
		got = append(got, s)
	}
	want := []string{"[Doreen]: what ", "level is ", "horde?"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	// a piece wider than a line breaks between characters
	long := wrapSegs(0, 0, []wseg{{s: "abcdefghij", col: 1}}, 4, width)
	if len(long) != 3 {
		t.Fatalf("long word: %d lines", len(long))
	}
}
