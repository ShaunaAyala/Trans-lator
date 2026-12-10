package main

// WoW-style chat commands in the reply box. Typing "/g " (or
// /guild, /p, /ra, /s, /y, /o, /i, /1…/9, /w Name, /r) switches where the
// reply goes, like WoW's own chat box, and the box shows it as
// "Hermandad: …". Backspace on an empty box, or a click on that label, goes
// back to the chat open in WoW. Ctrl+R replies to your last whisper and
// Ctrl+A selects everything you typed.

import (
	"strings"
	"time"
)

var (
	pGetKeyStateB = user32.NewProc("GetKeyState")
	replyLabelW   int32 // width of the "Hermandad:" label inside the reply box
)

func ctrlDown() bool {
	r, _, _ := pGetKeyStateB.Call(0x11 /*VK_CONTROL*/)
	return int16(r) < 0
}

var slashTypes = map[string]string{
	"s": "S", "say": "S", "decir": "S",
	"y": "Y", "yell": "Y", "sh": "Y", "shout": "Y", "gritar": "Y",
	"p": "P", "party": "P", "grupo": "P",
	"g": "G", "guild": "G", "hermandad": "G",
	"o": "O", "officer": "O", "oficial": "O",
	"ra": "R", "raid": "R", "rw": "R", "banda": "R",
	"i": "I", "instance": "I", "bg": "I", "battleground": "I",
}

// parseSlash reads a chat command at the start of text. It returns the new
// target, what's left of the text, and whether text started with a command
// (complete: "/w" needs a name). reply is true for "/r".
func parseSlash(text string) (t ReplyTarget, rest string, reply, ok bool) {
	if !strings.HasPrefix(text, "/") {
		return t, text, false, false
	}
	cmd, after, _ := strings.Cut(text[1:], " ")
	cmd = strings.ToLower(cmd)
	switch {
	case cmd == "r" || cmd == "reply":
		return t, strings.TrimLeft(after, " "), true, true
	case cmd == "w" || cmd == "whisper" || cmd == "t" || cmd == "tell" || cmd == "susurrar":
		name, msg, _ := strings.Cut(strings.TrimLeft(after, " "), " ")
		if name == "" {
			return t, text, false, false
		}
		return ReplyTarget{Type: "W", Sender: name}, strings.TrimLeft(msg, " "), false, true
	case len(cmd) == 1 && cmd[0] >= '1' && cmd[0] <= '9':
		return ReplyTarget{Type: "C", ChanNum: cmd}, strings.TrimLeft(after, " "), false, true
	}
	if typ, found := slashTypes[cmd]; found {
		return ReplyTarget{Type: typ}, strings.TrimLeft(after, " "), false, true
	}
	return t, text, false, false
}

// applySlash points the reply at t (from a command), keeping the language
// rules: whispers to someone you've talked with go out in their language.
func (a *App) applySlash(t ReplyTarget, reply bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if reply { // last whisper you got
		for i := len(a.entries) - 1; i >= 0; i-- {
			e := a.entries[i]
			if !e.Own && (e.Msg.Type == "W" || e.Msg.Type == "B") {
				t = ReplyTarget{Type: e.Msg.Type, Sender: e.Msg.Sender}
				break
			}
		}
		if !t.set() {
			a.notice, a.noticeAt = T("Nobody has whispered you yet."), time.Now()
			return false
		}
	}
	if t.Type == "C" { // the channel's name, from a message seen in it
		for i := len(a.entries) - 1; i >= 0; i-- {
			if m := a.entries[i].Msg; m.Type == "C" && m.ChanNum == t.ChanNum {
				t.ChanName = m.ChanName
				break
			}
		}
	}
	t.Lang = a.reply.Lang
	if !a.langManual {
		t.Lang = defaultReplyLang
		if t.Sender != "" { // their language, if they've written to you
			for i := len(a.entries) - 1; i >= 0; i-- {
				e := a.entries[i]
				if !e.Own && strings.EqualFold(shortName(e.Msg.Sender), shortName(t.Sender)) {
					if l := replyTarget(e.Detected); l != "" {
						t.Lang = l
					}
					break
				}
			}
		}
	}
	a.reply = t
	return true
}

// replyLabel is the target shown at the start of the reply box.
func replyLabel(r ReplyTarget) string {
	switch r.Type {
	case "":
		return ""
	case "W", "B":
		if r.Sender == "" {
			return T("Whisper") + ":"
		}
		return Tf("To %s", shortName(r.Sender)) + ":"
	case "C":
		ch, _, _ := strings.Cut(r.ChanName, " - ")
		if r.ChanNum != "" {
			if ch == "" {
				return r.ChanNum + ":"
			}
			ch = r.ChanNum + ". " + ch
		}
		return ch + ":"
	}
	if n, ok := chanNames[r.Type]; ok {
		return T(n) + ":"
	}
	return ""
}

// editKey handles the extra keys in the reply box; true if it used the key.
func editKey(h, wp uintptr) bool {
	switch {
	case wp == 0x08 /*VK_BACK*/ && getText(h) == "":
		app.mu.Lock()
		was := app.reply.set()
		app.mu.Unlock()
		if was {
			app.clearReply()
			invalidate(app.overlay)
			return true
		}
	case wp == 'R' && ctrlDown():
		if app.applySlash(ReplyTarget{}, true) {
			invalidate(app.overlay)
		} else {
			invalidate(app.overlay)
		}
		return true
	case wp == 'A' && ctrlDown():
		pSendMessageW.Call(h, EM_SETSEL, 0, ^uintptr(0))
		return true
	}
	return false
}

// editSpace turns "/g" + space into the Guild target, like WoW's chat box.
func editSpace(h uintptr) bool {
	text := getText(h)
	if !strings.HasPrefix(text, "/") || strings.TrimSpace(text) != text {
		return false
	}
	t, rest, reply, ok := parseSlash(text + " ")
	if !ok || rest != "" {
		return false
	}
	app.applySlash(t, reply)
	setText(h, "")
	invalidate(app.overlay)
	return true
}
