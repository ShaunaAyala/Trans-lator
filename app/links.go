package main

// Item, quest and spell links. The addon sends each link as
// "|cn<kind>:[Name]" (kind IQ0..IQ8 = item of that quality, Q = quest,
// S = spell, A = achievement). The marker comes off before translation (the
// engines already leave [bracketed] text alone) and is kept on the message,
// so the window can paint the name in its colour.

import (
	"regexp"
	"strings"
)

type chatLink struct {
	Name string // "[Cruel Barb]"
	Kind string // "IQ3", "Q", "S", "A"
}

var (
	linkMarkRe  = regexp.MustCompile(`\|cn(IQ[0-9]|Q|S|A):(\[[^\[\]]{1,120}\])`)
	strayMarkRe = regexp.MustCompile(`\|cn[A-Za-z0-9_]*:`) // colour codes left without a link
)

// extractLinks removes the link markers from text and lists the links.
func extractLinks(text string) (string, []chatLink) {
	var links []chatLink
	text = linkMarkRe.ReplaceAllStringFunc(text, func(m string) string {
		sm := linkMarkRe.FindStringSubmatch(m)
		links = append(links, chatLink{Name: sm[2], Kind: sm[1]})
		return sm[2]
	})
	return strayMarkRe.ReplaceAllString(text, ""), links
}

// splitLinks cuts text into plain pieces and link pieces, in order.
func splitLinks(text string, links []chatLink) []struct {
	s    string
	link *chatLink
} {
	type piece = struct {
		s    string
		link *chatLink
	}
	out := []piece{{s: text}}
	for i := range links {
		l := &links[i]
		var next []piece
		for _, p := range out {
			if p.link != nil || !strings.Contains(p.s, l.Name) {
				next = append(next, p)
				continue
			}
			rest := p.s
			for {
				j := strings.Index(rest, l.Name)
				if j < 0 {
					break
				}
				if j > 0 {
					next = append(next, piece{s: rest[:j]})
				}
				next = append(next, piece{s: l.Name, link: l})
				rest = rest[j+len(l.Name):]
			}
			if rest != "" {
				next = append(next, piece{s: rest})
			}
		}
		out = next
	}
	return out
}

// questieRe: Questie's automatic progress lines ("{rt1} Questie: 3/3 …"),
// which the player asked to ignore.
var questieRe = regexp.MustCompile(`(?i)^\s*(?:\{[^}]*\}\s*)*Questie\s*:`)

func isQuestie(text string) bool { return questieRe.MatchString(text) }
