package main

// MyMemory (api.mymemory.translated.net): free online translation, no key.
// Anonymous use allows about 5,000 characters a day per internet connection
// (50,000 with an email address in config.json "myMemoryEmail"). When it fails
// Trans-lator falls back to offline.

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type MyMemory struct {
	mu    sync.Mutex
	cache map[string]Translation
	order []string
	http  *http.Client
	// after the daily allowance runs out, don't ask again until this time
	pausedUntil time.Time
}

var myMemory = &MyMemory{cache: map[string]Translation{}, http: &http.Client{Timeout: 8 * time.Second}}

// mmLang turns Trans-lator codes ("EN-US", "PT-BR", "ES") into MyMemory's ("en", "pt-BR", "es").
func mmLang(code string) string {
	switch strings.ToUpper(code) {
	case "":
		return "autodetect"
	case "PT-BR":
		return "pt-BR"
	case "PT-PT":
		return "pt-PT"
	case "ZH", "ZH-HANS":
		return "zh-CN"
	case "ZH-HANT":
		return "zh-TW"
	}
	return strings.ToLower(baseLang(code))
}

func (m *MyMemory) Translate(email, text, source, target string) (Translation, error) {
	text = stripKeep(text)
	ck := source + "|" + target + "|" + text
	m.mu.Lock()
	if tr, ok := m.cache[ck]; ok {
		m.mu.Unlock()
		return tr, nil
	}
	if time.Now().Before(m.pausedUntil) {
		m.mu.Unlock()
		return Translation{}, errors.New("MyMemory: daily allowance used up")
	}
	m.mu.Unlock()

	q := url.Values{}
	q.Set("q", text)
	q.Set("langpair", mmLang(source)+"|"+mmLang(target))
	if e := strings.TrimSpace(email); e != "" {
		q.Set("de", e)
	}
	resp, err := m.http.Get("https://api.mymemory.translated.net/get?" + q.Encode())
	if err != nil {
		return Translation{}, fmt.Errorf("MyMemory unreachable: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		ResponseData struct {
			TranslatedText   string `json:"translatedText"`
			DetectedLanguage string `json:"detectedLanguage"`
		} `json:"responseData"`
		ResponseStatus  any    `json:"responseStatus"`
		ResponseDetails string `json:"responseDetails"`
		QuotaFinished   bool   `json:"quotaFinished"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Translation{}, fmt.Errorf("MyMemory: bad answer (HTTP %d)", resp.StatusCode)
	}
	status := fmt.Sprint(out.ResponseStatus)
	txt := html.UnescapeString(out.ResponseData.TranslatedText)
	if out.QuotaFinished || status == "429" || strings.HasPrefix(txt, "MYMEMORY WARNING") {
		m.mu.Lock()
		m.pausedUntil = time.Now().Add(time.Hour)
		m.mu.Unlock()
		return Translation{}, errors.New("MyMemory: daily allowance used up")
	}
	if status != "200" || txt == "" {
		return Translation{}, fmt.Errorf("MyMemory: %s %s", status, out.ResponseDetails)
	}
	det := strings.ToUpper(source)
	if det == "" {
		det = strings.ToUpper(out.ResponseData.DetectedLanguage)
	}
	tr := Translation{Text: txt, Detected: baseLang(det)}
	m.mu.Lock()
	m.cache[ck] = tr
	m.order = append(m.order, ck)
	if len(m.order) > 2000 {
		delete(m.cache, m.order[0])
		m.order = m.order[1:]
	}
	m.mu.Unlock()
	return tr, nil
}
