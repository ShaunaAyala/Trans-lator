package main

// Raid target icons written in chat as {rt1}..{rt8}, {star},
// {skull}… (English, Spanish and Portuguese names). The window draws its own
// shapes for them (Blizzard's images are not used); the translators never see
// them as words.

import (
	"regexp"
	"strings"
)

var raidIconNames = map[string]int{
	"rt1": 1, "star": 1, "estrella": 1, "estrela": 1,
	"rt2": 2, "circle": 2, "coin": 2, "círculo": 2, "circulo": 2,
	"rt3": 3, "diamond": 3, "diamante": 3,
	"rt4": 4, "triangle": 4, "triángulo": 4, "triangulo": 4, "triângulo": 4,
	"rt5": 5, "moon": 5, "luna": 5, "lua": 5,
	"rt6": 6, "square": 6, "cuadrado": 6, "quadrado": 6,
	"rt7": 7, "cross": 7, "x": 7, "cruz": 7, "xis": 7,
	"rt8": 8, "skull": 8, "calavera": 8, "caveira": 8,
}

var raidIconRe = func() *regexp.Regexp {
	names := make([]string, 0, len(raidIconNames))
	for k := range raidIconNames {
		names = append(names, regexp.QuoteMeta(k))
	}
	return regexp.MustCompile(`(?i)\{(` + strings.Join(names, "|") + `)\}`)
}()

// raidIcon returns the icon number for "{skull}" etc., or 0.
func raidIcon(tok string) int {
	if len(tok) < 3 || tok[0] != '{' || tok[len(tok)-1] != '}' {
		return 0
	}
	return raidIconNames[strings.ToLower(tok[1:len(tok)-1])]
}

// lockRaidIcons keeps the icons away from the translators.
func lockRaidIcons(s string) string {
	return raidIconRe.ReplaceAllStringFunc(s, lock)
}
