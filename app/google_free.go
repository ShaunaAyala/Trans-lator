package main

// Google Translator: Free — the public Google Translate endpoint (no key needed).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type GoogleFree struct {
	mu    sync.Mutex
	cache map[string]Translation
	order []string
	http  *http.Client
}

var googleFree = &GoogleFree{cache: map[string]Translation{}, http: &http.Client{Timeout: 10 * time.Second}}

func (g *GoogleFree) Translate(text, source, target string) (Translation, error) {
	ck := source + "|" + target + "|" + text
	g.mu.Lock()
	if tr, ok := g.cache[ck]; ok {
		g.mu.Unlock()
		return tr, nil
	}
	g.mu.Unlock()

	params := url.Values{
		"params.client":        {"gtx"},
		"dataTypes":            {"TRANSLATION"},
		"key":                  {"AIzaSyDLEeFI5OtFBwYBIoK_jj5m32rZK5CkCXA"},
		"query.targetLanguage": {gCode(target)},
		"query.text":           {text},
	}
	if s := gCode(source); s != "" {
		params.Set("query.sourceLanguage", s)
	} else {
		params.Set("query.sourceLanguage", "auto")
	}

	u := "https://translate-pa.googleapis.com/v1/translate?" + params.Encode()
	resp, err := g.http.Get(u)
	if err != nil {
		return Translation{}, fmt.Errorf("Google Free unreachable: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		if resp.StatusCode == 429 {
			return Translation{}, errors.New("Google Free: too many requests, wait a moment")
		}
		return Translation{}, fmt.Errorf("Google Free error %d", resp.StatusCode)
	}

	var out struct {
		Translation    string `json:"translation"`
		SourceLanguage string `json:"sourceLanguage"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Translation == "" {
		return Translation{}, errors.New("Google Free sent an unreadable reply")
	}

	det := out.SourceLanguage
	tr := Translation{Text: out.Translation, Detected: gUICode(det)}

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
