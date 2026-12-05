# 3LUCLI — `trello-cli`

**A Trello CLI designed for agents, not for eyes.**

`trello-cli` gives an agent a small, predictable command surface over the Trello
REST API: one JSON document per command, structured errors with stable exit
codes, no prompts, and an explicit dry run before anything is written.

It is one static Go binary with zero third-party dependencies.

- Repository: <https://github.com/atheerium/3LUCLI>
- Binary: `trello-cli`
- Go: 1.23 or newer
- License: MIT

## Install with an AI agent

Copy this prompt into your coding agent. It installs the tool, asks you for the
board, and links the current project:

```text
Install and configure 3LUCLI (the `trello-cli` binary) for me.

Rules:
- Do not print, commit, or paste my Trello API key or token anywhere.
- Do not install system packages without asking.

Steps:
1. Check `go version` (need Go 1.23 or newer) and `git --version`.
   If Go is missing, stop and give me the install command for my OS.
2. Install the CLI:
       go install github.com/atheerium/3lucli/cmd/trello-cli@latest
   Make sure "$(go env GOPATH)/bin" is on PATH. If it is not, tell me the
   line to add to my shell profile and do not edit it without asking.
3. Run `trello-cli doctor`. If credentials are missing:
   - Tell me to create an API key at https://trello.com/power-ups/admin.
   - Run `trello-cli auth url` and give me the URL.
   - Ask me to export TRELLO_API_KEY and TRELLO_TOKEN in the terminal where
     you run commands. Do not ask me to paste secrets into chat.
   - Optionally persist them with:
       trello-cli config set --key "$TRELLO_API_KEY" --token "$TRELLO_TOKEN"
4. Once `trello-cli doctor` reports ok, run `trello-cli board ls` and show me
   the board names.
5. Ask me which board this project uses. Then run
   `trello-cli link "<board name or id>"` from the project root.
6. Confirm with `trello-cli link` and `trello-cli snapshot --desc=false`.
7. Report the installed version, the config path, the linked board, and any
   failing check.
```

What the agent will do: read the board list, ask you which board the project
belongs to, and write `.trello-cli.json` in the project root so every later
command uses that board automatically.

## Install manually

### With Go (recommended)

```sh
go install github.com/atheerium/3lucli/cmd/trello-cli@latest
```

The binary lands in `$(go env GOPATH)/bin`. Make sure that directory is on
`PATH`:

```sh
# add to ~/.zshrc, ~/.bashrc or the equivalent
export PATH="$(go env GOPATH)/bin:$PATH"
```

### From source

```sh
git clone https://github.com/atheerium/3LUCLI.git
cd 3LUCLI
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/trello-cli ./cmd/trello-cli
install -m 0755 bin/trello-cli ~/.local/bin/trello-cli
```

`~/.local/bin` is commonly already on `PATH` on Linux and macOS. On Windows
the `go install` route is simplest; it writes `trello-cli.exe` to
`%USERPROFILE%\go\bin`.

### Verify

```sh
trello-cli version
trello-cli doctor
```

## Quick start

```sh
# 1. Credentials (see Auth below)
export TRELLO_API_KEY=...
export TRELLO_TOKEN=...

# 2. Check connectivity
trello-cli doctor

# 3. See your boards
trello-cli board ls

# 4. Pin this project to one board
trello-cli link "My project"

# 5. Read the whole board in one call
trello-cli snapshot --desc=false
```

## Why it is agent-friendly

- **JSON on stdout, always.** Even without `--json`. `--text` is opt-in for humans.
- **Errors are data.** JSON on stderr: `{"error":{"code","message","hint",...}}`,
  plus an exit code that tells the agent whether retrying can help.
- **Never interactive.** No prompts, no editors, no pagers, no color detection.
- **IDs are the contract.** Names work too, but an ambiguous name never guesses:
  it exits `6` and returns the candidates, so the agent can pick.
- **Writes are reversible-ish by default.** `card archive` and `list archive`
  are non-destructive. Permanent deletion requires `--yes`.
- **`--dry-run` on every write.** Prints the exact request it would send.
- **Dedupe on create.** By default, creating a card or list that already exists
  with the same name in the same place returns the existing one with
  `"deduped": true` instead of making a duplicate. Retry safely.
- **Small payloads by default.** Compact projections keep token usage down;
  `--fields` and `--full` widen the view without extra commands.
- **`snapshot` reads the whole board in one call.** Lists, cards, labels and
  members in one document, ready to reason about.
- **`commands` is a live catalog.** Every command, flag, default and exit code
  as JSON, generated from the same table the parser uses.
- **Batches from stdin.** One card per line or a JSON array, for planning
  sessions that create a dozen tasks at once.
- **Rate limits are handled.** `429` and `5xx` are retried with exponential
  backoff, honoring `Retry-After`, up to four attempts.

## Auth

`trello-cli` needs a Trello API key and a token.

```sh
export TRELLO_API_KEY=...        # https://trello.com/power-ups/admin
trello-cli auth url              # prints the URL that turns the key into a token
export TRELLO_TOKEN=...
```

`TRELLO_API_TOKEN` is accepted as an alias for `TRELLO_TOKEN`.

If the token lives in a dotenv file, load it into the shell first:

```sh
set -a; . ~/.env; set +a
```

Persist them instead of exporting every time:

```sh
trello-cli config set --key "$TRELLO_API_KEY" --token "$TRELLO_TOKEN"
trello-cli config path      # ~/.config/trello-cli/config.json unless XDG_CONFIG_HOME
trello-cli config get       # secrets are redacted
```

Credentials are resolved in this order: `--key` / `--token` flags, then the
environment, then the config file. The config file is written with mode `0600`,
and `trello-cli config get` reports only whether a secret is set, never its
value. Set `TRELLO_CLI_CONFIG` to use a different config file.

`trello-cli doctor` checks credentials, connectivity, the directory link and the
default board. It always exits 0; read the `ok` field in its JSON to decide.

### Where the credentials live

| Source | How to set it |
|--------|---------------|
| Flags | `--key`, `--token` (highest precedence, useful in CI) |
| Environment | `TRELLO_API_KEY`, `TRELLO_TOKEN` (or `TRELLO_API_TOKEN`) |
| Config file | `trello-cli config set --key ... --token ...` |

The config file is `~/.config/trello-cli/config.json` (or
`$XDG_CONFIG_HOME/trello-cli/config.json`, or `$TRELLO_CLI_CONFIG`). It is
plain text with mode `0600`; treat it like an SSH key. `.trello-cli.json` is
different: it contains only a board id and name, never credentials.

The Trello API key is created at <https://trello.com/power-ups/admin>. The
token is issued by the URL from `trello-cli auth url` (scope `read,write`, no
expiry).

## Pin a board to a project directory

With several projects, give each checkout its own board:

```sh
cd ~/dev/shop
trello-cli link "Shop"          # writes .trello-cli.json here
trello-cli link                 # show the link in effect
trello-cli unlink               # remove it
```

`.trello-cli.json` holds the board id and name and is written in the current
directory:

```json
{"board":"b00000000000000000000001","name":"Shop"}
```

Board commands without an explicit board search the working directory and then
its parents, so any subdirectory of the repo uses the same board. Run
`trello-cli link` at the repository root to cover the checkout, or in a
subdirectory to give that nested project its own board. The file can be
committed, or ignored if each teammate links their own board. This repository
ignores it by default; remove that line from your own project's `.gitignore`
if you want to commit the board choice.

Board precedence for commands that accept a board:

1. `--board` on the command line
2. the nearest `.trello-cli.json`
3. `TRELLO_CLI_BOARD`
4. `board` in the config file

`trello-cli board ls` marks the linked board with `"linked": true`, and
`trello-cli doctor` reports the link file and where the effective board came
from. `TRELLO_CLI_LINK` naming a file skips discovery and uses that file
directly. A malformed link file is an error rather than a silent fallback, so a
typo cannot quietly switch the project to another board.

The global fallback still works:

```sh
export TRELLO_CLI_BOARD="Tasks"   # id, shortLink or name
# or: trello-cli config set --board Tasks
```

### Typical agent startup

```sh
trello-cli board ls                       # 1. discover
trello-cli link "Project board"           # 2. after the user picks one
trello-cli snapshot --desc=false          # 3. read the board
```

## Output contract

Success writes exactly one JSON document to stdout:

```json
{"id":"...","name":"...","closed":false}
```

List commands wrap the rows:

```json
{"count":2,"total":37,"has_more":true,"items":[...]}
```

`count` is what you got, `total` is how many matched before `--limit`, and
`has_more` says whether `--limit` cut the result.

Errors write one JSON document to stderr and exit non-zero:

```json
{"error":{"code":"ambiguous","message":"ambiguous board name \"Sprint\"",
          "hint":"pass the id from candidates...",
          "candidates":[{"id":"...","name":"Sprint 1"},{"id":"...","name":"Sprint 2"}]}}
```

| Exit | Code | Meaning |
|------|------|---------|
| 0 | - | success |
| 1 | `usage` | bad arguments or missing context |
| 2 | `not_found` | resource or name does not exist |
| 3 | `auth`, `auth_missing` | missing or rejected credentials |
| 4 | `rate_limited` | still limited after retries |
| 5 | `upstream`, `network`, `timeout` | Trello or the network failed |
| 6 | `ambiguous` | the name matched several resources |
| 7 | `invalid` | Trello rejected the values |
| 8 | `internal` | a bug in `trello-cli` |
| 9 | `precondition` | destructive call without `--yes` |

Shaping flags work on any command:

| Flag | Effect |
|------|--------|
| `--fields id,name,due` | project only these fields; dotted paths like `labels.name` and `lists.cards.name` work and keep the array shape |
| `--full` | return every field Trello sent |
| `--text` | human-readable output instead of JSON |
| `--pretty` | indent JSON |
| `--quiet` / `-q` | print ids only, one per line |
| `--limit N` | cap rows; `0` means all |

`--fields` overlaps with nothing: it selects from the object Trello returned,
so `--fields desc` works even when the compact view omits the description.
On list commands it applies to each item. Nested selection preserves
structure: `--fields lists.cards.name` returns an array of lists, each with an
array of `{name}` card objects.

For multi-step writes, `--dry-run` prints every request and marks ids that
only exist after the first step with a placeholder such as `<new-board-id>`.

## Commands

Every command below is run as `trello-cli <command>`. Run
`trello-cli commands` for the machine-readable catalog, or
`trello-cli help <command>`.

### Boards

| Command | What it does |
|---------|--------------|
| `board ls [--filter open\|closed\|all]` | boards of the authenticated member |
| `board get <board>` | one board with lists, labels, members |
| `board create <name> [--desc t] [--lists a,b,c] [--org o] [--permission p]` | create a board, optionally with lists |
| `board update <board> [--name] [--desc] [--closed] [--permission]` | edit a board |
| `board rm <board> --yes` | close then permanently delete |
| `board members <board>` | members |
| `board labels <board>` | labels with colors |
| `board activity <board> [--filter f]` | recent actions |

### Lists

| Command | What it does |
|---------|--------------|
| `list ls [<board>] [--filter ...]` | lists of a board |
| `list get <list>` | one list |
| `list create <name> [--board b] [--pos top\|bottom\|N]` | create a list |
| `list update <list> [--name] [--pos] [--closed]` | edit a list |
| `list archive <list>` / `list unarchive <list>` | archive / restore |
| `list archive-cards <list> --yes` | archive every card in it |

Trello has no hard delete for lists; `list archive` is the closest thing.

### Cards

| Command | What it does |
|---------|--------------|
| `card ls [<board>] [--list l] [--filter ...]` | cards, with `--label`, `--member`, `--due`, `--search` filters |
| `card get <card> [--actions]` | full card, checklists, attachments |
| `card create [<name>] --list l [--desc] [--due] [--labels a,b] [--members u1,u2] [--pos]` | create a card |
| `card create --list l --stdin` | create many cards from JSON on stdin |
| `card update <card> [--name] [--desc] [--due] [--due-complete] [--closed] [--pos]` | edit fields |
| `card mv <card> --list l [--pos]` | move between lists |
| `card archive <card>` / `card unarchive <card>` | archive / restore |
| `card rm <card> --yes` | permanent delete |
| `card comment <card> [text...] [--text t] [--stdin]` | comment |
| `card comments <card>` | comments, oldest first |
| `card checklist add <card> <name> [--items a,b]` | add a checklist |
| `card check <card> <item> [--done=false]` | tick or untick an item |
| `card attach <card> <url> [--name]` | attach a URL |
| `card label add\|rm <card> <label>` | add / remove a label |
| `card member add\|rm <card> <member>` | assign / unassign a member |

### Read, resolve, inspect

| Command | What it does |
|---------|--------------|
| `snapshot [<board>] [--all] [--desc=false]` | whole board in one document |
| `search <query> [--type cards,boards,members] [--org o]` | Trello search |
| `resolve <board\|list\|card\|member\|label> <name>` | name to id, with candidates |
| `link [<board>]` | pin this directory to a board; no board shows the current link |
| `unlink` | remove this directory's `.trello-cli.json` |
| `me [--boards]` | authenticated member |
| `doctor` | credentials, connectivity, directory link, default board |
| `commands` | machine-readable catalog |
| `version` | version |

### Auth and config

`auth url`, `config path`, `config set`, `config get`.

## Agent recipes

### Read a board before planning

```sh
export TRELLO_CLI_BOARD=Tasks
trello-cli snapshot --desc=false | jq '{counts, lists: [.lists[] | {name, id, cards: [.cards[].name]}]}'
```

Or, with a directory link, omit the environment variable:

```sh
trello-cli snapshot --desc=false
```

### Create a project board with columns

```sh
trello-cli board create "Sprint 12" --lists "Todo,Doing,Done" --desc "Sprint 12 work"
```

### Plan a batch of cards from a list of tasks

```sh
printf '%s\n' \
  '{"name":"Fix login redirect","desc":"Repro on mobile","due":"2026-12-10"}' \
  '{"name":"Write release notes","due":"2026-12-12"}' \
  | trello-cli card create --list Todo --stdin
```

Each line may be a string (the card name) or an object with
`name, desc, due, labels, members, pos`. The response is an array of cards.

### Daily triage

```sh
trello-cli card ls --due overdue --fields id,name,due
trello-cli card mv <id> --list Doing
trello-cli card comment <id> "Taking this today"
trello-cli card check <id> "Reproduce" --done=true
```

### Be safe on writes

```sh
trello-cli card rm <id> --dry-run     # prints DELETE /cards/<id>, sends nothing
trello-cli card rm <id> --yes         # permanent, no prompt
```

Every write prints the affected object (or `{"deleted":true,"id":...}`), so the
agent always has the id it needs for the next step.

## Name resolution

A reference can be an id (24 hex), a shortLink (8 characters) or a name.
Names are resolved case-insensitively, in this order: exact match, then prefix,
then substring. If a tier has more than one hit, the command fails with exit
`6` and the candidates. It never picks one silently.

Name lookups need a board context. Use `--board`, `TRELLO_CLI_BOARD`, a
directory link, or pass a list id directly where a list is expected.

## HTTP behavior

- 30 second timeout by default (`--timeout`).
- `429`, `500`, `502`, `503`, `504` and transport errors are retried up to
  four attempts with jittered exponential backoff, honoring `Retry-After`.
- `--verbose` logs one JSON line per attempt to stderr (never the token).
- `TRELLO_CLI_API_BASE` overrides the API root; point it at a mock server in tests.

## Security and privacy

- Credentials are bearer secrets. Never commit `TRELLO_API_KEY`,
  `TRELLO_TOKEN`, a populated `.env`, or `~/.config/trello-cli/config.json`.
- The config file is written with mode `0600`; `config get` redacts secrets;
  `--verbose` logs method, path, status, duration and attempt only.
- `.trello-cli.json` contains a board id and name — no credentials, no email,
  no personal data. Commit it only if you want to share the board choice.
- The repository's `.gitignore` excludes build output, link files, env files,
  keys and editor state.
- Report a vulnerability privately through the repository's **Security** tab
  (GitHub Security Advisories), not a public issue.

## Testing

```sh
gofmt -l .             # must print nothing
go vet ./...
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/trello-cli ./cmd/trello-cli
```

The CLI suite drives `Main` against an `httptest` server, so every write path is
tested without touching a real Trello account. Tests isolate the directory link
with `TRELLO_CLI_LINK`.

## Deliberate limits

- No file uploads; `card attach` takes a URL.
- No webhooks, no streaming, no watch mode.
- No interactive token login; `auth url` prints the link.
- Trello exposes no hard delete for lists; archive instead.
- Labels are resolved within the list's board, which is where they live.
- Custom fields and stickers are not exposed.
- `card ls` rows carry the list id, not the list name; use `snapshot` for a
  board grouped by list.

## License

MIT. See [LICENSE](LICENSE).
