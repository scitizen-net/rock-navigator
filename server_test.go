package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOtherSitesCannotReachTheBase(t *testing.T) {
	e := nyxEngine(t, t.TempDir())
	h := e.handler("127.0.0.1:28457")
	for _, c := range []struct {
		method, host, header string
		want                 int
	}{
		{"GET", "127.0.0.1:28457", "", 200},
		{"GET", "evil.example:28457", "", 403},
		{"POST", "127.0.0.1:28457", "", 403},
		{"POST", "127.0.0.1:28457", "1", 200},
	} {
		path := "/api/state"
		if c.method == "POST" {
			path = "/api/do"
		}
		r := httptest.NewRequest(c.method, path, strings.NewReader(`{"do":"stop"}`))
		r.Host = c.host
		if c.header != "" {
			r.Header.Set("X-Rock", c.header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
}

func TestCommands(t *testing.T) {
	e := nyxEngine(t, t.TempDir())
	do := func(c command, ok bool) {
		t.Helper()
		if err := e.run(c); (err == nil) != ok {
			t.Fatalf("%s: %v", c.Do, err)
		}
	}
	rocks := len(e.current().Rocks)
	do(command{Do: "delete", ID: e.current().Rocks[0].ID}, true)
	do(command{Do: "delete", ID: 99999}, false)
	if len(e.current().Rocks) != rocks-1 {
		t.Fatal("not deleted")
	}
	do(command{Do: "point", Text: "x"}, false)
	do(command{Do: "point", Text: "Coordinates: x:1 y:2 z:3", Name: "bexalite"}, true)
	if len(e.db.Maps) != 2 || len(e.current().Rocks) != 1 {
		t.Fatal("a far point needs a new map")
	}
	do(command{Do: "start"}, true)
	do(command{Do: "map_delete", ID: e.mapID}, true)
	if len(e.db.Maps) != 1 || e.guiding {
		t.Fatal("map still there")
	}
	do(command{Do: "map_clear", ID: e.db.Maps[0].ID}, true)
	do(command{Do: "map_open", ID: e.db.Maps[0].ID}, true)
	do(command{Do: "start"}, false)
}

func TestShowLocationFormats(t *testing.T) {
	want := vec3{5432518939.12, -14320975267, -21163.5}
	for _, s := range []string{
		"Coordinates: x:5432518939.12 y:-14320975267 z:-21163.5",
		"  coordinates: x: 5432518939.12, y: -14320975267, z: -21163.5\r\n",
		"x:5432518939.12 y:-14320975267 z:-21163.5",
	} {
		if p, ok := parseShowLocation(s); !ok || p != want {
			t.Errorf("%q: %v %v", s, p, ok)
		}
	}
	for _, s := range []string{"", "x:1 y:2", "hello x:1 y:2 z:3", "Coordinates: x:a y:2 z:3"} {
		if _, ok := parseShowLocation(s); ok {
			t.Errorf("%q accepted", s)
		}
	}
}
