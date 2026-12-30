package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var minerals = []string{
	"AGRICIUM (ORE)", "ALUMINUM (ORE)", "ASLARITE (RAW)", "BERYL (RAW)", "BEXALITE (RAW)", "BORASE (ORE)",
	"COPPER (ORE)", "CORUNDUM (RAW)", "DIAMOND (RAW)", "GOLD (ORE)", "HEPHAESTANITE (R)", "IRON (ORE)",
	"JACLIUM (ORE)", "LARANITE (RAW)", "LINDINIUM (ORE)", "QUANTAINIUM (RAW)", "QUARTZ (RAW)", "RAW ICE",
	"RAW OURATITE", "RAW SILICON", "RICCITE (ORE)", "SALDYNIUM (ORE)", "SAVRILIUM (ORE)", "STILERON (ORE)",
	"TARANITE (RAW)", "TIN (ORE)", "TITANIUM (ORE)", "TORITE (ORE)", "TUNGSTEN (ORE)", "INERT MATERIALS",
}

var gems = []string{
	"APHORITE", "BERADOM", "CARINITE", "DOLIVINE", "FEYNMALINE", "GLACOSITE", "HADANITE", "JANALITE", "SADARYX",
}

// mineralKey is the name without its (ORE)/(RAW) ending.
func mineralKey(s string) string {
	words := strings.Fields(strings.ToUpper(s))
	for i, w := range words {
		if at := strings.IndexByte(w, '('); at > 0 && isEnding(w[at:]) { // no blank before it
			return strings.Join(append(words[:i:i], w[:at]), " ")
		}
		if strings.HasPrefix(w, "(") || i > 0 && isEnding(w) {
			return strings.Join(words[:i], " ") // what comes after it is noise
		}
	}
	return strings.Join(words, " ")
}

func isEnding(word string) bool {
	word = strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) })
	return word == "R" || len(word) >= 3 && len(word) <= 4 && (editDistance(word, "ORE") <= 1 || editDistance(word, "RAW") <= 1)
}

// oreKey is the same for RAW ICE, ICE (RAW) and ICE.
func oreKey(name string) string { return strings.TrimPrefix(mineralKey(name), "RAW ") }

func mineralName(s string) (string, bool) {
	s = strings.Trim(strings.ToUpper(s), " .,:;-_~*'\"“”‘’")
	key := oreKey(s)
	if len(key) < 3 {
		return s, false
	}
	if slices.Contains(gems, key) {
		return key, true
	}
	near := func(key string) (best string, cost, next int) {
		cost, next = len(key), len(key)
		for _, m := range minerals {
			if c := min(editDistance(key, oreKey(m)), editDistance(key, strings.ReplaceAll(mineralKey(m), " ", ""))); c < cost {
				best, cost, next = m, c, cost
			} else {
				next = min(next, c)
			}
		}
		return
	}
	best, cost, next := near(key)
	if n := max(len(key), len(oreKey(best))); best != "" && next > cost && (cost*3 <= n || cost*8 <= n*3 && next > cost+1) {
		return best, true
	}
	// Noise beside the name: one of the words has to be it.
	found := ""
	for _, w := range strings.Fields(key) {
		if best, cost, next := near(w); len(w) >= 4 && best != "" && next > cost && cost*4 <= len(w) {
			if found != "" && found != best {
				return s, false
			}
			found = best
		}
	}
	if found != "" {
		return found, true
	}
	return s, false
}

var (
	newMineral = regexp.MustCompile(`^[A-Z]{4,}( [A-Z]{3,})? \((ORE|RAW)\)$`)
	plainName  = regexp.MustCompile(`^\pL[\pL -]{2,}$`)
)

// readMineral is what the panel says; "" when that is not a name.
func readMineral(s string) string {
	name, known := mineralName(s)
	if known || newMineral.MatchString(name) {
		return name
	}
	return ""
}

func (r *rock) correctNames() {
	fix := func(s string) string {
		if name := readMineral(s); name != "" || !plainName.MatchString(s) {
			return name
		}
		return s // the player wrote it
	}
	for i, p := range r.Parts {
		r.Parts[i].Name = fix(p.Name)
	}
	if len(r.Parts) == 0 {
		return
	}
	if r.Name = fix(r.Name); r.Name == "" && r.Parts[0].Name != "INERT MATERIALS" {
		r.Name = r.Parts[0].Name
	}
}

// named: every name of the composition was read.
func (s scanResult) named() bool {
	return !slices.ContainsFunc(s.Parts, func(p part) bool { return p.Name == "" })
}
