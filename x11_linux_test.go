package main

import "testing"

func TestGameCommand(t *testing.T) {
	for line, want := range map[string]bool{
		"C:\\Program Files\\Roberts Space Industries\\StarCitizen\\LIVE\\Bin64\\StarCitizen.exe\x00-no_login_dialog\x00": true,
		"/games/LIVE/Bin64/starcitizen.exe\x00":                       true,
		"StarCitizen.exe":                                             true,
		"python3\x00/usr/bin/umu-run\x00/x/Bin64/StarCitizen.exe\x00": false,
		"C:\\x\\StarCitizen_Launcher.exe\x00":                         false,
		"":                                                            false,
	} {
		if gameCommand(line) != want {
			t.Errorf("%q", line)
		}
	}
}
