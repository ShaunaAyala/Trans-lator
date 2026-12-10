package main

// Google Cloud Translation (Basic, v2). Free tier: 500,000
// characters a month; needs the user's own API key from Google Cloud.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type GoogleCloud struct {
	mu    sync.Mutex
	cache map[string]Translation
	order []string
	http  *http.Client
}

var googleCloud = &GoogleCloud{cache: map[string]Translation{}, http: &http.Client{Timeout: 10 * time.Second}}

func googleEndpoint() string {
	if u := os.Getenv("TRANSLATOR_GOOGLE_URL"); u != "" { // testing only
		return u
	}
	return "https://translation.googleapis.com/language/translate/v2"
}

// gCode turns Trans-lator's codes into Google's ("pt", "zh-CN", "zh-TW", "no").
func gCode(code string) string {
	switch c := azCode(code); c {
	case "zh-Hans":
		return "zh-CN"
	case "zh-Hant":
		return "zh-TW"
	case "nb":
		return "no"
	case "pt-pt":
		return "pt-PT"
	default:
		return c
	}
}

func gUICode(c string) string {
	switch strings.ToLower(c) {
	case "zh-cn", "zh":
		return "ZH"
	case "zh-tw":
		return "ZH-HANT"
	case "no":
		return "NB"
	}
	return strings.ToUpper(c)
}

// Translate sends one message to Google. source may be "" to auto-detect.
func (g *GoogleCloud) Translate(key, text, source, target string) (Translation, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Translation{}, errors.New("add your Google Cloud key in Settings")
	}
	ck := source + "|" + target + "|" + text
	g.mu.Lock()
	if tr, ok := g.cache[ck]; ok {
		g.mu.Unlock()
		return tr, nil
	}
	g.mu.Unlock()

	form := url.Values{"q": {toAzureHTML(text, target)}, "target": {gCode(target)}, "format": {"html"}}
	if s := gCode(source); s != "" {
		form.Set("source", s)
	}
	req, _ := http.NewRequest("POST", googleEndpoint()+"?key="+url.QueryEscape(key), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.http.Do(req)
	if err != nil {
		return Translation{}, fmt.Errorf("Google unreachable: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		low := strings.ToLower(string(body))
		switch {
		case resp.StatusCode == 400 && strings.Contains(low, "key"), resp.StatusCode == 401:
			return Translation{}, errors.New("Google rejected the key")
		case resp.StatusCode == 403 && strings.Contains(low, "billing"):
			return Translation{}, errors.New("Google rejected the key: turn on billing for the project")
		case resp.StatusCode == 403 && (strings.Contains(low, "not been used") || strings.Contains(low, "disabled")):
			return Translation{}, errors.New("Google rejected the key: turn on the Cloud Translation API")
		case resp.StatusCode == 403, resp.StatusCode == 429:
			return Translation{}, errors.New("Google character allowance used up")
		default:
			return Translation{}, fmt.Errorf("Google error %d", resp.StatusCode)
		}
	}
	var out struct {
		Data struct {
			Translations []struct {
				Text     string `json:"translatedText"`
				Detected string `json:"detectedSourceLanguage"`
			} `json:"translations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || len(out.Data.Translations) == 0 {
		return Translation{}, errors.New("Google sent an unreadable reply")
	}
	t := out.Data.Translations[0]
	det := t.Detected
	if det == "" {
		det = gCode(source)
	}
	tr := Translation{Text: fromAzureHTML(t.Text), Detected: gUICode(det)}
	g.mu.Lock()
	g.cache[ck] = tr
	g.order = append(g.order, ck)
	if len(g.order) > 2000 {
		delete(g.cache, g.order[0])
		g.order = g.order[1:]
	}
	g.mu.Unlock()
	return tr, nil
}
