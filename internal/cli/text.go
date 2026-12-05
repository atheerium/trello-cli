package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func renderText(v any) string {
	switch t := v.(type) {
	case map[string]any:
		if board, ok := t["board"].(map[string]any); ok {
			if lists, ok := t["lists"].([]any); ok {
				return renderSnapshotText(board, lists, t)
			}
		}
		if items, ok := t["items"].([]any); ok {
			return renderItemsText(items)
		}
		if _, ok := t["checks"].([]any); ok {
			return renderChecksText(t)
		}
		if _, ok := t["query"]; ok {
			return renderSearchText(t)
		}
		if _, ok := t["url"]; ok && t["id"] == nil && asString(t["name"]) == "" {
			if u, ok := t["url"].(string); ok {
				return u + "\n"
			}
		}
		return renderObjectText(t)
	case []any:
		return renderItemsText(t)
	default:
		return fmt.Sprintf("%v\n", v)
	}
}

func renderItemsText(items []any) string {
	var b strings.Builder
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			fmt.Fprintf(&b, "  %v\n", raw)
			continue
		}
		name := asString(m["name"])
		if _, ok := m["cards"]; ok && name != "" {
			fmt.Fprintf(&b, "  %s  [%s]\n", name, asString(m["id"]))
			continue
		}
		if u := asString(m["username"]); u != "" {
			fmt.Fprintf(&b, "  @%s  %s  [%s]\n", u, asString(m["fullName"]), asString(m["id"]))
			continue
		}
		if typ := asString(m["type"]); typ != "" {
			line := "  " + typ
			if cardName := asString(asMap(m["card"])["name"]); cardName != "" {
				line += "  " + cardName
			}
			if author := asString(asMap(m["author"])["username"]); author != "" {
				line += "  @" + author
			}
			if id := asString(m["id"]); id != "" {
				line += "  [" + id + "]"
			}
			b.WriteString(line + "\n")
			continue
		}
		if name == "" {
			name = asString(m["text"])
		}
		if name == "" {
			name = asString(m["type"])
		}
		line := "  " + name
		if id := asString(m["id"]); id != "" {
			line += "  [" + id + "]"
		}
		var extras []string
		if due := asString(m["due"]); due != "" {
			extras = append(extras, "due="+due)
		}
		if labels, ok := m["labels"].([]any); ok && len(labels) > 0 {
			var names []string
			for _, l := range labels {
				lm := asMap(l)
				n := asString(lm["name"])
				if n == "" {
					n = asString(lm["color"])
				}
				if n != "" {
					names = append(names, "#"+n)
				}
			}
			if len(names) > 0 {
				extras = append(extras, strings.Join(names, " "))
			}
		}
		if members, ok := m["members"].([]any); ok && len(members) > 0 {
			var names []string
			for _, mm := range members {
				if u := asString(asMap(mm)["username"]); u != "" {
					names = append(names, "@"+u)
				}
			}
			if len(names) > 0 {
				extras = append(extras, strings.Join(names, " "))
			}
		}
		if len(extras) > 0 {
			line += "  " + strings.Join(extras, "  ")
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func renderObjectText(m map[string]any) string {
	if _, ok := m["checklists"].([]any); ok {
		return renderCardText(m)
	}
	var b strings.Builder
	for _, k := range sortedKeys(m) {
		v := m[k]
		switch t := v.(type) {
		case string:
			if t != "" {
				fmt.Fprintf(&b, "%s: %s\n", k, t)
			}
		case bool, float64, int, nil:
			fmt.Fprintf(&b, "%s: %v\n", k, t)
		default:
			data, err := json.Marshal(t)
			if err == nil {
				fmt.Fprintf(&b, "%s: %s\n", k, data)
			}
		}
	}
	return b.String()
}

func renderCardText(m map[string]any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", asString(m["name"]))
	fmt.Fprintf(&b, "  id: %s\n", asString(m["id"]))
	if v := asString(m["idList"]); v != "" {
		fmt.Fprintf(&b, "  list: %s\n", v)
	}
	closed, _ := m["closed"].(bool)
	fmt.Fprintf(&b, "  closed: %v\n", closed)
	if due := asString(m["due"]); due != "" {
		fmt.Fprintf(&b, "  due: %s\n", due)
	}
	if labels, ok := m["labels"].([]any); ok && len(labels) > 0 {
		var names []string
		for _, l := range labels {
			lm := asMap(l)
			n := asString(lm["name"])
			if n == "" {
				n = asString(lm["color"])
			}
			names = append(names, n)
		}
		fmt.Fprintf(&b, "  labels: %s\n", strings.Join(names, ", "))
	}
	if members, ok := m["members"].([]any); ok && len(members) > 0 {
		var names []string
		for _, mm := range members {
			names = append(names, "@"+asString(asMap(mm)["username"]))
		}
		fmt.Fprintf(&b, "  members: %s\n", strings.Join(names, ", "))
	}
	if desc := asString(m["desc"]); desc != "" {
		b.WriteString("\n")
		for _, line := range strings.Split(desc, "\n") {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	if cls, ok := m["checklists"].([]any); ok {
		for _, raw := range cls {
			cl := asMap(raw)
			fmt.Fprintf(&b, "\n  checklist %s (%v/%v)\n", asString(cl["name"]), cl["done"], cl["total"])
			for _, rawItem := range asSlice(cl["items"]) {
				item := asMap(rawItem)
				mark := " "
				if asString(item["state"]) == "complete" {
					mark = "x"
				}
				fmt.Fprintf(&b, "    [%s] %s  (%s)\n", mark, asString(item["name"]), asString(item["id"]))
			}
		}
	}
	return b.String()
}

func renderSnapshotText(board map[string]any, lists []any, root map[string]any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  [%s]\n", asString(board["name"]), asString(board["id"]))
	if p := asString(board["permission"]); p != "" {
		fmt.Fprintf(&b, "  visibility: %s\n", p)
	}
	if counts, ok := root["counts"].(map[string]any); ok {
		fmt.Fprintf(&b, "  lists: %v  cards: %v\n", counts["lists"], counts["cards"])
	}
	for _, raw := range lists {
		l := asMap(raw)
		fmt.Fprintf(&b, "\n  %s  [%s]  %v cards\n", asString(l["name"]), asString(l["id"]), l["count"])
		for _, rawCard := range asSlice(l["cards"]) {
			c := asMap(rawCard)
			fmt.Fprintf(&b, "    - %s  [%s]", asString(c["name"]), asString(c["id"]))
			if due := asString(c["due"]); due != "" {
				fmt.Fprintf(&b, "  due=%s", due)
			}
			if labels, ok := c["labels"].([]any); ok && len(labels) > 0 {
				var names []string
				for _, l := range labels {
					lm := asMap(l)
					n := asString(lm["name"])
					if n == "" {
						n = asString(lm["color"])
					}
					names = append(names, "#"+n)
				}
				fmt.Fprintf(&b, "  %s", strings.Join(names, " "))
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func renderSearchText(m map[string]any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "query: %s\n", asString(m["query"]))
	for _, section := range []struct {
		key   string
		title string
	}{{"cards", "cards"}, {"boards", "boards"}, {"members", "members"}} {
		items, ok := m[section.key].([]any)
		if !ok || len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s (%d):\n", section.title, len(items))
		b.WriteString(renderItemsText(items))
	}
	return b.String()
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func renderChecksText(m map[string]any) string {
	var b strings.Builder
	ok, _ := m["ok"].(bool)
	if ok {
		b.WriteString("ok\n")
	} else {
		b.WriteString("not ok\n")
	}
	for _, raw := range asSlice(m["checks"]) {
		c := asMap(raw)
		status := "FAIL"
		if v, _ := c["ok"].(bool); v {
			status = "ok"
		}
		fmt.Fprintf(&b, "  [%s] %s\n", status, asString(c["name"]))
		if e := asString(c["error"]); e != "" {
			fmt.Fprintf(&b, "         %s\n", e)
		}
	}
	return b.String()
}
