package main

import "testing"

func TestFixEnglishChat(t *testing.T) {
	for in, want := range map[string]string{
		"lol its rough until you get passed lvl 45": "haha it's rough until you get passed lvl 45",
		"its okay if u don't have any exp":          "it's okay if you don't have any exp",
		"on its way":                                "on its way",
		"ill be back":                               "I'll be back",
		"im still pretty new to wow":                "I'm still pretty new to wow",
		"ive been sending out whispers":             "I've been sending out whispers",
		"will do":                                   "I will do it",
		"which is fine":                             "and that is fine",
		"yea im off today so lets see":              "yeah I'm off today so let's see",
		"how r u":                                   "how are you",
		"FREE LESSER BEASTSLAYER, OPEN TRADE":       "free lesser beastslayer, open trade",
		"WTS [Lionheart Helm] CHEAP NOW":            "wts [Lionheart Helm] cheap now",
		"grats fury":                                "congratulations fury",
		"teh raid":                                  "the raid",
		"rez us and we skip it":                     "resurrect us and we skip it",
	} {
		if got := fixEnglishChat(in); got != want {
			t.Errorf("fixEnglishChat(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLooksSpanish(t *testing.T) {
	for in, want := range map[string]bool{
		"y hay un druida":                true,
		"yo me puise duro xd":            false, // only "yo": not enough to be sure
		"hola, alguien para la mazmorra": true,
		"lol its rough":                  false,
		"vc vem? bora q falta 1 tank":    false,
		"the boss is y to the left":      false,
	} {
		if got := looksSpanish(in); got != want {
			t.Errorf("looksSpanish(%q) = %v, want %v", in, got, want)
		}
	}
}
