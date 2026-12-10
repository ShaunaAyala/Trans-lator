package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"translator/addon"
)

type Config struct {
	DeepLKeyEnc   []byte   `json:"deeplKeyEnc,omitempty"` // DPAPI-encrypted
	MyLang        string   `json:"myLang"`
	WowPath       string   `json:"wowPath"`
	FontSize      int      `json:"fontSize"`
	Opacity       int      `json:"opacity"` // percent
	ShowOriginal  bool     `json:"showOriginal"`
	CellSize      int      `json:"cellSize"`
	Skin          string   `json:"skin"`
	VoiceMode     string   `json:"voiceMode"`             // "silent" or "typing" (Win+H)
	VoiceModel    string   `json:"voiceModel"`            // "accurate" (small) or "fast" (base)
	VoiceManual   bool     `json:"voiceManual"`           // true = review before sending
	ExplainTerms  string   `json:"explainTerms"`          // ""/auto, "on", "off"
	Engine        string   `json:"engine"`                // ""/auto, "offline", "deepl", "azure", "mymemory", "google", "google_free"
	Muted         []string `json:"muted,omitempty"`       // senders whose messages are hidden
	History       string   `json:"history"`               // ""/on, "off": save translated chat to a daily text file
	ClickThrough  bool     `json:"clickThrough"`          // overlay ignores the mouse until Ctrl+Shift+T
	UILang        string   `json:"uiLang"`                // interface language; ""/auto = Windows
	AzureKeyEnc   []byte   `json:"azureKeyEnc,omitempty"` // DPAPI-encrypted
	AzureRegion   string   `json:"azureRegion,omitempty"`
	GoogleKeyEnc  []byte   `json:"googleKeyEnc,omitempty"`  // DPAPI-encrypted Google Cloud Translation key
	ChatStyle     string   `json:"chatStyle,omitempty"`     // "" / "wow" (default) or "cards"
	OrigMode      string   `json:"origMode,omitempty"`      // "below", "hover" (default) or "off"
	LangTag       string   `json:"langTag,omitempty"`       // "off" hides the source-language tag
	AutoSend      bool     `json:"autoSend,omitempty"`      // Enter sends the reply straight into WoW
	WowWords      string   `json:"wowWords,omitempty"`      // "off" lets WoW words (VC, lock, BoE…) be translated
	MyMemoryEmail string   `json:"myMemoryEmail,omitempty"` // optional: raises MyMemory's free allowance to 50,000 characters a day
	AlertWords    string   `json:"alertWords,omitempty"`    // comma-separated; the character name is added automatically
	KeepWords     string   `json:"keepWords,omitempty"`     // comma-separated names and terms never translated
	BackCheck     string   `json:"backCheck,omitempty"`     // ""/on, "off": translate replies back to check them
	AlertSound    string   `json:"alertSound,omitempty"`    // ""/on, "off"
	CharName      string   `json:"charName,omitempty"`      // last character the addon reported
	ChatMode      string   `json:"chatMode,omitempty"`      // ""/translated only, "full": every chat line
	UpdateCheck   string   `json:"updateCheck,omitempty"`   // ""/on, "off"
	AutoHide      int      `json:"autoHide,omitempty"`      // seconds of quiet before the overlay fades out; 0 = off
	X, Y, W, H    int
}

func defaultConfig() Config {
	return Config{
		MyLang:       "EN-US",
		WowPath:      `C:\Program Files (x86)\World of Warcraft\_classic_era_`,
		FontSize:     15,
		Opacity:      92,
		ShowOriginal: true,
		CellSize:     2,
		Skin:         "minimal",
		Engine:       "google_free",
		X:            40, Y: 260, W: 460, H: 320,
	}
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "Trans-lator")
}

func loadConfig() Config {
	c := defaultConfig()
	b, err := os.ReadFile(filepath.Join(configDir(), "settings.json"))
	if err == nil && json.Unmarshal(b, &c) != nil {
		// damaged file: fall back to the copy of the last good one
		c = defaultConfig()
		if b2, err2 := os.ReadFile(filepath.Join(configDir(), "settings.json.bak")); err2 == nil {
			json.Unmarshal(b2, &c)
		}
	}
	if err != nil {
		// first run: read chat in the Windows language
		c.MyLang = chatLangForLocale(systemLocaleName())
	}
	if c.FontSize < 10 || c.FontSize > 32 {
		c.FontSize = 15
	}
	if c.Opacity < 40 || c.Opacity > 100 {
		c.Opacity = 92
	}
	if c.MyLang == "" {
		c.MyLang = "EN-US"
	}
	if c.Engine == "" {
		c.Engine = "google_free"
	}
	return c
}

// configMu serializes saves: the GUI, the capture goroutine (character
// name) and the addon installer can all save at once.
var configMu sync.Mutex

// liveConfig, when set (the running app), returns the current settings. Saves
// always write that, so two saves racing can't leave an older copy on disk.
var liveConfig func() Config

func saveConfig(c Config) error {
	configMu.Lock()
	defer configMu.Unlock()
	if liveConfig != nil {
		c = liveConfig()
	}
	dir := configDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(b)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	path := filepath.Join(dir, "settings.json")
	if old, err := os.ReadFile(path); err == nil && json.Valid(old) {
		os.WriteFile(filepath.Join(dir, "settings.json.bak"), old, 0o600) // last good copy
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

var addonFS = addon.FS

// installAddon copies the embedded addon into <wowPath>\Interface\AddOns\Trans-lator.
func installAddon(wowPath string) (string, error) {
	wowPath = strings.TrimSpace(wowPath)
	if wowPath == "" {
		return "", errors.New("set your WoW folder first")
	}
	if st, err := os.Stat(wowPath); err != nil || !st.IsDir() {
		return "", errors.New("WoW folder not found: " + wowPath)
	}
	dest := filepath.Join(wowPath, "Interface", "AddOns", addonFolder)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	err := fs.WalkDir(addonFS, addonFolder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := addonFS.ReadFile(p)
		if err != nil {
			return err
		}
		out := filepath.Join(dest, filepath.FromSlash(strings.TrimPrefix(p, addonFolder+"/")))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	return dest, err
}

// wowFlavors are the game folders Trans-lator supports, under the World of Warcraft
// folder: Classic Era (incl. Hardcore and Season of Discovery), the Anniversary
// realms, progression Classic (currently Mists of Pandaria), Retail, and the
// Classic beta folder (where the WoW: Forever beta installs).
var wowFlavors = []string{"_classic_era_", "_anniversary_", "_classic_", "_retail_", "_classic_beta_", "_forever_"}

// wowInstalls returns the folder you picked plus the other supported game
// folders next to it (e.g. _retail_ beside _classic_era_) that exist.
func wowInstalls(wowPath string) []string {
	wowPath = strings.TrimRight(strings.TrimSpace(wowPath), `\/`)
	if wowPath == "" {
		return nil
	}
	out := []string{wowPath}
	base := strings.ToLower(filepath.Base(wowPath))
	root := filepath.Dir(wowPath)
	if !strings.HasPrefix(base, "_") || !strings.HasSuffix(base, "_") {
		root = wowPath // they picked the World of Warcraft folder itself
		out = nil
	}
	for _, fl := range wowFlavors {
		p := filepath.Join(root, fl)
		if strings.EqualFold(p, wowPath) {
			continue
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// installAddonAll installs the addon into every supported game folder found
// from wowPath and returns where it went. It fails only if nothing worked.
func installAddonAll(wowPath string) ([]string, error) {
	var dests []string
	var firstErr error
	for _, w := range wowInstalls(wowPath) {
		d, err := installAddon(w)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		dests = append(dests, d)
	}
	if len(dests) == 0 {
		if firstErr == nil {
			firstErr = errors.New("WoW folder not found: " + wowPath)
		}
		return nil, firstErr
	}
	return dests, nil
}

// addonInstalledVersion returns the Version line of the installed TOC, or "".
func addonInstalledVersion(wowPath string) string {
	b, err := os.ReadFile(filepath.Join(wowPath, "Interface", "AddOns", addonFolder, addonFolder+".toc"))
	if err != nil {
		return ""
	}
	return tocVersion(string(b))
}

func embeddedAddonVersion() string {
	b, _ := addonFS.ReadFile(addonFolder + "/" + addonFolder + ".toc")
	return tocVersion(string(b))
}

func tocVersion(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "## Version:") {
			return strings.TrimSpace(strings.TrimPrefix(l, "## Version:"))
		}
	}
	return ""
}

func sleepMs(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }
