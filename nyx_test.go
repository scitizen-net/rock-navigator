package main

import (
	_ "embed"
	"encoding/json"
	"testing"
	"time"
)

//go:embed testdata/nyx-map.json
var nyxMap []byte

const nyxShard = "pub_use1b_13459838_1"

func nyxEngine(t *testing.T, dir string) *engine {
	t.Helper()
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := e.db.importMap(nyxMap, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.Shard, e.mapID = nyxShard, m.ID
	return e
}

// A new player starts with nobody's rocks.
func TestNewBaseIsEmpty(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.db.Maps)+len(e.db.ShardNames) != 0 || e.current() != nil {
		t.Fatalf("%+v", e.db)
	}
	if _, err := e.snapshot(); err != nil {
		t.Fatal(err)
	}
	if v := e.overlay(); len(v.Plan.Stops) != 0 {
		t.Fatalf("%+v", v.Plan)
	}
	c := &testClock{time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)}
	e.now = func() time.Time { return c.t }
	for i := range 6 {
		scanFrom(e, c, bexalite, beltOrigin.add(vec3{200, 0, 0}), beltOrigin.add(vec3{float64(i) * 6, 0, 0}))
	}
	if len(e.db.Maps) != 1 || len(e.current().Rocks) != 1 {
		t.Fatal("the first rock makes the first map")
	}
}

// importMap adds a map from JSON: {"name","system","rocks":[...]}.
func (db *database) importMap(raw []byte, now time.Time) (*place, error) {
	var m place
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	m.ID, m.Created = db.next(), now
	if m.Name == "" {
		m.Name = m.System
	}
	kept := m.Rocks[:0]
	for _, r := range m.Rocks {
		if r == nil || r.Pos == (vec3{}) {
			continue
		}
		r.ID = db.next()
		if r.Err <= 0 {
			r.Err = 500 // noted from the ship while scanning
		}
		r.Image = ""
		if r.First.IsZero() {
			r.First, r.Last = now, now
		}
		kept = append(kept, r)
	}
	m.Rocks = kept
	db.Maps = append(db.Maps, &m)
	return &m, nil
}
