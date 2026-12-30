package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type engine struct {
	mu  sync.Mutex
	dir string
	db  *database
	now func() time.Time

	system, zone, shard  string
	known                *knownMark // beside what the scanner names
	shardRead            string     // the last reading, how many like it and since when
	shardReads           int
	shardFrom            time.Time
	shardAsked           time.Time // when its row was first seen in this game
	zoneRead             string
	zoneSeen, systemSeen int
	systemRead           string
	pos                  vec3
	posAt                time.Time
	posSource            string
	fixes                []fix
	velocity             vec3
	moving               bool
	view                 *basis
	viewAt               time.Time
	viewFOV              float64 // printed beside it
	viewDoubt            *basis  // read once and far from the last one
	wide                 float64 // the map now
	narrow               float64 // width of the map beside the scanner panel
	viewMap              *basis  // the same for the map, without steps
	viewMid              *basis  // halfway to it
	gaze                 gaze
	glide                glide
	turned               attitude // how the ship is turned, from its flight
	angles               []angleAt
	heading              float64 // what is ahead on the map, radians from the Y axis
	headingAt            time.Time
	zoomAt               time.Time
	radius               float64 // of the map around the ship
	beside               bool    // a deposit is right here
	doubt                []vec3  // unverified positions far from the last one

	mapID    int
	pinned   bool // the player opened this map on the page
	guiding  bool
	toBase   bool
	target   int // a rock of the stop we fly to
	arrived  bool
	first    int     // a rock of the deposit the route began with
	route    [][]int // the deposits of the route, by their rocks
	leg      int     // the one it leads to now
	leafs    [][]int // the list as it was when the player began to go through it
	leafAt   time.Time
	obs      *observation
	lastScan int       // rock saved last, for the overlay
	scanAt   time.Time // its last reading
	toldAt   time.Time // when the player was told about it
	aimed    int       // the rock on the scanner
	aimedAt  time.Time // when its panel was read
	shown    shown
	lostAt   time.Time // last told that a scan has no place
	scanTold int       // what was said about it: told...
	undo     *removed  // the deposit taken off the map last
	note     note      // what the overlay says about it
	noteAt   time.Time

	game, reader string // what is going on, for the page
	lines        []string
	dirty        bool
	traced       []byte     // for flight.log
	mouse        [2]float64 // its way since the last line there
	saveErr      string
	level        int
	levelAt      time.Time
	sound        func(string)
	cache        *plan
	cacheKey     string
	planFrom     vec3 // the ship's place the route begins at
}

type fix struct {
	t time.Time
	p vec3
}

func newEngine(dir string) (*engine, error) {
	db, err := loadDatabase(filepath.Join(dir, "rocks.json"))
	if err != nil {
		return nil, fmt.Errorf(tr("база камней повреждена (%s): %w"), filepath.Join(dir, "rocks.json"), err)
	}
	setLanguage(db.Settings.Language)
	e := &engine{dir: dir, db: db, now: time.Now, sound: func(string) {}}
	if len(db.Maps) > 0 {
		e.mapID = db.Maps[len(db.Maps)-1].ID
		e.checkFilter()
	}
	return e, nil
}

func (e *engine) save() {
	e.mu.Lock()
	if !e.dirty {
		e.mu.Unlock()
		return
	}
	raw, err := json.MarshalIndent(e.db, "", " ")
	e.dirty = false
	e.mu.Unlock()
	if err == nil {
		err = writeFileSafely(filepath.Join(e.dir, "rocks.json"), raw)
	}
	e.mu.Lock()
	e.saveErr = ""
	if err != nil {
		e.saveErr, e.dirty = err.Error(), true
	}
	e.mu.Unlock()
}

func (e *engine) changed() { e.dirty, e.cache = true, nil }

// ---- position ----

var systemPattern = regexp.MustCompile(`^([A-Z][a-z]+?)(?:Star|SolarSystem|\d.*)$`)

func systemName(placeName string) string {
	if m := systemPattern.FindStringSubmatch(placeName); m != nil {
		return m[1]
	}
	return ""
}

func (e *engine) readSystem(s string) {
	if s == "" {
		return
	}
	for _, k := range knownSystems {
		if misread(k, s) {
			s = k
		}
	}
	if e.systemSeen++; s != e.systemRead {
		e.systemRead, e.systemSeen = s, 1
	}
	if slices.Contains(knownSystems, s) || e.systemSeen >= 5 {
		e.system = s
	}
}

func (e *engine) takeReading(r debugReading, at time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(r.Lines) >= len(e.lines) || r.Place != "" || !r.OK {
		e.lines = r.Lines
	}
	e.readSystem(systemName(r.Place))
	if r.shardRow > 0 && e.shardAsked.IsZero() {
		e.shardAsked = at
	}
	e.readShardAs(r.shard, at)
	if r.View != nil {
		e.takeView(camBasis(*r.View), at)
		if r.FOV > 0 {
			e.viewFOV = r.FOV
		}
	} else if at.Sub(e.viewAt) > 3*time.Second {
		e.view = nil
	}
	if !r.OK {
		return false
	}
	if !r.Verified && !e.believable(r.Pos, at) {
		return false
	}
	if e.zoneSeen++; r.Zone != e.zoneRead {
		e.zoneRead, e.zoneSeen = r.Zone, 1
	}
	if e.zoneSeen >= 3 { // a name misread once must not get into the map
		e.zone = r.Zone
	}
	e.moveTo(r.Pos, at, "r_DisplayInfo")
	if m := e.current(); m != nil && m == e.mapNear(e.pos) {
		e.describe(m)
	}
	return true
}

func (e *engine) takeView(b basis, at time.Time) {
	const leap = 40.0 // degrees between two readings
	if e.view != nil && at.Sub(e.viewAt) < time.Second && b.turnedFrom(*e.view) > leap {
		if d := e.viewDoubt; d == nil || b.turnedFrom(*d) > leap {
			e.viewDoubt = &b
			return
		}
	}
	e.view, e.viewAt, e.viewDoubt = &b, at, nil
}

// speed is how fast the ship flies; 0 when it is not known.
func (e *engine) speed() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.havePosition() {
		return 0
	}
	return e.velocity.length()
}

const usualFOV = 54.5 // the game's own, until another is printed beside the view

func (e *engine) sees() float64 {
	if e.view != nil && e.viewFOV > 0 {
		return e.viewFOV
	}
	return usualFOV
}

func (e *engine) believable(p vec3, at time.Time) bool {
	if !e.posAt.IsZero() && p.distance(e.pos) < 2000*at.Sub(e.posAt).Seconds()+500 {
		e.doubt = nil
		return true
	}
	if n := len(e.doubt); n > 0 && e.doubt[n-1].distance(p) < 3000 {
		e.doubt = append(e.doubt, p)
	} else {
		e.doubt = []vec3{p}
	}
	if len(e.doubt) >= 3 {
		e.doubt = nil
		return true
	}
	return false
}

func (e *engine) takeShowLocation(p vec3) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.now().Sub(e.posAt) > 3*time.Second || e.posSource != "r_DisplayInfo" {
		e.moveTo(p, e.now(), "/showlocation")
	}
}

func (e *engine) moveTo(p vec3, at time.Time, source string) {
	if n := len(e.fixes); n > 0 {
		dt := at.Sub(e.fixes[n-1].t).Seconds()
		if dt <= 0 {
			return
		}
		// /showlocation comes once in a while: two of them are a course too.
		longest := 4.0
		if source == "/showlocation" {
			longest = 600
		}
		if dt > longest || p.distance(e.fixes[n-1].p) > 5000*dt+200 {
			e.fixes = nil // a jump
		}
	}
	e.fixes = append(e.fixes, fix{at, p})
	window := 3 * time.Second
	if source == "/showlocation" {
		window = 10 * time.Minute
		if len(e.fixes) > 2 {
			e.fixes = e.fixes[len(e.fixes)-2:]
		}
	}
	for len(e.fixes) > 2 && at.Sub(e.fixes[0].t) > window {
		e.fixes = e.fixes[1:]
	}
	e.pos, e.posAt, e.posSource = p, at, source
	e.velocity, e.moving = velocityOf(e.fixes)
	if v, ok := velocityOf(since(e.fixes, at.Add(-courseFrom))); ok && v.length() > noseSpeed {
		e.velocity = v // fast enough to be known at once
	}
	if source == "r_DisplayInfo" {
		had := e.turned.up != (vec3{})
		e.turned.moved(p, at)
		if has := e.turned.up != (vec3{}); has != had {
			logLine(fmt.Sprintf("ship's side known: %v", has))
		}
	}
	e.selectMap()
	e.follow()
	if source == "r_DisplayInfo" {
		e.trace(at)
	}
}

func since(f []fix, t time.Time) []fix {
	for len(f) > 0 && f[0].t.Before(t) {
		f = f[1:]
	}
	return f
}

// velocityOf fits a straight line through the last positions.
func velocityOf(f []fix) (vec3, bool) {
	if len(f) < 2 || f[len(f)-1].t.Sub(f[0].t) < 400*time.Millisecond {
		return vec3{}, false
	}
	n := float64(len(f))
	origin := f[0].p
	var mt float64
	var mp vec3
	for _, x := range f {
		mt += x.t.Sub(f[0].t).Seconds() / n
		mp = mp.add(x.p.sub(origin).scale(1 / n))
	}
	var tt float64
	var tp vec3
	for _, x := range f {
		dt := x.t.Sub(f[0].t).Seconds() - mt
		tt += dt * dt
		tp = tp.add(x.p.sub(origin).sub(mp).scale(dt))
	}
	v := tp.scale(1 / tt)
	return v, v.length() > 4
}

func (e *engine) havePosition() bool {
	if e.posAt.IsZero() {
		return false
	}
	age := e.now().Sub(e.posAt)
	if e.posSource == "/showlocation" {
		return age < 15*time.Minute
	}
	return age < 5*time.Second
}

// ---- maps ----

func (e *engine) current() *place {
	for _, m := range e.db.Maps {
		if m.ID == e.mapID {
			return m
		}
	}
	return nil
}

// box is what the map takes up, without any margin.
func (m *place) box() (c cube, ok bool) {
	if m.Base != nil {
		c, ok = cube{m.Base.Pos, m.Base.Pos}, true
	}
	for _, r := range m.Rocks {
		if !ok {
			c, ok = cube{r.Pos, r.Pos}, true
		}
		c = c.with(r.Pos)
	}
	return c, ok
}

func (c cube) with(p vec3) cube {
	for k := range p {
		c.Min[k], c.Max[k] = math.Min(c.Min[k], p[k]), math.Max(c.Max[k], p[k])
	}
	return c
}

func (c cube) takes(p, size vec3) bool {
	wide := c.with(p)
	for k := range size {
		if wide.Max[k]-wide.Min[k] > math.Max(size[k]*1000, c.Max[k]-c.Min[k]) {
			return false
		}
	}
	return true
}

// mapNear is the map this place belongs to.
func (e *engine) mapNear(p vec3) *place {
	var best *place
	limit := math.Inf(1)
	for _, m := range e.db.Maps {
		if box, ok := m.box(); !ok || e.foreign(m.Shard) || !box.takes(p, e.db.Settings.MapSize) {
			continue
		}
		for _, r := range m.Rocks {
			if d := r.Pos.distance(p); d < limit {
				best, limit = m, d
			}
		}
		if m.Base != nil && m.Base.Pos.distance(p) < limit {
			best, limit = m, m.Base.Pos.distance(p)
		}
	}
	return best
}

// selectMap opens the map of the place where the ship is.
func (e *engine) selectMap() {
	m := e.mapNear(e.pos)
	id := 0
	if m != nil {
		id = m.ID
	} else if c := e.current(); c != nil && len(c.Rocks) == 0 && !e.foreign(c.Shard) {
		id = c.ID // an empty map waits for its first rock
	}
	if e.pinned {
		if id != e.mapID {
			return
		}
		e.pinned = false
	}
	if id != e.mapID {
		logLine(fmt.Sprintf("map %d instead of %d", id, e.mapID))
		e.stopRoute()
		e.mapID = id
	}
}

func (e *engine) mapHere(p vec3) *place {
	if m := e.mapNear(p); m != nil {
		if m.Shard == "" {
			m.Shard = e.shard // the player works here, so it is this shard's map
		}
		return m
	}
	if c := e.current(); c != nil && len(c.Rocks) == 0 && !e.foreign(c.Shard) {
		return c
	}
	m := e.addMap("")
	if e.havePosition() && (cube{p, p}).takes(e.pos, e.db.Settings.MapSize) {
		m.System = e.system
		e.describe(m)
	}
	return m
}

func (e *engine) addMap(name string) *place {
	m := &place{ID: e.db.next(), Name: name, Created: e.now(), Shard: e.shard, AutoName: name == ""}
	if m.AutoName {
		m.Name = e.db.autoName(m)
	}
	e.db.Maps = append(e.db.Maps, m)
	e.changed()
	return m
}

// ---- scanning ----

type observation struct {
	started, last time.Time
	reads         int
	extracted     int          // of them said "EXTRACTION MODE"
	quiet         string       // why it doesn't belong in the base: nothing is said
	aside         []scanResult // the last readings, when they show another rock
	missed        int          // readings that match nothing in the base
	guessed       bool         // rock was found by one reading only
	votes         map[string]map[string]int
	values        map[string]scanResult
	steady        string // the whole composition read last, and how many times on end
	steadyFor     int
	samples       []sample
	heard         []sample // the last distances, right and wrong
	from          vec3
	picture       *image.RGBA
	pictureFull   bool
	fresh         bool // a rock that was not on the map
	told          int
	rock          int
}

func newObservation(at time.Time) *observation {
	return &observation{started: at, votes: map[string]map[string]int{}, values: map[string]scanResult{}}
}

func (o *observation) measured(x sample) {
	sure := len(o.samples) > 0 && o.samples[0].Sure
	for i := range o.heard {
		if y := &o.heard[i]; x.confirms(*y) {
			x.Sure = true
			if !y.Sure {
				y.Sure = true
				if !sure {
					o.samples, sure = nil, true
				}
				o.keep(*y)
			}
		}
	}
	if o.heard = append(o.heard, x); len(o.heard) > 12 {
		o.heard = o.heard[1:]
	}
	if x.Sure || !sure {
		o.keep(x)
	}
}

func (o *observation) keep(x sample) {
	if n := len(o.samples); n == 0 || o.samples[n-1].From.distance(x.From) > 5 {
		o.samples = append(o.samples, x)
	}
}

func (o *observation) vote(field, key string, s scanResult, weight int) {
	if o.votes[field] == nil {
		o.votes[field] = map[string]int{}
	}
	o.votes[field][key] += weight
	o.values[field+"\x00"+key] = s
}

func (o *observation) best(field string) (scanResult, int) {
	key, n := "", 0
	for k, v := range o.votes[field] {
		if v > n || v == n && k < key {
			key, n = k, v
		}
	}
	return o.values[field+"\x00"+key], n
}

func plausibleSCU(mass, scu float64, ice bool) bool {
	least := 200.0
	if ice {
		least = 100
	}
	return mass <= 0 || scu > 0 && mass/scu > least && mass/scu < 4000
}

func (s scanResult) ofIce() bool {
	return oreKey(s.Name) == "ICE" || slices.ContainsFunc(s.Parts, func(p part) bool { return oreKey(p.Name) == "ICE" })
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (p part) key() string {
	if p.About {
		return "? " + p.Name + ";"
	}
	return number(p.Percent) + " " + p.Name + ";"
}

func (o *observation) add(s scanResult) {
	o.reads++
	if s.Extraction {
		o.extracted++
	}
	if s.Name != "" {
		o.vote("name", s.Name, s, 1)
	}
	if s.Mass >= 0 {
		o.vote("mass", number(s.Mass), s, 1)
	}
	if s.Resistance >= 0 {
		o.vote("resistance", number(s.Resistance), s, 1)
	}
	if s.Instability >= 0 {
		o.vote("instability", number(s.Instability), s, 1)
	}
	if s.SCU >= 0 && plausibleSCU(s.Mass, s.SCU, s.ofIce()) {
		o.vote("scu", number(s.SCU), s, 1)
	}
	if len(s.Parts) > 0 {
		weight := 1
		if s.complete() { // adds up to 100 %: certainly read right
			weight = 10
			if !slices.ContainsFunc(s.Parts, func(p part) bool { _, ok := mineralName(p.Name); return !ok }) {
				weight = 30
			}
		}
		key := ""
		for _, p := range s.Parts {
			key += p.key()
			if p.Quality >= 0 {
				o.vote("quality "+p.key(), strconv.Itoa(p.Quality), scanResult{Parts: []part{p}}, 1)
			}
		}
		o.vote("parts", key, s, weight)
		if weight == 30 {
			if key != o.steady {
				o.steady, o.steadyFor = key, 0
			}
			o.steadyFor++
		}
	}
}

func (o *observation) result() (scanResult, bool) {
	r := scanResult{Mass: -1, Resistance: -1, Instability: -1, SCU: -1}
	mass, n := o.best("mass")
	if n > 0 {
		r.Mass = mass.Mass
	}
	if s, k := o.best("name"); k > 0 {
		r.Name = s.Name
	}
	if s, k := o.best("resistance"); k > 0 {
		r.Resistance = s.Resistance
	}
	if s, k := o.best("instability"); k > 0 {
		r.Instability = s.Instability
	}
	if s, k := o.best("scu"); k > 0 {
		r.SCU = s.SCU
	}
	if s, k := o.best("parts"); k > 0 {
		if o.steadyFor >= 3 { // the panel may show more resources and other shares after a while
			s = o.values["parts\x00"+o.steady]
		}
		r.Parts = append([]part(nil), s.Parts...)
		for i, p := range r.Parts {
			if q, k := o.best("quality " + p.key()); k > 0 {
				r.Parts[i].Quality = q.Parts[0].Quality
			}
		}
	}
	if r.Mass > 0 && !plausibleSCU(r.Mass, r.SCU, r.ofIce()) {
		for key, k := range o.votes["mass"] { // digits were missing most of the time
			if whole := o.values["mass\x00"+key].Mass; k >= 2 && cutOff(r.Mass, whole) && plausibleSCU(whole, r.SCU, r.ofIce()) {
				r.Mass = whole
				break
			}
		}
	}
	_, known := alike(r, r) // with less it can't be told from another rock
	return r, n >= 3 && known >= enoughAlike && (r.complete() && r.named() || o.reads >= 8)
}

func (e *engine) takeScan(s scanResult, m *marker, ship *vec3, centred bool, picture *image.RGBA, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s.Mass < 0 && len(s.Parts) == 0 || e.shardComes(at) {
		return
	}
	if ship == nil && e.havePosition() { // not read on this picture: where it is by now
		age := at.Sub(e.posAt)
		if e.moving {
			m = nil // the distance would be measured from a wrong place
		}
		if !e.moving || age < 2*time.Second {
			p := e.pos
			if e.moving {
				p = p.add(e.velocity.scale(age.Seconds()))
			}
			ship = &p
		}
	}
	if ship == nil {
		if at.Sub(e.lostAt) > 30*time.Second {
			e.lostAt = at
			logLine("scan not recorded: no coordinates")
		}
		return // a rock without a place is of no use on the map
	}
	var here []sample
	if m != nil {
		x := sample{From: *ship, Distance: m.Distance, Error: m.Error}
		if e.view != nil && at.Sub(e.viewAt) < 300*time.Millisecond && (centred || m.Off != nil) {
			f := e.view.Forward
			if m.Off != nil {
				f = e.view.toOffset(m.Off[0], m.Off[1])
			}
			x.Dir = &f
		} else if centred {
			if f, ok := e.turned.ahead(at); ok {
				x.Dir, x.Loose = &f, true
			}
		}
		here = []sample{x}
	}
	o := e.obs
	if o != nil && (at.Sub(o.last) > lookLasts || ship.distance(o.from) > 2*scanReach) {
		o = nil
	}
	var first []scanResult
	if o != nil {
		known, other := o.compare(s)
		if so, _ := o.result(); !other && elsewhere(o.samples, here) && differs(so, s) {
			other = true // the ship stands and looks at another place
		}
		if other {
			if o.aside = append(o.aside, s); len(o.aside) < 2 && !e.inBase(s) {
				return
			}
			first = o.aside[:len(o.aside)-1]
			if n := len(first); n > 0 {
				if same, _ := alike(first[n-1], s); same < 2 {
					first = nil
				}
			}
			e.leave(o)
			o = nil
		} else if !known {
			e.aimedAt = at
			return // too little is read to tell whose it is
		} else {
			o.aside = nil
		}
	}
	if o == nil {
		o = newObservation(at)
		for _, x := range first {
			o.add(x)
		}
	}
	e.obs = o
	o.last, o.from = at, *ship
	o.add(s)
	for _, x := range here {
		o.measured(x)
	}
	if picture != nil && (o.picture == nil || !o.pictureFull && s.complete()) {
		o.picture, o.pictureFull = picture, s.complete()
	}
	if o.rock == 0 { // first of all: is it in the base?
		p, err := o.place()
		if r := e.knownRock(s, o.from, p, err, o.samples); r != nil {
			o.guessed = true
			e.meet(o, r, at)
			e.tell(o, r, at)
		} else if _, n := alike(s, s); n >= enoughAlike {
			o.missed++
		}
		if o.rock == 0 {
			best, _ := o.result()
			e.hush(o, best, at)
		}
	}
	if r, ok := o.result(); ok {
		e.record(o, r, at)
	} else if o.rock != 0 {
		e.scanAt = at
	}
	if o.rock != 0 {
		e.aimed = o.rock
	} else if o.reads >= 3 { // surely not the one before
		e.aimed = 0
	}
	e.aimedAt = at
	e.sightRock(o, m, centred, *ship, at)
}

// panelGone: nothing is under the crosshair any more.
func (e *engine) panelGone() {
	e.mu.Lock()
	e.aimed = 0
	e.mu.Unlock()
}

// brief is for the log.
func (s scanResult) brief() string {
	out := fmt.Sprintf("%s %.0f kg %.0f%% %.2f %.2f SCU", s.Name, s.Mass, s.Resistance, s.Instability, s.SCU)
	for _, p := range s.Parts {
		out += fmt.Sprintf(", %.2f%% %s %d", p.Percent, mineralKey(p.Name), p.Quality)
	}
	return out
}

// hush notes why a rock is not recorded, and tells the log once.
func (e *engine) hush(o *observation, s scanResult, at time.Time) {
	why := e.notNew(o, s, at)
	if why != "" && why != o.quiet {
		logLine(fmt.Sprintf("scan not recorded: %s: %s", why, s.brief()))
	}
	o.quiet = why
}

func (e *engine) sightRock(o *observation, m *marker, centred bool, ship vec3, at time.Time) {
	k, i := e.db.find(o.rock)
	if o.rock == 0 || k == nil {
		return
	}
	r := k.Rocks[i]
	to := r.Pos.sub(ship)
	if r.Err > 0.1*to.length() {
		return // where exactly it is from here is not known
	}
	had := e.turned.up != (vec3{})
	var off *[2]float64
	if m != nil && !centred {
		if m.Off == nil {
			return
		}
		off = m.Off
	}
	e.turned.sight(to, off, at)
	if has := e.turned.up != (vec3{}); has != had {
		logLine(fmt.Sprintf("ship's side known: %v (rock)", has))
	}
}

// similarNumbers: equal, or one misread digit.
func similarNumbers(a, b float64) bool {
	x, y := number(a), number(b)
	return x == y || len(x) >= 4 && len(x) == len(y) && editDistance(x, y) <= 1
}

// sameNumber: equal, one digit misread, or the start or end not read.
func sameNumber(a, b float64) bool {
	return similarNumbers(a, b) || a >= 10 && cutOff(a, b) || b >= 10 && cutOff(b, a)
}

func sameShare(a, b float64) bool {
	off := math.Abs(a - b)
	return off < 0.015 || off <= 0.05 && (cutOff(a, b) || cutOff(b, a))
}

func sameDigits(a, b float64) bool { return a == b || cutOff(a, b) || cutOff(b, a) }

func anotherRock(a, b scanResult) bool {
	if a.SCU > 0 && b.SCU > 0 {
		if !sameNumber(a.SCU, b.SCU) {
			return true
		}
		if a.Mass > 0 && b.Mass > 0 && !sameDigits(a.SCU, b.SCU) && !sameDigits(a.Mass, b.Mass) && !samePercents(a.Parts, b.Parts) {
			return true
		}
	}
	if len(a.Parts) != len(b.Parts) {
		return false
	}
	for i, x := range a.Parts { // what was not read contradicts nothing
		if y := b.Parts[i]; x.Quality >= 100 && y.Quality >= 100 && sameMineral(x.Name, y.Name) &&
			editDistance(strconv.Itoa(x.Quality), strconv.Itoa(y.Quality)) > 1 {
			return true
		}
	}
	return len(a.Parts) >= 3 && a.complete() && b.complete() && !samePercents(a.Parts, b.Parts)
}

func alike(a, b scanResult) (same, known int) {
	compare := func(x, y float64, equal func(a, b float64) bool) {
		if x > 0 && y > 0 {
			known++
			if equal(x, y) {
				same++
			}
		}
	}
	other := anotherRock(a, b)
	digits := func(x, y float64) bool { return sameNumber(x, y) && (!other || sameDigits(x, y)) }
	compare(a.Mass, b.Mass, digits)
	compare(a.Resistance, b.Resistance, func(x, y float64) bool { return x == y })
	compare(a.Instability, b.Instability, digits)
	compare(a.SCU, b.SCU, digits)
	used := make([]bool, len(b.Parts))
	resources := func(s scanResult) (n int) {
		for _, p := range s.Parts {
			if p.Name != "INERT MATERIALS" && !p.About {
				n++
			}
		}
		return n
	}
	known += min(resources(a), resources(b))
	for _, x := range a.Parts {
		for i, y := range b.Parts {
			if x.Name != "INERT MATERIALS" && !used[i] && !x.About && !y.About && sameShare(x.Percent, y.Percent) && sameMineral(x.Name, y.Name) {
				used[i] = true
				same++
				break
			}
		}
	}
	if doubtful(a, b) {
		same = 0
	}
	return same, known
}

func compared(a, b scanResult) (kept, changed, laser int) {
	compare := func(x, y float64) {
		if x > 0 && y > 0 {
			if sameDigits(x, y) {
				kept++
			} else {
				changed++
			}
		}
	}
	compare(a.Resistance, b.Resistance)
	compare(a.Instability, b.Instability)
	laser, changed = min(changed, 1), 0
	compare(a.Mass, b.Mass)
	compare(a.SCU, b.SCU)
	if len(a.Parts) == len(b.Parts) && a.complete() && b.complete() { // else the rows may not be the same ones
		for i, x := range a.Parts {
			if y := b.Parts[i]; x.Name != "INERT MATERIALS" {
				compare(x.Percent, y.Percent)
				compare(float64(x.Quality), float64(y.Quality))
			}
		}
	}
	return
}

func doubtful(a, b scanResult) bool {
	kept, changed, laser := compared(a, b)
	return changed+laser > 2 && changed+laser >= kept
}

func differs(a, b scanResult) bool { _, changed, _ := compared(a, b); return changed > 0 }

// sameMineral: a name that couldn't be read contradicts nothing.
func sameMineral(a, b string) bool {
	x, known := mineralName(a)
	y, too := mineralName(b)
	return !known || !too || mineralKey(x) == mineralKey(y)
}

const enoughAlike = 3

func near(r *rock, p vec3, err float64) bool { return r.Pos.distance(p) <= r.Err+err+60 }

// sameRock compares what the panel says. Both rocks are on one map.
func sameRock(r *rock, s scanResult, p vec3, err float64, seen []sample) bool {
	if elsewhere(r.Samples, seen) && differs(r.scan(), s) {
		return false
	}
	if r.Name != "" && s.Name != "" && !sameMineral(r.Name, s.Name) {
		return false
	}
	same, known := alike(r.scan(), s)
	return same >= enoughAlike || same > 0 && same == known && r.Mass > 0 && near(r, p, err)
}

func (r *rock) scan() scanResult {
	return scanResult{Name: r.Name, Mass: r.Mass, Resistance: r.Resistance, Instability: r.Instability, SCU: r.SCU, Parts: r.Parts}
}

func samePercents(a, b []part) bool {
	if len(a) != len(b) || len(a) < 3 || !(scanResult{Parts: a}).complete() {
		return false
	}
	for i := range a {
		if !sameShare(a[i].Percent, b[i].Percent) {
			return false
		}
	}
	return true
}

func cutOff(short, long float64) bool {
	a, b := number(short), number(long)
	return short > 0 && len(a) < len(b) && (strings.HasPrefix(b, a) || strings.HasSuffix(b, a))
}

// betterMass doesn't let a cut off number replace the whole one.
func betterMass(old, mass, scu float64, ice bool) float64 {
	if mass <= 0 || cutOff(mass, old) && plausibleSCU(old, scu, ice) {
		return old
	}
	return mass
}

func betterParts(old, parts []part) []part {
	if (scanResult{Parts: old}).complete() && !(scanResult{Parts: parts}).complete() {
		old, parts = parts, old
	}
	out := append([]part(nil), parts...)
	used := make([]bool, len(old))
	for i := range out {
		q := &out[i]
		if len(old) == len(out) && (q.About || old[i].About) && sameMineral(old[i].Name, q.Name) { // the same row
			used[i] = true
			if q.About && !old[i].About {
				q.Percent, q.About = old[i].Percent, false
			}
			if q.Quality < 0 {
				q.Quality = old[i].Quality
			}
			continue
		}
		for k, p := range old {
			if used[k] || !sameShare(p.Percent, q.Percent) || !sameMineral(p.Name, q.Name) {
				continue
			}
			used[k] = true
			if _, ok := mineralName(q.Name); !ok {
				if name, ok := mineralName(p.Name); ok {
					q.Name = name
				}
			}
			if cutOff(q.Percent, p.Percent) {
				q.Percent = p.Percent
			}
			if q.Quality < 0 || cutOff(float64(q.Quality), float64(p.Quality)) {
				q.Quality = p.Quality
			}
			break
		}
	}
	if exact(total(out)) { // the shares that were missing have all come
		return out
	}
	shareOut(out)
	return out
}

// lookLasts: aimed again after so long, the rock is told about again.
const lookLasts = 30 * time.Second

func (o *observation) compare(s scanResult) (this, other bool) {
	so, _ := o.result()
	same, known := alike(so, s)
	massDiffers := so.Mass > 0 && s.Mass > 0 && (!sameNumber(so.Mass, s.Mass) || anotherRock(so, s) && !sameDigits(so.Mass, s.Mass))
	switch {
	case so.Name != "" && s.Name != "" && !sameMineral(so.Name, s.Name) && same < 2:
		return false, true
	case same >= 2 || same > 0 && !massDiffers || known == 0:
		return true, false
	case known >= enoughAlike || massDiffers:
		return false, true
	}
	return false, false
}

func (e *engine) leave(o *observation) {
	if m, i := e.db.find(o.rock); m != nil && m.Rocks[i].Pending {
		m.Rocks[i].Pending = false
		e.dirty = true
	}
}

func (o *observation) place() (vec3, float64) {
	p, err := locate(o.samples)
	if math.IsInf(err, 1) {
		return o.from, noDistance
	}
	return p, err
}

// where is for the log: how the place became known.
func (o *observation) where(err float64) string {
	if len(o.samples) == 0 {
		return "distance not read"
	}
	x := o.samples[len(o.samples)-1]
	return fmt.Sprintf("%.0f m, view %v, sure %v, off by %.0f m", x.Distance, x.Dir != nil, x.Sure, err)
}

func (e *engine) inBase(s scanResult) bool {
	return e.havePosition() && e.knownRock(s, e.pos, e.pos, 500, nil) != nil
}

const (
	scanReach  = 1000.0
	sameWithin = 1500.0
)

func (r *rock) inReach(from vec3) bool {
	return r.Pos.distance(from) <= sameWithin+min(max(r.Err, 0), noDistance)
}

// knownRock finds the rock on the map of this place and shard.
func (e *engine) knownRock(s scanResult, ship, p vec3, err float64, seen []sample) (r *rock) {
	m, most := e.mapNear(p), 0
	if m == nil {
		return nil
	}
	for _, x := range m.Rocks {
		if !x.inReach(ship) || !sameRock(x, s, p, err, seen) {
			continue
		}
		if n, _ := alike(x.scan(), s); n > most || n == most && x.Pos.distance(p) < r.Pos.distance(p) {
			r, most = x, n
		}
	}
	return r
}

// meet ties the observation to a rock of the base.
func (e *engine) meet(o *observation, r *rock, at time.Time) {
	o.rock, o.fresh = r.ID, r.Pending // pending: still the scan that found it
	if e.stillLooking(r.ID, at) {     // the reading was only interrupted: say nothing twice
		o.told = e.scanTold
	}
	e.lastScan, e.scanAt = r.ID, at
	r.Err = math.Max(r.Err, 0)
	if e.shown.id != r.ID && !r.Pending {
		e.shown = shown{id: r.ID, scan: r.scan(), from: r.Pos}
	}
}

func (e *engine) record(o *observation, s scanResult, at time.Time) {
	p, err := o.place()
	var r *rock
	if o.rock != 0 {
		if m, i := e.db.find(o.rock); m != nil {
			r = m.Rocks[i]
		} else {
			return // deleted by the player while still in view
		}
	}
	if r != nil && o.guessed {
		// All readings together say more than the first one.
		if same, known := alike(r.scan(), s); same < enoughAlike && known >= enoughAlike || elsewhere(r.Samples, o.samples) && differs(r.scan(), s) {
			r, o.rock, o.told = nil, 0, toldScanning
		}
	}
	o.guessed = false
	if r != nil && o.fresh {
		if x := e.knownRock(s, o.from, p, err, o.samples); x != nil && x != r && x.First.Before(r.First) {
			if same, _ := alike(x.scan(), s); same >= enoughAlike {
				logLine(fmt.Sprintf("rock %d is rock %d: %s", r.ID, x.ID, s.brief()))
				m, i := e.db.find(r.ID)
				m.Rocks = slices.Delete(m.Rocks, i, i+1)
				r, o.fresh = x, false
				o.rock = x.ID
			}
		}
	}
	if r == nil {
		if r = e.knownRock(s, o.from, p, err, o.samples); r == nil {
			if e.hush(o, s, at); o.quiet != "" {
				return
			}
			m := e.mapHere(p)
			r = &rock{ID: e.db.next(), Pos: p, First: at, Pending: true}
			e.keepApart(m, r, at)
			e.undo = nil // the place has a new deposit: the key is for that one now
			m.Rocks = append(m.Rocks, r)
			logLine(fmt.Sprintf("rock %d recorded: %s; %s", r.ID, s.brief(), o.where(err)))
			if e.mapID != m.ID && !e.pinned {
				e.mapID = m.ID
			}
		}
		e.meet(o, r, at)
	}
	if r.First != at && !near(r, p, err) { // its place was wrong
		r.Samples = nil
		r.put(p, err)
	}
	e.lastScan, e.scanAt = r.ID, at
	before, _ := json.Marshal(r)
	r.Mass = betterMass(r.Mass, s.Mass, math.Max(s.SCU, r.SCU), s.ofIce())
	if s.Name != "" {
		r.Name = s.Name
	}
	if s.Resistance >= 0 || r.Name == "" {
		r.Resistance = s.Resistance
	}
	if s.Instability >= 0 {
		r.Instability = s.Instability
	}
	if s.SCU >= 0 {
		r.SCU = s.SCU
	}
	if len(s.Parts) > 0 && (s.complete() || len(s.Parts) >= len(r.Parts)) {
		r.Parts = betterParts(r.Parts, s.Parts)
	}
	if e.zone != "" {
		r.Zone = e.zone
	}
	if e.shard != "" {
		r.Shard = e.shard
	}
	moved := false
	if len(o.samples) > 0 && o.samples[0].Sure {
		p, err := locate(o.samples)
		q, qe := locate(r.Samples)
		moved = !math.IsInf(err, 1) && err <= settledErr &&
			(math.IsInf(qe, 1) || !r.Samples[0].Sure && err <= math.Max(qe, 15) || p.distance(q) > err+qe+20)
		if moved {
			r.Samples = nil
		}
	}
	for _, x := range o.samples {
		fresh := true
		for _, y := range r.Samples {
			if y.From.distance(x.From) < 5 {
				fresh = false
				break
			}
		}
		if fresh {
			r.Samples = append(r.Samples, x)
		}
	}
	if n := len(r.Samples); n > 60 {
		// Keep the first and the last ones: they are the farthest apart.
		r.Samples = append(r.Samples[:30:30], r.Samples[n-30:]...)
	}
	if q, qe := locate(r.Samples); !math.IsInf(qe, 1) && (moved || r.Err <= 0 || qe < r.Err) {
		r.put(q, qe)
	} else if r.Err <= 0 {
		r.put(p, err)
	}
	e.tell(o, r, at)
	e.news(o, r, at)
	if o.picture != nil && (r.Image == "" || o.pictureFull) {
		name := fmt.Sprintf("rock-%d.png", r.ID)
		if savePNG(filepath.Join(e.dir, "images", name), o.picture) == nil {
			r.Image = name
		}
		o.picture = nil
	}
	if after, _ := json.Marshal(r); string(after) != string(before) {
		r.Last = at
		e.changed()
	}
}

// What the player hears and reads about a scan.
const (
	toldScanning = iota // it is saved already, but where exactly is unknown
	toldSaved
	toldKnown // it was on the map already
	toldNews  // and something about it was put right
)

const settledErr = 75

const scanLasts = 4 * time.Second

// tell says once what became of the scan.
func (e *engine) tell(o *observation, r *rock, at time.Time) {
	if o.told == toldScanning {
		if !o.fresh {
			o.told, e.toldAt = toldKnown, at
			e.sound("known")
		} else if r.Err <= settledErr || at.Sub(r.First) > scanLasts {
			o.told, e.toldAt, r.Pending = toldSaved, at, false
			e.sound("saved")
		}
	}
	e.scanTold = o.told
}

// shown is what the player was shown about a rock.
type shown struct {
	id   int
	scan scanResult
	from vec3
	line string // what changed since then, as it is told
	next string // the same, read once so far
	at   time.Time
}

// news tells what was put right about a rock that is in the base.
func (e *engine) news(o *observation, r *rock, at time.Time) {
	if o.told == toldScanning || e.shown.id != r.ID {
		if o.told != toldScanning {
			e.shown = shown{id: r.ID, scan: r.scan(), from: r.Pos}
		}
		return
	}
	line := changes(e.shown.scan, r.scan())
	if r.Pos.distance(e.shown.from) > 20 {
		line = strings.TrimPrefix(line+tr(" · расстояние ")+formatDistance(r.Pos.distance(e.pos)), " · ")
	}
	if line == "" || line != e.shown.next { // twice, so that a misread one is not told
		e.shown.next = line
		return
	}
	e.shown = shown{id: r.ID, scan: r.scan(), from: r.Pos, line: line, at: at}
}

// changes names the values of b that differ from those of a.
func changes(a, b scanResult) string {
	var out []string
	add := func(old, v float64, form string) {
		if v > 0 && v != old {
			out = append(out, decimal(fmt.Sprintf(form, v)))
		}
	}
	add(a.Mass, b.Mass, tr("масса %.0f"))
	add(a.SCU, b.SCU, "%.2f SCU")
	add(a.Resistance, b.Resistance, tr("сопротивление %.0f%%"))
	add(a.Instability, b.Instability, tr("нестабильность %.2f"))
	for _, p := range b.Parts {
		if p.Name == "INERT MATERIALS" || p.Name == "" {
			continue
		}
		if !slices.ContainsFunc(a.Parts, func(q part) bool {
			return math.Abs(p.Percent-q.Percent) <= 0.05 && p.Quality == q.Quality
		}) {
			s := decimal(fmt.Sprintf("%s %.2f%%", mineralKey(p.Name), p.Percent))
			if p.About {
				s = decimal(fmt.Sprintf("%s ≈%.0f%%", mineralKey(p.Name), p.Percent))
			}
			if p.Quality > 0 {
				s += fmt.Sprintf(" Q%d", p.Quality)
			}
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}

func (e *engine) endScan(at time.Time) {
	m, i := e.db.find(e.lastScan)
	if m == nil || e.scanTold != toldScanning || !m.Rocks[i].Pending || at.Sub(m.Rocks[i].First) <= scanLasts {
		return
	}
	m.Rocks[i].Pending = false
	e.scanTold, e.toldAt, e.dirty = toldSaved, at, true
	if e.obs != nil && e.obs.rock == e.lastScan {
		e.obs.told = toldSaved
	}
	e.sound("saved")
}

// toldFor is how long the overlay shows what became of a scan.
const toldFor = 5 * time.Second

func (e *engine) stillLooking(id int, at time.Time) bool {
	return id != 0 && id == e.lastScan && at.Sub(e.scanAt) < 30*time.Second
}

func savePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, img)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// ---- base ----

// unnamed is a base set before the player gave any a name.
const unnamed = "База"

func (b *base) title() string {
	if b.Name == "" || b.Name == unnamed { // the word was written into the file up to 0.39.0
		return tr(unnamed)
	}
	return b.Name
}

func (e *engine) setBase(p vec3) {
	m := e.mapHere(p)
	name := e.db.Settings.BaseName
	if m.Base != nil {
		name = m.Base.Name
	}
	m.Base = &base{Name: name, Pos: p, Seen: e.now(), System: e.system, Shard: e.shard}
	if !e.pinned {
		e.mapID = m.ID
	}
	e.changed()
}

func (e *engine) renameBase(name string) error {
	m := e.current()
	if m == nil || m.Base == nil {
		return errNoBase
	}
	if name = strings.TrimSpace(name); name == "" {
		return told("нужно название")
	}
	if name == m.Base.title() {
		return nil // the word of this language stays out of the file
	}
	m.Base.Name, e.db.Settings.BaseName = name, name
	e.changed()
	return nil
}

// base is that of the open map.
func (e *engine) base() *base {
	if m := e.current(); m != nil {
		return m.Base
	}
	return nil
}

// ---- route ----

type stop struct {
	cluster
	Quality []int `json:"quality"` // the best quality of every rock's main ore; 0 is unknown
}

// plan is the map as it is drawn: stops in the order of the flight.
type plan struct {
	Stops  []stop  `json:"stops"`
	Way    int     `json:"way"`    // so many of them, the first ones, are on the route
	Target int     `json:"target"` // 0 when the ship flies to the first one, else -1
	Length float64 `json:"length"`
	Cube   *cube   `json:"cube,omitempty"`
}

func (e *engine) plan() *plan {
	base := e.base()
	key := fmt.Sprint(e.mapID, e.target, e.guiding, e.leg, len(e.route), e.toBase, base != nil)
	if e.cache != nil && e.cacheKey == key && (!e.havePosition() || e.pos.distance(e.planFrom) < 500) {
		return e.cache
	}
	p := &plan{Target: -1}
	e.cache, e.cacheKey, e.planFrom = p, key, e.pos
	m := e.current()
	if m == nil {
		return p
	}
	var rocks []*rock
	for _, r := range m.Rocks {
		if !r.Done {
			rocks = append(rocks, r)
		}
	}
	clusters := e.onlyWanted(m, e.deposits(rocks))
	var all []vec3
	for _, c := range clusters {
		for _, r := range rocks {
			if contains(c.Rocks, r.ID) {
				all = append(all, r.Pos)
			}
		}
	}
	pts := make([]vec3, len(clusters))
	first := -1
	for i, c := range clusters {
		if pts[i] = c.Pos; e.guiding && !e.toBase && contains(c.Rocks, e.target) {
			first, p.Target = i, 0
		}
	}
	var start *vec3
	if e.havePosition() && e.mapNear(e.pos) == m {
		start = &e.pos
	} else if base != nil {
		start = &base.Pos
	}
	if base != nil {
		all = append(all, base.Pos)
	}
	if first < 0 && start != nil {
		first = e.nearestStop(clusters)
	}
	order := routeOrder(pts, start, first)
	if e.routing() { // it stays as it was laid
		var way []int
		for _, ids := range e.route[e.leg:] {
			for i, c := range clusters {
				if !contains(way, i) && slices.ContainsFunc(ids, func(id int) bool { return contains(c.Rocks, id) }) {
					way = append(way, i)
				}
			}
		}
		p.Way = len(way)
		for _, i := range order {
			if !contains(way, i) {
				way = append(way, i)
			}
		}
		order = way
	}
	last := start
	for n, i := range order {
		p.Stops = append(p.Stops, stop{cluster: clusters[i]})
		if last != nil && (p.Way == 0 || n < p.Way) {
			p.Length += last.distance(pts[i])
		}
		last = &pts[i]
	}
	if len(p.Stops) > 0 && start != nil {
		e.first = p.Stops[0].Rocks[0]
	}
	for i := range p.Stops {
		s := &p.Stops[i]
		if e.db.Settings.Filter != (filter{}) {
			s.Title, s.Quality = e.wantedTitle(m, s.Rocks)
			continue
		}
		s.Title = e.stopTitle(m, s.Rocks)
		for _, id := range s.Rocks {
			for _, r := range m.Rocks {
				if r.ID == id {
					s.Quality = append(s.Quality, r.best())
				}
			}
		}
	}
	if c, ok := boundingCube(all, 0.15); ok {
		p.Cube = &c
	}
	return p
}

func (e *engine) nearestStop(clusters []cluster) int {
	if !e.havePosition() {
		return -1
	}
	best, before := -1, -1
	for i, c := range clusters {
		if best < 0 || c.Pos.distance(e.pos) < clusters[best].Pos.distance(e.pos) {
			best = i
		}
		if contains(c.Rocks, e.first) {
			before = i
		}
	}
	if before >= 0 && clusters[before].Pos.distance(e.pos) < clusters[best].Pos.distance(e.pos)*1.1+300 {
		return before
	}
	return best
}

func (r *rock) title() string {
	if r.Tag != "" {
		return r.Tag
	}
	if r.Name != "" {
		return r.Name
	}
	return tr("Точка")
}

func (r *rock) best() (q int) {
	for _, p := range r.Parts {
		if mineralKey(p.Name) == mineralKey(r.Name) {
			q = max(q, p.Quality)
		}
	}
	return
}

func (e *engine) stopTitle(m *place, ids []int) string {
	count, quality := map[string]int{}, map[string]int{}
	var names []string
	for _, r := range m.Rocks {
		for _, id := range ids {
			if r.ID == id {
				n := strings.TrimSpace(mineralKey(r.Name))
				if n == "" {
					n = r.title()
				}
				if count[n]++; count[n] == 1 {
					names = append(names, n)
				}
				quality[n] = max(quality[n], r.best())
			}
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return count[names[i]] > count[names[j]] })
	for i, n := range names {
		if quality[n] > 0 {
			names[i] += fmt.Sprintf(" Q%d", quality[n])
		}
		if count[n] > 1 {
			names[i] += fmt.Sprintf(" ×%d", count[n])
		}
	}
	return strings.Join(names, ", ")
}

// ---- guidance ----

const (
	levelNone = iota
	levelGood
	levelClose
	levelWrong
)

// guide tells the player how to fly to the target.
type guide struct {
	Active   bool    `json:"active"`
	Title    string  `json:"title"`
	Base     bool    `json:"base"`
	Total    int     `json:"total"`
	Pos      vec3    `json:"pos"`
	Distance float64 `json:"distance"`
	Speed    float64 `json:"speed"`
	Moving   bool    `json:"moving"`
	Angle    float64 `json:"angle"` // between the course and the target
	Miss     float64 `json:"miss"`  // how far past it the course goes
	Away     bool    `json:"away"`
	Trend    int     `json:"trend"` // -1: the angle shrinks, 1: it grows
	Level    int     `json:"level"`
	HasTurn  bool    `json:"has_turn"`
	Right    float64 `json:"right"` // degrees to turn
	Up       float64 `json:"up"`
	Aiming   bool    `json:"aiming"`  // it stands, and the angle is that of the view
	ByView   bool    `json:"by_view"` // the turn is relative to the view, not to the nose
	Arrived  bool    `json:"arrived"`
	Lost     bool    `json:"lost"` // the position is not being read
	Text     string  `json:"text"`
	Seconds  float64 `json:"seconds"`
}

func (e *engine) targetPoint() (pos vec3, title string, ok bool) {
	if e.toBase {
		if b := e.base(); b != nil {
			return b.Pos, b.title(), true
		}
		return
	}
	p := e.plan()
	if p.Target < 0 {
		return
	}
	s := p.Stops[p.Target]
	return s.Pos, s.Title, true
}

func (e *engine) look() *basis {
	if e.view != nil {
		return e.view
	}
	return e.turned.basis(e.now())
}

type angleAt struct {
	t      time.Time
	target vec3
	angle  float64
}

// trend compares the angle to the target with the one a moment ago.
func (e *engine) trend(target vec3, angle float64) int {
	for i := len(e.angles) - 1; i >= 0; i-- {
		a := e.angles[i]
		if age := e.now().Sub(a.t); a.target != target || age > 3*time.Second {
			break
		} else if age > 900*time.Millisecond {
			switch {
			case angle < a.angle-0.7:
				return -1
			case angle > a.angle+0.7:
				return 1
			}
			break
		}
	}
	return 0
}

const (
	offAngle   = 5.0  // from here on the course is off
	wrongAngle = 15.0 // and from here on wrong
)

func (e *engine) courseLevel(distance, angle float64) int {
	miss := distance * math.Sin(math.Min(angle, 90)*math.Pi/180)
	switch {
	case angle >= 90:
		return levelWrong
	case miss <= math.Max(arriveMeters*0.6, 200) || angle <= offAngle:
		return levelGood
	case angle <= wrongAngle:
		return levelClose
	}
	return levelWrong
}

func (e *engine) guidance() guide {
	var g guide
	if !e.guiding {
		return g
	}
	target, title, ok := e.targetPoint()
	if !ok {
		return g
	}
	g = guide{Active: true, Title: title, Base: e.toBase, Total: len(e.plan().Stops), Pos: target}
	if !e.havePosition() {
		g.Lost, g.Text = true, tr("Нет координат: r_DisplayInfo 2")
		return g
	}
	to := target.sub(e.pos)
	g.Distance, g.Speed, g.Moving = to.length(), e.velocity.length(), e.moving
	g.Arrived = g.Distance < arriveMeters
	look := e.look()
	if e.view != nil {
		look = e.seen()
	}
	g.ByView = e.view != nil
	if look != nil && !g.Arrived {
		g.HasTurn = true
		g.Right, g.Up = look.offset(to)
	}
	if g.Arrived {
		g.Level, g.Text = levelGood, tr("На месте")
		return g
	}
	if !e.moving || g.ByView && g.Speed < corridorSlow {
		g.Text = tr("Стоишь")
		if g.ByView { // it is aimed before the start
			g.Angle = angle(look.Forward, to)
			g.Miss, g.Aiming = g.Distance*math.Sin(math.Min(g.Angle, 90)*math.Pi/180), true
			g.Level = e.courseLevel(g.Distance, g.Angle)
			g.Text = tr("Нос не на цели")
			if g.Angle < 4 {
				g.Text = tr("Нос на цели")
			}
		}
		return g
	}
	g.Angle = angle(e.velocity, to)
	g.Away = g.Angle >= 90
	g.Trend = e.trend(target, g.Angle)
	g.Miss = g.Distance * math.Sin(math.Min(g.Angle, 90)*math.Pi/180)
	switch g.Level = e.courseLevel(g.Distance, g.Angle); {
	case g.Away:
		g.Text = tr("Удаляешься от цели")
	case g.Level == levelGood:
		g.Text = tr("Курс верный")
	case g.Level == levelClose:
		g.Text = tr("Пройдёшь мимо на ") + formatDistance(g.Miss)
	default:
		g.Text = tr("Неверный курс, мимо на ") + formatDistance(g.Miss)
	}
	if closing := e.velocity.dot(to.unit()); closing > 1 {
		g.Seconds = g.Distance / closing
	}
	return g
}

func formatDistance(m float64) string {
	s := ""
	switch {
	case m < 1000:
		s = fmt.Sprintf(tr("%.0f м"), m)
	case m < 100000:
		s = fmt.Sprintf(tr("%.1f км"), m/1000)
	default:
		s = fmt.Sprintf(tr("%.0f км"), m/1000)
	}
	return decimal(s)
}

// follow advances the route and gives the sound signals.
func (e *engine) follow() {
	if !e.guiding {
		return
	}
	g := e.guidance()
	if !g.Active {
		e.goOn()
		return
	}
	at := e.now()
	if g.Moving {
		if e.angles = append(e.angles, angleAt{at, g.Pos, g.Angle}); len(e.angles) > 16 {
			e.angles = e.angles[1:]
		}
	}
	if g.Arrived && !e.arrived {
		e.arrived = true
		e.sound("arrived")
	}
	// Been there and left.
	if e.arrived && !e.toBase && g.Distance > arriveMeters+1000 {
		e.goOn()
		return
	}
	if e.arrived {
		e.level = levelGood
		return
	}
	if g.Level != e.level {
		if e.levelAt.IsZero() {
			e.levelAt = at
		}
		if at.Sub(e.levelAt) > 1500*time.Millisecond { // no beeping on every wobble
			if g.Level == levelWrong {
				e.sound("wrong")
			} else if g.Level == levelGood && e.level != levelNone {
				e.sound("right")
			}
			e.level, e.levelAt = g.Level, time.Time{}
		}
	} else {
		e.levelAt = time.Time{}
	}
}
