package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	instanceZone = regexp.MustCompile(`_\d{8,}$`) // a ship or a station, not a region
	sectorToken  = regexp.MustCompile(`^\d{1,3}(-\d{1,3})?$`)
	placeSuffix  = regexp.MustCompile(`(?i)^(.{3,}?)(ring|belt|cluster|field|cloud|halo)$`)
	placeWords   = regexp.MustCompile(`^\p{L}[\p{L}\d' ]{2,}$`)

	plainWords   = []string{"segment", "mission", "genrl", "general", "zone", "root", "solarsystem", "gen", "pu", "ooc"}
	knownPlaces  = []string{"Glaciem Ring", "Keeger Belt", "Aaron Halo"}
	knownSystems = []string{"Stanton", "Pyro", "Nyx"}
)

// misread: b is a, perhaps with some letters read wrong.
func misread(a, b string) bool {
	a, b = compact(a), compact(b)
	return a == b || editDistance(a, b) <= min(len(a), len(b))/3 && min(len(a), len(b)) >= 3
}

func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func isPlain(word string) bool {
	return slices.ContainsFunc(plainWords, func(p string) bool { return misread(p, word) })
}

func cleanPlace(s string) string {
	if isPlain(s) {
		return ""
	}
	var words []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '_' }) {
		if w = strings.Trim(w, "[]()-.,:;"); w != "" && !isPlain(w) {
			words = append(words, w)
		}
	}
	name := strings.Join(words, " ")
	for _, k := range knownPlaces {
		if misread(k, name) {
			return k
		}
	}
	if !placeWords.MatchString(name) {
		return ""
	}
	return name
}

func zoneLabel(zone string) (name, sector string) {
	if zone == "" || instanceZone.MatchString(zone) {
		return "", ""
	}
	var words, numbers []string
	for _, w := range strings.Split(zone, "_") {
		if w == "" {
			continue
		}
		if unicode.IsDigit([]rune(w)[0]) {
			if !sectorToken.MatchString(w) || len(numbers) > 0 {
				return "", "" // misread
			}
			numbers = append(numbers, w)
		} else {
			words = append(words, w)
		}
	}
	name = cleanPlace(strings.Join(words, " "))
	if name != "" && !slices.Contains(knownPlaces, name) {
		m := placeSuffix.FindStringSubmatch(strings.ReplaceAll(name, " ", ""))
		if m == nil {
			return "", ""
		}
		name = title(m[1]) + " " + title(m[2])
	}
	if name == "" {
		return "", ""
	}
	return name, strings.Join(numbers, "")
}

func title(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// surroundings is what is known about the ship's place now.
func (e *engine) surroundings() (system, name, sector string) {
	system = e.system
	name, sector = zoneLabel(e.zone)
	return
}

func addOnce(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) || len(list) >= 20 {
		return list
	}
	return append(list, s)
}

func (e *engine) describe(m *place) {
	named, sectored := len(m.Places) > 0, len(m.Sectors) > 0
	if named && sectored && m.System != "" {
		return
	}
	system, name, sector := e.surroundings()
	sure := e.zoneSeen >= 10
	if !named && name != "" && (sure || slices.Contains(knownPlaces, name)) {
		m.Places = []string{name}
	}
	if !sectored && sector != "" && sure {
		m.Sectors = []string{sector}
	}
	if (len(m.Places) > 0) == named && (len(m.Sectors) > 0) == sectored && (m.System != "" || system == "") {
		return
	}
	if m.System == "" {
		m.System = system
	}
	if m.AutoName {
		m.Name = e.db.autoName(m)
	}
	e.changed()
}

func (db *database) autoName(m *place) string {
	parts := []string{}
	if m.System != "" {
		parts = append(parts, m.System)
	}
	if len(m.Places) > 0 {
		parts = append(parts, m.Places[0])
	} else if len(m.Sectors) == 0 {
		parts = append(parts, m.Created.Format("02.01 15:04"))
	}
	taken := func(name string) bool {
		return name == "" || slices.ContainsFunc(db.Maps, func(o *place) bool { return o != m && o.Name == name })
	}
	name := strings.Join(parts, " · ")
	if taken(name) && len(m.Sectors) > 0 {
		name = strings.Join(append(parts, m.Sectors[0]), " · ")
	}
	try := name
	for n := 2; taken(try); n++ {
		try = fmt.Sprintf("%s (%d)", name, n)
	}
	return try
}

func (e *engine) about(m *place) string {
	if m.Note != "" {
		return m.Note
	}
	var out []string
	if !m.AutoName { // otherwise the name says it
		where := addOnce(nil, m.System)
		if len(m.Places) > 0 {
			where = addOnce(where, m.Places[0])
		}
		if s := strings.Join(where, " · "); s != "" && s != m.Name {
			out = append(out, s)
		}
	}
	if len(m.Sectors) > 0 {
		out = append(out, tr("Участок ")+m.Sectors[0])
	}
	if m.Shard != "" {
		out = append(out, tr("Шард ")+e.shardLabel(m.Shard))
	}
	return strings.Join(out, ". ")
}
