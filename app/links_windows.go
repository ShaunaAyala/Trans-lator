package main

// Colours WoW uses for links.
var linkColors = map[string]uintptr{
	"IQ0": rgb(157, 157, 157), "IQ1": rgb(255, 255, 255), "IQ2": rgb(30, 255, 0),
	"IQ3": rgb(0, 112, 221), "IQ4": rgb(163, 53, 238), "IQ5": rgb(255, 128, 0),
	"IQ6": rgb(230, 204, 128), "IQ7": rgb(0, 204, 255), "IQ8": rgb(0, 204, 255),
	"Q": rgb(255, 255, 0), "S": rgb(113, 213, 255), "A": rgb(255, 255, 0),
}

// linkSegs turns a message body into segments, links in their colour.
func linkSegs(body string, col uintptr, links []chatLink) []wseg {
	var segs []wseg
	for _, p := range splitLinks(body, links) {
		if p.link == nil {
			segs = append(segs, raidSegs(p.s, col)...) // {skull} and friends
			continue
		}
		c := col
		if lc, ok := linkColors[p.link.Kind]; ok {
			c = lc
		}
		segs = append(segs, wseg{s: p.s, col: c})
	}
	return segs
}
