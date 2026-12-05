package cli

import (
	"fmt"
	"net/url"
	"strings"
)

func runMe(a *App, pos []string) error {
	v, err := a.Req("GET", "/members/me", query("fields", "id,username,fullName,email,url,initials,avatarUrl"))
	if err != nil {
		return err
	}
	m := asMap(v)
	compact := map[string]any{"id": asString(m["id"]), "username": asString(m["username"]), "fullName": asString(m["fullName"])}
	for _, k := range []string{"email", "url", "initials", "avatarUrl"} {
		if s := asString(m[k]); s != "" {
			compact[k] = s
		}
	}
	if a.Flags.Bool("boards") {
		bv, err := a.Req("GET", "/members/me/boards", query("filter", "open", "fields", "id,name,closed,url,shortUrl,dateLastActivity,prefs"))
		if err != nil {
			return err
		}
		boards := make([]any, 0)
		for _, raw := range asSlice(bv) {
			boards = append(boards, compactBoard(asMap(raw)))
		}
		m["boards"] = boards
		compact["boards"] = boards
	}
	return a.out(m, compact)
}

func validFilter(v string) bool {
	switch v {
	case "open", "closed", "all":
		return true
	}
	return false
}

func runBoardLs(a *App, pos []string) error {
	filter := a.Flags.Str("filter")
	if !validFilter(filter) {
		return usageErr("invalid --filter "+quote(filter), "use open, closed or all")
	}
	v, err := a.Req("GET", "/members/me/boards", query("filter", filter, "fields", "id,name,desc,closed,url,shortUrl,dateLastActivity,prefs"))
	if err != nil {
		return err
	}
	items := asSlice(v)
	total := len(items)
	items = applyLimit(a, items)
	linked := ""
	if a.LinkErr == nil {
		linked = a.Link.Board
	}
	return a.outList(items, func(raw any) map[string]any {
		row := compactBoard(asMap(raw))
		if isLinkedBoard(linked, asMap(raw)) {
			row["linked"] = true
		}
		return row
	}, total)
}

func isLinkedBoard(ref string, board map[string]any) bool {
	if ref == "" {
		return false
	}
	ref = strings.ToLower(ref)
	for _, key := range []string{"id", "name", "shortLink"} {
		if strings.ToLower(asString(board[key])) == ref {
			return true
		}
	}
	return false
}

func runBoardGet(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
	if err != nil {
		return err
	}
	id := asString(b["id"])
	v, err := a.Req("GET", "/boards/"+url.PathEscape(id), query(
		"fields", "id,name,desc,closed,url,shortUrl,dateLastActivity,prefs,idOrganization",
		"members", "all", "member_fields", "id,username,fullName",
		"labels", "all", "lists", "open", "list_fields", "id,name,pos,closed",
	))
	if err != nil {
		return err
	}
	board := asMap(v)
	compact := compactBoard(board)
	compact["members"] = compactMembers(asSlice(board["members"]))
	compact["labels"] = compactLabels(asSlice(board["labels"]))
	lists := make([]any, 0)
	for _, l := range asSlice(board["lists"]) {
		lists = append(lists, compactList(asMap(l)))
	}
	compact["lists"] = lists
	return a.out(board, compact)
}

func runBoardCreate(a *App, pos []string) error {
	name := joinArgs(pos)
	if name == "" {
		return usageErr("board name is required", "usage: trello-cli board create <name>")
	}
	permission := a.Flags.Str("permission")
	if permission != "private" && permission != "org" && permission != "public" {
		return usageErr("invalid --permission "+quote(permission), "use private, org or public")
	}
	body := map[string]any{
		"name":                  name,
		"defaultLists":          false,
		"prefs_permissionLevel": permission,
	}
	if a.Flags.Has("desc") {
		body["desc"] = a.Flags.Str("desc")
	}
	if org := a.Flags.Str("org"); org != "" {
		id, err := a.resolveOrg(org)
		if err != nil {
			return err
		}
		body["idOrganization"] = id
	}
	listNames := splitCSV(a.Flags.Str("lists"))
	if a.Flags.Bool("dry-run") {
		reqs := []any{map[string]any{"method": "POST", "path": "/boards", "body": body}}
		for _, listName := range listNames {
			reqs = append(reqs, map[string]any{
				"method": "POST", "path": "/lists",
				"body": map[string]any{"name": listName, "idBoard": "<new-board-id>", "pos": "bottom"},
			})
		}
		return a.emit(map[string]any{"dry_run": true, "requests": reqs})
	}
	v, err := a.Write("POST", "/boards", nil, body)
	if err != nil {
		return err
	}
	board := asMap(v)
	compact := compactBoard(board)
	createdLists := make([]any, 0)
	for _, listName := range listNames {
		lv, err := a.Write("POST", "/lists", nil, map[string]any{
			"name": listName, "idBoard": asString(board["id"]), "pos": "bottom",
		})
		if err != nil {
			return err
		}
		createdLists = append(createdLists, compactList(asMap(lv)))
	}
	if len(createdLists) > 0 {
		compact["lists"] = createdLists
	}
	return a.out(board, compact)
}

func runBoardUpdate(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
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
	if a.Flags.Has("desc") {
		body["desc"] = a.Flags.Str("desc")
	}
	if a.Flags.Has("closed") {
		body["closed"] = a.Flags.Bool("closed")
	}
	if a.Flags.Has("permission") {
		permission := a.Flags.Str("permission")
		if permission != "private" && permission != "org" && permission != "public" {
			return usageErr("invalid --permission "+quote(permission), "use private, org or public")
		}
		body["prefs_permissionLevel"] = permission
	}
	if len(body) == 0 {
		return usageErr("nothing to update", "pass at least one of --name, --desc, --closed, --permission")
	}
	v, err := a.Write("PUT", "/boards/"+url.PathEscape(asString(b["id"])), nil, body)
	if err != nil {
		return err
	}
	return a.out(v, compactBoard(asMap(v)))
}

func runBoardRm(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
	if err != nil {
		return err
	}
	id := asString(b["id"])
	if a.Flags.Bool("dry-run") {
		reqs := []any{
			map[string]any{"method": "PUT", "path": "/boards/" + id, "body": map[string]any{"closed": true}},
			map[string]any{"method": "DELETE", "path": "/boards/" + id},
		}
		return a.emit(map[string]any{"dry_run": true, "requests": reqs})
	}
	if err := requireYes(a); err != nil {
		return err
	}
	if closed, _ := b["closed"].(bool); !closed {
		if _, err := a.Req("PUT", "/boards/"+url.PathEscape(id), nil, map[string]any{"closed": true}); err != nil {
			return err
		}
	}
	if _, err := a.Req("DELETE", "/boards/"+url.PathEscape(id), nil, nil); err != nil {
		return err
	}
	return a.emit(map[string]any{"deleted": true, "id": id, "type": "board"})
}

func runBoardMembers(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
	if err != nil {
		return err
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(asString(b["id"]))+"/members", query("fields", "id,username,fullName"))
	if err != nil {
		return err
	}
	items := asSlice(v)
	total := len(items)
	return a.outList(applyLimit(a, items), func(raw any) map[string]any { return compactMember(asMap(raw)) }, total)
}

func runBoardLabels(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
	if err != nil {
		return err
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(asString(b["id"]))+"/labels", query("fields", "id,name,color", "limit", "1000"))
	if err != nil {
		return err
	}
	items := asSlice(v)
	total := len(items)
	return a.outList(applyLimit(a, items), func(raw any) map[string]any { return compactLabel(asMap(raw)) }, total)
}

func runBoardActivity(a *App, pos []string) error {
	b, err := a.resolveBoard(pos[0])
	if err != nil {
		return err
	}
	limit := a.Flags.Int("limit")
	apiLimit := limit
	if apiLimit <= 0 || apiLimit > 1000 {
		apiLimit = 1000
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(asString(b["id"]))+"/actions", query(
		"filter", a.Flags.Str("filter"),
		"limit", fmt.Sprint(apiLimit),
		"fields", "id,date,type,data",
		"memberCreator", "true", "memberCreator_fields", "id,username,fullName",
	))
	if err != nil {
		return err
	}
	items := asSlice(v)
	total := len(items)
	return a.outList(applyLimit(a, items), func(raw any) map[string]any { return compactAction(asMap(raw)) }, total)
}

func (a *App) resolveOrg(ref string) (string, error) {
	if looksLikeID(ref) {
		return ref, nil
	}
	v, err := a.Req("GET", "/members/me/organizations", query("fields", "id,name,displayName"))
	if err != nil {
		return "", err
	}
	org, err := pickOne(ref, mapsOf(asSlice(v)), "displayName", []string{"id", "name"}, "organization")
	if err != nil {
		return "", err
	}
	return asString(org["id"]), nil
}
