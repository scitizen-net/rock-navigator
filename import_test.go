package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImportOfAnotherBase(t *testing.T) {
	from := nyxEngine(t, t.TempDir())
	m := from.current()
	at := m.Rocks[0].Pos
	add := func(m *place, name string, mass float64, p vec3) *rock {
		r := &rock{ID: from.db.next(), Name: name, Mass: mass, Resistance: 40, Instability: 100, SCU: -1, Err: 500, First: time.Now(), Last: time.Now()}
		r.put(p, 500)
		m.Rocks = append(m.Rocks, r)
		return r
	}
	add(m, "GOLD (ORE)", 20000, at)
	add(m, "GOLD (ORE)", 31777, at).Resistance = 7 // from the same spot
	add(m, "", -1, at.add(vec3{5000}))
	other := &place{ID: from.db.next(), Name: "Мой пояс", Shard: "another_shard"}
	from.db.Maps = append(from.db.Maps, other)
	add(other, "GOLD (ORE)", 20000, at)
	from.db.Bases = []*base{{Name: "Старая", Pos: at, Shard: nyxShard, Seen: time.Now().Add(-time.Hour)}, {Name: "Drake Ironclad", Pos: at, Shard: nyxShard, Seen: time.Now()}} // as before 0.25.0
	raw, _ := json.Marshal(from.db)

	dir := t.TempDir()
	e := nyxEngine(t, dir)
	// What this base has of its own, and one rock known to both.
	mine := e.current()
	n := len(mine.Rocks)
	mine.Rocks = append(mine.Rocks,
		&rock{ID: e.db.next(), Name: "GOLD (ORE)", Mass: 20000, Resistance: 40, Instability: 100, Pos: at.add(vec3{90}), Err: 3, Note: "моя"},
		&rock{ID: e.db.next(), Name: "BORASE (ORE)", Mass: 1000, Resistance: 1, Instability: 2, Pos: at, Err: 3})
	for range 2 { // the second time adds nothing
		if err := e.run(command{Do: "import", Data: "\ufeff" + string(raw)}); err != nil {
			t.Fatal(err)
		}
		if len(e.db.Maps) != 2 || len(mine.Rocks) != n+4 || len(e.db.Maps[1].Rocks) != 1 || len(e.db.Bases) != 0 || mine.Base == nil || mine.Base.Name != "Drake Ironclad" || e.db.Maps[1].Base != nil {
			t.Fatalf("%d maps, %d rocks of %d", len(e.db.Maps), len(mine.Rocks), n)
		}
	}
	if r := mine.Rocks[n]; r.Note != "моя" || r.Err != 3 {
		t.Fatalf("%+v", *r)
	}
	ids := map[int]bool{}
	for _, m := range e.db.Maps {
		for _, r := range m.Rocks {
			if ids[r.ID] || r.ID > e.db.Seq {
				t.Fatal("number", r.ID)
			}
			ids[r.ID] = true
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "rocks-before-import.json")); err != nil {
		t.Fatal(err)
	}

	one, _ := json.Marshal(other) // a map saved from the panel
	if err := e.run(command{Do: "import", Data: string(one)}); err != nil || len(e.db.Maps) != 2 {
		t.Fatal(err, len(e.db.Maps))
	}
	for _, bad := range []string{"", "{}", "[]", `{"maps":[null]}`, `{"maps":[{"rocks":[null]}]}`, `{"maps":5}`, "text"} {
		if e.run(command{Do: "import", Data: bad}) == nil {
			t.Error(bad)
		}
	}
}

func TestSeveralMapsInOneFile(t *testing.T) {
	from := nyxEngine(t, t.TempDir())
	far := func(id int, shard string, km float64) *place {
		return &place{ID: id, Name: shard, Shard: shard, Rocks: []*rock{{ID: id + 1, Name: "GOLD (ORE)", Mass: 100 + km, Pos: vec3{km * 1000, 0, 0}, Err: 5}}}
	}
	from.db.Maps = append(from.db.Maps, far(500, "one", 1), far(510, "two", 5000), far(520, "three", 9000))
	from.db.ShardNames = map[string]string{"two": "name of two", "three": "name of three"}
	raw, err := from.exportMaps([]string{"500", "510"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := from.exportMaps([]string{"77"}); err == nil {
		t.Fatal("no such map")
	}
	e := nyxEngine(t, t.TempDir())
	mine := far(600, "mine", 5000) // the same place on another shard
	e.db.Seq = 700
	e.db.Maps = append(e.db.Maps, mine)
	before, _ := json.Marshal(e.db.Maps)
	for range 2 {
		if err := e.run(command{Do: "import", Data: string(raw)}); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(e.db.Maps[:2])
		if string(before) != string(after) || len(e.db.Maps) != 4 || e.db.Maps[2].Shard != "one" || e.db.Maps[3].Shard != "two" || len(e.db.Maps[3].Rocks) != 1 {
			t.Fatalf("%d maps", len(e.db.Maps))
		}
	}
	if e.db.ShardNames["two"] == "" || e.db.ShardNames["three"] != "" {
		t.Fatal(e.db.ShardNames)
	}
}
