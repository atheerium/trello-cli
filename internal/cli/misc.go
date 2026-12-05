package cli

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/atheerium/trello-cli/internal/config"
)

func runSearch(a *App, pos []string) error {
	q := joinArgs(pos)
	if q == "" {
		return usageErr("search query is required", "usage: trello-cli search <query...>")
	}
	types := splitCSV(a.Flags.Str("type"))
	allowed := map[string]bool{"cards": true, "boards": true, "members": true, "organizations": true}
	for _, t := range types {
		if !allowed[t] {
			return usageErr("invalid --type "+quote(t), "use cards, boards, members or organizations")
		}
	}
	if len(types) == 0 {
		return usageErr("empty --type", "use cards, boards, members or organizations")
	}
	limit := apiLimit(a, 1000)
	qv := query(
		"query", q,
		"modelTypes", strings.Join(types, ","),
		"partial", "true",
		"cards_limit", fmt.Sprint(limit),
		"boards_limit", fmt.Sprint(limit),
		"members_limit", fmt.Sprint(limit),
		"card_fields", "id,name,idBoard,idList,closed,shortUrl,desc",
		"board_fields", "id,name,closed,url,shortUrl,desc",
		"member_fields", "id,username,fullName",
	)
	if a.Flags.Has("board") && a.Flags.Str("board") != "" {
		b, err := a.resolveBoard(a.Flags.Str("board"))
		if err != nil {
			return err
		}
		qv.Set("idBoards", asString(b["id"]))
	}
	if org := a.Flags.Str("org"); org != "" {
		id, err := a.resolveOrg(org)
		if err != nil {
			return err
		}
		qv.Set("idOrganizations", id)
	}
	v, err := a.Req("GET", "/search", qv)
	if err != nil {
		return err
	}
	m := asMap(v)
	out := map[string]any{"query": q}
	if cards, ok := m["cards"].([]any); ok {
		rows := make([]any, 0, len(cards))
		for _, raw := range cards {
			rows = append(rows, compactCard(asMap(raw), false))
		}
		out["cards"] = rows
	}
	if boards, ok := m["boards"].([]any); ok {
		rows := make([]any, 0, len(boards))
		for _, raw := range boards {
			rows = append(rows, compactBoard(asMap(raw)))
		}
		out["boards"] = rows
	}
	if members, ok := m["members"].([]any); ok {
		rows := make([]any, 0, len(members))
		for _, raw := range members {
			rows = append(rows, compactMember(asMap(raw)))
		}
		out["members"] = rows
	}
	if orgs, ok := m["organizations"].([]any); ok {
		out["organizations"] = orgs
	}
	return a.out(m, out)
}

func runSnapshot(a *App, pos []string) error {
	ref := ""
	if len(pos) == 1 {
		ref = pos[0]
	}
	base, err := a.resolveBoard(ref)
	if err != nil {
		return err
	}
	boardID := asString(base["id"])
	listFilter, cardFilter := "open", "open"
	if a.Flags.Bool("all") {
		listFilter, cardFilter = "all", "all"
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(boardID), query(
		"fields", "id,name,desc,closed,url,shortUrl,dateLastActivity,prefs,idOrganization",
		"lists", listFilter, "list_fields", "id,name,pos,closed",
		"cards", cardFilter, "card_fields", "id,name,idBoard,idList,due,dueComplete,closed,pos,idLabels,idMembers,shortUrl,desc",
		"labels", "all", "members", "all", "member_fields", "id,username,fullName",
	))
	if err != nil {
		return err
	}
	board := asMap(v)

	labels := mapsOf(asSlice(board["labels"]))
	memberList := mapsOf(asSlice(board["members"]))
	labelsByID := map[string]map[string]any{}
	for _, l := range labels {
		labelsByID[asString(l["id"])] = l
	}
	membersByID := map[string]map[string]any{}
	for _, m := range memberList {
		membersByID[asString(m["id"])] = m
	}

	cards := mapsOf(asSlice(board["cards"]))
	for _, c := range cards {
		if ids, ok := c["idLabels"].([]any); ok {
			var out []any
			for _, id := range ids {
				if l, ok := labelsByID[asString(id)]; ok {
					out = append(out, l)
				}
			}
			c["labels"] = out
		}
		if ids, ok := c["idMembers"].([]any); ok {
			var out []any
			for _, id := range ids {
				if m, ok := membersByID[asString(id)]; ok {
					out = append(out, m)
				}
			}
			c["members"] = out
		}
	}

	byList := map[string][]map[string]any{}
	for _, c := range cards {
		id := asString(c["idList"])
		byList[id] = append(byList[id], c)
	}

	includeDesc := a.Flags.Bool("desc")
	listMaps := mapsOf(asSlice(board["lists"]))
	sortByPos(listMaps)
	listIDs := map[string]bool{}
	listRows := make([]any, 0, len(listMaps))
	cardCount := 0
	for _, l := range listMaps {
		id := asString(l["id"])
		listIDs[id] = true
		group := byList[id]
		sortByPos(group)
		rows := make([]any, 0, len(group))
		for _, c := range group {
			row := compactCard(c, false)
			if includeDesc {
				if d := asString(c["desc"]); d != "" {
					row["desc"] = d
				}
			}
			rows = append(rows, row)
		}
		cardCount += len(rows)
		listRows = append(listRows, map[string]any{
			"id":     id,
			"name":   asString(l["name"]),
			"pos":    l["pos"],
			"closed": l["closed"],
			"count":  len(rows),
			"cards":  rows,
		})
	}

	orphans := make([]any, 0)
	for _, c := range cards {
		if !listIDs[asString(c["idList"])] {
			row := compactCard(c, false)
			if includeDesc {
				if d := asString(c["desc"]); d != "" {
					row["desc"] = d
				}
			}
			orphans = append(orphans, row)
		}
	}
	cardCount += len(orphans)

	out := map[string]any{
		"board":        compactBoard(board),
		"lists":        listRows,
		"orphan_cards": orphans,
		"labels":       compactLabels(asSlice(board["labels"])),
		"members":      compactMembers(asSlice(board["members"])),
		"counts": map[string]any{
			"lists":   len(listRows),
			"cards":   cardCount,
			"labels":  len(labels),
			"members": len(memberList),
		},
	}
	return a.out(board, out)
}

func runResolve(a *App, pos []string) error {
	kind := pos[0]
	name := joinArgs(pos[1:])
	var (
		obj map[string]any
		err error
	)
	switch kind {
	case "board":
		obj, err = a.resolveBoard(name)
	case "list":
		obj, err = a.resolveList(name)
	case "card":
		obj, err = a.resolveCard(name)
	case "member":
		obj, err = a.resolveMember(name)
	case "label":
		obj, err = a.resolveLabel(name)
	default:
		return usageErr("unknown kind "+quote(kind), "use board, list, card, member or label")
	}
	if err != nil {
		return err
	}
	out := map[string]any{"type": kind, "id": asString(obj["id"]), "name": asString(obj["name"])}
	if v := asString(obj["username"]); v != "" {
		out["username"] = v
		out["name"] = asString(obj["fullName"])
	}
	for _, k := range []string{"idBoard", "idList"} {
		if v := asString(obj[k]); v != "" {
			out[k] = v
		}
	}
	return a.out(obj, out)
}

func runDoctor(a *App, pos []string) error {
	checks := make([]any, 0, 4)
	key := firstNonEmpty(a.Flags.Str("key"), os.Getenv("TRELLO_API_KEY"), a.Cfg.Key)
	token := firstNonEmpty(a.Flags.Str("token"), os.Getenv("TRELLO_TOKEN"), os.Getenv("TRELLO_API_TOKEN"), a.Cfg.Token)
	ok := key != "" && token != ""
	checks = append(checks, map[string]any{"name": "credentials", "ok": ok, "key_set": key != "", "token_set": token != ""})
	if !ok {
		return a.emit(map[string]any{"ok": false, "checks": checks,
			"hint": "set TRELLO_API_KEY and TRELLO_TOKEN; get a token with: trello-cli auth url"})
	}
	v, err := a.Req("GET", "/members/me", query("fields", "id,username,fullName"))
	if err != nil {
		checks = append(checks, map[string]any{"name": "auth", "ok": false, "error": err.Error()})
		return a.emit(map[string]any{"ok": false, "checks": checks})
	}
	me := asMap(v)
	checks = append(checks, map[string]any{"name": "auth", "ok": true, "member": asString(me["username"])})
	healthy := true
	switch {
	case a.LinkErr != nil:
		healthy = false
		checks = append(checks, map[string]any{"name": "directory_link", "ok": false, "file": a.LinkPath, "error": a.LinkErr.Error()})
	case a.Link.Board != "":
		checks = append(checks, map[string]any{"name": "directory_link", "ok": true, "file": a.LinkPath, "board": a.Link.Board, "board_name": a.Link.Name})
	default:
		checks = append(checks, map[string]any{"name": "directory_link", "ok": true, "note": "none found; create one with: trello-cli link <board>"})
	}
	ref, source, refErr := a.boardDefaultSource()
	switch {
	case refErr != nil:
		healthy = false
		checks = append(checks, map[string]any{"name": "default_board", "ok": false, "error": refErr.Error()})
	case ref != "":
		b, err := a.resolveBoard(ref)
		if err != nil {
			healthy = false
			checks = append(checks, map[string]any{"name": "default_board", "ok": false, "source": source, "error": err.Error()})
		} else {
			checks = append(checks, map[string]any{"name": "default_board", "ok": true, "source": source, "board": compactBoard(b)})
		}
	default:
		checks = append(checks, map[string]any{"name": "default_board", "ok": true, "note": "not set; pass --board, set TRELLO_CLI_BOARD, or run: trello-cli link <board>"})
	}
	return a.emit(map[string]any{"ok": healthy, "checks": checks})
}

func runCommands(a *App, pos []string) error {
	return a.emit(catalog(commandList))
}

func runVersion(a *App, pos []string) error {
	return a.emit(map[string]any{"version": Version})
}

func runAuthURL(a *App, pos []string) error {
	key := firstNonEmpty(a.Flags.Str("key"), os.Getenv("TRELLO_API_KEY"), a.Cfg.Key)
	if key == "" {
		return authErr("no API key", "create one at https://trello.com/power-ups/admin, then set TRELLO_API_KEY")
	}
	u := "https://trello.com/1/authorize?expiration=never&scope=read,write&response_type=token&name=trello-cli&key=" + url.QueryEscape(key)
	return a.emit(map[string]any{"url": u, "scope": "read,write", "expiration": "never"})
}

func runConfigPath(a *App, pos []string) error {
	p := a.CfgPath
	_, err := os.Stat(p)
	return a.emit(map[string]any{"path": p, "exists": err == nil})
}

func runConfigSet(a *App, pos []string) error {
	cfg := a.Cfg
	if a.Flags.Has("key") {
		cfg.Key = a.Flags.Str("key")
	}
	if a.Flags.Has("token") {
		cfg.Token = a.Flags.Str("token")
	}
	if a.Flags.Has("board") {
		cfg.Board = a.Flags.Str("board")
	}
	if !a.Flags.Has("key") && !a.Flags.Has("token") && !a.Flags.Has("board") {
		return usageErr("nothing to save", "pass --key, --token or --board")
	}
	if err := config.Save(a.CfgPath, cfg); err != nil {
		return &CodedError{Code: "io", Message: "save config: " + err.Error(), Exit: exitInternal}
	}
	return a.emit(redactedConfig(a.CfgPath, cfg))
}

func runConfigGet(a *App, pos []string) error {
	cfg, err := config.Load(a.CfgPath)
	if err != nil {
		return &CodedError{Code: "io", Message: "read config: " + err.Error(), Exit: exitInternal}
	}
	return a.emit(redactedConfig(a.CfgPath, cfg))
}

func redactedConfig(path string, cfg config.Config) map[string]any {
	out := map[string]any{"path": path}
	if cfg.Key != "" {
		out["key"] = "set"
	}
	if cfg.Token != "" {
		out["token"] = "set"
	}
	if cfg.Board != "" {
		out["board"] = cfg.Board
	}
	return out
}
