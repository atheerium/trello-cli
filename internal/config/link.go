package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// LinkFile is the per-directory file that pins a Trello board to a project.
const LinkFile = ".trello-cli.json"

// Link is the content of a directory link file.
type Link struct {
	Board string `json:"board"`
	Name  string `json:"name,omitempty"`
}

// FindLink returns the nearest link file at or above start. When TRELLO_CLI_LINK is
// set it names the file directly and no directories are searched. A missing
// file is not an error; the returned path is still the one to write.
func FindLink(start string) (Link, string, error) {
	if path := os.Getenv("TRELLO_CLI_LINK"); path != "" {
		return loadLinkFile(path)
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return Link{}, "", err
	}
	for {
		path := filepath.Join(dir, LinkFile)
		if _, err := os.Stat(path); err == nil {
			return loadLinkFile(path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return Link{}, path, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Link{}, "", nil
		}
		dir = parent
	}
}

func loadLinkFile(path string) (Link, string, error) {
	var l Link
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, path, nil
	}
	if err != nil {
		return l, path, err
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return l, path, err
	}
	if l.Board == "" {
		return l, path, errors.New("link file has no board")
	}
	return l, path, nil
}

// SaveLink writes a link file, creating its directory if needed.
func SaveLink(path string, l Link) error {
	if path == "" {
		return errors.New("no link path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RemoveLink deletes a link file and reports whether it existed.
func RemoveLink(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
