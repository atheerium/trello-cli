package cli

import (
	"fmt"
	"strings"
)

type selTree map[string]selTree

func projectFields(v any, spec string) any {
	tree := selTree{}
	for _, f := range strings.Split(spec, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		segs := strings.Split(f, ".")
		node := tree
		for i, seg := range segs {
			if i == len(segs)-1 {
				if _, ok := node[seg]; !ok {
					node[seg] = nil
				}
				continue
			}
			child, ok := node[seg]
			if !ok || child == nil {
				child = selTree{}
				node[seg] = child
			}
			node = child
		}
	}
	out, ok := projectValue(v, tree)
	if !ok {
		return map[string]any{}
	}
	return out
}

func validateFields(spec string) error {
	for _, f := range strings.Split(spec, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		for _, seg := range strings.Split(f, ".") {
			if seg == "" {
				return fmt.Errorf("empty path segment in --fields %q", f)
			}
		}
	}
	return nil
}

func projectValue(v any, tree selTree) (any, bool) {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, sub := range tree {
			val, ok := t[k]
			if !ok {
				continue
			}
			if sub == nil {
				out[k] = val
				continue
			}
			if projected, ok := projectValue(val, sub); ok {
				out[k] = projected
			}
		}
		return out, true
	case []any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			if projected, ok := projectValue(item, tree); ok {
				out = append(out, projected)
			}
		}
		return out, true
	default:
		return nil, false
	}
}
