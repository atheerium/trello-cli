package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := Config{Key: "k", Token: "t", Board: "B"}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %#v want %#v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got != (Config{}) {
		t.Fatalf("got %#v", got)
	}
}

func TestPathHonorsEnv(t *testing.T) {
	t.Setenv("TRELLO_CLI_CONFIG", "/tmp/explicit.json")
	if got := Path(); got != "/tmp/explicit.json" {
		t.Fatalf("path: %s", got)
	}
	t.Setenv("TRELLO_CLI_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	if got := Path(); got != "/tmp/xdg/trello-cli/config.json" {
		t.Fatalf("path: %s", got)
	}
}
