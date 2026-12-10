package main

// "Full Trans-lator chat" mode and click-to-translate.
//
// Full chat: the overlay shows every chat line (foreign ones translated,
// ones already in your language and your own as they are), so the Trans-lator
// window can sit over WoW's chat and replace it.
//
// Click-to-translate: the addon puts an icon before each chat line; clicking
// it sends the line again with "!" after its type code. Such a line is always
// shown, even if Trans-lator would normally hide it.

import (
	"strings"
	"time"
)

// defaultReplyLang: replies go out in English unless you click someone's
// message (their language) or pick a language yourself.
const defaultReplyLang = "EN-US"

func (a *App) fullChat() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.ChatMode == "full"
}

// clickedLine strips the click marker from a message type.
func clickedLine(m *ChatMessage) bool {
	if strings.HasSuffix(m.Type, "!") {
		m.Type = strings.TrimSuffix(m.Type, "!")
		return true
	}
	return false
}

// isOwnLine reports whether the addon sent one of your own chat lines.
func (a *App) isOwnLine(m ChatMessage) bool {
	a.mu.Lock()
	me := a.cfg.CharName
	a.mu.Unlock()
	if me == "" {
		return false
	}
	name := strings.ToLower(shortName(m.Sender))
	me = strings.ToLower(me)
	// Some servers show a first and last name ("Ana Silva" for "Ana").
	return name == me || strings.HasPrefix(name, me+" ")
}

// spanishMarked: Spanish-only punctuation and letters. Such a line is in your
// language even when the detector calls it Portuguese.
func spanishMarked(text string) bool {
	return strings.ContainsAny(text, "¡¿ñÑ")
}

// addSent shows a whisper you sent from WoW ("You → name").
func (a *App) addSent(m ChatMessage) {
	m.Type = strings.ToUpper(m.Type)
	a.mu.Lock()
	for i := len(a.entries) - 1; i >= 0 && i >= len(a.entries)-20; i-- {
		e := a.entries[i]
		if e.Own && time.Since(e.At) < 3*time.Minute && sameText(e.Translated, m.Text) {
			a.mu.Unlock()
			return // a reply written in Trans-lator: already listed
		}
	}
	a.entries = append(a.entries, &Entry{Msg: m, Own: true, Plain: true, State: stateDone, Translated: m.Text, At: time.Now()})
	if len(a.entries) > 300 {
		a.entries = a.entries[len(a.entries)-300:]
	}
	a.mu.Unlock()
	a.refresh()
	a.wake()
}

// addPlain shows a line as it is, without translating it.
func (a *App) addPlain(m ChatMessage) {
	a.mu.Lock()
	// A reply written in Trans-lator and pasted into WoW is already in the list.
	for i := len(a.entries) - 1; i >= 0 && i >= len(a.entries)-20; i-- {
		e := a.entries[i]
		if e.Own && time.Since(e.At) < 3*time.Minute && sameText(e.Translated, m.Text) {
			a.mu.Unlock()
			return
		}
	}
	a.entries = append(a.entries, &Entry{Msg: m, State: stateDone, Plain: true, Translated: m.Text, At: time.Now()})
	if len(a.entries) > 300 {
		a.entries = a.entries[len(a.entries)-300:]
	}
	a.mu.Unlock()
	a.refresh()
	a.wake()
}
