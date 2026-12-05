package cli

import (
	"os"
	"path/filepath"

	"github.com/atheerium/trello-cli/internal/config"
)

func invalidLinkErr(path string, err error) *CodedError {
	hint := "fix or remove the file, or pass --board"
	if path == "" {
		hint = "pass --board"
	}
	ce := usageErr("invalid directory link file: "+err.Error(), hint)
	if path != "" {
		ce.Details = map[string]any{"file": path}
	}
	return ce
}

func runLink(a *App, pos []string) error {
	if len(pos) == 0 {
		return showLink(a)
	}
	ref := joinArgs(pos)
	b, err := a.resolveBoard(ref)
	if err != nil {
		return err
	}
	link := config.Link{Board: asString(b["id"]), Name: asString(b["name"])}
	path := os.Getenv("TRELLO_CLI_LINK")
	if path == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return &CodedError{Code: "internal", Message: "working directory: " + err.Error(), Exit: exitInternal}
		}
		path = filepath.Join(cwd, config.LinkFile)
	}
	out := map[string]any{"file": path, "board": compactBoard(b)}
	if a.Flags.Bool("dry-run") {
		out["dry_run"] = true
		out["content"] = link
		return a.emit(out)
	}
	if err := config.SaveLink(path, link); err != nil {
		return &CodedError{Code: "io", Message: "save link: " + err.Error(), Exit: exitInternal}
	}
	out["linked"] = true
	return a.emit(out)
}

func showLink(a *App) error {
	if a.LinkErr != nil {
		return invalidLinkErr(a.LinkPath, a.LinkErr)
	}
	if a.Link.Board == "" {
		out := map[string]any{"linked": false}
		if cwd, err := os.Getwd(); err == nil {
			out["searched_from"] = cwd
		}
		out["note"] = "run: trello-cli link <board>"
		return a.emit(out)
	}
	board := map[string]any{"id": a.Link.Board}
	if a.Link.Name != "" {
		board["name"] = a.Link.Name
	}
	return a.emit(map[string]any{"linked": true, "file": a.LinkPath, "board": board})
}

func runUnlink(a *App, pos []string) error {
	path := a.LinkPath
	if path == "" {
		return a.emit(map[string]any{"unlinked": false, "note": "no .trello-cli.json found"})
	}
	if a.Flags.Bool("dry-run") {
		return a.emit(map[string]any{"dry_run": true, "delete": path})
	}
	removed, err := config.RemoveLink(path)
	if err != nil {
		return &CodedError{Code: "io", Message: "remove link: " + err.Error(), Exit: exitInternal}
	}
	out := map[string]any{"unlinked": removed, "file": path}
	if !removed {
		out["note"] = "file does not exist"
	}
	return a.emit(out)
}
