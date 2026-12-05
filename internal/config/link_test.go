package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindLinkWalksUp(t *testing.T) {
	t.Setenv("TRELLO_CLI_LINK", "")
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	want := Link{Board: "b1", Name: "Alpha"}
	path := filepath.Join(root, LinkFile)
	if err := SaveLink(path, want); err != nil {
		t.Fatal(err)
	}
	got, gotPath, err := FindLink(sub)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || gotPath != path {
		t.Fatalf("got %#v from %q, want %#v from %q", got, gotPath, want, path)
	}
}

func TestFindLinkMissing(t *testing.T) {
	t.Setenv("TRELLO_CLI_LINK", "")
	link, path, err := FindLink(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if link.Board != "" || path != "" {
		t.Fatalf("got %#v from %q, want no link", link, path)
	}
}

func TestFindLinkExplicitPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	t.Setenv("TRELLO_CLI_LINK", path)
	link, gotPath, err := FindLink(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if link.Board != "" || gotPath != path {
		t.Fatalf("got %#v from %q, want empty link at %q", link, gotPath, path)
	}
}

func TestRemoveLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), LinkFile)
	if err := SaveLink(path, Link{Board: "b1"}); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveLink(path)
	if err != nil || !removed {
		t.Fatalf("first remove: %v %v", removed, err)
	}
	removed, err = RemoveLink(path)
	if err != nil || removed {
		t.Fatalf("second remove: %v %v", removed, err)
	}
}
