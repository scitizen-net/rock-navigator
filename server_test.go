package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	do(command{Do: "point"}, false)
	e.pos, e.posAt = vec3{1, 2, 3}, e.now().Add(-time.Minute) // the ship stands, the player is in the window
	do(command{Do: "point", Name: "bexalite"}, true)
	e.moving = true
	do(command{Do: "point"}, false)
	e.moving, e.posAt = false, time.Time{}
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
