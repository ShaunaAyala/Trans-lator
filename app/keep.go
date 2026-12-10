package main

// The WoW word list can be turned off, and "/keep word" in
// the reply box adds a word to your never-translate list.

import (
	"strings"
	"sync/atomic"
)

var wowWordsOff atomic.Bool

// addKeepWord appends word to a comma-separated keep list unless it's there.
func addKeepWord(list, word string) string {
	word = strings.TrimSpace(word)
	if word == "" {
		return list
	}
	for _, w := range keepWordList(list) {
		if strings.EqualFold(w, word) {
			return list
		}
	}
	if strings.TrimSpace(list) == "" {
		return word
	}
	return strings.TrimRight(strings.TrimSpace(list), ",") + ", " + word
}

// keepCommand handles "/keep word" (or /notraducir) typed in the reply box.
func keepCommand(text string) bool {
	cmd, word, _ := strings.Cut(text, " ")
	switch strings.ToLower(cmd) {
	case "/keep", "/notraducir", "/nt":
	default:
		return false
	}
	word = strings.TrimSpace(word)
	if word == "" {
		app.setNotice(T("Type /keep and the word, e.g. /keep Ragnaros"))
		return true
	}
	app.mu.Lock()
	app.cfg.KeepWords = addKeepWord(app.cfg.KeepWords, word)
	cfg := app.cfg
	app.mu.Unlock()
	setKeepWords(cfg.KeepWords)
	saveConfig(cfg)
	setText(overlayEdit, "")
	app.setNotice(Tf("“%s” won't be translated any more.", word))
	return true
}
