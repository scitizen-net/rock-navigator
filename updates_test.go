package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatestVersion(t *testing.T) {
	body, code := "", 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer s.Close()
	defer func(was string) { latestURL = was }(latestURL)
	latestURL = s.URL
	for _, c := range []struct {
		body string
		code int
		want string
		bad  bool
	}{
		{`{"tag_name":"v1.2.3","assets":[{"name":"` + programFile() + `"}]}`, 200, "1.2.3", false},
		{`{"tag_name":"v1.2.3","assets":[{"name":"notes.txt"}]}`, 200, "", false},
		{`{"message":"Not Found"}`, 404, "", true},
		{`<html>`, 200, "", true},
	} {
		body, code = c.body, c.code
		if v, err := latestVersion(); v != c.want || (err != nil) != c.bad {
			t.Errorf("%s: %q %v", c.body, v, err)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.34.0", "0.33.1", true}, {"0.33.1", "0.33.1", false}, {"0.9.9", "0.33.1", false}, {"1.0.0", "0.33.1", true}, {"", "0.33.1", false}, {"1.0", "0.33.1", false}, {"1.0.0-beta", "0.33.1", false}} {
		if isNewer(c.a, c.b) != c.want {
			t.Errorf("%+v", c)
		}
	}
}
