package main

import (
	"regexp"
	"slices"
	"time"
)

var shardPattern = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*_\d{6,10}_\d{1,5}$`)

const (
	shardChars = "abcdefghijklmnopqrstuvwxyz0123456789_"
	shardClear = 0.6
	shardApart = 0.05
)

func readShard(g *gray, size float64) (shard string, row int) {
	set := glyphsFor(size, wideStep)
	if at := set.find(g, "ShardId:"); len(at) > 0 {
		h := at[0]
		var out []byte
		x := h.x + 9*set.advance
		for x+set.advance <= float64(g.w)+1 {
			r, at, score, next := set.best(g, x, h.y, shardChars)
			if r == ' ' {
				break
			}
			if score < shardClear || score-next < shardApart {
				return "", h.y
			}
			out, x = append(out, byte(r)), at+set.advance
		}
		if len(out) == 0 {
			return "", 0
		}
		if float64(g.w)-x < 1.5*set.advance && shardPattern.Match(out) {
			return string(out), h.y
		}
		return "", h.y
	}
	return "", 0
}

const (
	shardWaits = 10 * time.Second // for the shard, before a rock is recorded without it
	knownReads = 3                // equal readings of a shard that has a map
	newReads   = 10               // and of one that has none
	leftAfter  = 5 * time.Second  // without the row of the shard: the next one may be another
)

func (e *engine) readShardAs(shard string, at time.Time) {
	if shard == "" {
		return
	}
	if shard != e.shardRead {
		e.shardRead, e.shardReads, e.shardFrom = shard, 0, at
	}
	e.shardReads++
	need, long := newReads, 3*time.Second
	if slices.ContainsFunc(e.db.Maps, func(m *place) bool { return m.Shard == shard }) {
		need, long = knownReads, time.Second/2
	}
	if e.shardReads >= need && at.Sub(e.shardFrom) >= long {
		e.changeShard(shard)
	}
}

// shardSettled: nothing is being found out about the shard.
func (e *engine) shardSettled() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shard != "" && (e.shardRead == "" || e.shardRead == e.shard)
}

func (e *engine) newGame() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.playing = true
	e.forgetShard()
}

func (e *engine) forgetShard() {
	e.shard, e.shardRead, e.shardAsked, e.cache = "", "", time.Time{}, nil
}

func (e *engine) endGame() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.playing = false
}

func (e *engine) shardComes(at time.Time) bool {
	return e.shard == "" && !e.shardAsked.IsZero() && at.Sub(e.shardAsked) < shardWaits
}

func (e *engine) changeShard(shard string) {
	if shard == e.shard {
		return
	}
	e.shard, e.obs, e.cache = shard, nil, nil
	logLine("shard " + shard)
	if m := e.current(); m != nil && !e.foreign(m.Shard) {
		return
	}
	// The old map stays in the base; here it is of no use.
	e.stopRoute()
	e.mapID, e.pinned = 0, false
	if e.havePosition() {
		e.selectMap()
		return
	}
	for _, m := range e.db.Maps {
		if m.Shard == shard {
			e.mapID = m.ID
		}
	}
}

// foreign: it belongs to another shard than the one the player is on.
func (e *engine) foreign(shard string) bool {
	return shard != "" && e.shard != "" && shard != e.shard
}

// unsure: it may be another shard, the player's one is not read yet.
func (e *engine) unsure(shard string) bool {
	return shard != "" && e.shard == "" && e.playing
}

func (e *engine) elsewhere(shard string) bool {
	return e.foreign(shard) || e.unsure(shard)
}

func (e *engine) shardLabel(shard string) string {
	if name := e.db.ShardNames[shard]; name != "" {
		return name
	}
	return shard
}

func (e *engine) nameShard(shard, name string) {
	if shard == "" || e.db.ShardNames[shard] == name {
		return
	}
	if e.db.ShardNames == nil {
		e.db.ShardNames = map[string]string{}
	}
	e.db.ShardNames[shard] = name
	e.changed()
}
