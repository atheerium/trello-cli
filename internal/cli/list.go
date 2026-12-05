package cli

import (
	"net/url"
	"strconv"
	"strings"
)

func validatePos(pos string) error {
	if pos == "top" || pos == "bottom" {
		return nil
	}
	f, err := strconv.ParseFloat(pos, 64)
	if err != nil || f < 0 {
		return usageErr("invalid --pos "+quote(pos), "use top, bottom or a positive number")
	}
	return nil
}

func runListLs(a *App, pos []string) error {
	filter := a.Flags.Str("filter")
	if !validFilter(filter) {
		return usageErr("invalid --filter "+quote(filter), "use open, closed or all")
	}
	ref := ""
	if len(pos) == 1 {
		ref = pos[0]
	}
	b, err := a.resolveBoard(ref)
	if err != nil {
		return err
	}
	lists, err := a.boardLists(asString(b["id"]), filter)
	if err != nil {
		return err
	}
	raw := make([]any, 0, len(lists))
	for _, l := range lists {
		raw = append(raw, l)
	}
	total := len(raw)
	return a.outList(applyLimit(a, raw), func(item any) map[string]any { return compactList(asMap(item)) }, total)
}

func runListGet(a *App, pos []string) error {
	l, err := a.resolveList(pos[0])
	if err != nil {
		return err
	}
	v, err := a.Req("GET", "/lists/"+url.PathEscape(asString(l["id"])), query("fields", "id,name,idBoard,pos,closed"))
	if err != nil {
		return err
	}
	return a.out(v, compactList(asMap(v)))
}

func runListCreate(a *App, pos []string) error {
	name := joinArgs(pos)
	if name == "" {
		return usageErr("list name is required", "usage: trello-cli list create <name> [--board <board>]")
	}
	if err := validatePos(a.Flags.Str("pos")); err != nil {
		return err
	}
	b, err := a.resolveBoard("")
	if err != nil {
		return err
	}
	boardID := asString(b["id"])
	if a.Flags.Bool("dedupe") {
		lists, err := a.boardLists(boardID, "open")
		if err != nil {
			return err
		}
		for _, l := range lists {
			if strings.EqualFold(asString(l["name"]), name) {
				out := compactList(l)
				out["deduped"] = true
				return a.emit(out)
			}
		}
	}
	v, err := a.Write("POST", "/lists", nil, map[string]any{
		"name": name, "idBoard": boardID, "pos": a.Flags.Str("pos"),
	})
	if err != nil {
		return err
	}
	return a.out(v, compactList(asMap(v)))
}

func runListUpdate(a *App, pos []string) error {
	l, err := a.resolveList(pos[0])
	if err != nil {
		return err
	}
	body := map[string]any{}
	if a.Flags.Has("name") {
		if strings.TrimSpace(a.Flags.Str("name")) == "" {
			return usageErr("--name cannot be empty", "omit the flag to keep the current name")
		}
		body["name"] = a.Flags.Str("name")
	}
	if a.Flags.Has("pos") {
		if err := validatePos(a.Flags.Str("pos")); err != nil {
			return err
		}
		body["pos"] = a.Flags.Str("pos")
	}
	if a.Flags.Has("closed") {
		body["closed"] = a.Flags.Bool("closed")
	}
	if len(body) == 0 {
		return usageErr("nothing to update", "pass at least one of --name, --pos, --closed")
	}
	v, err := a.Write("PUT", "/lists/"+url.PathEscape(asString(l["id"])), nil, body)
	if err != nil {
		return err
	}
	return a.out(v, compactList(asMap(v)))
}

func runListArchive(a *App, pos []string) error { return setListClosed(a, pos[0], true) }

func runListUnarchive(a *App, pos []string) error { return setListClosed(a, pos[0], false) }

func setListClosed(a *App, ref string, closed bool) error {
	l, err := a.resolveList(ref)
	if err != nil {
		return err
	}
	v, err := a.Write("PUT", "/lists/"+url.PathEscape(asString(l["id"])), nil, map[string]any{"closed": closed})
	if err != nil {
		return err
	}
	return a.out(v, compactList(asMap(v)))
}

func runListArchiveCards(a *App, pos []string) error {
	l, err := a.resolveList(pos[0])
	if err != nil {
		return err
	}
	if !a.Flags.Bool("dry-run") {
		if err := requireYes(a); err != nil {
			return err
		}
	}
	if _, err := a.Write("POST", "/lists/"+url.PathEscape(asString(l["id"]))+"/archiveAllCards", nil, nil); err != nil {
		return err
	}
	return a.emit(map[string]any{"archived": true, "id": asString(l["id"]), "type": "list"})
}

func joinArgs(pos []string) string {
	return strings.TrimSpace(strings.Join(pos, " "))
}

func applyLimit(a *App, items []any) []any {
	n := a.Flags.Int("limit")
	if n > 0 && len(items) > n {
		return items[:n]
	}
	return items
}

func requireYes(a *App) error {
	if a.Flags.Bool("yes") {
		return nil
	}
	return preconditionErr("refusing to continue without --yes", "this operation is destructive or bulk; re-run with --yes")
}

func apiLimit(a *App, max int) int {
	n := a.Flags.Int("limit")
	if n <= 0 || n > max {
		return max
	}
	return n
}
