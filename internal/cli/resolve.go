package cli

import (
	"errors"
	"net/url"
	"sort"
	"strings"
)

func query(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

func looksLikeID(s string) bool {
	if len(s) == 24 {
		for _, r := range s {
			if !isHex(r) {
				return false
			}
		}
		return true
	}
	if len(s) == 8 {
		for _, r := range s {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
				return false
			}
		}
		return true
	}
	return false
}

func isHex(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
}

func mapsOf(items []any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func isNotFound(err error) bool {
	var ce *CodedError
	return errors.As(err, &ce) && ce.Code == "not_found"
}

func pickOne(ref string, items []map[string]any, nameField string, idFields []string, kind string) (map[string]any, error) {
	var byID, byExact, byPrefix, bySub []map[string]any
	for _, it := range items {
		matchedID := false
		for _, f := range idFields {
			if strings.EqualFold(asString(it[f]), ref) && ref != "" {
				matchedID = true
				break
			}
		}
		if matchedID {
			byID = appendUnique(byID, it)
			continue
		}
		name := asString(it[nameField])
		if name == "" {
			continue
		}
		switch {
		case strings.EqualFold(name, ref):
			byExact = appendUnique(byExact, it)
		case strings.HasPrefix(strings.ToLower(name), strings.ToLower(ref)):
			byPrefix = appendUnique(byPrefix, it)
		case strings.Contains(strings.ToLower(name), strings.ToLower(ref)):
			bySub = appendUnique(bySub, it)
		}
	}
	for _, tier := range [][]map[string]any{byID, byExact, byPrefix, bySub} {
		switch len(tier) {
		case 0:
			continue
		case 1:
			return tier[0], nil
		default:
			sort.SliceStable(tier, func(i, j int) bool {
				return strings.ToLower(asString(tier[i][nameField])) < strings.ToLower(asString(tier[j][nameField]))
			})
			return nil, ambiguousErr("ambiguous "+kind+" name "+quote(ref), candidateList(tier, 20))
		}
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		if n := asString(it[nameField]); n != "" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) > 25 {
		names = names[:25]
	}
	return nil, &CodedError{
		Code:    "not_found",
		Message: kind + " not found: " + quote(ref),
		Hint:    "run the matching ls command, or pass an id",
		Exit:    exitNotFound,
		Details: map[string]any{"available": names},
	}
}

func appendUnique(list []map[string]any, item map[string]any) []map[string]any {
	id := asString(item["id"])
	for _, x := range list {
		if asString(x["id"]) == id {
			return list
		}
	}
	return append(list, item)
}

func candidateList(items []map[string]any, max int) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for i, it := range items {
		if i >= max {
			break
		}
		c := map[string]any{"id": asString(it["id"]), "name": asString(it["name"])}
		if v := asString(it["username"]); v != "" {
			c["username"] = v
		}
		out = append(out, c)
	}
	return out
}

func quote(s string) string {
	return "\"" + s + "\""
}

func (a *App) resolveBoard(ref string) (map[string]any, error) {
	if ref == "" {
		r, _, err := a.boardDefaultSource()
		if err != nil {
			return nil, err
		}
		ref = r
	}
	if ref == "" {
		return nil, usageErr("no board specified", "pass a board id, shortLink or name, set --board / TRELLO_CLI_BOARD, or run: trello-cli link <board>")
	}
	if b, ok := a.boardCache[ref]; ok {
		return b, nil
	}
	if looksLikeID(ref) {
		v, err := a.Req("GET", "/boards/"+url.PathEscape(ref), query("fields", "id,name,desc,closed,url,shortUrl,dateLastActivity,prefs,idOrganization"))
		if err == nil {
			return a.cacheBoard(asMap(v)), nil
		}
		if !isNotFound(err) {
			return nil, err
		}
	}
	v, err := a.Req("GET", "/members/me/boards", query("filter", "all", "fields", "id,name,closed,url,shortUrl,dateLastActivity"))
	if err != nil {
		return nil, err
	}
	b, err := pickOne(ref, mapsOf(asSlice(v)), "name", []string{"id", "shortLink"}, "board")
	if err != nil {
		return nil, err
	}
	return a.cacheBoard(b), nil
}

func (a *App) cacheBoard(b map[string]any) map[string]any {
	id := asString(b["id"])
	if id == "" {
		return b
	}
	a.boardCache[id] = b
	if sl := asString(b["shortUrl"]); sl != "" {
		if u, err := url.Parse(sl); err == nil {
			parts := strings.Split(strings.TrimPrefix(u.Path, "/b/"), "/")
			if len(parts) > 0 && parts[0] != "" {
				a.boardCache[parts[0]] = b
			}
		}
	}
	if a.BoardID == "" {
		a.BoardID = id
	}
	return b
}

func (a *App) boardLists(boardID, filter string) ([]map[string]any, error) {
	v, err := a.Req("GET", "/boards/"+url.PathEscape(boardID)+"/lists", query("fields", "id,name,idBoard,pos,closed", "filter", filter))
	if err != nil {
		return nil, err
	}
	return mapsOf(asSlice(v)), nil
}

func (a *App) resolveList(ref string) (map[string]any, error) {
	if ref == "" {
		return nil, usageErr("no list specified", "pass a list id or name")
	}
	idLike := looksLikeID(ref)
	if idLike {
		v, err := a.Req("GET", "/lists/"+url.PathEscape(ref), query("fields", "id,name,idBoard,pos,closed"))
		if err == nil {
			return asMap(v), nil
		}
		if !isNotFound(err) {
			return nil, err
		}
	}
	boardRef := a.BoardID
	if boardRef == "" {
		r, _, err := a.boardDefaultSource()
		if err != nil {
			return nil, err
		}
		boardRef = r
	}
	if boardRef == "" {
		if idLike {
			return nil, notFoundErr("list not found: "+quote(ref), "run 'trello-cli list ls <board>' to see list ids")
		}
		return nil, usageErr("a list name needs a board context", "pass --board <board>, use a list id, or run: trello-cli link <board>")
	}
	board, err := a.resolveBoard(boardRef)
	if err != nil {
		return nil, err
	}
	lists, err := a.boardLists(asString(board["id"]), "all")
	if err != nil {
		return nil, err
	}
	return pickOne(ref, lists, "name", []string{"id"}, "list")
}

func (a *App) resolveCard(ref string) (map[string]any, error) {
	if ref == "" {
		return nil, usageErr("no card specified", "pass a card id or name")
	}
	idLike := looksLikeID(ref)
	if idLike {
		v, err := a.Req("GET", "/cards/"+url.PathEscape(ref), query("fields", "id,name,idBoard,idList,closed,desc"))
		if err == nil {
			return asMap(v), nil
		}
		if !isNotFound(err) {
			return nil, err
		}
	}
	boardRef := a.BoardID
	if boardRef == "" {
		r, _, err := a.boardDefaultSource()
		if err != nil {
			return nil, err
		}
		boardRef = r
	}
	if boardRef == "" {
		if idLike {
			return nil, notFoundErr("card not found: "+quote(ref), "run 'trello-cli card ls <board>' to see card ids")
		}
		return nil, usageErr("a card name needs a board context", "pass --board <board>, use a card id, or run: trello-cli link <board>")
	}
	board, err := a.resolveBoard(boardRef)
	if err != nil {
		return nil, err
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(asString(board["id"]))+"/cards", query("fields", "id,name,idBoard,idList,closed,desc", "filter", "all"))
	if err != nil {
		return nil, err
	}
	return pickOne(ref, mapsOf(asSlice(v)), "name", []string{"id"}, "card")
}

func (a *App) resolveMember(ref string) (map[string]any, error) {
	if ref == "" {
		return nil, usageErr("no member specified", "pass a username, full name or id")
	}
	v, err := a.Req("GET", "/members/"+url.PathEscape(ref), query("fields", "id,username,fullName"))
	if err == nil {
		return asMap(v), nil
	}
	if !isNotFound(err) {
		return nil, err
	}
	boardRef := a.BoardID
	if boardRef == "" {
		r, _, err := a.boardDefaultSource()
		if err != nil {
			return nil, err
		}
		boardRef = r
	}
	if boardRef == "" {
		return nil, usageErr("a member name needs a board context", "pass --board <board>, use a Trello username, or run: trello-cli link <board>")
	}
	board, err := a.resolveBoard(boardRef)
	if err != nil {
		return nil, err
	}
	members, err := a.boardMembers(asString(board["id"]))
	if err != nil {
		return nil, err
	}
	return pickOne(ref, members, "fullName", []string{"id", "username"}, "member")
}

func (a *App) resolveLabel(ref string) (map[string]any, error) {
	if ref == "" {
		return nil, usageErr("no label specified", "pass a label name, color or id")
	}
	boardRef := a.BoardID
	if boardRef == "" {
		r, _, err := a.boardDefaultSource()
		if err != nil {
			return nil, err
		}
		boardRef = r
	}
	if boardRef == "" {
		return nil, usageErr("a label needs a board context", "pass --board <board>, use a label id, or run: trello-cli link <board>")
	}
	board, err := a.resolveBoard(boardRef)
	if err != nil {
		return nil, err
	}
	labels, err := a.boardLabels(asString(board["id"]))
	if err != nil {
		return nil, err
	}
	label, err := pickOne(ref, labels, "name", []string{"id"}, "label")
	if err == nil {
		return label, nil
	}
	var ce *CodedError
	if errors.As(err, &ce) && ce.Code == "not_found" {
		var byColor []map[string]any
		for _, l := range labels {
			if strings.EqualFold(asString(l["color"]), ref) {
				byColor = append(byColor, l)
			}
		}
		if len(byColor) == 1 {
			return byColor[0], nil
		}
		if len(byColor) > 1 {
			return nil, ambiguousErr("ambiguous label color "+quote(ref), candidateList(byColor, 20))
		}
	}
	return nil, err
}

func (a *App) boardLabels(boardID string) ([]map[string]any, error) {
	if v, ok := a.labelCache[boardID]; ok {
		return v, nil
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(boardID)+"/labels", query("fields", "id,name,color", "limit", "1000"))
	if err != nil {
		return nil, err
	}
	labels := mapsOf(asSlice(v))
	a.labelCache[boardID] = labels
	return labels, nil
}

func (a *App) boardMembers(boardID string) ([]map[string]any, error) {
	if v, ok := a.memberCache[boardID]; ok {
		return v, nil
	}
	v, err := a.Req("GET", "/boards/"+url.PathEscape(boardID)+"/members", query("fields", "id,username,fullName"))
	if err != nil {
		return nil, err
	}
	members := mapsOf(asSlice(v))
	a.memberCache[boardID] = members
	return members, nil
}

func (a *App) decorateCard(c map[string]any) map[string]any {
	boardID := asString(c["idBoard"])
	if boardID == "" {
		boardID = a.BoardID
	}
	if _, ok := c["labels"].([]any); !ok {
		if ids, ok := c["idLabels"].([]any); ok && len(ids) > 0 {
			labels, err := a.boardLabels(boardID)
			if err == nil {
				byID := map[string]map[string]any{}
				for _, l := range labels {
					byID[asString(l["id"])] = l
				}
				var expanded []any
				for _, id := range ids {
					if l, ok := byID[asString(id)]; ok {
						expanded = append(expanded, l)
					}
				}
				c["labels"] = expanded
			}
		}
	}
	if _, ok := c["members"].([]any); !ok {
		if ids, ok := c["idMembers"].([]any); ok && len(ids) > 0 {
			members, err := a.boardMembers(boardID)
			if err == nil {
				byID := map[string]map[string]any{}
				for _, m := range members {
					byID[asString(m["id"])] = m
				}
				var expanded []any
				for _, id := range ids {
					if m, ok := byID[asString(id)]; ok {
						expanded = append(expanded, m)
					}
				}
				c["members"] = expanded
			}
		}
	}
	return c
}
