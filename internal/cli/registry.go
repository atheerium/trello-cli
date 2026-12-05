package cli

import (
	"sort"
	"strings"
)

type Command struct {
	Name     string
	Summary  string
	Usage    string
	Args     []string
	MaxArgs  int
	Flags    []Spec
	Writes   bool
	Output   string
	Examples []string
	Run      func(*App, []string) error
}

var commandList []*Command
var commandByName map[string]*Command

func init() {
	commandList = []*Command{
		{
			Name: "me", Summary: "show the authenticated member", Usage: "trello-cli me [--boards]",
			MaxArgs: 0, Output: "member",
			Flags: []Spec{{Name: "boards", Kind: kBool, Help: "include the member's open boards"}},
			Run:   runMe,
		},
		{
			Name: "board ls", Summary: "list boards of the authenticated member", Usage: "trello-cli board ls [--filter open|closed|all]",
			MaxArgs: 0, Output: "board[]",
			Flags: []Spec{{Name: "filter", Kind: kString, Default: "open", Help: "open, closed or all"}},
			Run:   runBoardLs,
		},
		{
			Name: "board get", Summary: "show one board with its lists, labels and members", Usage: "trello-cli board get <board>",
			Args: []string{"board"}, MaxArgs: 1, Output: "board",
			Run: runBoardGet,
		},
		{
			Name: "board create", Summary: "create a board", Usage: "trello-cli board create <name> [--desc text] [--lists a,b]",
			Args: []string{"name"}, MaxArgs: -1, Writes: true, Output: "board",
			Flags: []Spec{
				{Name: "desc", Kind: kString, Help: "board description"},
				{Name: "permission", Kind: kString, Default: "private", Help: "private, org or public"},
				{Name: "org", Kind: kString, Help: "organization id or name; sets the board's team"},
				{Name: "lists", Kind: kString, Help: "comma-separated lists to create, e.g. Todo,Doing,Done"},
			},
			Examples: []string{`trello-cli board create "Sprint 12" --lists "Todo,Doing,Done"`},
			Run:      runBoardCreate,
		},
		{
			Name: "board update", Summary: "rename, re-describe, close or change visibility of a board", Usage: "trello-cli board update <board> [--name text] [--desc text] [--closed] [--permission p]",
			Args: []string{"board"}, MaxArgs: 1, Writes: true, Output: "board",
			Flags: []Spec{
				{Name: "name", Kind: kString, Help: "new name"},
				{Name: "desc", Kind: kString, Help: "new description"},
				{Name: "closed", Kind: kBool, Help: "close (true) or reopen (false) the board"},
				{Name: "permission", Kind: kString, Help: "private, org or public"},
			},
			Run: runBoardUpdate,
		},
		{
			Name: "board rm", Summary: "permanently delete a board (closes it first)", Usage: "trello-cli board rm <board> --yes",
			Args: []string{"board"}, MaxArgs: 1, Writes: true, Output: "deleted",
			Run: runBoardRm,
		},
		{
			Name: "board members", Summary: "list board members", Usage: "trello-cli board members <board>",
			Args: []string{"board"}, MaxArgs: 1, Output: "member[]",
			Run: runBoardMembers,
		},
		{
			Name: "board labels", Summary: "list board labels", Usage: "trello-cli board labels <board>",
			Args: []string{"board"}, MaxArgs: 1, Output: "label[]",
			Run: runBoardLabels,
		},
		{
			Name: "board activity", Summary: "recent board actions", Usage: "trello-cli board activity <board> [--filter ...]",
			Args: []string{"board"}, MaxArgs: 1, Output: "action[]",
			Flags: []Spec{{Name: "filter", Kind: kString, Default: "all", Help: "Trello action filter, e.g. commentCard,updateCard"}},
			Run:   runBoardActivity,
		},

		{
			Name: "list ls", Summary: "list the lists of a board", Usage: "trello-cli list ls [<board>] [--filter open|closed|all]",
			MaxArgs: 1, Output: "list[]",
			Flags: []Spec{{Name: "filter", Kind: kString, Default: "open", Help: "open, closed or all"}},
			Run:   runListLs,
		},
		{
			Name: "list get", Summary: "show one list", Usage: "trello-cli list get <list>",
			Args: []string{"list"}, MaxArgs: 1, Output: "list",
			Run: runListGet,
		},
		{
			Name: "list create", Summary: "create a list on a board", Usage: "trello-cli list create <name> [--board <board>] [--pos top|bottom|N]",
			Args: []string{"name"}, MaxArgs: -1, Writes: true, Output: "list",
			Flags: []Spec{
				{Name: "pos", Kind: kString, Default: "bottom", Help: "top, bottom or a positive number"},
				{Name: "dedupe", Kind: kBool, Default: "true", Help: "return an existing open list with the same name"},
			},
			Run: runListCreate,
		},
		{
			Name: "list update", Summary: "rename, reorder, close or reopen a list", Usage: "trello-cli list update <list> [--name text] [--pos p] [--closed]",
			Args: []string{"list"}, MaxArgs: 1, Writes: true, Output: "list",
			Flags: []Spec{
				{Name: "name", Kind: kString, Help: "new name"},
				{Name: "pos", Kind: kString, Help: "top, bottom or a positive number"},
				{Name: "closed", Kind: kBool, Help: "archive (true) or restore (false) the list"},
			},
			Run: runListUpdate,
		},
		{
			Name: "list archive", Summary: "archive a list", Usage: "trello-cli list archive <list>",
			Args: []string{"list"}, MaxArgs: 1, Writes: true, Output: "list",
			Run: runListArchive,
		},
		{
			Name: "list unarchive", Summary: "restore an archived list", Usage: "trello-cli list unarchive <list>",
			Args: []string{"list"}, MaxArgs: 1, Writes: true, Output: "list",
			Run: runListUnarchive,
		},
		{
			Name: "list archive-cards", Summary: "archive every card in a list", Usage: "trello-cli list archive-cards <list> --yes",
			Args: []string{"list"}, MaxArgs: 1, Writes: true, Output: "list",
			Run: runListArchiveCards,
		},

		{
			Name: "card ls", Summary: "list cards of a board or list", Usage: "trello-cli card ls [<board>] [--list <list>] [--filter open|closed|all] [--label l] [--member m] [--due none|overdue|today|upcoming|YYYY-MM-DD] [--search text]",
			MaxArgs: 1, Output: "card[]",
			Flags: []Spec{
				{Name: "list", Kind: kString, Help: "restrict to one list (name or id)"},
				{Name: "filter", Kind: kString, Default: "open", Help: "open, closed or all"},
				{Name: "label", Kind: kString, Help: "restrict to a label (name, color or id)"},
				{Name: "member", Kind: kString, Help: "restrict to a member (username, full name or id)"},
				{Name: "due", Kind: kString, Help: "none, overdue, today, upcoming or YYYY-MM-DD"},
				{Name: "search", Kind: kString, Help: "case-insensitive substring of name or description"},
			},
			Run: runCardLs,
		},
		{
			Name: "card get", Summary: "show one card, with checklists and optionally actions", Usage: "trello-cli card get <card> [--actions]",
			Args: []string{"card"}, MaxArgs: 1, Output: "card",
			Flags: []Spec{{Name: "actions", Kind: kBool, Help: "include recent actions"}},
			Run:   runCardGet,
		},
		{
			Name: "card create", Summary: "create one card, or many from JSON on stdin", Usage: "trello-cli card create [<name>] --list <list> [--desc text] [--due date] [--labels a,b] [--members u1,u2] [--pos top|bottom|N] [--stdin]",
			MaxArgs: -1, Writes: true, Output: "card",
			Flags: []Spec{
				{Name: "list", Kind: kString, Required: true, Help: "target list (name or id)"},
				{Name: "name", Kind: kString, Help: "card name; positional words are joined when omitted"},
				{Name: "desc", Kind: kString, Help: "card description"},
				{Name: "due", Kind: kString, Help: "due date: YYYY-MM-DD or RFC3339"},
				{Name: "labels", Kind: kString, Help: "comma-separated label names, colors or ids"},
				{Name: "members", Kind: kString, Help: "comma-separated usernames, full names or ids"},
				{Name: "pos", Kind: kString, Default: "bottom", Help: "top, bottom or a positive number"},
				{Name: "dedupe", Kind: kBool, Default: "true", Help: "return an existing open card with the same name in the list"},
				{Name: "stdin", Kind: kBool, Help: "read one JSON object per line, or a JSON array, from stdin"},
			},
			Examples: []string{
				`trello-cli card create "Fix login redirect" --list "In Progress" --due 2026-12-10`,
				`printf '%s\n' '{"name":"A"}' '{"name":"B","desc":"details"}' | trello-cli card create --list Todo --stdin`,
			},
			Run: runCardCreate,
		},
		{
			Name: "card update", Summary: "change fields of a card without moving it", Usage: "trello-cli card update <card> [--name text] [--desc text] [--due date] [--due-complete=false] [--closed=false]",
			Args: []string{"card"}, MaxArgs: 1, Writes: true, Output: "card",
			Flags: []Spec{
				{Name: "name", Kind: kString, Help: "new name"},
				{Name: "desc", Kind: kString, Help: "new description"},
				{Name: "due", Kind: kString, Help: "due date: YYYY-MM-DD, RFC3339, or empty to clear"},
				{Name: "due-complete", Kind: kBool, Help: "mark the due date complete (or incomplete with =false)"},
				{Name: "closed", Kind: kBool, Help: "archive (true) or restore (false)"},
				{Name: "pos", Kind: kString, Help: "top, bottom or a positive number"},
			},
			Run: runCardUpdate,
		},
		{
			Name: "card mv", Summary: "move a card to another list", Usage: "trello-cli card mv <card> --list <list> [--pos top|bottom|N]",
			Args: []string{"card"}, MaxArgs: 1, Writes: true, Output: "card",
			Flags: []Spec{
				{Name: "list", Kind: kString, Required: true, Help: "destination list (name or id)"},
				{Name: "pos", Kind: kString, Default: "bottom", Help: "top, bottom or a positive number"},
			},
			Run: runCardMove,
		},
		{
			Name: "card archive", Summary: "archive a card", Usage: "trello-cli card archive <card>",
			Args: []string{"card"}, MaxArgs: 1, Writes: true, Output: "card",
			Run: runCardArchive,
		},
		{
			Name: "card unarchive", Summary: "restore an archived card", Usage: "trello-cli card unarchive <card>",
			Args: []string{"card"}, MaxArgs: 1, Writes: true, Output: "card",
			Run: runCardUnarchive,
		},
		{
			Name: "card rm", Summary: "permanently delete a card", Usage: "trello-cli card rm <card> --yes",
			Args: []string{"card"}, MaxArgs: 1, Writes: true, Output: "deleted",
			Run: runCardRm,
		},
		{
			Name: "card comment", Summary: "post a comment on a card", Usage: "trello-cli card comment <card> [text...] [--text text] [--stdin]",
			Args: []string{"card"}, MaxArgs: -1, Writes: true, Output: "action",
			Flags: []Spec{
				{Name: "text", Kind: kString, Help: "comment body; positional words are joined when omitted"},
				{Name: "stdin", Kind: kBool, Help: "read the comment body from stdin"},
			},
			Run: runCardComment,
		},
		{
			Name: "card comments", Summary: "list comments on a card, oldest first", Usage: "trello-cli card comments <card> [--limit N]",
			Args: []string{"card"}, MaxArgs: 1, Output: "action[]",
			Run: runCardComments,
		},
		{
			Name: "card checklist add", Summary: "add a checklist, optionally with items", Usage: "trello-cli card checklist add <card> <name> [--items a,b,c]",
			Args: []string{"card", "name"}, MaxArgs: -1, Writes: true, Output: "checklist",
			Flags: []Spec{
				{Name: "items", Kind: kString, Help: "comma-separated checklist item names"},
				{Name: "dedupe", Kind: kBool, Default: "true", Help: "return an existing checklist with the same name"},
			},
			Run: runChecklistAdd,
		},
		{
			Name: "card check", Summary: "mark a checklist item complete or incomplete", Usage: "trello-cli card check <card> <item> [--done=false]",
			Args: []string{"card", "item"}, MaxArgs: -1, Writes: true, Output: "checkitem",
			Flags: []Spec{{Name: "done", Kind: kBool, Default: "true", Help: "complete (true) or incomplete (false)"}},
			Run:   runCardCheck,
		},
		{
			Name: "card attach", Summary: "attach a URL to a card", Usage: "trello-cli card attach <card> <url> [--name text]",
			Args: []string{"card", "url"}, MaxArgs: 2, Writes: true, Output: "attachment",
			Flags: []Spec{{Name: "name", Kind: kString, Help: "attachment name"}},
			Run:   runCardAttach,
		},
		{
			Name: "card label add", Summary: "add a label to a card", Usage: "trello-cli card label add <card> <label>",
			Args: []string{"card", "label"}, MaxArgs: -1, Writes: true, Output: "label",
			Run: runCardLabelAdd,
		},
		{
			Name: "card label rm", Summary: "remove a label from a card", Usage: "trello-cli card label rm <card> <label>",
			Args: []string{"card", "label"}, MaxArgs: -1, Writes: true, Output: "label",
			Run: runCardLabelRm,
		},
		{
			Name: "card member add", Summary: "assign a member to a card", Usage: "trello-cli card member add <card> <member>",
			Args: []string{"card", "member"}, MaxArgs: -1, Writes: true, Output: "member",
			Run: runCardMemberAdd,
		},
		{
			Name: "card member rm", Summary: "unassign a member from a card", Usage: "trello-cli card member rm <card> <member>",
			Args: []string{"card", "member"}, MaxArgs: -1, Writes: true, Output: "member",
			Run: runCardMemberRm,
		},

		{
			Name: "search", Summary: "search cards, boards and members", Usage: "trello-cli search <query...> [--type cards,boards,members] [--org id]",
			Args: []string{"query"}, MaxArgs: -1, Output: "search",
			Flags: []Spec{
				{Name: "type", Kind: kString, Default: "cards,boards,members", Help: "cards, boards, members, organizations"},
				{Name: "org", Kind: kString, Help: "restrict to an organization id"},
			},
			Run: runSearch,
		},
		{
			Name: "snapshot", Summary: "one compact JSON document with the whole board state", Usage: "trello-cli snapshot [<board>] [--all] [--desc=false]",
			MaxArgs: 1, Output: "snapshot",
			Flags: []Spec{
				{Name: "all", Kind: kBool, Help: "include archived lists and cards"},
				{Name: "desc", Kind: kBool, Default: "true", Help: "include card descriptions"},
			},
			Run: runSnapshot,
		},
		{
			Name: "resolve", Summary: "turn a name into an id, with candidates when ambiguous", Usage: "trello-cli resolve <board|list|card|member|label> <name> [--board <board>]",
			Args: []string{"kind", "name"}, MaxArgs: -1, Output: "ref",
			Run: runResolve,
		},
		{
			Name: "link", Summary: "pin this directory to a Trello board", Usage: "trello-cli link [<board>]",
			MaxArgs: -1, Writes: true, Output: "link",
			Examples: []string{"trello-cli link \"Sprint 12\"", "trello-cli link"},
			Run:      runLink,
		},
		{
			Name: "unlink", Summary: "remove this directory's Trello board link", Usage: "trello-cli unlink [--dry-run]",
			MaxArgs: 0, Writes: true, Output: "link",
			Run: runUnlink,
		},
		{
			Name: "doctor", Summary: "check credentials, connectivity and default board", Usage: "trello-cli doctor",
			MaxArgs: 0, Output: "checks",
			Run: runDoctor,
		},
		{
			Name: "commands", Summary: "machine-readable catalog of every command and flag", Usage: "trello-cli commands",
			MaxArgs: 0, Output: "catalog",
			Run: runCommands,
		},
		{
			Name: "version", Summary: "print the version", Usage: "trello-cli version",
			MaxArgs: 0, Output: "version",
			Run: runVersion,
		},
		{
			Name: "auth url", Summary: "print the URL that turns an API key into a token", Usage: "trello-cli auth url",
			MaxArgs: 0, Output: "auth",
			Run: runAuthURL,
		},
		{
			Name: "config path", Summary: "print the config file path", Usage: "trello-cli config path",
			MaxArgs: 0, Output: "config",
			Run: runConfigPath,
		},
		{
			Name: "config set", Summary: "store key, token or default board in the config file", Usage: "trello-cli config set [--key k] [--token t] [--board b]",
			MaxArgs: 0, Writes: true, Output: "config",
			Run: runConfigSet,
		},
		{
			Name: "config get", Summary: "show the config with secrets redacted", Usage: "trello-cli config get",
			MaxArgs: 0, Output: "config",
			Run: runConfigGet,
		},
	}
	commandByName = map[string]*Command{}
	for _, c := range commandList {
		commandByName[c.Name] = c
	}
}

func matchCommand(args []string) (*Command, int) {
	for n := 3; n >= 1; n-- {
		if len(args) < n {
			continue
		}
		name := strings.Join(args[:n], " ")
		if c, ok := commandByName[name]; ok {
			return c, n
		}
	}
	return nil, 0
}

func groupOf(prefix string) bool {
	p := prefix + " "
	for _, c := range commandList {
		if strings.HasPrefix(c.Name, p) {
			return true
		}
	}
	return false
}

func groupCommandNames(prefix string) []string {
	var out []string
	p := prefix + " "
	for _, c := range commandList {
		if strings.HasPrefix(c.Name, p) {
			out = append(out, strings.TrimPrefix(c.Name, p))
		}
	}
	sort.Strings(out)
	return out
}

func groupCommands(prefix string) []*Command {
	var out []*Command
	p := prefix + " "
	for _, c := range commandList {
		if strings.HasPrefix(c.Name, p) {
			out = append(out, c)
		}
	}
	return out
}
