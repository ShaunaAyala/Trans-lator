package main

// Spanish-speaker additions: reading and writing English and Portuguese
// chat in Spanish.

import (
	"regexp"
	"strings"
)

// releaseRepo is the GitHub repository ("user/name") whose releases the app
// checks for updates. Empty: no update checks.
const releaseRepo = ""

func init() {
	// Shortcuts phrased the way the offline model translates best:
	// "on my way" -> "En mi camino", "I'm on my way" -> "Estoy en camino".
	// (This file sorts before slang.go, so its init runs before the
	// shortcut regexp is built.)
	shortcuts["omw"] = "I'm on my way"
}

// ---------------------------------------------------------------- incoming

// ptMarkers: words and letters that mark Brazilian/European Portuguese and
// never appear in Spanish chat. The language detector sometimes calls short
// Brazilian lines Spanish ("vc vem? bora q falta 1 tank"), which would hide
// them from a Spanish reader.
var ptMarkers = set(`você voce vc vcs vocês voces não nao obg obgd obrigado obrigada vlw valeu bora tô tá cadê kd blz beleza tmj flw eu meu minha também tbm agr hj mto muito pra tudo td fazer então entao ninguém ngm mesmo msm gente gnt galera mano oi eae`)

func portugueseHint(text string) bool {
	if strings.ContainsAny(text, "ãõçêôàÃÕÇÊÔ") {
		return true
	}
	for _, w := range wordRe.FindAllString(strings.ToLower(text), -1) {
		if ptMarkers[w] || (len(w) >= 3 && strings.Trim(w, "k") == "") || w == "rsrs" {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- your replies

// spanishSlang: Spanish chat shorthand in your replies, spelled out so the
// offline model understands it ("invítame porfa" used to come out as noise).
var spanishSlang = map[string]string{
	"porfa": "por favor", "porfis": "por favor", "plis": "por favor", "xfa": "por favor", "xfavor": "por favor", "pls": "por favor", "plz": "por favor",
	"tmb": "también", "tb": "también", "tbn": "también", "tambien": "también",
	"q": "que", "k": "que", "ke": "que", "d": "de", "x": "por", "bn": "bien", "msj": "mensaje",
	"grax": "gracias", "grs": "gracias", "grcs": "gracias", "ntp": "no te preocupes", "toy": "estoy", "tas": "estás",
	"dnd": "dónde", "pa": "para", "salu2": "saludos", "nd": "nada", "vdd": "verdad", "bno": "bueno", "sip": "sí", "nop": "no",
	"aki": "aquí", "kiero": "quiero", "kieres": "quieres", "aora": "ahora", "ahorita": "ahora", "nos vemos": "nos vemos",
	"tqm": "te quiero mucho", "mñn": "mañana", "mñna": "mañana", "finde": "fin de semana",
}

// spanishGamerWords: Spanish gamer verbs and nouns -> the word players of the
// target language use. They're marked so no engine translates them again
// ("tanquear" used to become "descarar"/"abastecer").
var spanishGamerWords = map[string]map[string]string{
	"tanquear": {"pt": "tankar", "en": "tank"}, "tanqueo": {"pt": "tanko", "en": "tank"}, "tanqueando": {"pt": "tankando", "en": "tanking"},
	"tanqueas": {"pt": "tanka", "en": "tank"}, "tanquea": {"pt": "tanka", "en": "tanks"},
	"healear": {"pt": "healar", "en": "heal"}, "hilear": {"pt": "healar", "en": "heal"}, "healeo": {"pt": "healo", "en": "heal"},
	"hileo": {"pt": "healo", "en": "heal"}, "healeando": {"pt": "healando", "en": "healing"}, "hileando": {"pt": "healando", "en": "healing"},
	"farmear": {"pt": "farmar", "en": "farm"}, "farmeo": {"pt": "farmo", "en": "farm"}, "farmeando": {"pt": "farmando", "en": "farming"},
	"lootear": {"pt": "lootear", "en": "loot"}, "pullear": {"pt": "puxar", "en": "pull"}, "pulear": {"pt": "puxar", "en": "pull"},
	"tanque": {"pt": "tank", "en": "tank"}, "sanador": {"pt": "healer", "en": "healer"}, "curandero": {"pt": "healer", "en": "healer"},
	"healer": {"pt": "healer", "en": "healer"}, "mazmorra": {"pt": "dungeon", "en": "dungeon"},
}

var spanishWordRe = regexp.MustCompile(`[\p{L}\p{N}']+`)

// prepareSpanishReply spells out Spanish chat shorthand and swaps gamer words
// for the target language's, before the usual place-name and keep-word fixes.
func prepareSpanishReply(text, target string) string {
	tgt := strings.ToLower(baseLang(target))
	question := strings.Contains(text, "?")
	return spanishWordRe.ReplaceAllStringFunc(text, func(w string) string {
		lw := strings.ToLower(w)
		if g, ok := spanishGamerWords[lw]; ok {
			if v := g[tgt]; v != "" {
				return keep(v)
			}
		}
		if lw == "xq" || lw == "pq" || lw == "porq" {
			if question {
				return "por qué"
			}
			return "porque"
		}
		if full, ok := spanishSlang[lw]; ok {
			return full
		}
		return w
	})
}

// ---------------------------------------------------------------- word boundaries

// jargonBoundRe finds jargon with Unicode-aware boundaries. Go's \b only knows
// ASCII letters, so `\binv\b` matched inside "invítame" and `\bah\b` inside
// "ahí", and the offline model then mangled those words.
var jargonBoundRe = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])(` + jargonTerms + `)`)

func isWordByte(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	r := []rune(s[i:min(len(s), i+4)])
	return len(r) > 0 && isWordRune(r[0])
}

// replaceJargon wraps every jargon term with f, only where the term is a
// whole word.
func replaceJargon(s string, f func(string) string) string {
	if wowWordsOff.Load() { // the user turned the WoW word list off
		return s
	}
	var out strings.Builder
	last := 0
	for _, m := range jargonBoundRe.FindAllStringSubmatchIndex(s, -1) {
		start, end := m[4], m[5]
		if isWordByte(s, end) {
			continue
		}
		if start > 0 && s[start-1] == '>' && strings.HasPrefix(s[end:], "</") {
			continue // already inside a no-translate tag
		}
		out.WriteString(s[last:start])
		out.WriteString(f(s[start:end]))
		last = end
	}
	out.WriteString(s[last:])
	return out.String()
}
