package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// state is what the page sees.
type state struct {
	Version    string      `json:"version"`
	Now        time.Time   `json:"now"`
	Status     string      `json:"status"`
	Position   *vec3       `json:"position"`
	AgeSeconds float64     `json:"age_seconds"`
	System     string      `json:"system"`
	Zone       string      `json:"zone"`
	Shard      string      `json:"shard"` // the name the game shows, when known
	ShardID    string      `json:"shard_id"`
	View       *basis      `json:"view"`
	Lines      []string    `json:"lines"`
	Maps       []mapHeader `json:"maps"`
	MapID      int         `json:"map_id"`
	Rocks      []*rock     `json:"rocks"`
	Plan       *plan       `json:"plan"`
	Base       *base       `json:"base"`
	Guide      guide       `json:"guide"`
	Guiding    bool        `json:"guiding"`
	Routing    bool        `json:"routing"`
	ToBase     bool        `json:"to_base"`
	Settings   settings    `json:"settings"`
	Resources  []string    `json:"resources"` // of all maps
	Find       string      `json:"find"`      // what is searched for
	Error      string      `json:"error"`
	Language   string      `json:"language"`
	Update     string      `json:"update"` // a newer version, "" when this is the newest
}

type mapHeader struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	System string `json:"system"`
	Rocks  int    `json:"rocks"`
	Done   int    `json:"done"`

	About   string    `json:"about"`
	Shard   string    `json:"shard"`
	ShardID string    `json:"shard_id"`
	Foreign bool      `json:"foreign"` // another shard than the one the player is on
	Created time.Time `json:"created"`
}

func (e *engine) snapshot() ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := state{Version: appVersion, Now: e.now(), Status: e.statusText(), System: e.system, Zone: e.zone, Shard: e.shardLabel(e.shard), ShardID: e.shard,
		View: e.view, Lines: e.lines, MapID: e.mapID, Plan: e.plan(), Base: e.base(), Guide: e.guidance(),
		Guiding: e.guiding, Routing: e.routing(), ToBase: e.toBase, Settings: e.db.Settings, Resources: e.allResources(), Find: e.db.Settings.Filter.Find, Error: e.saveErr, Language: currentLanguage(), Update: newVersion()}
	if e.havePosition() {
		s.Position, s.AgeSeconds = &e.pos, e.now().Sub(e.posAt).Seconds()
	}
	for _, m := range e.db.Maps {
		h := mapHeader{ID: m.ID, Name: m.Name, System: m.System, Rocks: len(m.Rocks), About: e.about(m), Shard: e.shardLabel(m.Shard), ShardID: m.Shard, Foreign: e.foreign(m.Shard), Created: m.Created}
		for _, r := range m.Rocks {
			if r.Done {
				h.Done++
			}
		}
		s.Maps = append(s.Maps, h)
	}
	if m := e.current(); m != nil {
		s.Rocks = m.Rocks
	}
	return json.Marshal(s)
}

// command is one button on the page or a hot key.
type command struct {
	Do     string    `json:"do"`
	ID     int       `json:"id"`
	IDs    []int     `json:"ids"`
	On     bool      `json:"on"`
	Name   string    `json:"name"`
	Text   string    `json:"text"` // coordinates
	Note   *string   `json:"note"`
	Shard  *string   `json:"shard"` // name of the map's shard
	Rock   *rockEdit `json:"rock"`
	Values *settings `json:"values"`
	Data   string    `json:"data"`
}

// rockEdit changes only the values that are given.
type rockEdit struct {
	Name        *string  `json:"name"`
	Mass        *float64 `json:"mass"`
	Resistance  *float64 `json:"resistance"`
	Instability *float64 `json:"instability"`
	SCU         *float64 `json:"scu"`
	Parts       *[]part  `json:"parts"`
	Note        *string  `json:"note"`
}

func (r *rock) apply(x *rockEdit) error {
	if x == nil {
		return nil
	}
	for _, v := range []*float64{x.Mass, x.Resistance, x.Instability, x.SCU} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < -1) {
			return told("неверное число")
		}
	}
	if x.Parts != nil {
		if len(*x.Parts) > 20 {
			return told("слишком много строк состава")
		}
		r.Parts = *x.Parts
	}
	if x.Name != nil {
		r.Name = strings.TrimSpace(*x.Name)
	}
	if x.Mass != nil {
		r.Mass = *x.Mass
	}
	if x.Resistance != nil {
		r.Resistance = *x.Resistance
	}
	if x.Instability != nil {
		r.Instability = *x.Instability
	}
	if x.SCU != nil {
		r.SCU = *x.SCU
	}
	if x.Note != nil {
		r.Note = strings.TrimSpace(*x.Note)
	}
	return nil
}

var (
	errNoMap      = told("такой карты нет")
	errNoRock     = told("такой точки нет")
	errForeign    = told("эта карта с другого шарда: лететь по ней сейчас нельзя")
	errNoBase     = told("базы на этой карте нет")
	errNoPosition = told("позиция корабля неизвестна: введи r_DisplayInfo 2 или вставь координаты из /showlocation")
	errText       = told("не понял координаты: вставь строку из /showlocation целиком")
)

func (e *engine) run(c command) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.runLocked(c)
	if c.Do != "filter" {
		e.checkFilter()
	}
	return err
}

func (e *engine) where(text string) (vec3, error) {
	if strings.TrimSpace(text) != "" {
		p, ok := parseShowLocation(text)
		if !ok {
			return p, errText
		}
		return p, nil
	}
	if !e.havePosition() {
		return vec3{}, errNoPosition
	}
	return e.pos, nil
}

func (e *engine) runLocked(c command) error {
	rocks := func(change func(*rock)) error {
		ids := c.IDs
		if len(ids) == 0 {
			ids = []int{c.ID}
		}
		var found []*rock
		for _, id := range ids {
			m, i := e.db.find(id)
			if m == nil {
				return errNoRock
			}
			found = append(found, m.Rocks[i])
		}
		for _, r := range found {
			change(r)
		}
		e.changed()
		return nil
	}
	mapByID := func() *place {
		for _, m := range e.db.Maps {
			if m.ID == c.ID {
				return m
			}
		}
		return nil
	}
	if m := e.current(); m != nil && e.foreign(m.Shard) {
		switch c.Do {
		case "start", "go", "to_base", "skip", "back":
			return errForeign
		}
	}
	switch c.Do {
	case "map_shard":
		m := mapByID()
		if m == nil {
			return errNoMap
		}
		if e.shard == "" {
			return told("шард неизвестен: зайди в игру")
		}
		m.Shard = e.shard
		e.changed()
	case "start":
		if len(e.plan().Stops) == 0 {
			return told("на этой карте нет точек для маршрута")
		}
		e.startRoute()
	case "stop":
		e.stopRoute()
	case "toggle": // drops what is chosen; with nothing chosen it lays the route
		if e.guiding {
			e.stopRoute()
			return nil
		}
		if m := e.current(); m != nil && e.foreign(m.Shard) {
			return errForeign
		}
		return e.runLocked(command{Do: "start"})
	case "skip":
		e.leaf(1)
	case "back":
		e.leaf(-1)
	case "to_base":
		if e.base() == nil {
			return errNoBase
		}
		e.stopRoute()
		e.guiding, e.toBase, e.target, e.arrived, e.level = true, true, 0, false, levelNone
		e.cache = nil
	case "go": // fly to this rock's stop first
		m, i := e.db.find(c.ID)
		if m == nil || m.ID != e.mapID {
			return errNoRock
		}
		m.Rocks[i].Done = false
		if !e.db.Settings.Filter.passes(m.Rocks[i]) {
			e.setFilter(filter{})
		}
		e.goTo(c.ID)
		e.changed()
	case "base":
		p, err := e.where("")
		if err != nil {
			return err
		}
		e.setBase(p)
		e.sound("saved")
	case "mined":
		return e.takeOff()
	case "base_delete":
		if e.base() == nil {
			return errNoBase
		}
		if e.toBase {
			e.stopRoute()
		}
		e.current().Base = nil
		e.changed()
	case "base_rename":
		return e.renameBase(c.Name)
	case "point":
		p, err := e.where(c.Text)
		if err != nil {
			return err
		}
		m := e.mapHere(p)
		r := &rock{ID: e.db.next(), Pos: p, Err: 300, Mass: -1, Resistance: -1, Instability: -1, SCU: -1, First: e.now(), Last: e.now()}
		if err := r.apply(c.Rock); err != nil {
			return err
		}
		if c.Name != "" {
			r.Name = strings.TrimSpace(c.Name)
			if known, ok := mineralName(r.Name); ok {
				r.Name = known
			}
		}
		if c.Note != nil {
			r.Note = strings.TrimSpace(*c.Note)
		}
		m.Rocks = append(m.Rocks, r)
		if e.mapID != m.ID {
			e.stopRoute()
			e.mapID, e.pinned = m.ID, e.havePosition() && e.mapNear(e.pos) != m
		}
		e.changed()
	case "done":
		return rocks(func(r *rock) { r.Done = c.On })
	case "edit":
		m, i := e.db.find(c.ID)
		if m == nil {
			return errNoRock
		}
		if err := m.Rocks[i].apply(c.Rock); err != nil {
			return err
		}
		e.changed()
	case "delete":
		ids := c.IDs
		if len(ids) == 0 {
			ids = []int{c.ID}
		}
		if slices.ContainsFunc(ids, func(id int) bool { m, _ := e.db.find(id); return m == nil }) {
			return errNoRock
		}
		var rest []int // of the deposit the ship flies to
		for _, s := range e.plan().Stops {
			if contains(s.Rocks, e.target) {
				rest = s.Rocks
			}
		}
		for _, id := range ids {
			if m, i := e.db.find(id); m != nil { // the same one may be named twice
				m.Rocks = append(m.Rocks[:i:i], m.Rocks[i+1:]...)
			}
		}
		if contains(ids, e.target) {
			if i := slices.IndexFunc(rest, func(id int) bool { return !contains(ids, id) }); i >= 0 {
				e.target = rest[i]
			} else {
				e.cache = nil
				e.goOn()
			}
		}
		e.changed()
	case "map_open":
		m := mapByID()
		if m == nil {
			return errNoMap
		}
		if e.mapID != m.ID {
			e.stopRoute()
			e.mapID, e.cache = m.ID, nil
		}
		e.pinned = !e.havePosition() || e.mapNear(e.pos) != m
	case "map_new":
		m := e.addMap(strings.TrimSpace(c.Name))
		if e.havePosition() {
			m.System = e.system
			e.describe(m)
		}
		e.stopRoute()
		e.mapID, e.pinned = m.ID, false
	case "map_rename":
		m := mapByID()
		if m == nil || strings.TrimSpace(c.Name) == "" {
			return errNoMap
		}
		about := e.about(m)
		if c.Shard != nil && m.Shard != "" {
			name := strings.TrimSpace(*c.Shard)
			if name == m.Shard {
				name = ""
			}
			e.nameShard(m.Shard, name)
		}
		if name := strings.TrimSpace(c.Name); name != m.Name {
			m.Name, m.AutoName = name, false
		}
		if c.Note != nil {
			if note := strings.TrimSpace(*c.Note); note != about {
				m.Note = note // empty brings the automatic one back
			}
		}
		e.changed()
	case "map_clear", "map_delete":
		m := mapByID()
		if m == nil {
			return errNoMap
		}
		if err := e.backup(); err != nil {
			return fmt.Errorf(tr("не смог сохранить копию базы, ничего не удалено: %w"), err)
		}
		e.stopRoute()
		m.Rocks, e.undo = nil, nil
		if c.Do == "map_delete" {
			for i, x := range e.db.Maps {
				if x == m {
					e.db.Maps = append(e.db.Maps[:i:i], e.db.Maps[i+1:]...)
					break
				}
			}
			e.pinned = false
			if e.mapID == m.ID {
				e.mapID = 0
				if e.havePosition() {
					e.selectMap()
				} else if n := len(e.db.Maps); n > 0 {
					e.mapID = e.db.Maps[n-1].ID
				}
			}
		}
		e.obs = nil
		e.changed()
	case "import":
		return e.importFile([]byte(c.Data))
	case "overlay":
		e.db.Settings.Overlay = !e.db.Settings.Overlay
		e.changed()
	case "update":
		if newVersion() != "" {
			go openPage(updateFile())
		}
	case "filter":
		e.setFilter(filter{Ore: c.Text, Good: c.On}) // and the search is over
	case "find":
		e.setFind(c.Text)
	case "settings":
		if c.Values == nil {
			return told("нет настроек")
		}
		v := *c.Values
		if !mapSizeOK(v.MapSize) {
			return told("размер карты: от 100 до 1000000 км")
		}
		v.BaseName, v.Filter = e.db.Settings.BaseName, e.db.Settings.Filter // set elsewhere
		if !languageKnown(v.Language) {
			v.Language = e.db.Settings.Language
		}
		setLanguage(v.Language)
		e.db.Settings = v
		e.changed()
	default:
		return told("неизвестная команда")
	}
	return nil
}

// backup keeps a copy of the base before something big is deleted.
func (e *engine) backup() error {
	raw, err := json.MarshalIndent(e.db, "", " ")
	if err != nil {
		return err
	}
	dir := filepath.Join(e.dir, "backup")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeFileSafely(filepath.Join(dir, "rocks-"+e.now().Format("2006-01-02-150405")+".json"), raw)
}
