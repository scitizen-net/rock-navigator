package main

import (
	"strings"
	"testing"
	"time"
)

func TestZoneLabel(t *testing.T) {
	for zone, want := range map[string][2]string{
		"glaciemring_segment_mission_genrl_002-007": {"Glaciem Ring", "002-007"},
		"MISC_Prospector_BTALA_100000000001":        {"", ""},
		"keegerbelt_segment_01":                     {"Keeger Belt", "01"},
		"":                                          {"", ""},
		"glaciemrihg_egment_missidn_gehrl_002-007":      {"Glaciem Ring", "002-007"},
		"Glaciem_ihg_segmehl_missipn_genrl_002-007":     {"Glaciem Ring", "002-007"},
		"glaciemring_segment_missio_genrl_990-20-28783": {"", ""},
		"SolarSystem":         {"", ""},
		"So_arSystem":         {"", ""},
		"[Root":               {"", ""},
		"MISC_Prospector_BTA": {"", ""},
	} {
		if name, sector := zoneLabel(zone); name != want[0] || sector != want[1] {
			t.Errorf("%q: %q %q", zone, name, sector)
		}
	}
}

func TestMapNamesItself(t *testing.T) {
	e, c, _ := testEngine(t)
	at := beltOrigin.add(vec3{4e6, 0, 0})
	fly := func(p vec3, zone string) {
		for range 12 {
			c.t = c.t.Add(250 * time.Millisecond)
			e.takeReading(debugReading{OK: true, Verified: true, Pos: p, Place: "NyxStar", Zone: zone}, c.t)
		}
	}
	fly(at, "glaciemring_segment_mission_genrl_002-007")
	if err := e.run(command{Do: "point"}); err != nil {
		t.Fatal(err)
	}
	fly(at.add(vec3{100, 0, 0}), "glaciemring_segment_mission_genrl_002-008")
	fly(at.add(vec3{100, 0, 0}), "glaciemring_segment_mission_genrl_002-008")
	m := e.current()
	if m.Name != "Nyx · Glaciem Ring · 002-007" || e.about(m) != "Участок 002-007. Шард "+nyxShard {
		t.Fatalf("%q %q", m.Name, e.about(m))
	}
	// A second map of the same place, and the player's own words.
	e.run(command{Do: "map_new"})
	if n := e.current().Name; n != "Nyx · Glaciem Ring · 002-008" {
		t.Fatal(n)
	}
	note := "Хорошее место"
	e.run(command{Do: "map_rename", ID: m.ID, Name: "Моё", Note: &note})
	fly(at.add(vec3{200, 0, 0}), "glaciemring_segment_mission_genrl_002-009")
	fly(at.add(vec3{200, 0, 0}), "glaciemring_segment_mission_genrl_002-009")
	if m.Name != "Моё" || e.about(m) != note {
		t.Fatalf("%q %q", m.Name, e.about(m))
	}
	// Points pasted from far away do not get the ship's place.
	e.run(command{Do: "point", Text: "Coordinates: x:1 y:2 z:3"})
	if far := e.current(); far.System != "" || len(far.Places) != 0 {
		t.Fatalf("%+v", far)
	}
}

// Names read wrong again and again.
func TestCleansDescription(t *testing.T) {
	e, _, _ := testEngine(t)
	m := e.current()
	rocks := len(m.Rocks)
	m.Name = "Nyx"
	m.Places = strings.Split("Glaciem Ring; Glaciem Ring Gehrl; Glaciem Ring Missidn; Glaciem Ring Segmehl; Glaciem Ring Segmeht; Glaciemrihg; Glaciem Ring Egmeht; So ArSystem; Sola Sys Em; Glaciem Ihg Egment; Glaciem Ihg; Zone]; Glaciem Ring Egment; [Root; -Root; Glaciem Ring Segmen; ]Root; Glaciem Ring Missipn; Glaciem Ring Missio; Zon", "; ")
	m.Sectors = []string{"002-007", "100-00-00002", "10000-00-02"}
	e.db.correct()
	if m.Name != "Nyx · Glaciem Ring" || e.about(m) != "Участок 002-007. Шард "+nyxShard || len(m.Places) != 1 || len(m.Rocks) != rocks {
		t.Fatalf("%q %q %q", m.Name, e.about(m), m.Places)
	}
}

func TestMisreadSystemKeepsMap(t *testing.T) {
	e, c, _ := testEngine(t)
	c.step(e, beltOrigin, "NyxStar")
	id := e.mapID
	for _, bad := range []string{"NvxStar", "NyxSolarSystem", "MyStar", "Hyx1"} {
		c.step(e, beltOrigin, bad)
		if e.system != "Nyx" || e.mapID != id || id == 0 {
			t.Fatalf("%q: %q, map %d", bad, e.system, e.mapID)
		}
	}
}
