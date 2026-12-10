package main

// "Enter sends to WoW". When it's on, a translated reply is
// copied, WoW is brought to the front, and Trans-lator presses Enter, Ctrl+V,
// Enter for you: one message per Enter you press, nothing else.

import (
	"time"
	"unicode/utf16"
	"unsafe"
)

var pMapVirtualKeyW = user32.NewProc("MapVirtualKeyW")

func keyEvent(vk uint16, up bool) keyInput {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0 /*MAPVK_VK_TO_VSC*/)
	k := keyInput{Type: 1, Vk: vk, Scan: uint16(scan)}
	if up {
		k.Flags = 0x2 // KEYEVENTF_KEYUP
	}
	return k
}

func sendKeys(keys ...keyInput) {
	for _, k := range keys {
		pSendInput.Call(1, uintptr(unsafe.Pointer(&k)), unsafe.Sizeof(k))
		time.Sleep(25 * time.Millisecond)
	}
}

// typeText types s as characters (KEYEVENTF_UNICODE), as if from the keyboard.
func typeText(s string) {
	for _, r := range s {
		for _, u := range utf16.Encode([]rune{r}) {
			sendKeys(keyInput{Type: 1, Scan: u, Flags: 0x4}, keyInput{Type: 1, Scan: u, Flags: 0x4 | 0x2})
		}
	}
}

// pasteIntoWow opens WoW's chat box, types the channel command (prefix,
// e.g. "/g "), pastes the reply and sends it.
func pasteIntoWow(wow uintptr, prefix string) {
	time.Sleep(150 * time.Millisecond) // let WoW take the focus
	if fg, _, _ := pGetForegroundWindow.Call(); fg != wow {
		app.setNotice(T("WoW wasn't in front, so the reply was only copied."))
		return
	}
	const vkReturn, vkControl = 0x0D, 0x11
	sendKeys(keyEvent(vkReturn, false), keyEvent(vkReturn, true))
	time.Sleep(80 * time.Millisecond) // the chat box opens
	if prefix != "" {
		typeText(prefix) // WoW switches channel on the space after the command
		time.Sleep(60 * time.Millisecond)
	}
	sendKeys(keyEvent(vkControl, false), keyEvent('V', false), keyEvent('V', true), keyEvent(vkControl, true))
	time.Sleep(60 * time.Millisecond)
	sendKeys(keyEvent(vkReturn, false), keyEvent(vkReturn, true))
	app.setNotice(T("Sent to WoW."))
}

func toggleAutoSend() {
	app.mu.Lock()
	app.cfg.AutoSend = !app.cfg.AutoSend
	on := app.cfg.AutoSend
	cfg := app.cfg
	app.mu.Unlock()
	saveConfig(cfg)
	if on {
		app.setNotice(T("Enter now sends your replies straight to WoW."))
	} else {
		app.setNotice(T("Enter now only copies your replies; paste them in WoW with Ctrl+V."))
	}
	invalidate(app.overlay)
}

func sendTip() string {
	app.mu.Lock()
	on := app.cfg.AutoSend
	app.mu.Unlock()
	if on {
		return T("Enter sends your reply straight to WoW. Click to turn it off (then it's only copied).")
	}
	return T("Enter copies your reply to paste in WoW. Click so Enter sends it straight to WoW.")
}

// drawSendToggle paints the paper-plane button left of the quick replies:
// lit when Enter sends to WoW, dim when it only copies.
func drawSendToggle(mem uintptr) {
	app.mu.Lock()
	on := app.cfg.AutoSend
	app.mu.Unlock()
	sendRect = RECT{qrRect.Left - micWidth(), qrRect.Top, qrRect.Left, qrRect.Bottom}
	switch {
	case on:
		roundRect(mem, sendRect, sc(6), colSelect)
		pSetTextColor.Call(mem, colAccent)
	case hoverBtn == 9:
		roundRect(mem, sendRect, sc(6), colSelect)
		pSetTextColor.Call(mem, colText)
	default:
		pSetTextColor.Call(mem, colDim)
	}
	pSelectObject.Call(mem, fIcon)
	r := sendRect
	drawText(mem, "", &r, DT_SINGLELINE|DT_VCENTER|DT_CENTER) // Send (paper plane)
}
