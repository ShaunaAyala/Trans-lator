package main

// Clean up informal English chat before the offline engine
// sees it. The models were trained on proper text, so "its rough", "ill be
// back" or "FREE LESSER BEASTSLAYER" come out wrong ("su duro", "Insén que
// vuelvas", "OPER OPER"). Only run on lines that look English.
//
// Also: looksSpanish catches plain Spanish without accents ("y hay un
// druida"), which the detector took for English and the engine mangled.

import (
	"regexp"
	"strings"
	"unicode"
)

// Contractions written without the apostrophe, and chat words, spelled out.
var informalWords = map[string]string{
	"im": "I'm", "ive": "I've", "youre": "you're", "theyre": "they're", "youve": "you've",
	"dont": "don't", "doesnt": "doesn't", "didnt": "didn't", "cant": "can't", "wont": "won't",
	"isnt": "isn't", "arent": "aren't", "wasnt": "wasn't", "werent": "weren't", "havent": "haven't",
	"hasnt": "hasn't", "couldnt": "couldn't", "shouldnt": "shouldn't", "wouldnt": "wouldn't",
	"aint": "isn't", "thats": "that's", "whats": "what's", "wheres": "where's", "hows": "how's",
	"whos": "who's", "theres": "there's", "heres": "here's", "lets": "let's", "itll": "it'll",
	"u": "you", "ur": "your", "yall": "you all", "y'all": "you all",
	"yea": "yeah", "ye": "yeah", "yeh": "yeah", "yup": "yes", "nah": "no",
	"wanna": "want to", "gonna": "going to", "gotta": "have to", "gimme": "give me", "lemme": "let me",
	"dunno": "I don't know", "kinda": "kind of", "sorta": "sort of", "prolly": "probably", "probs": "probably",
	"tho": "though", "cuz": "because", "cus": "because", "coz": "because", "bc": "because",
	"rn": "right now", "lol": "haha", "lmao": "haha", "lmfao": "haha", "rofl": "haha", "xd": "haha",
	"grats": "congratulations", "gratz": "congratulations", "congrats": "congratulations",
	"howdy": "hello", "sesh": "session", "wep": "weapon", "weap": "weapon", "summ": "summon",
	"rez": "resurrect", "res": "resurrect", "fp": "flight path", "chants": "enchants",
	"lvling": "leveling", "lfw": "looking for work",
	// common typos
	"teh": "the", "nto": "not", "aroudn": "around", "pelase": "please", "pleease": "please",
	"pelsae": "please", "plase": "please", "alittle": "a little", "alot": "a lot",
	"goodmorning": "good morning", "wokeup": "woke up", "unfornately": "unfortunately",
	"unfortunatly": "unfortunately", "frsot": "frost", "becuase": "because", "becasue": "because",
	"thier": "their", "wierd": "weird", "definately": "definitely", "realy": "really",
}

// Whole short messages the models get wrong, said the way they translate well.
var informalPhrases = map[string]string{
	"will do": "I will do it", "which is fine": "and that is fine", "fun": "how fun",
	"lame": "that's bad", "same": "same here", "yw": "you're welcome", "np": "no problem",
	"ok lets not": "ok, let's not do it", "lets do it": "we are going to do it", "live and learn": "you live and you learn",
}

var (
	informalRe = func() *regexp.Regexp {
		keys := make([]string, 0, len(informalWords))
		for k := range informalWords {
			keys = append(keys, regexp.QuoteMeta(k))
		}
		return regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}'])(` + strings.Join(keys, "|") + `)($|[^\p{L}\p{N}'])`)
	}()
	// "its" is "it's" unless it follows a word that takes a possessive ("on its way").
	itsRe     = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}'])(?:(\p{L}+)\s+)?its($|[^\p{L}\p{N}'])`)
	possessor = map[string]bool{"of": true, "on": true, "in": true, "at": true, "from": true, "to": true,
		"with": true, "for": true, "by": true, "into": true, "onto": true, "about": true, "lost": true, "has": true}
	// "ill" is "I'll" before a verb-ish word
	illRe = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}'])ill(\s+(?:be|go|do|get|try|come|take|help|tank|heal|wait|need|make|see|check|invite|inv|buy|sell|pay|give|send|join|remove|run|carry|port|summon|craft|log|brb|have|just|probably|prob|still|never|always|let|leave|stay|kill|pull|keep))`)
	// "u r" -> "you are"
	urRe = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}'])(you|we|they|u)\s+r(\s|$)`)
	// "r u" -> "are you"
	ruRe = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}'])r(\s+(?:you|u|we|they)(?:$|[^\p{L}\p{N}']))`)
)

// fixEnglishChat rewrites informal English so the offline engine follows it.
func fixEnglishChat(s string) string {
	t := strings.TrimSpace(s)
	if p, ok := informalPhrases[strings.ToLower(strings.TrimRight(t, ".!?"))]; ok {
		return p
	}
	s = shoutToLower(s)
	s = urRe.ReplaceAllString(s, "${1}${2} are${3}")
	s = ruRe.ReplaceAllString(s, "${1}are${2}")
	s = illRe.ReplaceAllString(s, "${1}I'll${2}")
	s = itsRe.ReplaceAllStringFunc(s, func(m string) string {
		sm := itsRe.FindStringSubmatch(m)
		if possessor[strings.ToLower(sm[2])] {
			return m
		}
		word := ""
		if sm[2] != "" {
			word = sm[2] + " "
		}
		its := "it's"
		if strings.HasPrefix(strings.TrimPrefix(m, sm[1]+word), "I") {
			its = "It's"
		}
		return sm[1] + word + its + sm[3]
	})
	for i := 0; i < 2; i++ { // neighbours share a boundary character
		s = informalRe.ReplaceAllStringFunc(s, func(m string) string {
			sm := informalRe.FindStringSubmatch(m)
			full := informalWords[strings.ToLower(sm[2])]
			if sm[2] != "" && unicode.IsUpper([]rune(sm[2])[0]) && full != "" {
				r := []rune(full)
				r[0] = unicode.ToUpper(r[0])
				full = string(r)
			}
			return sm[1] + full + sm[3]
		})
	}
	return s
}

// shoutToLower turns ALL-CAPS messages into lower case: the models translate
// shouting badly. Item links and {markers} are left alone.
func shoutToLower(s string) string {
	upper, letters, depth := 0, 0, 0
	for _, r := range s { // count outside item links and {markers}
		switch r {
		case '[', '{':
			depth++
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	if letters < 8 || upper*10 < letters*8 {
		return s
	}
	var b strings.Builder
	depth = 0
	for _, r := range s {
		switch r {
		case '[', '{':
			depth++
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 {
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Words that mark plain Spanish (and aren't Portuguese or English).
var spanishOnly = map[string]bool{
	"y": true, "hay": true, "yo": true, "el": true, "los": true, "las": true, "una": true, "muy": true,
	"pero": true, "estoy": true, "tengo": true, "quiero": true, "puedo": true, "voy": true, "vamos": true,
	"hola": true, "gracias": true, "tambien": true, "eso": true, "esto": true,
	"ese": true, "esa": true, "bueno": true, "donde": true, "cuando": true,
	"tienes": true, "puedes": true, "necesito": true, "ayuda": true, "alguien": true, "dale": true,
	"jaja": true, "jajaja": true, "porfa": true, "xfa": true, "pues": true, "ahora": true, "mazmorra": true,
	"oye": true, "vale": true, "ya": true, "mi": true, "del": true, "al": true,
}

var englishMarkers = map[string]bool{
	"the": true, "is": true, "are": true, "you": true, "and": true, "i": true, "to": true, "it": true,
	"for": true, "of": true, "this": true, "that": true, "with": true, "my": true, "what": true, "have": true,
}

// looksSpanish: plain-ASCII Spanish like "y hay un druida" or "yo me puse duro xd".
func looksSpanish(text string) bool {
	es, en := 0, 0
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if spanishOnly[w] {
			es++
		}
		if englishMarkers[w] {
			en++
		}
	}
	return es >= 2 && en == 0
}
