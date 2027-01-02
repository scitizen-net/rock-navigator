package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// goodQuality is what the filter for quality lets through.
const goodQuality = 700

type filter struct {
	Ore  string `json:"ore"`  // "" is any
	Good bool   `json:"good"` // only of good quality
	Find string `json:"-"`    // the search in the window; it stands before the two others
}

func (f filter) wanted(r *rock) map[string]int {
	out := r.resources()
	if f.Find != "" {
		look := lookFor(f.Find)
		for name, q := range out {
			if !look.takes(name, q, r.Mass) {
				delete(out, name)
			}
		}
		return out
	}
	for name, q := range out {
		if f.Ore != "" && name != f.Ore || f.Good && q < goodQuality {
			delete(out, name)
		}
	}
	return out
}

func (f filter) passes(r *rock) bool { return f == filter{} || len(f.wanted(r)) > 0 }

func (f filter) String() string {
	if f.Find != "" {
		return strings.ToUpper(f.Find)
	}
	if f.Good {
		return strings.TrimSpace(fmt.Sprintf("%s Q%d+", f.Ore, goodQuality))
	}
	return f.Ore
}

func (e *engine) setFilter(f filter) {
	f.Ore = strings.TrimSpace(strings.ToUpper(f.Ore))
	if f == e.db.Settings.Filter {
		return
	}
	e.db.Settings.Filter = f
	e.leafs = nil
	e.changed()
	if e.routing() {
		e.startRoute()
	} else if e.guiding && !e.toBase && e.stillThere([]int{e.target}) == 0 {
		e.stopRoute()
	}
}

func (e *engine) setFind(query string) {
	f := e.db.Settings.Filter
	if f.Find = strings.TrimSpace(query); lookFor(f.Find).nothing() {
		f.Find = ""
	}
	e.setFilter(f)
}

// checkFilter drops an ore that no deposit has any more.
func (e *engine) checkFilter() {
	if f := e.db.Settings.Filter; f.Ore != "" && !slices.Contains(resourcesOf(e.db.Maps...), f.Ore) {
		f.Ore = ""
		e.setFilter(f)
	}
}

func (e *engine) onlyWanted(m *place, all []cluster) []cluster {
	f := e.db.Settings.Filter
	if f == (filter{}) {
		return all
	}
	has := map[int]bool{}
	for _, r := range m.Rocks {
		has[r.ID] = f.passes(r)
	}
	return slices.DeleteFunc(all, func(c cluster) bool {
		return !slices.ContainsFunc(c.Rocks, func(id int) bool { return has[id] })
	})
}

func (e *engine) wantedTitle(m *place, ids []int) (title string, quality []int) {
	count, best := map[string]int{}, map[string]int{}
	var names []string
	for _, r := range m.Rocks {
		if !contains(ids, r.ID) {
			continue
		}
		most := -1
		for name, q := range e.db.Settings.Filter.wanted(r) {
			if count[name]++; count[name] == 1 {
				names = append(names, name)
			}
			best[name], most = max(best[name], q), max(most, q)
		}
		if most >= 0 {
			quality = append(quality, most)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(best[b], best[a]), cmp.Compare(a, b)) })
	for i, n := range names {
		if best[n] > 0 {
			names[i] += fmt.Sprintf(" Q%d", best[n])
		}
		if count[n] > 1 {
			names[i] += fmt.Sprintf(" ×%d", count[n])
		}
	}
	return strings.Join(names, ", "), quality
}

// resources are those of the chosen map, for the choice.
func (e *engine) resources() []string {
	if m := e.current(); m != nil {
		return resourcesOf(m)
	}
	return []string{}
}

func resourcesOf(maps ...*place) []string {
	seen := map[string]int{}
	for _, m := range maps {
		for _, r := range m.Rocks {
			for name := range r.resources() {
				seen[name]++
			}
		}
	}
	out := make([]string, 0, len(seen))
	for name, n := range seen {
		if _, known := mineralName(name); known || n > 1 { // a single unknown one is likely misread
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
