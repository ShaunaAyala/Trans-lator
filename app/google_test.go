package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGoogleCloud(t *testing.T) {
	var gotQ, gotTarget, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		gotQ, gotTarget, gotKey = r.PostForm.Get("q"), r.PostForm.Get("target"), r.URL.Query().Get("key")
		if gotKey == "bad" {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"message":"API key not valid. Please pass a valid API key."}}`))
			return
		}
		w.Write([]byte(`{"data":{"translations":[{"translatedText":"Necesito 2 más &quot;<span translate=\"no\">dps</span>&quot;","detectedSourceLanguage":"en"}]}}`))
	}))
	defer srv.Close()
	t.Setenv("TRANSLATOR_GOOGLE_URL", srv.URL)
	g := &GoogleCloud{cache: map[string]Translation{}, http: srv.Client()}
	tr, err := g.Translate("k1", `need 2 more "dps"`, "", "ES")
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "k1" || gotTarget != "es" || !strings.Contains(gotQ, `translate="no">dps<`) {
		t.Errorf("request: key=%q target=%q q=%q", gotKey, gotTarget, gotQ)
	}
	if tr.Text != `Necesito 2 más "dps"` || tr.Detected != "EN" {
		t.Errorf("got %+v", tr)
	}
	if _, err := g.Translate("bad", "hi", "", "ES"); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Errorf("bad key error = %v", err)
	}
	if gCode("ZH-HANT") != "zh-TW" || gCode("PT-BR") != "pt" {
		t.Error("gCode")
	}
}
