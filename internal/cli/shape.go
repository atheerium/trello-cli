package cli

import (
	"sort"
	"strconv"
	"strings"
)

func compactBoard(b map[string]any) map[string]any {
	out := map[string]any{
		"id":   asString(b["id"]),
		"name": asString(b["name"]),
	}
	for _, k := range []string{"desc", "closed", "url", "shortUrl", "dateLastActivity", "idOrganization"} {
		if v, ok := b[k]; ok && v != nil && v != "" {
			out[k] = v
		}
	}
	if prefs := asMap(b["prefs"]); prefs != nil {
		if p, ok := prefs["permissionLevel"]; ok {
			out["permission"] = p
		}
	}
	return out
}

func compactList(l map[string]any) map[string]any {
	return map[string]any{
		"id":      asString(l["id"]),
		"name":    asString(l["name"]),
		"idBoard": asString(l["idBoard"]),
		"pos":     l["pos"],
		"closed":  boolOf(l["closed"]),
	}
}

func compactLabel(l map[string]any) map[string]any {
	return map[string]any{
		"id":    asString(l["id"]),
		"name":  asString(l["name"]),
		"color": asString(l["color"]),
	}
}

func compactMember(m map[string]any) map[string]any {
	return map[string]any{
		"id":       asString(m["id"]),
		"username": asString(m["username"]),
		"fullName": asString(m["fullName"]),
	}
}

func compactCard(c map[string]any, detail bool) map[string]any {
	out := map[string]any{
		"id":          asString(c["id"]),
		"name":        asString(c["name"]),
		"idList":      asString(c["idList"]),
		"closed":      boolOf(c["closed"]),
		"due":         c["due"],
		"dueComplete": boolOf(c["dueComplete"]),
		"labels":      compactLabels(asSlice(c["labels"])),
		"members":     compactMembers(asSlice(c["members"])),
	}
	if v, ok := c["pos"]; ok {
		out["pos"] = v
	}
	for _, k := range []string{"shortUrl", "dateLastActivity"} {
		if v := asString(c[k]); v != "" {
			out[k] = v
		}
	}
	if detail {
		out["desc"] = asString(c["desc"])
		out["url"] = asString(c["url"])
		out["idBoard"] = asString(c["idBoard"])
		out["checklists"] = compactChecklists(asSlice(c["checklists"]))
		out["attachments"] = compactAttachments(asSlice(c["attachments"]))
	}
	return out
}

func boolOf(v any) bool {
	b, _ := v.(bool)
	return b
}

func compactLabels(items []any) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, compactLabel(m))
		}
	}
	return out
}

func compactMembers(items []any) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, compactMember(m))
		}
	}
	return out
}

func compactChecklists(items []any) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		cl := map[string]any{"id": asString(m["id"]), "name": asString(m["name"])}
		if rawItems, ok := m["checkItems"].([]any); ok {
			rows := make([]any, 0, len(rawItems))
			for _, ri := range rawItems {
				if im, ok := ri.(map[string]any); ok {
					rows = append(rows, map[string]any{
						"id":    asString(im["id"]),
						"name":  asString(im["name"]),
						"state": asString(im["state"]),
					})
				}
			}
			cl["items"] = rows
			done := 0
			for _, ri := range rows {
				if rm, ok := ri.(map[string]any); ok && rm["state"] == "complete" {
					done++
				}
			}
			cl["total"] = len(rows)
			cl["done"] = done
		}
		out = append(out, cl)
	}
	return out
}

func compactAttachments(items []any) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		a := map[string]any{"id": asString(m["id"]), "name": asString(m["name"]), "url": asString(m["url"])}
		for _, k := range []string{"mimeType", "bytes", "date"} {
			if v, ok := m[k]; ok && v != nil && v != "" {
				a[k] = v
			}
		}
		out = append(out, a)
	}
	return out
}

func compactAction(a map[string]any) map[string]any {
	out := map[string]any{
		"id":   asString(a["id"]),
		"date": asString(a["date"]),
		"type": asString(a["type"]),
	}
	if data := asMap(a["data"]); data != nil {
		if t := asString(data["text"]); t != "" {
			out["text"] = t
		}
		if card := asMap(data["card"]); card != nil && card["id"] != nil {
			out["card"] = map[string]any{"id": asString(card["id"]), "name": asString(card["name"])}
		}
		if list := asMap(data["list"]); list != nil && list["id"] != nil {
			out["list"] = map[string]any{"id": asString(list["id"]), "name": asString(list["name"])}
		}
	}
	if m := asMap(a["memberCreator"]); m != nil && m["id"] != nil {
		out["author"] = compactMember(m)
	} else if m := asMap(a["member"]); m != nil && m["id"] != nil {
		out["author"] = compactMember(m)
	}
	return out
}

func compactAttachment(a map[string]any) map[string]any {
	out := map[string]any{"id": asString(a["id"]), "name": asString(a["name"]), "url": asString(a["url"])}
	for _, k := range []string{"mimeType", "bytes", "date"} {
		if v, ok := a[k]; ok && v != nil && v != "" {
			out[k] = v
		}
	}
	return out
}

func compactChecklist(cl map[string]any) map[string]any {
	out := map[string]any{"id": asString(cl["id"]), "name": asString(cl["name"])}
	items := make([]any, 0)
	for _, raw := range asSlice(cl["checkItems"]) {
		if m, ok := raw.(map[string]any); ok {
			items = append(items, map[string]any{
				"id":    asString(m["id"]),
				"name":  asString(m["name"]),
				"state": asString(m["state"]),
			})
		}
	}
	out["items"] = items
	out["total"] = len(items)
	done := 0
	for _, i := range items {
		if m, ok := i.(map[string]any); ok && m["state"] == "complete" {
			done++
		}
	}
	out["done"] = done
	return out
}

func sortByPos(items []map[string]any) {
	sort.SliceStable(items, func(i, j int) bool {
		return posValue(items[i]["pos"]) < posValue(items[j]["pos"])
	})
}

func posValue(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case string:
		switch t {
		case "top":
			return -1e9
		case "bottom":
			return 1e9
		}
		f, err := strconv.ParseFloat(t, 64)
		if err == nil {
			return f
		}
	}
	return 0
}

func csv(xs []string) string {
	clean := make([]string, 0, len(xs))
	for _, x := range xs {
		x = strings.TrimSpace(x)
		if x != "" {
			clean = append(clean, x)
		}
	}
	return strings.Join(clean, ",")
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
