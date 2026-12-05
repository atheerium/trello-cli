package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/atheerium/trello-cli/internal/config"
	"github.com/atheerium/trello-cli/internal/trello"
)

const Version = "1.3.0"

var errDryRun = errors.New("dry run")

type App struct {
	In          io.Reader
	Out         io.Writer
	Err         io.Writer
	Flags       *Flags
	Cmd         *Command
	Cfg         config.Config
	CfgPath     string
	Link        config.Link
	LinkPath    string
	LinkErr     error
	BoardID     string
	client      *trello.Client
	traceReady  bool
	boardCache  map[string]map[string]any
	labelCache  map[string][]map[string]any
	memberCache map[string][]map[string]any
}

func newApp(in io.Reader, out, errW io.Writer, flags *Flags, cmd *Command) *App {
	path := config.Path()
	cfg, _ := config.Load(path)
	var link config.Link
	var linkPath string
	var linkErr error
	if cwd, err := os.Getwd(); err == nil {
		link, linkPath, linkErr = config.FindLink(cwd)
	}
	return &App{
		In:          in,
		Out:         out,
		Err:         errW,
		Flags:       flags,
		Cmd:         cmd,
		Cfg:         cfg,
		CfgPath:     path,
		Link:        link,
		LinkPath:    linkPath,
		LinkErr:     linkErr,
		boardCache:  map[string]map[string]any{},
		labelCache:  map[string][]map[string]any{},
		memberCache: map[string][]map[string]any{},
	}
}

func Main(args []string, in io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, overviewHelp())
		return exitOK
	}
	first := args[0]
	switch first {
	case "-h", "--help":
		fmt.Fprint(stdout, helpFor(args[1:]))
		return exitOK
	case "-V", "--version":
		_ = writeJSON(stdout, map[string]any{"version": Version}, false)
		return exitOK
	case "help":
		fmt.Fprint(stdout, helpFor(args[1:]))
		return exitOK
	}
	if strings.HasPrefix(first, "-") {
		return fail(stderr, usageErr("flags must come after the command", "run: trello-cli --help"))
	}

	cmd, consumed := matchCommand(args)
	if cmd == nil {
		if groupOf(first) {
			for _, a := range args[1:] {
				if a == "-h" || a == "--help" {
					fmt.Fprint(stdout, groupHelp(first))
					return exitOK
				}
			}
			names := groupCommandNames(first)
			return fail(stderr, &CodedError{
				Code:    "usage",
				Message: "missing command after " + first,
				Hint:    "use one of: " + strings.Join(names, ", "),
				Exit:    exitUsage,
				Details: map[string]any{"commands": names},
			})
		}
		return fail(stderr, usageErr("unknown command: "+first, "run: trello-cli --help"))
	}

	pos, flags, err := ParseFlags(args[consumed:], cmd.Flags, globalFlags)
	if err != nil {
		return fail(stderr, err)
	}
	if flags.Bool("version") {
		_ = writeJSON(stdout, map[string]any{"version": Version}, false)
		return exitOK
	}
	if flags.Bool("help") {
		fmt.Fprint(stdout, commandHelp(cmd))
		return exitOK
	}
	if f := flags.Str("fields"); f != "" {
		if err := validateFields(f); err != nil {
			return fail(stderr, usageErr(err.Error(), "--fields takes comma-separated names, e.g. id,name,due"))
		}
	}
	for _, s := range cmd.Flags {
		if s.Required && !flags.Has(s.Name) {
			return fail(stderr, &CodedError{
				Code:    "usage",
				Message: "--" + s.Name + " is required",
				Hint:    "usage: " + cmd.Usage,
				Exit:    exitUsage,
				Details: map[string]any{"usage": cmd.Usage},
			})
		}
	}
	if err := checkArity(cmd, pos); err != nil {
		return fail(stderr, err)
	}

	app := newApp(in, stdout, stderr, flags, cmd)
	if err := cmd.Run(app, pos); err != nil {
		if errors.Is(err, errDryRun) {
			return exitOK
		}
		return fail(stderr, err)
	}
	return exitOK
}

func checkArity(cmd *Command, pos []string) error {
	if len(pos) < len(cmd.Args) {
		missing := cmd.Args[len(pos):]
		return &CodedError{
			Code:    "usage",
			Message: "missing argument: " + strings.Join(missing, ", "),
			Hint:    "usage: " + cmd.Usage,
			Exit:    exitUsage,
			Details: map[string]any{"usage": cmd.Usage},
		}
	}
	if cmd.MaxArgs >= 0 && len(pos) > cmd.MaxArgs {
		return &CodedError{
			Code:    "usage",
			Message: fmt.Sprintf("too many arguments: %s", strings.Join(pos[cmd.MaxArgs:], " ")),
			Hint:    "usage: " + cmd.Usage,
			Exit:    exitUsage,
			Details: map[string]any{"usage": cmd.Usage},
		}
	}
	return nil
}

func fail(w io.Writer, err error) int {
	ce := toCodedError(err)
	body := map[string]any{"code": ce.Code, "message": ce.Message}
	if ce.Hint != "" {
		body["hint"] = ce.Hint
	}
	for k, v := range ce.Details {
		body[k] = v
	}
	_ = writeJSON(w, map[string]any{"error": body}, false)
	return ce.Exit
}

func writeJSON(w io.Writer, v any, pretty bool) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}

func (a *App) emit(v any) error {
	if a.Flags.Bool("quiet") {
		return a.emitQuiet(v)
	}
	if a.Flags.Bool("text") {
		_, err := io.WriteString(a.Out, renderText(v))
		return err
	}
	return writeJSON(a.Out, v, a.Flags.Bool("pretty"))
}

func (a *App) emitQuiet(v any) error {
	switch t := v.(type) {
	case map[string]any:
		if id, ok := t["id"].(string); ok && id != "" {
			_, err := fmt.Fprintln(a.Out, id)
			return err
		}
		if items, ok := t["items"].([]any); ok {
			return a.emitQuiet(items)
		}
	case []any:
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				if id, ok := m["id"].(string); ok && id != "" {
					if _, err := fmt.Fprintln(a.Out, id); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return writeJSON(a.Out, v, false)
}

func (a *App) shape(raw any, compact any) any {
	if f := a.Flags.Str("fields"); f != "" {
		return projectFields(mergedView(raw, compact), f)
	}
	if a.Flags.Bool("full") {
		return raw
	}
	return compact
}

func mergedView(raw any, compact any) any {
	rm, okRaw := raw.(map[string]any)
	cm, okCompact := compact.(map[string]any)
	if !okRaw || !okCompact {
		return compact
	}
	out := make(map[string]any, len(rm)+len(cm))
	for k, v := range rm {
		out[k] = v
	}
	for k, v := range cm {
		out[k] = v
	}
	return out
}

func (a *App) out(raw any, compact any) error {
	return a.emit(a.shape(raw, compact))
}

func (a *App) outList(rawItems []any, shapeOne func(any) map[string]any, total int) error {
	items := make([]any, 0, len(rawItems))
	for _, raw := range rawItems {
		items = append(items, a.shape(raw, shapeOne(raw)))
	}
	return a.emit(map[string]any{
		"count":    len(items),
		"total":    total,
		"has_more": total > len(items),
		"items":    items,
	})
}

func (a *App) boardDefaultSource() (string, string, error) {
	if v := a.Flags.Str("board"); v != "" {
		return v, "flag", nil
	}
	if a.LinkErr != nil {
		return "", "", invalidLinkErr(a.LinkPath, a.LinkErr)
	}
	if a.Link.Board != "" {
		return a.Link.Board, "directory", nil
	}
	if v := os.Getenv("TRELLO_CLI_BOARD"); v != "" {
		return v, "env", nil
	}
	if a.Cfg.Board != "" {
		return a.Cfg.Board, "config", nil
	}
	return "", "", nil
}

func (a *App) clientOrErr() (*trello.Client, error) {
	if a.client != nil {
		return a.client, nil
	}
	key := firstNonEmpty(a.Flags.Str("key"), os.Getenv("TRELLO_API_KEY"), a.Cfg.Key)
	token := firstNonEmpty(a.Flags.Str("token"), os.Getenv("TRELLO_TOKEN"), os.Getenv("TRELLO_API_TOKEN"), a.Cfg.Token)
	if key == "" {
		return nil, authErr("Trello API key not found",
			"set TRELLO_API_KEY, or create a key at https://trello.com/power-ups/admin")
	}
	if token == "" {
		return nil, authErr("Trello token not found",
			"set TRELLO_TOKEN; open the URL from 'trello-cli auth url' to generate one")
	}
	base := firstNonEmpty(a.Flags.Str("api-base"), os.Getenv("TRELLO_CLI_API_BASE"), trello.DefaultBaseURL)
	c := trello.New(key, token, seconds(a.Flags.Int("timeout")))
	c.BaseURL = base
	a.client = c
	return c, nil
}

func (a *App) Req(method, path string, q url.Values, body ...any) (any, error) {
	var payload any
	if len(body) > 0 {
		payload = body[0]
	}
	c, err := a.clientOrErr()
	if err != nil {
		return nil, err
	}
	if a.Flags.Bool("verbose") && !a.traceReady {
		a.traceReady = true
		c.Trace = func(t trello.Trace) {
			_ = writeJSON(a.Err, map[string]any{"http": map[string]any{
				"method":  t.Method,
				"path":    t.Path,
				"status":  t.Status,
				"ms":      t.Duration.Milliseconds(),
				"attempt": t.Attempt,
			}}, false)
		}
	}
	v, err := c.Do(context.Background(), method, path, q, payload)
	if err != nil {
		return nil, mapAPIError(err)
	}
	return v, nil
}

func (a *App) Write(method, path string, q url.Values, body any) (any, error) {
	if a.Flags.Bool("dry-run") {
		req := map[string]any{"method": method, "path": path}
		if len(q) > 0 {
			req["query"] = q
		}
		if body != nil {
			req["body"] = body
		}
		if err := a.emit(map[string]any{"dry_run": true, "request": req}); err != nil {
			return nil, err
		}
		return nil, errDryRun
	}
	return a.Req(method, path, q, body)
}

func mapAPIError(err error) error {
	var te *trello.Error
	if errors.As(err, &te) {
		switch te.Code {
		case "not_found":
			return &CodedError{Code: "not_found", Message: te.Message, Exit: exitNotFound}
		case "auth":
			return &CodedError{Code: "auth", Message: te.Message, Hint: "check TRELLO_API_KEY and TRELLO_TOKEN; get a token with: trello-cli auth url", Exit: exitAuth}
		case "rate_limited":
			return &CodedError{Code: "rate_limited", Message: "Trello rate limit hit after retries", Hint: "wait a few seconds and retry", Exit: exitRateLimit}
		case "invalid":
			return &CodedError{Code: "invalid", Message: te.Message, Exit: exitInvalid}
		case "timeout":
			return &CodedError{Code: "timeout", Message: te.Message, Hint: "raise --timeout", Exit: exitUpstream}
		default:
			return &CodedError{Code: "upstream", Message: te.Message, Exit: exitUpstream}
		}
	}
	return &CodedError{Code: "internal", Message: err.Error(), Exit: exitInternal}
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func seconds(n int) time.Duration {
	return time.Duration(n) * time.Second
}
