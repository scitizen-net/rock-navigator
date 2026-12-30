package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var errNotABase = told("файл не похож на базу Rock Navigator")

func (e *engine) exportMaps(ids []string) ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out struct {
		Maps       []*place          `json:"maps"`
		ShardNames map[string]string `json:"shard_names,omitempty"`
	}
	out.ShardNames = map[string]string{}
	for _, m := range e.db.Maps {
		if slices.Contains(ids, strconv.Itoa(m.ID)) {
			out.Maps = append(out.Maps, m)
			if name := e.db.ShardNames[m.Shard]; name != "" {
				out.ShardNames[m.Shard] = name
			}
		}
	}
	if len(out.Maps) == 0 {
		return nil, errNoMap
	}
	return json.MarshalIndent(out, "", " ")
}

func (e *engine) importFile(raw []byte) error {
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	from, one := &database{}, &place{}
	var whole struct {
		Maps []*place `json:"maps"`
	}
	if json.Unmarshal(raw, &whole) != nil {
		return errNotABase
	}
	if whole.Maps != nil {
		if json.Unmarshal(raw, from) != nil {
			return errNotABase
		}
	} else {
		if json.Unmarshal(raw, one) != nil {
			return errNotABase
		}
		from.Maps = []*place{one}
	}
	total := 0
	from.Maps = slices.DeleteFunc(from.Maps, func(m *place) bool {
		if m == nil {
			return true
		}
		m.Rocks = slices.DeleteFunc(m.Rocks, func(r *rock) bool { return r == nil || r.Pos == vec3{} })
		total += len(m.Rocks)
		return len(m.Rocks) == 0
	})
	if total == 0 {
		return errNotABase
	}
	for _, m := range from.Maps {
		for _, r := range m.Rocks {
			if r.Err <= 0 {
				r.Err = noDistance
			}
			if r.First.IsZero() {
				r.First, r.Last = e.now(), e.now()
			}
			r.Image = "" // the pictures are not in the file
		}
	}
	from.correct()

	before, err := json.MarshalIndent(e.db, "", " ")
	if err == nil {
		err = writeFileSafely(filepath.Join(e.dir, "rocks-before-import.json"), before)
	}
	if err != nil {
		return err
	}
	own := slices.Clone(e.db.Maps)
	for _, m := range from.Maps {
		for _, r := range m.Rocks {
			r.ID = e.db.next()
		}
		to := e.db.mapFor(m, own)
		if to == nil {
			m.ID = e.db.next()
			if m.Created.IsZero() {
				m.Created = e.now()
			}
			if m.Name == "" {
				m.Name = m.System
			}
			e.db.Maps = append(e.db.Maps, m)
			to = m
		} else {
			to.takeIn(m)
		}
		e.mapID = to.ID
	}
	e.db.Bases = append(e.db.Bases, from.Bases...)
	if e.db.Settings.BaseName == "" {
		e.db.Settings.BaseName = from.Settings.BaseName
	}
	for id, name := range from.ShardNames {
		if e.db.ShardNames[id] == "" {
			if e.db.ShardNames == nil {
				e.db.ShardNames = map[string]string{}
			}
			e.db.ShardNames[id] = name
		}
	}
	e.obs = nil
	e.stopRoute()
	e.pinned = true
	if e.havePosition() && e.mapNear(e.pos) != nil {
		e.pinned = false
		e.selectMap()
	}
	e.changed()
	return nil
}

func (db *database) mapFor(m *place, own []*place) (to *place) {
	most := 0
	for _, o := range own {
		if o.Shard != m.Shard && o.Shard != "" && m.Shard != "" || !o.meets(m, db.Settings.MapSize) {
			continue
		}
		fit := 1
		if o.Shard == m.Shard {
			fit += 2
		}
		if o.Name == m.Name {
			fit++
		}
		if fit > most {
			to, most = o, fit
		}
	}
	return to
}

// meets tells whether two maps lie over each other or fit into one.
func (m *place) meets(o *place, size vec3) bool {
	a, ok := m.box()
	b, also := o.box()
	if !ok || !also {
		return false
	}
	apart := false
	for k := range size {
		apart = apart || a.Min[k] > b.Max[k] || b.Min[k] > a.Max[k]
	}
	return !apart || a.takes(b.Min, size) && a.with(b.Min).takes(b.Max, size)
}

// takeIn adds the rocks of another record of this map.
func (m *place) takeIn(o *place) {
	if m.AutoName && !o.AutoName && o.Name != "" {
		m.Name, m.AutoName = o.Name, false
	}
	if m.Note == "" {
		m.Note = o.Note
	}
	if m.Shard == "" {
		m.Shard = o.Shard
	}
	if m.System == "" {
		m.System = o.System
	}
	if len(m.Places) == 0 {
		m.Places = o.Places
	}
	if len(m.Sectors) == 0 {
		m.Sectors = o.Sectors
	}
	if m.Base == nil {
		m.Base = o.Base
	}
	known := len(m.Rocks)
next:
	for _, r := range o.Rocks {
		for _, k := range m.Rocks[:known] {
			if k.copyOf(r) {
				k.join(r)
				continue next
			}
		}
		m.Rocks = append(m.Rocks, r)
	}
	m.joinTwins()
}

func (r *rock) copyOf(o *rock) bool {
	at := func(r *rock) vec3 {
		if r.Ship != nil {
			return *r.Ship
		}
		return r.Pos
	}
	same, known := alike(r.scan(), o.scan())
	return at(r).distance(at(o)) < 1 && r.Tag == o.Tag && sameMineral(r.Name, o.Name) && same == known
}
