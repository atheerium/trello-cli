# trello-cli - agent notes

`trello-cli` is a Trello CLI whose primary user is an agent. It is published as
`github.com/atheerium/trello-cli`; the installed binary is `trello-cli`. The README
is the user manual; this file is the contract to preserve when changing code.

## Build and verification gates

These are the project's gates and are approved to run at the end of a change:

```sh
gofmt -l .          # must print nothing
go vet ./...
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/trello-cli ./cmd/trello-cli
```

## Invariants

1. **stdout carries exactly one JSON document on success.** Never logs, never
   prompts, never color. Human output only behind `--text`.
2. **stderr carries exactly one JSON error document on failure**, shaped
   `{"error":{code,message,hint,details...}}`, with the exit code from
   `internal/cli/errors.go`. New failure modes must map to one of those codes.
3. **Never prompt.** Destructive and bulk operations require `--yes` and return
   exit 9 (`precondition`) without it.
4. **Every write supports `--dry-run`.** It must emit the request and send
   nothing. Multi-step writes emit `{"dry_run":true,"requests":[...]}`.
5. **Creates dedupe by default** (cards in a list, lists on a board,
   checklists on a card). `--dedupe=false` is the escape hatch.
6. **Ambiguity is an error, never a guess.** Return exit 6 with candidates.
7. **The catalog is generated.** Any new command is added to the table in
   `internal/cli/registry.go`; `trello-cli commands` and `trello-cli help` follow from it.
   Never hand-write a separate command list.
8. **No third-party dependencies.** Standard library only. The module graph is
   the standard library.
9. **Secrets never appear in output or logs.** Config reads redact key/token.
   `--verbose` logs method, path, status, duration and attempt only. The
   directory link file contains a board id and name, never credentials.
10. **The directory link supplies the default board.** The nearest `.trello-cli.json`
    at or above the working directory wins over `TRELLO_CLI_BOARD` and the config
    file, but `--board` still overrides it. `trello-cli link` writes the file,
    `trello-cli unlink` removes it, and a malformed file is an error, never a silent
    fallback. Tests isolate discovery with `TRELLO_CLI_LINK`.

## Layout

```
cmd/trello-cli/main.go        process entry point
internal/cli/app.go           App, Main, dispatch, HTTP, output shaping
internal/cli/spec.go          flag parser and global flags
internal/cli/registry.go      command table (the source of truth)
internal/cli/board.go         board commands
internal/cli/list.go          list commands
internal/cli/card.go          card commands
internal/cli/misc.go          me/search/snapshot/resolve/doctor/auth/config
internal/cli/resolve.go       id/name resolution and caches
internal/cli/link.go          directory board links (link/unlink)
internal/cli/shape.go         compact projections, pos sorting
internal/cli/project.go       --fields projection
internal/cli/text.go          --text renderer
internal/cli/errors.go        error codes and exit statuses
internal/trello/client.go     HTTP client, retries, error mapping
internal/config/config.go     config file
internal/config/link.go       .trello-cli.json discovery and storage
```

## Adding a command

1. Add a `*Command` entry to the table in `registry.go` with `Usage`, `Args`,
   `MaxArgs` (`-1` for unlimited), `Output`, `Writes` and local `Flags`.
2. Write `runX(a *App, pos []string) error` in the matching file. Use
   `a.resolve*` for references and `a.out`/`a.outList`/`a.emit` for output.
3. Use `a.Write` for mutations (gives you `--dry-run` for free). Check
   `--yes` with `requireYes` for destructive or bulk operations.
4. Add an `httptest`-backed test in `internal/cli/cli_test.go` covering the
   success shape and any safety behavior (`--dry-run`, `--yes`, dedupe,
   ambiguity).
5. Run the gates above.

## Testing pattern

`runCLI(t, srv, args, stdin)` sets `TRELLO_CLI_API_BASE`, dummy credentials and a
temporary config and link path, runs `Main`, and returns the exit code plus
parsed JSON (stdout on success, stderr on failure). `runCLIEnv` adds or
overrides environment values per test. Mock only the routes a command needs;
assert on the decoded request body for writes.

## Agent-facing defaults to keep

- At the start of a project, run `board ls`, ask the user which board the
  project uses, then run `link <board>` from the project root. Every later
  command then inherits that board.
- Compact card rows omit descriptions; `snapshot` includes them (`--desc=false`
  to drop them) and `card get` always includes them.
- `card ls` and list commands apply `--limit` client-side so `total` and
  `has_more` are truthful.
- `snapshot` sorts lists and cards by `pos`, groups cards under their list, and
  reports cards whose list is archived under `orphan_cards`.
