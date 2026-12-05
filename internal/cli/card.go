package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"
)

type cardFilters struct {
	closed   string
	labelID  string
	memberID string
	due      string
	search   string
}

func runCardLs(a *App, pos []string) error {
	filter := a.Flags.Str("filter")
	if !validFilter(filter) {
		return usageErr("invalid --filter "+quote(filter), "use open, closed or all")
	}
	var boardID string
	if len(pos) == 1 {
		b, err := a.resolveBoard(pos[0])
		if err != nil {
			return err
		}
		boardID = asString(b["id"])
		a.BoardID = boardID
	} else {
		ref, _, err := a.boardDefaultSource()
		if err != nil {
			return err
		}
		if ref != "" {
			b, err := a.resolveBoard(ref)
			if err != nil {
				return err
			}
			boardID = asString(b["id"])
			a.BoardID = boardID
		}
	}

	var raw []any
	if listRef := a.Flags.Str("list"); listRef != "" {
		l, err := a.resolveList(listRef)
		if err != nil {
			return err
		}
		if b := asString(l["idBoard"]); b != "" {
			boardID = b
			a.BoardID = b
		}
		v, err := a.Req("GET", "/lists/"+url.PathEscape(asString(l["id"]))+"/cards", query("fields", "all"))
		if err != nil {
			return err
		}
		raw = asSlice(v)
	} else {
		if boardID == "" {
			return usageErr("no board specified", "pass a board, set --board / TRELLO_CLI_BOARD, or run: trello-cli link <board>")
		}
		v, err := a.Req("GET", "/boards/"+url.PathEscape(boardID)+"/cards", query("fields", "all", "filter", "all"))
		if err != nil {
			return err
		}
		raw = asSlice(v)
	}

	f := cardFilters{closed: filter, due: a.Flags.Str("due"), search: a.Flags.Str("search")}
	if f.due != "" && !validDueFilter(f.due) {
		return usageErr("invalid --due "+quote(f.due), "use none, overdue, today, upcoming or YYYY-MM-DD")
	}
	if ref := a.Flags.Str("label"); ref != "" {
		l, err := a.resolveLabel(ref)
		if err != nil {
			return err
		}
		f.labelID = asString(l["id"])
	}
	if ref := a.Flags.Str("member"); ref != "" {
		m, err := a.resolveMember(ref)
		if err != nil {
			return err
		}
		f.memberID = asString(m["id"])
	}

	cards := make([]any, 0, len(raw))
	for _, r := range raw {
		c := a.decorateCard(asMap(r))
		if matchesCard(c, f) {
			cards = append(cards, c)
		}
	}
	total := len(cards)
	return a.outList(applyLimit(a, cards), func(item any) map[string]any { return compactCard(asMap(item), false) }, total)
}

func matchesCard(c map[string]any, f cardFilters) bool {
	closed, _ := c["closed"].(bool)
	switch f.closed {
	case "open":
		if closed {
			return false
		}
	case "closed":
		if !closed {
			return false
		}
	}
	if f.labelID != "" && !hasCardLabel(c, f.labelID) {
		return false
	}
	if f.memberID != "" && !hasCardMember(c, f.memberID) {
		return false
	}
	if !matchesDue(c, f.due) {
		return false
	}
	if f.search != "" {
		hay := strings.ToLower(asString(c["name"]) + "\n" + asString(c["desc"]))
		if !strings.Contains(hay, strings.ToLower(f.search)) {
			return false
		}
	}
	return true
}

func hasCardLabel(c map[string]any, id string) bool {
	for _, raw := range asSlice(c["labels"]) {
		if asString(asMap(raw)["id"]) == id {
			return true
		}
	}
	for _, raw := range asSlice(c["idLabels"]) {
		if asString(raw) == id {
			return true
		}
	}
	return false
}

func hasCardMember(c map[string]any, id string) bool {
	for _, raw := range asSlice(c["members"]) {
		if asString(asMap(raw)["id"]) == id {
			return true
		}
	}
	for _, raw := range asSlice(c["idMembers"]) {
		if asString(raw) == id {
			return true
		}
	}
	return false
}

func validDueFilter(s string) bool {
	switch s {
	case "none", "overdue", "today", "upcoming":
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func matchesDue(c map[string]any, want string) bool {
	if want == "" {
		return true
	}
	due := asString(c["due"])
	if want == "none" {
		return due == ""
	}
	if due == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, due)
	if err != nil {
		return false
	}
	now := time.Now()
	switch want {
	case "overdue":
		if done, _ := c["dueComplete"].(bool); done {
			return false
		}
		return t.Before(now)
	case "upcoming":
		return t.After(now)
	case "today":
		ly, lm, ld := now.Date()
		ty, tm, td := t.Local().Date()
		return ly == ty && lm == tm && ld == td
	}
	if d, err := time.Parse("2006-01-02", want); err == nil {
		ty, tm, td := t.Local().Date()
		return d.Year() == ty && d.Month() == tm && d.Day() == td
	}
	return true
}

func runCardGet(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	qv := query(
		"fields", "all",
		"members", "true", "member_fields", "id,username,fullName",
		"checklists", "all", "checklist_fields", "all",
		"checkItems", "all", "checkItem_fields", "id,name,state,pos",
		"attachments", "true",
	)
	if a.Flags.Bool("actions") {
		qv.Set("actions", "all")
		qv.Set("actions_limit", fmt.Sprint(apiLimit(a, 100)))
	}
	v, err := a.Req("GET", "/cards/"+url.PathEscape(asString(c["id"])), qv)
	if err != nil {
		return err
	}
	card := a.decorateCard(asMap(v))
	compact := compactCard(card, true)
	if acts, ok := card["actions"].([]any); ok {
		compact["actions"] = compactActions(acts)
	}
	return a.out(card, compact)
}

func compactActions(items []any) []any {
	out := make([]any, 0, len(items))
	for _, raw := range items {
		out = append(out, compactAction(asMap(raw)))
	}
	return out
}

func runCardCreate(a *App, pos []string) error {
	listRef := a.Flags.Str("list")
	if listRef == "" {
		return usageErr("--list is required", "usage: trello-cli card create <name> --list <list>")
	}
	l, err := a.resolveList(listRef)
	if err != nil {
		return err
	}
	listID := asString(l["id"])
	boardID := asString(l["idBoard"])
	if boardID != "" {
		a.BoardID = boardID
	}

	var specs []map[string]any
	batch := a.Flags.Bool("stdin")
	if batch {
		if a.Flags.Has("name") || len(pos) > 0 {
			return usageErr("--stdin cannot be combined with a card name", "put the names in the JSON on stdin")
		}
		data, err := io.ReadAll(a.In)
		if err != nil {
			return &CodedError{Code: "usage", Message: "read stdin: " + err.Error(), Exit: exitUsage}
		}
		specs, err = parseCardSpecs(data)
		if err != nil {
			return err
		}
		if len(specs) == 0 {
			return usageErr("no cards on stdin", "send one JSON object per line, or a JSON array")
		}
	} else {
		name := a.Flags.Str("name")
		if name == "" {
			name = joinArgs(pos)
		}
		if strings.TrimSpace(name) == "" {
			return usageErr("card name is required", "pass a name, or use --stdin")
		}
		spec := map[string]any{"name": name}
		if a.Flags.Has("desc") {
			spec["desc"] = a.Flags.Str("desc")
		}
		if a.Flags.Has("due") {
			spec["due"] = a.Flags.Str("due")
		}
		if v := a.Flags.Str("labels"); v != "" {
			spec["labels"] = v
		}
		if v := a.Flags.Str("members"); v != "" {
			spec["members"] = v
		}
		spec["pos"] = a.Flags.Str("pos")
		specs = []map[string]any{spec}
	}

	bodies := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		body, err := a.buildCardBody(listID, spec)
		if err != nil {
			return err
		}
		bodies = append(bodies, body)
	}

	if a.Flags.Bool("dry-run") {
		reqs := make([]any, 0, len(bodies))
		for _, body := range bodies {
			reqs = append(reqs, map[string]any{"method": "POST", "path": "/cards", "body": body})
		}
		return a.emit(map[string]any{"dry_run": true, "requests": reqs})
	}

	results := make([]any, 0, len(bodies))
	for _, body := range bodies {
		if a.Flags.Bool("dedupe") {
			if existing, err := a.findOpenCard(listID, asString(body["name"])); err != nil {
				return err
			} else if existing != nil {
				out := compactCard(a.decorateCard(existing), false)
				out["deduped"] = true
				results = append(results, out)
				continue
			}
		}
		v, err := a.Req("POST", "/cards", nil, body)
		if err != nil {
			return err
		}
		results = append(results, compactCard(asMap(v), false))
	}
	if batch {
		return a.emit(results)
	}
	return a.emit(results[0])
}

func (a *App) buildCardBody(listID string, spec map[string]any) (map[string]any, error) {
	name := strings.TrimSpace(asString(spec["name"]))
	if name == "" {
		return nil, usageErr("card name is required", "each card needs a non-empty name")
	}
	body := map[string]any{"idList": listID, "name": name}
	if v, ok := spec["desc"]; ok {
		body["desc"] = asString(v)
	}
	if v, ok := spec["pos"]; ok {
		pos := asString(v)
		if pos == "" {
			pos = "bottom"
		}
		if err := validatePos(pos); err != nil {
			return nil, err
		}
		body["pos"] = pos
	}
	if v, ok := spec["due"]; ok {
		due, err := normalizeDue(asString(v))
		if err != nil {
			return nil, err
		}
		if due != "" {
			body["due"] = due
		}
	}
	if v, ok := spec["labels"]; ok {
		var ids []string
		for _, ref := range splitCSV(asString(v)) {
			label, err := a.resolveLabel(ref)
			if err != nil {
				return nil, err
			}
			ids = append(ids, asString(label["id"]))
		}
		if len(ids) > 0 {
			body["idLabels"] = strings.Join(ids, ",")
		}
	}
	if v, ok := spec["members"]; ok {
		var ids []string
		for _, ref := range splitCSV(asString(v)) {
			m, err := a.resolveMember(ref)
			if err != nil {
				return nil, err
			}
			ids = append(ids, asString(m["id"]))
		}
		if len(ids) > 0 {
			body["idMembers"] = strings.Join(ids, ",")
		}
	}
	return body, nil
}

func (a *App) findOpenCard(listID, name string) (map[string]any, error) {
	v, err := a.Req("GET", "/lists/"+url.PathEscape(listID)+"/cards", query("fields", "id,name,idList,idBoard,closed"))
	if err != nil {
		return nil, err
	}
	for _, raw := range asSlice(v) {
		c := asMap(raw)
		closed, _ := c["closed"].(bool)
		if !closed && strings.EqualFold(asString(c["name"]), name) {
			return c, nil
		}
	}
	return nil, nil
}

func parseCardSpecs(data []byte) ([]map[string]any, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, usageErr("empty stdin", "send one JSON object per line, or a JSON array")
	}
	var raw []any
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			return nil, usageErr("stdin is not valid JSON: "+err.Error(), "expected a JSON array or one object per line")
		}
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var item any
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				return nil, usageErr("stdin line is not valid JSON: "+err.Error(), "expected one object per line")
			}
			raw = append(raw, item)
		}
	}
	specs := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		switch t := item.(type) {
		case string:
			specs = append(specs, map[string]any{"name": t})
		case map[string]any:
			specs = append(specs, t)
		default:
			return nil, usageErr("stdin items must be strings or objects", "each item needs at least a name")
		}
	}
	return specs, nil
}

func runCardUpdate(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	body := map[string]any{}
	if a.Flags.Has("name") {
		name := strings.TrimSpace(a.Flags.Str("name"))
		if name == "" {
			return usageErr("--name cannot be empty", "omit the flag to keep the current name")
		}
		body["name"] = name
	}
	if a.Flags.Has("desc") {
		body["desc"] = a.Flags.Str("desc")
	}
	if a.Flags.Has("due") {
		due, err := normalizeDue(a.Flags.Str("due"))
		if err != nil {
			return err
		}
		body["due"] = due
	}
	if a.Flags.Has("due-complete") {
		body["dueComplete"] = a.Flags.Bool("due-complete")
	}
	if a.Flags.Has("closed") {
		body["closed"] = a.Flags.Bool("closed")
	}
	if a.Flags.Has("pos") {
		if err := validatePos(a.Flags.Str("pos")); err != nil {
			return err
		}
		body["pos"] = a.Flags.Str("pos")
	}
	if len(body) == 0 {
		return usageErr("nothing to update", "pass at least one field flag")
	}
	v, err := a.Write("PUT", "/cards/"+url.PathEscape(asString(c["id"])), nil, body)
	if err != nil {
		return err
	}
	return a.out(v, compactCard(asMap(v), false))
}

func runCardMove(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	l, err := a.resolveList(a.Flags.Str("list"))
	if err != nil {
		return err
	}
	if err := validatePos(a.Flags.Str("pos")); err != nil {
		return err
	}
	v, err := a.Write("PUT", "/cards/"+url.PathEscape(asString(c["id"])), nil, map[string]any{
		"idList": asString(l["id"]),
		"pos":    a.Flags.Str("pos"),
	})
	if err != nil {
		return err
	}
	return a.out(v, compactCard(asMap(v), false))
}

func runCardArchive(a *App, pos []string) error { return setCardClosed(a, pos[0], true) }

func runCardUnarchive(a *App, pos []string) error { return setCardClosed(a, pos[0], false) }

func setCardClosed(a *App, ref string, closed bool) error {
	c, err := a.resolveCard(ref)
	if err != nil {
		return err
	}
	v, err := a.Write("PUT", "/cards/"+url.PathEscape(asString(c["id"])), nil, map[string]any{"closed": closed})
	if err != nil {
		return err
	}
	return a.out(v, compactCard(asMap(v), false))
}

func runCardRm(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	if !a.Flags.Bool("dry-run") {
		if err := requireYes(a); err != nil {
			return err
		}
	}
	if _, err := a.Write("DELETE", "/cards/"+url.PathEscape(asString(c["id"])), nil, nil); err != nil {
		return err
	}
	return a.emit(map[string]any{"deleted": true, "id": asString(c["id"]), "type": "card"})
}

func runCardComment(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	text := a.Flags.Str("text")
	if !a.Flags.Has("text") && len(pos) > 1 {
		text = joinArgs(pos[1:])
	}
	if a.Flags.Bool("stdin") {
		data, err := io.ReadAll(a.In)
		if err != nil {
			return &CodedError{Code: "usage", Message: "read stdin: " + err.Error(), Exit: exitUsage}
		}
		text = string(data)
	}
	if strings.TrimSpace(text) == "" {
		return usageErr("comment text is required", "pass words after the card, --text <value>, or --stdin")
	}
	v, err := a.Write("POST", "/cards/"+url.PathEscape(asString(c["id"]))+"/actions/comments", nil, map[string]any{"text": text})
	if err != nil {
		return err
	}
	return a.out(v, compactAction(asMap(v)))
}

func runCardComments(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	v, err := a.Req("GET", "/cards/"+url.PathEscape(asString(c["id"]))+"/actions", query(
		"filter", "commentCard",
		"limit", fmt.Sprint(apiLimit(a, 1000)),
		"fields", "id,date,type,data",
		"memberCreator", "true", "memberCreator_fields", "id,username,fullName",
	))
	if err != nil {
		return err
	}
	items := asSlice(v)
	sort.SliceStable(items, func(i, j int) bool {
		return asString(asMap(items[i])["date"]) < asString(asMap(items[j])["date"])
	})
	total := len(items)
	return a.outList(applyLimit(a, items), func(raw any) map[string]any { return compactAction(asMap(raw)) }, total)
}

func runChecklistAdd(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	name := strings.TrimSpace(joinArgs(pos[1:]))
	if name == "" {
		return usageErr("checklist name is required", "usage: trello-cli card checklist add <card> <name> [--items a,b]")
	}
	cardID := asString(c["id"])
	if a.Flags.Bool("dedupe") {
		v, err := a.Req("GET", "/cards/"+url.PathEscape(cardID)+"/checklists", query(
			"fields", "id,name", "checkItems", "all", "checkItem_fields", "id,name,state",
		))
		if err != nil {
			return err
		}
		for _, raw := range asSlice(v) {
			cl := asMap(raw)
			if strings.EqualFold(asString(cl["name"]), name) {
				out := compactChecklist(cl)
				out["deduped"] = true
				return a.emit(out)
			}
		}
	}
	if a.Flags.Bool("dry-run") {
		reqs := []any{map[string]any{
			"method": "POST", "path": "/cards/" + cardID + "/checklists",
			"body": map[string]any{"name": name},
		}}
		for _, itemName := range splitCSV(a.Flags.Str("items")) {
			reqs = append(reqs, map[string]any{
				"method": "POST", "path": "/checklists/<new-checklist-id>/checkItems",
				"body": map[string]any{"name": itemName, "pos": "bottom"},
			})
		}
		return a.emit(map[string]any{"dry_run": true, "requests": reqs})
	}
	v, err := a.Write("POST", "/cards/"+url.PathEscape(cardID)+"/checklists", nil, map[string]any{"name": name})
	if err != nil {
		return err
	}
	cl := asMap(v)
	items := make([]any, 0)
	for _, itemName := range splitCSV(a.Flags.Str("items")) {
		iv, err := a.Write("POST", "/checklists/"+url.PathEscape(asString(cl["id"]))+"/checkItems", nil, map[string]any{"name": itemName, "pos": "bottom"})
		if err != nil {
			return err
		}
		items = append(items, asMap(iv))
	}
	cl["checkItems"] = items
	return a.out(cl, compactChecklist(cl))
}

func runCardCheck(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	want := strings.TrimSpace(joinArgs(pos[1:]))
	if want == "" {
		return usageErr("checklist item is required", "usage: trello-cli card check <card> <item>")
	}
	cardID := asString(c["id"])
	v, err := a.Req("GET", "/cards/"+url.PathEscape(cardID)+"/checklists", query(
		"fields", "id,name", "checkItems", "all", "checkItem_fields", "id,name,state,pos",
	))
	if err != nil {
		return err
	}
	type itemRef struct {
		item      map[string]any
		checklist map[string]any
	}
	var refs []itemRef
	for _, rawCL := range asSlice(v) {
		cl := asMap(rawCL)
		for _, rawItem := range asSlice(cl["checkItems"]) {
			refs = append(refs, itemRef{item: asMap(rawItem), checklist: cl})
		}
	}
	var chosen *itemRef
	for i := range refs {
		if asString(refs[i].item["id"]) == want {
			chosen = &refs[i]
			break
		}
	}
	if chosen == nil {
		var exact, prefix, sub []itemRef
		for _, r := range refs {
			n := asString(r.item["name"])
			switch {
			case strings.EqualFold(n, want):
				exact = append(exact, r)
			case strings.HasPrefix(strings.ToLower(n), strings.ToLower(want)):
				prefix = append(prefix, r)
			case strings.Contains(strings.ToLower(n), strings.ToLower(want)):
				sub = append(sub, r)
			}
		}
		for _, tier := range [][]itemRef{exact, prefix, sub} {
			if len(tier) == 1 {
				chosen = &tier[0]
				break
			}
			if len(tier) > 1 {
				candidates := make([]map[string]any, 0, len(tier))
				for _, r := range tier {
					candidates = append(candidates, map[string]any{
						"id":        asString(r.item["id"]),
						"name":      asString(r.item["name"]),
						"checklist": asString(r.checklist["name"]),
					})
				}
				return ambiguousErr("ambiguous checklist item "+quote(want), candidates)
			}
		}
	}
	if chosen == nil {
		return notFoundErr("checklist item not found: "+quote(want), "run 'trello-cli card get <card>' to see checklist items")
	}
	state := "complete"
	if !a.Flags.Bool("done") {
		state = "incomplete"
	}
	itemID := asString(chosen.item["id"])
	out, err := a.Write("PUT", "/cards/"+url.PathEscape(cardID)+"/checkItem/"+url.PathEscape(itemID), nil, map[string]any{"state": state})
	if err != nil {
		return err
	}
	result := asMap(out)
	compact := map[string]any{
		"id":        asString(result["id"]),
		"name":      asString(result["name"]),
		"state":     asString(result["state"]),
		"checklist": map[string]any{"id": asString(chosen.checklist["id"]), "name": asString(chosen.checklist["name"])},
	}
	return a.out(result, compact)
}

func runCardAttach(a *App, pos []string) error {
	rawURL := strings.TrimSpace(pos[1])
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return usageErr("invalid attachment URL "+quote(rawURL), "only http and https URLs are supported")
	}
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	body := map[string]any{"url": rawURL}
	if a.Flags.Has("name") {
		body["name"] = a.Flags.Str("name")
	}
	v, err := a.Write("POST", "/cards/"+url.PathEscape(asString(c["id"]))+"/attachments", nil, body)
	if err != nil {
		return err
	}
	return a.out(v, compactAttachment(asMap(v)))
}

func runCardLabelAdd(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	setCardBoard(a, c)
	label, err := a.resolveLabel(joinArgs(pos[1:]))
	if err != nil {
		return err
	}
	v, err := a.Write("POST", "/cards/"+url.PathEscape(asString(c["id"]))+"/idLabels", nil, map[string]any{"value": asString(label["id"])})
	if err != nil {
		return err
	}
	return a.out(v, compactLabel(label))
}

func runCardLabelRm(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	setCardBoard(a, c)
	label, err := a.resolveLabel(joinArgs(pos[1:]))
	if err != nil {
		return err
	}
	if _, err := a.Write("DELETE", "/cards/"+url.PathEscape(asString(c["id"]))+"/idLabels/"+url.PathEscape(asString(label["id"])), nil, nil); err != nil {
		return err
	}
	out := compactLabel(label)
	out["removed"] = true
	return a.emit(out)
}

func runCardMemberAdd(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	setCardBoard(a, c)
	member, err := a.resolveMember(joinArgs(pos[1:]))
	if err != nil {
		return err
	}
	v, err := a.Write("POST", "/cards/"+url.PathEscape(asString(c["id"]))+"/idMembers", nil, map[string]any{"value": asString(member["id"])})
	if err != nil {
		return err
	}
	return a.out(v, compactMember(member))
}

func runCardMemberRm(a *App, pos []string) error {
	c, err := a.resolveCard(pos[0])
	if err != nil {
		return err
	}
	setCardBoard(a, c)
	member, err := a.resolveMember(joinArgs(pos[1:]))
	if err != nil {
		return err
	}
	if _, err := a.Write("DELETE", "/cards/"+url.PathEscape(asString(c["id"]))+"/idMembers/"+url.PathEscape(asString(member["id"])), nil, nil); err != nil {
		return err
	}
	out := compactMember(member)
	out["removed"] = true
	return a.emit(out)
}

func setCardBoard(a *App, c map[string]any) {
	if id := asString(c["idBoard"]); id != "" {
		a.BoardID = id
	}
}

func normalizeDue(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format("2006-01-02T15:04:05.000Z"), nil
	}
	if t, err := time.Parse("2006-01-02T15:04", s); err == nil {
		return t.UTC().Format("2006-01-02T15:04:05.000Z"), nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		t = time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC)
		return t.Format("2006-01-02T15:04:05.000Z"), nil
	}
	return "", usageErr("invalid due date "+quote(raw), "use YYYY-MM-DD or RFC3339, e.g. 2026-12-10")
}
