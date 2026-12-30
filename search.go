package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// found is one resource of one deposit that the player looks for.
type found struct {
	Map     int     `json:"map"`
	Place   string  `json:"place"`
	Foreign bool    `json:"foreign"` // on another shard
	Name    string  `json:"name"`
	Quality int     `json:"quality"`        // the best of it
	Count   int     `json:"count"`          // rocks that have it
	Rock    int     `json:"rock"`           // the one with the best
	Mass    float64 `json:"mass,omitempty"` // its mass, when that is asked for: then the heaviest is the best
	Away    float64 `json:"away"`           // metres, -1 when that means nothing
}

const mostFound = 200

type wish struct {
	words []string
	least int
	mass  float64
}

const mostQuality = 1000

func lookFor(query string) (out wish) {
	words := strings.Fields(strings.ToUpper(query))
	for i, w := range words {
		number, kg := strings.CutSuffix(strings.Replace(w, "КГ", "KG", 1), "KG")
		if number == "" && kg && i > 0 {
			continue // "800 kg": said with the number before it
		}
		kg = kg || i+1 < len(words) && (words[i+1] == "KG" || words[i+1] == "КГ")
		if n, err := strconv.Atoi(strings.TrimSuffix(number, "+")); err == nil && n >= 0 && (kg || n > mostQuality) {
			if out.mass == 0 || float64(n) < out.mass {
				out.mass = float64(n)
			}
		} else if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(w, "Q"), "+")); err == nil && n >= 0 {
			out.least = max(out.least, n)
		} else {
			out.words = append(out.words, w)
		}
	}
	return out
}

func (w wish) nothing() bool { return len(w.words) == 0 && w.least == 0 && w.mass == 0 }

func (w wish) takes(name string, quality int, mass float64) bool {
	return (w.mass == 0 || mass > 0 && mass <= w.mass) && quality >= w.least && !slices.ContainsFunc(w.words, func(x string) bool { return !strings.Contains(name, x) })
}

// search looks through the deposits of all maps. The best come first.
func (e *engine) search(query string) []found {
	look := lookFor(query)
	out := []found{}
	if look.nothing() {
		return out
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, m := range e.db.Maps {
		rocks, byID := []*rock{}, map[int]*rock{}
		for _, r := range m.Rocks {
			if !r.Done {
				rocks, byID[r.ID] = append(rocks, r), r
			}
		}
		foreign := e.foreign(m.Shard)
		for _, c := range e.deposits(rocks) {
			at := map[string]int{} // by resource, its place in out
			for _, id := range c.Rocks {
				for name, q := range byID[id].resources() {
					if !look.takes(name, q, byID[id].Mass) {
						continue
					}
					i, ok := at[name]
					if !ok {
						i = len(out)
						at[name] = i
						f := found{Map: m.ID, Place: m.Name, Foreign: foreign, Name: name, Quality: -1, Away: -1}
						if e.havePosition() && !foreign {
							f.Away = c.Pos.distance(e.pos)
						}
						out = append(out, f)
					}
					out[i].Count++
					if mass := byID[id].Mass; look.mass > 0 && mass > out[i].Mass {
						out[i].Quality, out[i].Rock, out[i].Mass = q, id, mass
					} else if look.mass == 0 && q > out[i].Quality {
						out[i].Quality, out[i].Rock = q, id
					}
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b found) int {
		return cmp.Or(cmp.Compare(b.Mass, a.Mass), cmp.Compare(b.Quality, a.Quality), cmp.Compare(a.Away, b.Away), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), mostFound)]
}

func (r *rock) resources() map[string]int {
	out := map[string]int{}
	for _, p := range r.Parts {
		if name := mineralKey(p.Name); name != "" && !strings.HasPrefix(name, "INERT") {
			out[name] = max(out[name], p.Quality)
		}
	}
	if name := mineralKey(r.Name); len(out) == 0 && name != "" {
		out[name] = 0
	}
	return out
}
