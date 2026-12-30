package main

import (
	"os"
	"slices"
	"testing"
)

func TestMineralNames(t *testing.T) {
	for read, want := range map[string]string{
		"TUNGSTEN CORE": "TUNGSTEN (ORE)", "TUNGSTEN (ORE' SES": "TUNGSTEN (ORE)", "GOLD CORE)": "GOLD (ORE)", "IRON(ORE)": "IRON (ORE)",
		"(ORE": "", "(ORE' SES": "", "(ORE)": "", "ORE)": "", "RAW": "", "": "", "UNDIMUM CORE)": "",
		"ICE (RAW)": "RAW ICE", "RAW ICE": "RAW ICE", "RAWICE": "RAW ICE", "SILICON (RAW)": "RAW SILICON", "OURATITE (RAW)": "RAW OURATITE",
		"HEPHAESTANITE (RAW)": "HEPHAESTANITE (R)", "HEPHAESTANITE (R)": "HEPHAESTANITE (R)", "Hadanite": "HADANITE",
		"TARANITE (RAW)": "TARANITE (RAW)", "LARANITE (RAW)": "LARANITE (RAW)", "JARANITE (RAW)": "", // it may be either
		"TORITE (0RE)": "TORITE (ORE)", "TIN (ORE)": "TIN (ORE)", "INERT MATERIALS": "INERT MATERIALS", "INERT MATERIAL5": "INERT MATERIALS",
		"KRYPTONIUM (ORE)": "KRYPTONIUM (ORE)", // of a later version
	} {
		if got := readMineral(read); got != want && !(want == "" && read == "JARANITE (RAW)" && got == read) {
			t.Errorf("%q: %q, want %q", read, got, want)
		}
	}
}

func TestNamesRecordedBefore(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/rocks.json", []byte(`{"seq":9,"maps":[{"id":1,"rocks":[
{"id":2,"name":"TUNGSTEN CORE","err":5,"pos":[1,2,3],"mass":100,"parts":[{"percent":40,"name":"TUNGSTEN CORE","quality":530},{"percent":10,"name":"(ORE' SES","quality":300},{"percent":50,"name":"INERT MATERIALS","quality":0}]},
{"id":3,"name":"(ORE","err":5,"pos":[90000,2,3],"mass":200,"parts":[{"percent":40,"name":"GOLD (ORE)","quality":530},{"percent":60,"name":"INERT MATERIALS","quality":0}]},
{"id":4,"name":"My place","err":5,"pos":[190000,2,3]}]}],"settings":{"filter":{"ore":"TUNGSTEN CORE"}}}`), 0600)
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := e.current().Rocks
	if len(r) != 3 || r[0].Name != "TUNGSTEN (ORE)" || r[0].Parts[1].Name != "" || r[0].Parts[1].Quality != 300 || r[1].Name != "GOLD (ORE)" || r[2].Name != "My place" {
		t.Fatalf("%+v %+v %+v", r[0], r[1], r[2])
	}
	if e.db.Settings.Filter.Ore != "" {
		t.Fatal("filter by a name that is gone")
	}
	// The list follows what is deleted; a filter by it goes too.
	list := e.allResources()
	if !slices.Contains(list, "GOLD") || !slices.Contains(list, "TUNGSTEN") || slices.Contains(list, "") {
		t.Fatal(list)
	}
	e.run(command{Do: "filter", Text: "GOLD"})
	if e.run(command{Do: "delete", ID: 3}); slices.Contains(e.allResources(), "GOLD") || e.db.Settings.Filter.Ore != "" || len(e.plan().Stops) != 2 {
		t.Fatal(e.allResources(), e.db.Settings.Filter)
	}
}
