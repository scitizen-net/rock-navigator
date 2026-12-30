package main

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// rock is one asteroid the player scanned or entered by hand.
type rock struct {
	ID          int       `json:"id"`
	Tag         string    `json:"tag,omitempty"`
	Name        string    `json:"name"`
	Mass        float64   `json:"mass"`
	Resistance  float64   `json:"resistance"`
	Instability float64   `json:"instability"`
	SCU         float64   `json:"scu"`
	Parts       []part    `json:"parts"`
	Pos         vec3      `json:"pos"`
	Err         float64   `json:"err"`            // the place may be off by this many metres
	Ship        *vec3     `json:"ship,omitempty"` // the place isn't known, this is where the ship was
	Samples     []sample  `json:"samples,omitempty"`
	Zone        string    `json:"zone,omitempty"`
	Shard       string    `json:"shard,omitempty"`
	Note        string    `json:"note,omitempty"`
	Image       string    `json:"image,omitempty"`
	Apart       int       `json:"apart,omitempty"`   // joined only with rocks of the same number (see keepApart)
	Pending     bool      `json:"pending,omitempty"` // new, and the player was not told yet that it is saved
	First       time.Time `json:"first"`
	Last        time.Time `json:"last"`
}

// place is one map: a part of the belt with its own rocks.
type place struct {
	ID      int       `json:"id"`
	Name    string    `json:"name"`
	System  string    `json:"system"`
	Rocks   []*rock   `json:"rocks"`
	Created time.Time `json:"created"`

	// Rocks exist on one shard of the game only; "" is not known yet.
	Shard string `json:"shard,omitempty"`

	AutoName bool     `json:"auto_name,omitempty"` // the player has not renamed it
	Note     string   `json:"note,omitempty"`      // the player's own description
	Places   []string `json:"places,omitempty"`
	Sectors  []string `json:"sectors,omitempty"`

	Base *base `json:"base,omitempty"` // one on every map
}

type base struct {
	Name   string    `json:"name"`
	System string    `json:"system"`
	Pos    vec3      `json:"pos"`
	Err    float64   `json:"err"`
	Seen   time.Time `json:"seen"`
	Shard  string    `json:"shard,omitempty"`
}

const (
	clusterMeters = 1500.0 // rocks closer than this are one deposit
	arriveMeters  = 500.0  // a deposit closer than this is reached
)

// defaultMapSize: east, north and up, km.
var defaultMapSize = vec3{1000, 1000, 1000}

func mapSizeOK(size vec3) bool {
	for _, v := range size {
		if !(v >= 100 && v <= 1000000) {
			return false
		}
	}
	return true
}

type settings struct {
	MapSize      vec3   `json:"map_size"`  // km; what doesn't fit into it is on another map
	BaseName     string `json:"base_name"` // the base set last
	Sound        bool   `json:"sound"`
	Overlay      bool   `json:"overlay"`
	HideCorridor bool   `json:"hide_corridor"`
	Filter       filter `json:"filter"`
	Language     string `json:"language"` // "auto", "ru", "en", "uk"
}

type database struct {
	Seq      int      `json:"seq"`
	Maps     []*place `json:"maps"`
	Bases    []*base  `json:"bases,omitempty"` // of all maps, see placeBases
	Settings settings `json:"settings"`

	// ShardNames: what the game shows when joining, by the id in ShardId.
	ShardNames map[string]string `json:"shard_names,omitempty"`
}

func newDatabase() *database {
	return &database{Settings: settings{MapSize: defaultMapSize, Sound: true, Overlay: true, Language: "auto"}}
}

func (db *database) next() int {
	db.Seq++
	return db.Seq
}

func (db *database) find(id int) (*place, int) {
	for _, m := range db.Maps {
		for i, r := range m.Rocks {
			if r.ID == id {
				return m, i
			}
		}
	}
	return nil, -1
}

func loadDatabase(path string) (*database, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return newDatabase(), nil
	}
	if err != nil {
		return nil, err
	}
	db := &database{}
	if err = json.Unmarshal(raw, db); err != nil {
		// Never overwrite a damaged file with an empty base.
		return nil, err
	}
	db.correct()
	if !languageKnown(db.Settings.Language) {
		db.Settings.Language = "auto"
	}
	if !mapSizeOK(db.Settings.MapSize) {
		db.Settings.MapSize = defaultMapSize
	}
	return db, nil
}

func (db *database) placeBases() {
	var left []*base
	for _, b := range db.Bases {
		if b == nil || b.Seen.IsZero() {
			continue
		}
		var to *place
		limit := 3e6
		for _, m := range db.Maps {
			if m.Shard != b.Shard && m.Shard != "" && b.Shard != "" || m.System != b.System && m.System != "" && b.System != "" {
				continue
			}
			for _, r := range m.Rocks {
				if d := r.Pos.distance(b.Pos); d < limit {
					to, limit = m, d
				}
			}
		}
		if to == nil {
			left = append(left, b)
		} else if to.Base == nil || b.Seen.After(to.Base.Seen) {
			to.Base = b
		}
	}
	db.Bases = left
}

// correct repairs what was saved from misread text.
func (db *database) correct() {
	db.placeBases()
	for _, m := range db.Maps {
		// One name and one sector, the first that was read well.
		var places, sectors []string
		for _, p := range m.Places {
			places = addOnce(places, cleanPlace(p))
		}
		for _, s := range m.Sectors {
			if sectorToken.MatchString(s) {
				sectors = append(sectors, s)
			}
		}
		m.Places, m.Sectors = places[:min(1, len(places))], sectors[:min(1, len(sectors))]
		if m.AutoName {
			m.Name = db.autoName(m)
		}
		for _, r := range m.Rocks {
			r.correctNames()
			for i := range r.Samples {
				if x := &r.Samples[i]; x.Loose {
					x.Dir, x.Loose = nil, false
				}
			}
		}
		m.joinTwins()
		for _, r := range m.Rocks {
			r.Pending = false
			if r.Ship == nil && r.Tag == "" && r.Err == noDistance && len(r.Samples) == 0 {
				r.put(r.Pos, r.Err)
			}
			if good := agreeing(r.Samples); len(good) < len(r.Samples) { // placed by a misread distance
				r.Samples = good
				if p, err := locate(good); err < 500 {
					r.put(p, err)
				} else {
					r.Err = 500
				}
			}
			if r.SCU >= 0 && !plausibleSCU(r.Mass, r.SCU, r.scan().ofIce()) {
				r.SCU = -1 // read again at the next scan
			}
		}
	}
}

func writeFileSafely(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync() // else a power cut may leave an empty file under the new name
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (m *place) joinTwins() {
	var rocks []*rock
next:
	for _, r := range m.Rocks {
		for _, k := range rocks {
			if !k.inReach(r.Pos) || k.Shard != r.Shard && k.Shard != "" && r.Shard != "" {
				continue
			}
			if same, _ := alike(k.scan(), r.scan()); same < enoughAlike || !sameRock(k, r.scan(), r.Pos, r.Err, r.Samples) {
				continue
			}
			k.join(r)
			continue next
		}
		rocks = append(rocks, r)
	}
	m.Rocks = rocks
}

// join adds what another record of the same rock knows better.
func (k *rock) join(r *rock) {
	scu := math.Max(k.SCU, r.SCU)
	k.Mass = betterMass(r.Mass, k.Mass, scu, r.scan().ofIce())
	if cutOff(k.Mass, r.Mass) && plausibleSCU(r.Mass, scu, r.scan().ofIce()) {
		k.Mass = r.Mass
	}
	k.SCU = scu
	k.Parts = betterParts(r.Parts, k.Parts)
	for _, x := range r.Samples {
		if !slices.ContainsFunc(k.Samples, func(o sample) bool { return o.From == x.From && o.Distance == x.Distance }) {
			k.Samples = append(k.Samples, x)
		}
	}
	if r.Err < k.Err {
		k.Pos, k.Err, k.Ship = r.Pos, r.Err, r.Ship
	}
	if k.Note == "" {
		k.Note = r.Note
	}
	if k.Image == "" {
		k.Image = r.Image
	}
	if r.Last.After(k.Last) {
		k.Last = r.Last
	}
	k.Pending = k.Pending && r.Pending
}

// noDistance is the error of a rock whose distance wasn't read.
const noDistance = 500

// noSide: from this error on the direction to the rock isn't known.
const noSide = 100

func (r *rock) put(p vec3, err float64) {
	if sum := p[0] + p[1] + p[2] + err; math.IsNaN(sum) || math.IsInf(sum, 0) {
		return // it could never be saved
	}
	r.Pos, r.Err, r.Ship = p, err, nil
	if err < noSide {
		return
	}
	far := 200.0
	if err < noDistance {
		far = err // how far it is was read, but not on which side: never at the ship itself
	}
	random := rand.New(rand.NewSource(int64(r.ID)))
	for {
		d := vec3{random.Float64()*2 - 1, random.Float64()*2 - 1, random.Float64()*2 - 1}
		if l := d.length(); l <= 1 && l > 0.1 {
			if err < noDistance {
				d = d.scale(1 / l)
			}
			r.Ship, r.Pos = &p, p.add(d.scale(far))
			return
		}
	}
}
