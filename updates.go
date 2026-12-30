package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const repository = "scitizen-net/rock-navigator"

var latestURL = "https://api.github.com/repos/" + repository + "/releases/latest"

var newer atomic.Value // string

// newVersion is "" while this is the newest.
func newVersion() string {
	v, _ := newer.Load().(string)
	return v
}

func programFile() string {
	if runtime.GOOS == "windows" {
		return "RockNavigator.exe"
	}
	return "RockNavigator.bin"
}

func updateFile() string {
	return "https://github.com/" + repository + "/releases/latest/download/" + programFile()
}

func watchUpdates() {
	for ; ; time.Sleep(time.Hour) {
		v, err := latestVersion()
		if err != nil { // what is known stays
			logLine("update: " + err.Error())
			continue
		}
		if !isNewer(v, appVersion) {
			v = ""
		}
		if v != newVersion() {
			logLine("update available: " + v)
		}
		newer.Store(v)
	}
}

func latestVersion() (string, error) {
	r, err := http.NewRequest(http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("User-Agent", "Rock-Navigator/"+appVersion)
	answer, err := (&http.Client{Timeout: 15 * time.Second}).Do(r)
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", answer.StatusCode)
	}
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&release); err != nil {
		return "", err
	}
	for _, a := range release.Assets {
		if a.Name == programFile() {
			return strings.TrimPrefix(release.Tag, "v"), nil
		}
	}
	return "", nil
}

func versionParts(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return out, false
		}
		out[i] = int(n)
	}
	return out, true
}

func isNewer(v, than string) bool {
	a, ok := versionParts(v)
	b, known := versionParts(than)
	if !ok || !known {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
