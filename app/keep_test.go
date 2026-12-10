package main

import (
	"strings"
	"testing"
)

func TestWowWordsAndKeep(t *testing.T) {
	wrap := func(m string) string { return "<" + m + ">" }
	for in, want := range map[string]string{
		"lock gg's mate":           "<lock> <gg>'s mate",
		"lf healer for vc":         "<lf> <healer> for <vc>",
		"wts boe sword, pst":       "<wts> <boe> sword, <pst>",
		"os jogadores estão aqui":  "os jogadores estão aqui", // Portuguese "os" stays translatable
		"sr. tank pally resto ret": "sr. <tank> <pally> <resto> <ret>",
	} {
		if got := replaceJargon(in, wrap); got != want {
			t.Errorf("replaceJargon(%q) = %q, want %q", in, got, want)
		}
	}
	wowWordsOff.Store(true)
	if got := replaceJargon("lock gg", wrap); got != "lock gg" {
		t.Errorf("list off: %q", got)
	}
	wowWordsOff.Store(false)

	l := addKeepWord("", "Ragnaros")
	l = addKeepWord(l, "ragnaros")
	l = addKeepWord(l, "Los Pibes")
	if l != "Ragnaros, Los Pibes" || !strings.Contains(l, "Los Pibes") {
		t.Errorf("keep list = %q", l)
	}
}
