package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTranslationsAreWhole(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	used, form := map[string]bool{}, regexp.MustCompile(`%[.0-9]*[a-z%]`)
	for _, name := range append(files, "page.html") {
		if strings.HasSuffix(name, "_test.go") || name == "language.go" {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{`\b(?:tr|told)\("([^"]*)"\)`, `\bT\('([^']*)'\)`, `<button id="\w+">([^<]+)<`, `aria-label="([^"]+)"`} {
			for _, m := range regexp.MustCompile(p).FindAllStringSubmatch(string(raw), -1) {
				used[m[1]] = true
			}
		}
	}
	used[unnamed] = true
	for s := range used {
		if _, ok := translations[s]; !ok {
			t.Errorf("not translated: %q", s)
		}
	}
	for s, both := range translations {
		if !used[s] {
			t.Errorf("not used: %q", s)
		}
		for _, v := range both {
			if v == "" || !slices.Equal(form.FindAllString(s, -1), form.FindAllString(v, -1)) {
				t.Errorf("%q: %q", s, v)
			}
			if strings.HasPrefix(s, " ") != strings.HasPrefix(v, " ") || strings.HasSuffix(s, " ") != strings.HasSuffix(v, " ") {
				t.Errorf("spaces: %q: %q", s, v)
			}
		}
		if regexp.MustCompile(`[А-Яа-яЁё]`).MatchString(both[0]) || regexp.MustCompile(`[ЁёЫыЭэЪъ]`).MatchString(both[1]) {
			t.Errorf("wrong letters: %q", both)
		}
	}
}

func TestLanguageChoice(t *testing.T) {
	defer language.Store("ru")
	for locale, want := range map[string]string{"ru-RU": "ru", "uk_UA.UTF-8": "uk", "en-US": "en", "de-DE": "en", "C": "en", "": "en", "rup": "en"} {
		if got := languageOf(locale); got != want {
			t.Errorf("%q: %s", locale, got)
		}
	}
	dir := t.TempDir()
	e, err := newEngine(dir)
	if err != nil || e.db.Settings.Language != "auto" {
		t.Fatal("a new base follows the system", err)
	}
	path := filepath.Join(dir, "rocks.json")
	os.WriteFile(path, []byte(`{"settings":{"cluster_meters":1500,"margin_percent":15,"map_radius_km":1000,"arrive_meters":500}}`), 0600)
	if e, err = newEngine(dir); err != nil || e.db.Settings.Language != "auto" || currentLanguage() != "ru" || formatDistance(1500) != "1,5 км" {
		t.Fatal(currentLanguage(), err)
	}
	s := e.db.Settings
	s.Language = "en"
	if err := e.run(command{Do: "settings", Values: &s}); err != nil || formatDistance(1500) != "1.5 km" || errNoMap.Error() != "there is no such map" {
		t.Fatal(formatDistance(1500), errNoMap, err)
	}
	e.save()
	if _, err = newEngine(dir); err != nil || currentLanguage() != "en" {
		t.Fatal("the choice is kept", err)
	}
	s.Language = "xx"
	if e.run(command{Do: "settings", Values: &s}); currentLanguage() != "en" {
		t.Fatal(currentLanguage())
	}
}

// The other tests expect Russian, whatever the system speaks.
func TestMain(m *testing.M) {
	os.Setenv("LC_ALL", "ru_RU.UTF-8")
	os.Exit(m.Run())
}

// A map is the same file whatever the language of the program is.
func TestFileHasNoLanguage(t *testing.T) {
	defer setLanguage("ru")
	var files []string
	for _, l := range []string{"ru", "en", "uk"} {
		e, c, _ := testEngine(t)
		e.db.Settings.Language = l
		setLanguage(l)
		c.step(e, beltOrigin, "NyxStar")
		for i := range 6 {
			scanFrom(e, c, bexalite, beltOrigin.add(vec3{200, 0, 0}), beltOrigin.add(vec3{float64(i) * 6, 0, 0}))
		}
		e.run(command{Do: "map_new"})
		e.run(command{Do: "map_open", ID: e.db.Maps[0].ID})
		e.setBase(beltOrigin)
		e.run(command{Do: "base_rename", Name: e.base().title()}) // saved as it was shown
		m := e.current()
		about := e.about(m)
		e.run(command{Do: "map_rename", ID: m.ID, Name: m.Name, Note: &about})
		e.db.Settings.Language = ""
		raw, _ := json.Marshal(e.db)
		files = append(files, regexp.MustCompile(`"(seen|created|first|last)":"[^"]*"`).ReplaceAllString(string(raw), ""))
	}
	if files[0] != files[1] || files[0] != files[2] {
		t.Fatal("the file depends on the language")
	}
	if w := regexp.MustCompile(`\p{Cyrillic}+`).FindString(files[1]); w != "" {
		t.Fatal(w)
	}
}
