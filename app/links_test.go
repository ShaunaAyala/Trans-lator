package main

import "testing"

func TestExtractLinks(t *testing.T) {
	txt, links := extractLinks("i just got |cnIQ3:[Verigan's Fist] and |cnQ:[The Defias Brotherhood] |cnPURE_RED:x")
	if txt != "i just got [Verigan's Fist] and [The Defias Brotherhood] x" {
		t.Fatalf("text = %q", txt)
	}
	if len(links) != 2 || links[0].Kind != "IQ3" || links[1].Name != "[The Defias Brotherhood]" {
		t.Fatalf("links = %+v", links)
	}
	ps := splitLinks("Acabo de conseguir [Verigan's Fist] y [The Defias Brotherhood]!", links)
	if len(ps) != 5 || ps[1].link == nil || ps[1].s != "[Verigan's Fist]" || ps[3].link.Kind != "Q" || ps[4].s != "!" {
		t.Fatalf("pieces = %+v", ps)
	}
}

func TestRaidIcons(t *testing.T) {
	if raidIcon("{rt8}") != 8 || raidIcon("{Skull}") != 8 || raidIcon("{estrella}") != 1 || raidIcon("{foo}") != 0 {
		t.Fatal("raidIcon")
	}
	if got := lockRaidIcons("{moon}[HAPPY {rt1} x"); got != lock("{moon}")+"[HAPPY "+lock("{rt1}")+" x" {
		t.Fatalf("lock = %q", got)
	}
}

func TestIsQuestie(t *testing.T) {
	for in, want := range map[string]bool{
		"{rt1} Questie: ¡8/8 Hoja serrada para [Sierras robadas]!": true,
		"Questie: 1/1 Amnennar the Coldbringer slain":              true,
		"{rt1} Polestar: [Bring the Light] is ready to turn in":    false,
		"do you use questie: it's great":                           false,
	} {
		if got := isQuestie(in); got != want {
			t.Errorf("isQuestie(%q) = %v", in, got)
		}
	}
}
