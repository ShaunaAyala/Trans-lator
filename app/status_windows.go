package main

// Hovering the status text ("Activo") tells which engine is
// translating right now.

func engineTip() string {
	app.mu.Lock()
	mode := app.engineModeLocked()
	noKey := (mode == "google" && app.gKey == "") || (mode == "deepl" && app.key == "") || (mode == "azure" && app.azKey == "")
	app.mu.Unlock()
	name := map[string]string{
		"offline":     T("Offline (free, on this PC)"),
		"deepl":       T("DeepL (API key)"),
		"azure":       T("Azure Translator (API key)"),
		"mymemory":    T("MyMemory (free, online)"),
		"google":      T("Google Cloud (API key)"),
		"google_free": T("Google Translator: Free"),
	}[mode]
	tip := Tf("Translating with %s", name)
	if noKey {
		tip += "\n" + T("Google needs a key (Settings). Until then Trans-lator translates offline.")
		if mode != "google" {
			tip = Tf("Translating with %s", T("Offline (free, on this PC)"))
		}
	}
	return tip
}
