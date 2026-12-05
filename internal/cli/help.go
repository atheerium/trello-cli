package cli

import (
	"fmt"
	"strings"
)

func helpFor(words []string) string {
	if len(words) == 0 {
		return overviewHelp()
	}
	topic := strings.Join(words, " ")
	if c, ok := commandByName[topic]; ok {
		return commandHelp(c)
	}
	if groupOf(topic) {
		return groupHelp(topic)
	}
	return fmt.Sprintf("unknown help topic %q\n\n%s", topic, overviewHelp())
}

func overviewHelp() string {
	var b strings.Builder
	fmt.Fprintf(&b, "trello-cli %s - Trello from the command line, built for agents\n\n", Version)
	b.WriteString("JSON is the default output and the only thing on stdout. Errors are JSON on stderr.\n")
	b.WriteString("Run \"trello-cli commands\" for a machine-readable catalog of every command and flag.\n\n")
	b.WriteString("Usage:\n  trello-cli <command> [arguments] [flags]\n\nCommands:\n")
	for _, c := range commandList {
		fmt.Fprintf(&b, "  %-22s %s\n", c.Name, c.Summary)
	}
	b.WriteString("\nGlobal flags:\n")
	b.WriteString(flagTable(globalFlags))
	b.WriteString("\nAuth:\n  TRELLO_API_KEY, TRELLO_TOKEN    credentials (a token is created with: trello-cli auth url)\n")
	b.WriteString("  TRELLO_CLI_BOARD                fallback board when the directory has no link\n")
	b.WriteString("  TRELLO_CLI_LINK                 explicit link file path (overrides discovery)\n")
	b.WriteString("  TRELLO_CLI_API_BASE             override the API root (tests, proxies)\n")
	b.WriteString("\nBoard context:\n  trello-cli link <board>         write .trello-cli.json here; parent directories are searched\n")
	b.WriteString("\nExamples:\n")
	b.WriteString("  trello-cli board ls\n")
	b.WriteString("  trello-cli snapshot --board \"Sprint 12\" --text\n")
	b.WriteString("  trello-cli card create \"Fix login\" --list \"In Progress\" --due 2026-12-10\n")
	return b.String()
}

func groupHelp(prefix string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "trello-cli %s - commands\n\n", prefix)
	for _, c := range groupCommands(prefix) {
		short := strings.TrimPrefix(c.Name, prefix+" ")
		fmt.Fprintf(&b, "  %-20s %s\n", short, c.Summary)
	}
	fmt.Fprintf(&b, "\nUsage:\n  trello-cli %s <command> [arguments] [flags]\n", prefix)
	return b.String()
}

func commandHelp(c *Command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "trello-cli %s - %s\n\nUsage:\n  %s\n", c.Name, c.Summary, c.Usage)
	if len(c.Examples) > 0 {
		b.WriteString("\nExamples:\n")
		for _, ex := range c.Examples {
			fmt.Fprintf(&b, "  %s\n", ex)
		}
	}
	if len(c.Flags) > 0 {
		b.WriteString("\nFlags:\n")
		b.WriteString(flagTable(c.Flags))
	}
	b.WriteString("\nGlobal flags:\n")
	b.WriteString(flagTable(globalFlags))
	if c.Writes {
		b.WriteString("\nThis command writes. Add --dry-run to print the request instead.\n")
	}
	return b.String()
}

func flagTable(specs []Spec) string {
	rows := make([][2]string, 0, len(specs))
	width := 0
	for _, s := range specs {
		left := flagUsage(s)
		if len(left) > width {
			width = len(left)
		}
		help := s.Help
		if s.Required {
			help = "required. " + help
		}
		if s.Default != "" && s.Default != "false" {
			help += fmt.Sprintf(" (default %s)", s.Default)
		}
		rows = append(rows, [2]string{left, help})
	}
	var b strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, row[0], row[1])
	}
	return b.String()
}

func flagUsage(s Spec) string {
	name := "--" + s.Name
	if len(s.Aliases) > 0 {
		name = "-" + s.Aliases[0] + ", " + name
	}
	switch s.Kind {
	case kString:
		name += " <value>"
	case kInt:
		name += " <n>"
	}
	return name
}

func catalog(cmds []*Command) map[string]any {
	rows := make([]any, 0, len(cmds))
	for _, c := range cmds {
		flags := make([]any, 0, len(c.Flags))
		for _, f := range c.Flags {
			flags = append(flags, flagJSON(f))
		}
		args := c.Args
		if args == nil {
			args = []string{}
		}
		examples := c.Examples
		if examples == nil {
			examples = []string{}
		}
		entry := map[string]any{
			"name":     c.Name,
			"summary":  c.Summary,
			"usage":    c.Usage,
			"args":     args,
			"writes":   c.Writes,
			"dry_run":  c.Writes,
			"output":   c.Output,
			"flags":    flags,
			"examples": examples,
		}
		rows = append(rows, entry)
	}
	globals := make([]any, 0, len(globalFlags))
	for _, f := range globalFlags {
		if f.Hidden {
			continue
		}
		globals = append(globals, flagJSON(f))
	}
	return map[string]any{
		"version": Version,
		"output": map[string]any{
			"default": "json",
			"stdout":  "one JSON document; list commands return {count,total,has_more,items}",
			"stderr":  "{\"error\":{code,message,hint,...}} on failure",
			"shaping": []string{"--fields id,name,due", "--full", "--text", "--pretty", "--quiet"},
		},
		"exit_codes": map[string]any{
			"0": "ok",
			"1": "usage",
			"2": "not found",
			"3": "auth",
			"4": "rate limited after retries",
			"5": "upstream or network",
			"6": "ambiguous name",
			"7": "Trello rejected the request",
			"8": "internal",
			"9": "precondition (missing --yes)",
		},
		"env":          []string{"TRELLO_API_KEY", "TRELLO_TOKEN", "TRELLO_API_TOKEN", "TRELLO_CLI_BOARD", "TRELLO_CLI_LINK", "TRELLO_CLI_API_BASE", "TRELLO_CLI_CONFIG"},
		"global_flags": globals,
		"commands":     rows,
	}
}

func flagJSON(f Spec) map[string]any {
	t := "string"
	switch f.Kind {
	case kBool:
		t = "bool"
	case kInt:
		t = "int"
	}
	aliases := f.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	return map[string]any{
		"name":     f.Name,
		"type":     t,
		"required": f.Required,
		"default":  f.Default,
		"help":     f.Help,
		"aliases":  aliases,
	}
}
