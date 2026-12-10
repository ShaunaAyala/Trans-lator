package main

// A plain log of every chat line the addon hands over and what
// Trans-lator did with it, to see why a message wasn't translated.
// File: %APPDATA%\Trans-lator\chat-debug.log (restarted when it passes 1 MB).

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var debugMu sync.Mutex

func chatDebug(format string, args ...any) {
	debugMu.Lock()
	defer debugMu.Unlock()
	p := filepath.Join(configDir(), "chat-debug.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

func chatDebugMsg(m ChatMessage) string {
	ch := m.Type
	if m.Type == "C" {
		ch = "C" + m.ChanNum + ":" + m.ChanName
	}
	who := m.Sender
	if m.Class != "" {
		who += " (" + m.Class + ")"
	}
	return fmt.Sprintf("[%s] %s: %q", ch, who, m.Text)
}
