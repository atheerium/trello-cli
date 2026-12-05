package cli

import (
	"strings"
	"testing"
)

func TestParseFlagsDefaultsAndOverrides(t *testing.T) {
	pos, f, err := ParseFlags([]string{"a", "b", "--limit", "10", "--dedupe=false", "--label", "x", "--label", "y"}, []Spec{
		{Name: "limit", Kind: kInt, Default: "50"},
		{Name: "dedupe", Kind: kBool, Default: "true"},
		{Name: "label", Kind: kString},
	}, globalFlags)
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 2 || pos[0] != "a" || pos[1] != "b" {
		t.Fatalf("positionals: %#v", pos)
	}
	if f.Int("limit") != 10 {
		t.Fatalf("limit: %d", f.Int("limit"))
	}
	if f.Bool("dedupe") {
		t.Fatal("dedupe should be false")
	}
	if got := strings.Join(f.Strs("label"), ","); got != "x,y" {
		t.Fatalf("labels: %s", got)
	}
}

func TestParseFlagsNoPrefix(t *testing.T) {
	_, f, err := ParseFlags([]string{"--no-dedupe"}, []Spec{{Name: "dedupe", Kind: kBool, Default: "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if f.Bool("dedupe") {
		t.Fatal("--no-dedupe did not turn the flag off")
	}
}

func TestParseFlagsShortAndTerminator(t *testing.T) {
	pos, f, err := ParseFlags([]string{"-q", "-b", "Board", "--", "--not-a-flag"}, globalFlags)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Bool("quiet") || f.Str("board") != "Board" {
		t.Fatalf("flags: %#v", f)
	}
	if len(pos) != 1 || pos[0] != "--not-a-flag" {
		t.Fatalf("positionals: %#v", pos)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	cases := [][]string{
		{"--bogus"},
		{"--limit"},
		{"--limit", "abc"},
		{"-z"},
	}
	for _, args := range cases {
		if _, _, err := ParseFlags(args, globalFlags); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestMatchLongestCommand(t *testing.T) {
	c, n := matchCommand([]string{"card", "checklist", "add", "c1", "Todo"})
	if c == nil || c.Name != "card checklist add" || n != 3 {
		t.Fatalf("got %#v n=%d", c, n)
	}
	c, n = matchCommand([]string{"snapshot", "Board"})
	if c == nil || c.Name != "snapshot" || n != 1 {
		t.Fatalf("got %#v n=%d", c, n)
	}
}

func TestProjectFieldsNested(t *testing.T) {
	raw := map[string]any{
		"id":   "c1",
		"name": "Card",
		"labels": []any{
			map[string]any{"id": "l1", "name": "Bug", "color": "red"},
		},
		"nested": map[string]any{"a": 1, "b": 2},
	}
	out := projectFields(raw, "id,nested.a,labels.name").(map[string]any)
	if out["id"] != "c1" {
		t.Fatalf("id: %#v", out)
	}
	if out["nested"].(map[string]any)["a"] != 1 {
		t.Fatalf("nested: %#v", out)
	}
	labels := out["labels"].([]any)
	if len(labels) != 1 || labels[0].(map[string]any)["name"] != "Bug" {
		t.Fatalf("labels: %#v", out["labels"])
	}
	if _, ok := out["name"]; ok {
		t.Fatalf("unprojected field leaked: %#v", out)
	}
}

func TestPosValue(t *testing.T) {
	if posValue("top") >= posValue(1.0) {
		t.Fatal("top should sort first")
	}
	if posValue("bottom") <= posValue(1e6) {
		t.Fatal("bottom should sort last")
	}
	if posValue("2.5") != 2.5 {
		t.Fatal("numeric string")
	}
}
