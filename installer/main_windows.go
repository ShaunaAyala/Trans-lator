package main

// Trans-lator-Setup.exe: per-user installer (no administrator rights).
//   Trans-lator-Setup.exe              install or update
//   Trans-lator-Setup.exe /uninstall   remove Trans-lator
//   Trans-lator-Setup.exe /update      quiet update started by Trans-lator itself
// Installs to %LOCALAPPDATA%\Programs\Trans-lator, adds Start menu and desktop
// shortcuts and an entry in Windows' "Installed apps" list.

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed payload
var payload embed.FS

const version = "1.0.0"

// wowFlavors: the WoW game folders Trans-lator installs its addon into (keep in
// step with app/config.go).
var wowFlavors = []string{"_classic_era_", "_anniversary_", "_classic_", "_retail_", "_classic_beta_", "_forever_"}

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	pMessageBoxW = user32.NewProc("MessageBoxW")
	pFindWindowW = user32.NewProc("FindWindowW")
	pPostMessage = user32.NewProc("PostMessageW")
)

const (
	mbOK          = 0x0
	mbYesNo       = 0x4
	mbRetryCancel = 0x5
	mbInfo        = 0x40
	mbWarn        = 0x30
	mbQuestion    = 0x20
	idYes         = 6
	idRetry       = 4
)

func u16(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func box(text string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(mainHwnd, u16(text), u16(T("Trans-lator Setup")), flags)
	return int(r)
}

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName)
}

// quiet keeps a helper program's console window from flashing up.
func quiet(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

func hidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

// closeTranslator asks a running Trans-lator to quit and waits for it.
func closeTranslator() bool {
	for i := 0; i < 3; i++ {
		h, _, _ := pFindWindowW.Call(u16("TranslatorOverlay"), 0)
		if h == 0 {
			return true
		}
		pPostMessage.Call(h, 0x8000+9, 0, 0)
		for j := 0; j < 20; j++ {
			time.Sleep(150 * time.Millisecond)
			if h, _, _ := pFindWindowW.Call(u16("TranslatorOverlay"), 0); h == 0 {
				time.Sleep(300 * time.Millisecond) // let it release its files
				return true
			}
		}
		if box(T("Trans-lator is still running. Quit it from its tray icon, then click Retry."), mbRetryCancel|mbWarn) != idRetry {
			return false
		}
	}
	return false
}

func shortcut(lnk, target, dir string) error {
	ps := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut('" + strings.ReplaceAll(lnk, "'", "''") + "');" +
		"$s.TargetPath='" + strings.ReplaceAll(target, "'", "''") + "';" +
		"$s.WorkingDirectory='" + strings.ReplaceAll(dir, "'", "''") + "';" +
		"$s.Description='Trans-lator: live chat translation for WoW';$s.Save()"
	return hidden("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps)
}

func desktopDir() string {
	out, err := quiet(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"[Environment]::GetFolderPath('Desktop')")).Output()
	if err == nil {
		if d := strings.TrimSpace(string(out)); d != "" {
			return d
		}
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "Desktop")
}

func startMenuLnk() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", appName+".lnk")
}

const uninstKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Trans-lator`
const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// copyPayload writes the app files into dir as one unit: each file being
// replaced is first renamed to *.old (Windows allows that even for a program
// that's still running), and if anything fails the old files are put back,
// so a failed update never leaves a mix of old and new files.
func copyPayload(dir string) error {
	cleanOld(dir)
	type swap struct{ dst, old string }
	var done []swap
	rollback := func() {
		for i := len(done) - 1; i >= 0; i-- {
			os.Remove(done[i].dst)
			if done[i].old != "" {
				os.Rename(done[i].old, done[i].dst)
			}
		}
	}
	err := fs.WalkDir(payload, "payload", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, "payload"), "/")
		if rel == "" {
			return nil
		}
		if rel == "models" { // offline languages go to %APPDATA%\Trans-lator (installModels)
			return fs.SkipDir
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := payload.ReadFile(p)
		if err != nil {
			return err
		}
		sw := swap{dst: dst}
		if exists(dst) {
			sw.old = dst + ".old"
			os.Remove(sw.old)
			var rerr error
			for try := 0; try < 20; try++ { // a file may stay locked for a moment
				if rerr = os.Rename(dst, sw.old); rerr == nil {
					break
				}
				time.Sleep(500 * time.Millisecond)
			}
			if rerr != nil {
				return rerr
			}
		}
		done = append(done, sw)
		return os.WriteFile(dst, b, 0o755)
	})
	if err != nil {
		rollback()
		return err
	}
	cleanOld(dir)
	return nil
}

// cleanOld removes the *.old files a previous update left behind (they
// can't be deleted while the old Trans-lator is still running).
func cleanOld(dir string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".old") {
			os.Remove(p)
		}
		return nil
	})
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// options are the choices made on the welcome or uninstall page.
type options struct {
	addon, desktop, autostart bool // install
	wipeData, removeAddon     bool // uninstall
}

type installResult struct {
	addonDirs []string
	langs     []string
}

// installSteps names the steps runInstall reports, in order.
var installSteps = []string{"Closing Trans-lator", "Copying files", "Installing offline languages", "Installing the WoW addon", "Creating shortcuts"}

func isInstalled() bool { return exists(filepath.Join(installDir(), exeName)) }

func startsWithWindows() bool {
	return quiet(exec.Command("reg", "query", runKey, "/v", appName)).Run() == nil
}

func desktopLnk() string { return filepath.Join(desktopDir(), appName+".lnk") }

// runInstall installs or updates Trans-lator, calling step(i) as it starts
// each of installSteps.
func runInstall(o options, update bool, step func(int)) (installResult, error) {
	var res installResult
	dir := installDir()
	step(0)
	if !closeTranslator() {
		return res, errors.New(T("Trans-lator is still running. Quit it from its tray icon and run setup again."))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, errors.New(T("Couldn't create the install folder:") + "\n" + err.Error())
	}
	step(1)
	if err := copyPayload(dir); err != nil {
		return res, errors.New(T("Install failed while copying files:") + "\n" + err.Error())
	}
	self, _ := os.Executable()
	uninst := filepath.Join(dir, "Uninstall "+exeName)
	if b, err := os.ReadFile(self); err == nil && !strings.EqualFold(self, uninst) {
		os.WriteFile(uninst, b, 0o755)
	}
	exe := filepath.Join(dir, exeName)
	step(2)
	res.langs = installModels()
	step(3)
	if o.addon {
		res.addonDirs = installAddonToWow()
	}
	step(4)
	shortcut(startMenuLnk(), exe, dir)
	if o.desktop {
		shortcut(desktopLnk(), exe, dir)
	} else {
		os.Remove(desktopLnk())
	}
	hidden("reg", "add", uninstKey, "/v", "DisplayName", "/d", appName, "/f")
	hidden("reg", "add", uninstKey, "/v", "DisplayVersion", "/d", version, "/f")
	hidden("reg", "add", uninstKey, "/v", "Publisher", "/d", appName, "/f")
	hidden("reg", "add", uninstKey, "/v", "DisplayIcon", "/d", exe, "/f")
	hidden("reg", "add", uninstKey, "/v", "InstallLocation", "/d", dir, "/f")
	hidden("reg", "add", uninstKey, "/v", "UninstallString", "/d", `"`+uninst+`" /uninstall`, "/f")
	hidden("reg", "add", uninstKey, "/v", "NoModify", "/t", "REG_DWORD", "/d", "1", "/f")
	hidden("reg", "add", uninstKey, "/v", "NoRepair", "/t", "REG_DWORD", "/d", "1", "/f")
	if !update {
		if o.autostart {
			hidden("reg", "add", runKey, "/v", appName, "/d", `"`+exe+`"`, "/f")
		} else {
			hidden("reg", "delete", runKey, "/v", appName, "/f")
		}
	}
	return res, nil
}

func launchApp(args ...string) error {
	cmd := exec.Command(filepath.Join(installDir(), exeName), args...)
	cmd.Dir = installDir()
	return cmd.Start()
}

// silentUpdate is the /update mode started by Trans-lator itself: no
// questions, then the new version is started.
func silentUpdate() {
	o := options{addon: true, desktop: exists(desktopLnk())}
	if _, err := runInstall(o, true, func(int) {}); err != nil {
		box(err.Error(), mbOK|mbWarn)
		if isInstalled() { // nothing was changed: bring the old version back
			launchApp()
		}
		return
	}
	if launchApp("--updated") != nil {
		box(T("Trans-lator is installed."), mbOK|mbInfo)
	}
}

var uninstallSteps = []string{"Closing Trans-lator", "Removing files"}

func runUninstall(o options, step func(int)) error {
	step(0)
	if !closeTranslator() {
		return errors.New(T("Trans-lator is still running. Quit it from its tray icon and run setup again."))
	}
	step(1)
	dir := installDir()
	os.Remove(startMenuLnk())
	os.Remove(desktopLnk())
	hidden("reg", "delete", uninstKey, "/f")
	hidden("reg", "delete", runKey, "/v", appName, "/f")
	if o.wipeData {
		if cfg, err := os.UserConfigDir(); err == nil {
			os.RemoveAll(filepath.Join(cfg, appName))
		}
	}
	if o.removeAddon {
		for _, w := range wowFolders() {
			os.RemoveAll(filepath.Join(w, "Interface", "AddOns", addonFolder))
		}
	}
	// The uninstaller lives in the folder it deletes, so cmd finishes the job after we exit.
	cmd := exec.Command("cmd", "/c", "ping 127.0.0.1 -n 3 >nul & rmdir /s /q \""+dir+"\"")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Start()
}

func main() {
	runtime.LockOSThread()
	mode := modeInstall
	for _, a := range os.Args[1:] {
		switch strings.ToLower(a) {
		case "/uninstall", "--uninstall":
			mode = modeUninstall
		case "/update", "--update":
			silentUpdate()
			return
		}
	}
	runUI(mode)
}

// wowFolders lists likely game folders (every supported WoW version): Battle.net's
// registry entry first, then the default locations.
func wowFolders() []string {
	var out []string
	for _, key := range []string{`HKLM\SOFTWARE\WOW6432Node\Blizzard Entertainment\World of Warcraft`,
		`HKLM\SOFTWARE\Blizzard Entertainment\World of Warcraft`} {
		b, err := quiet(exec.Command("reg", "query", key, "/v", "InstallPath")).Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if i := strings.Index(line, "REG_SZ"); i >= 0 {
				p := strings.TrimSpace(line[i+6:])
				// InstallPath points at e.g. ...\World of Warcraft\_retail_\
				root := filepath.Dir(strings.TrimRight(p, `\`))
				for _, fl := range wowFlavors {
					out = append(out, filepath.Join(root, fl))
				}
			}
		}
	}
	for _, drive := range []string{"C", "D", "E", "F"} {
		for _, rel := range []string{`Program Files (x86)\World of Warcraft`, `Program Files\World of Warcraft`,
			`World of Warcraft`, `Games\World of Warcraft`, `Games\WoW\World of Warcraft`, `Battle.net\World of Warcraft`} {
			for _, fl := range wowFlavors {
				out = append(out, drive+`:\`+rel+`\`+fl)
			}
		}
	}
	return out
}

// installAddonToWow copies the embedded addon into Interface\AddOns\Trans-lator.
func installAddonToWow() []string {
	var done []string
	seen := map[string]bool{}
	for _, w := range wowFolders() {
		if seen[strings.ToLower(w)] {
			continue
		}
		seen[strings.ToLower(w)] = true
		if st, err := os.Stat(w); err != nil || !st.IsDir() {
			continue
		}
		dest := filepath.Join(w, "Interface", "AddOns", addonFolder)
		if err := os.MkdirAll(dest, 0o755); err != nil {
			continue
		}
		ok, n := true, 0
		fs.WalkDir(payload, "payload/addon/"+addonFolder, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := payload.ReadFile(p)
			out := filepath.Join(dest, filepath.FromSlash(strings.TrimPrefix(p, "payload/addon/"+addonFolder+"/")))
			if err != nil || os.MkdirAll(filepath.Dir(out), 0o755) != nil || os.WriteFile(out, b, 0o644) != nil {
				ok = false
			}
			n++
			return nil
		})
		if ok && n > 0 {
			done = append(done, dest)
		}
	}
	return done
}

// installModels copies the offline languages packed into this installer
// (English and Portuguese) to where Trans-lator looks for them,
// %APPDATA%\Trans-lator\models\translate, so nothing has to be downloaded.
// Files already there with the same size are left alone. Each folder's
// ready.json is written last, so a half-copied folder is never used.
func installModels() []string {
	const root = "payload/models/translate"
	pairs, err := fs.ReadDir(payload, root)
	if err != nil || len(pairs) == 0 {
		return nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	base := filepath.Join(cfg, appName, "models", "translate")
	var names []string
	for _, pd := range pairs {
		if !pd.IsDir() {
			continue
		}
		dst := filepath.Join(base, pd.Name())
		files, _ := fs.ReadDir(payload, root+"/"+pd.Name())
		ok := os.MkdirAll(dst, 0o755) == nil
		var ready []byte
		for _, f := range files {
			if !ok {
				break
			}
			b, err := payload.ReadFile(root + "/" + pd.Name() + "/" + f.Name())
			if err != nil {
				ok = false
				break
			}
			if f.Name() == "ready.json" {
				ready = b
				continue
			}
			out := filepath.Join(dst, f.Name())
			if st, err := os.Stat(out); err == nil && st.Size() == int64(len(b)) {
				continue // same file already there
			}
			if os.WriteFile(out, b, 0o644) != nil {
				ok = false
			}
		}
		if ok && ready != nil && os.WriteFile(filepath.Join(dst, "ready.json"), ready, 0o644) == nil {
			names = append(names, pd.Name())
		}
	}
	return names
}
