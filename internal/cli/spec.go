package cli

import (
	"fmt"
	"strconv"
	"strings"
)

type kind int

const (
	kString kind = iota
	kBool
	kInt
)

type Spec struct {
	Name     string
	Kind     kind
	Aliases  []string
	Default  string
	Help     string
	Required bool
	Hidden   bool
}

type Flags struct {
	vals map[string][]string
	seen map[string]bool
}

func (f *Flags) Has(name string) bool { return f.seen[name] }

func (f *Flags) Str(name string) string {
	vs := f.vals[name]
	if len(vs) == 0 {
		return ""
	}
	return vs[len(vs)-1]
}

func (f *Flags) Strs(name string) []string { return f.vals[name] }

func (f *Flags) Bool(name string) bool {
	vs := f.vals[name]
	if len(vs) == 0 {
		return false
	}
	return vs[len(vs)-1] == "true"
}

func (f *Flags) Int(name string) int {
	n, _ := strconv.Atoi(f.Str(name))
	return n
}

type usageError struct {
	msg  string
	hint string
}

func (e *usageError) Error() string { return e.msg }

func ParseFlags(args []string, groups ...[]Spec) ([]string, *Flags, error) {
	byName := map[string]Spec{}
	byAlias := map[string]string{}
	for _, group := range groups {
		for _, s := range group {
			if _, dup := byName[s.Name]; dup {
				continue
			}
			byName[s.Name] = s
			for _, a := range s.Aliases {
				byAlias[a] = s.Name
			}
		}
	}

	f := &Flags{vals: map[string][]string{}, seen: map[string]bool{}}
	defaulted := map[string]bool{}
	for name, s := range byName {
		if s.Default != "" {
			f.vals[name] = []string{s.Default}
			defaulted[name] = true
		}
	}
	set := func(name, val string) {
		if !f.seen[name] && defaulted[name] {
			f.vals[name] = nil
		}
		f.vals[name] = append(f.vals[name], val)
		f.seen[name] = true
	}

	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "--") {
			raw := a[2:]
			if raw == "" {
				return nil, nil, &usageError{msg: "empty flag"}
			}
			name, val, hasVal := strings.Cut(raw, "=")
			spec, ok := byName[name]
			if !ok {
				if canonical, found := byAlias[name]; found {
					spec, ok = byName[canonical], true
				}
			}
			if !ok && strings.HasPrefix(name, "no-") {
				base := strings.TrimPrefix(name, "no-")
				if s, found := byName[base]; found && s.Kind == kBool {
					set(base, "false")
					continue
				}
			}
			if !ok {
				return nil, nil, &usageError{msg: "unknown flag --" + name, hint: "run with --help to list valid flags"}
			}
			if spec.Kind == kBool {
				b := true
				if hasVal {
					parsed, err := strconv.ParseBool(val)
					if err != nil {
						return nil, nil, &usageError{msg: fmt.Sprintf("flag --%s expects true or false", spec.Name)}
					}
					b = parsed
				}
				set(spec.Name, strconv.FormatBool(b))
				continue
			}
			if !hasVal {
				i++
				if i >= len(args) {
					return nil, nil, &usageError{msg: "flag --" + spec.Name + " needs a value"}
				}
				val = args[i]
			}
			if spec.Kind == kInt {
				if _, err := strconv.Atoi(val); err != nil {
					return nil, nil, &usageError{msg: fmt.Sprintf("flag --%s expects an integer, got %q", spec.Name, val)}
				}
			}
			set(spec.Name, val)
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			short := a[1:]
			for j := 0; j < len(short); j++ {
				c := string(short[j])
				name, ok := byAlias[c]
				if !ok {
					return nil, nil, &usageError{msg: "unknown flag -" + c, hint: "run with --help to list valid flags"}
				}
				spec := byName[name]
				if spec.Kind == kBool {
					set(name, "true")
					continue
				}
				val := short[j+1:]
				if val == "" {
					i++
					if i >= len(args) {
						return nil, nil, &usageError{msg: "flag -" + c + " needs a value"}
					}
					val = args[i]
				}
				if spec.Kind == kInt {
					if _, err := strconv.Atoi(val); err != nil {
						return nil, nil, &usageError{msg: fmt.Sprintf("flag -%s expects an integer, got %q", c, val)}
					}
				}
				set(name, val)
				j = len(short)
			}
			continue
		}
		pos = append(pos, a)
	}
	return pos, f, nil
}

var globalFlags = []Spec{
	{Name: "key", Kind: kString, Help: "Trello API key (env TRELLO_API_KEY)"},
	{Name: "token", Kind: kString, Help: "Trello token (env TRELLO_TOKEN)"},
	{Name: "board", Kind: kString, Aliases: []string{"b"}, Help: "default board id, shortLink or name (env TRELLO_CLI_BOARD)"},
	{Name: "limit", Kind: kInt, Default: "50", Help: "maximum items to return, 0 = all"},
	{Name: "fields", Kind: kString, Help: "comma-separated output fields, dotted paths allowed"},
	{Name: "full", Kind: kBool, Aliases: []string{"f"}, Help: "return every field Trello sends"},
	{Name: "text", Kind: kBool, Aliases: []string{"t"}, Help: "human-readable output instead of JSON"},
	{Name: "pretty", Kind: kBool, Aliases: []string{"p"}, Help: "indent JSON output"},
	{Name: "quiet", Kind: kBool, Aliases: []string{"q"}, Help: "print ids only"},
	{Name: "verbose", Kind: kBool, Aliases: []string{"v"}, Help: "log each HTTP request to stderr as JSON"},
	{Name: "dry-run", Kind: kBool, Help: "print the request instead of sending it"},
	{Name: "yes", Kind: kBool, Aliases: []string{"y"}, Help: "confirm a destructive operation"},
	{Name: "timeout", Kind: kInt, Default: "30", Help: "HTTP timeout in seconds"},
	{Name: "api-base", Kind: kString, Help: "API root (env TRELLO_CLI_API_BASE)"},
	{Name: "help", Kind: kBool, Aliases: []string{"h"}, Help: "show help"},
	{Name: "version", Kind: kBool, Aliases: []string{"V"}, Hidden: true, Help: "print version"},
	{Name: "json", Kind: kBool, Hidden: true, Help: "accepted for compatibility; JSON is the default"},
}
