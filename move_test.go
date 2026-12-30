package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The rocks of SCN Agent stay with the player under the new name.
func TestOldFolderMoves(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ROCK_DIR", "")
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("LOCALAPPDATA", root)
	old, dir := filepath.Join(root, oldFolderName), filepath.Join(root, folderName)
	if dataDir() != dir {
		t.Fatal(dataDir())
	}
	os.MkdirAll(filepath.Join(old, "images"), 0700)
	os.WriteFile(filepath.Join(old, "rocks.json"), []byte("rocks"), 0600)
	os.WriteFile(filepath.Join(old, "images", "rock-1.png"), []byte("picture"), 0600)
	if dataDir() != old {
		t.Fatal("before the move the old folder is used")
	}
	for range 2 {
		moveOldFolder()
		raw, _ := os.ReadFile(filepath.Join(dir, "rocks.json"))
		picture, _ := os.ReadFile(filepath.Join(dir, "images", "rock-1.png"))
		if dataDir() != dir || string(raw) != "rocks" || string(picture) != "picture" || isFolder(old) {
			t.Fatal("lost")
		}
	}
	// An old one that comes back does not replace what is there.
	os.MkdirAll(old, 0700)
	moveOldFolder()
	if raw, _ := os.ReadFile(filepath.Join(dir, "rocks.json")); string(raw) != "rocks" || !isFolder(old) {
		t.Fatal("replaced")
	}
}
