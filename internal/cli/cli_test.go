package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testBoardID = "b00000000000000000000001"
	testListID  = "a00000000000000000000001"
	testCardID  = "c00000000000000000000001"
)

type mockTrello struct {
	calls []string
	body  map[string]any
	route func(w http.ResponseWriter, r *http.Request) bool
}

func newMock(t *testing.T) (*mockTrello, *httptest.Server) {
	t.Helper()
	m := &mockTrello{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.calls = append(m.calls, r.Method+" "+r.URL.Path)
		if m.route != nil && m.route(w, r) {
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return m, srv
}

func (m *mockTrello) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func runCLI(t *testing.T, srv *httptest.Server, args []string, stdin string) (int, map[string]any, string) {
	t.Helper()
	return runCLIEnv(t, srv, args, stdin, nil)
}

func runCLIEnv(t *testing.T, srv *httptest.Server, args []string, stdin string, extra map[string]string) (int, map[string]any, string) {
	t.Helper()
	t.Setenv("TRELLO_CLI_API_BASE", srv.URL)
	t.Setenv("TRELLO_API_KEY", "key")
	t.Setenv("TRELLO_TOKEN", "token")
	t.Setenv("TRELLO_API_TOKEN", "")
	t.Setenv("TRELLO_CLI_BOARD", "")
	t.Setenv("TRELLO_CLI_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if _, ok := extra["TRELLO_CLI_LINK"]; !ok {
		t.Setenv("TRELLO_CLI_LINK", filepath.Join(t.TempDir(), "no-link.json"))
	}
	for k, v := range extra {
		t.Setenv(k, v)
	}

	var out, errOut bytes.Buffer
	code := Main(args, strings.NewReader(stdin), &out, &errOut)
	var parsed map[string]any
	source := out.Bytes()
	if out.Len() == 0 {
		source = errOut.Bytes()
	}
	if len(source) > 0 {
		if err := json.Unmarshal(source, &parsed); err != nil {
			t.Fatalf("output is not one JSON document: %v\n%s", err, source)
		}
	}
	return code, parsed, errOut.String()
}

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func TestBoardLsEnvelope(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{
				map[string]any{"id": testBoardID, "name": "Alpha", "closed": false, "url": "https://trello.com/b/aaaaaaaa/alpha"},
				map[string]any{"id": "b00000000000000000000002", "name": "Beta", "closed": true},
			})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"board", "ls", "--limit", "1"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["count"].(float64) != 1 || out["total"].(float64) != 2 || out["has_more"].(bool) != true {
		t.Fatalf("unexpected envelope: %#v", out)
	}
	items := out["items"].([]any)
	if items[0].(map[string]any)["name"] != "Alpha" {
		t.Fatalf("unexpected item: %#v", items[0])
	}
}

func TestSnapshotGroupsSortsAndResolvesLabels(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/boards/"+testBoardID {
			m.writeJSON(w, map[string]any{
				"id": testBoardID, "name": "Alpha", "desc": "d", "closed": false,
				"prefs":   map[string]any{"permissionLevel": "private"},
				"labels":  []any{map[string]any{"id": "lb1", "name": "Bug", "color": "red"}},
				"members": []any{map[string]any{"id": "m1", "username": "bob", "fullName": "Bob B"}},
				"lists": []any{
					map[string]any{"id": "l2", "name": "Later", "pos": 2.0},
					map[string]any{"id": "l1", "name": "Now", "pos": 1.0},
				},
				"cards": []any{
					map[string]any{"id": "c2", "name": "second", "idList": "l1", "pos": 2.0, "desc": "body", "idLabels": []any{"lb1"}, "idMembers": []any{"m1"}},
					map[string]any{"id": "c1", "name": "first", "idList": "l1", "pos": 1.0},
					map[string]any{"id": "c3", "name": "orphan", "idList": "gone", "pos": 1.0},
				},
			})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"snapshot", testBoardID}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	lists := out["lists"].([]any)
	if len(lists) != 2 {
		t.Fatalf("lists: %#v", lists)
	}
	first := lists[0].(map[string]any)
	if first["name"] != "Now" {
		t.Fatalf("lists not sorted by pos: %#v", lists)
	}
	cards := first["cards"].([]any)
	if len(cards) != 2 || cards[0].(map[string]any)["name"] != "first" {
		t.Fatalf("cards not sorted: %#v", cards)
	}
	second := cards[1].(map[string]any)
	labels := second["labels"].([]any)
	if len(labels) != 1 || labels[0].(map[string]any)["name"] != "Bug" {
		t.Fatalf("idLabels not expanded: %#v", second)
	}
	members := second["members"].([]any)
	if len(members) != 1 || members[0].(map[string]any)["username"] != "bob" {
		t.Fatalf("idMembers not expanded: %#v", second)
	}
	if out["counts"].(map[string]any)["cards"].(float64) != 3 {
		t.Fatalf("counts: %#v", out["counts"])
	}
	if len(out["orphan_cards"].([]any)) != 1 {
		t.Fatalf("orphans: %#v", out["orphan_cards"])
	}
	code, projected, errOut := runCLI(t, srv, []string{"snapshot", testBoardID, "--fields", "board.name,counts.cards"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if projected["board"].(map[string]any)["name"] != "Alpha" {
		t.Fatalf("projection lost derived keys: %#v", projected)
	}
	if projected["counts"].(map[string]any)["cards"].(float64) != 3 {
		t.Fatalf("projection counts: %#v", projected)
	}
}

func TestCardCreateBuildsBodyAndNormalizesDue(t *testing.T) {
	m, srv := newMock(t)
	var posted map[string]any
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/lists/"+testListID:
			m.writeJSON(w, map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID})
			return true
		case r.URL.Path == "/boards/"+testBoardID:
			m.writeJSON(w, map[string]any{"id": testBoardID, "name": "Alpha", "closed": false})
			return true
		case r.URL.Path == "/boards/"+testBoardID+"/labels":
			m.writeJSON(w, []any{map[string]any{"id": "lb1", "name": "Bug", "color": "red"}})
			return true
		case r.URL.Path == "/lists/"+testListID+"/cards" && r.Method == "GET":
			m.writeJSON(w, []any{})
			return true
		case r.URL.Path == "/cards" && r.Method == "POST":
			if err := decode(r, &posted); err != nil {
				t.Errorf("decode body: %v", err)
			}
			m.writeJSON(w, map[string]any{"id": testCardID, "name": posted["name"], "idList": testListID, "closed": false})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{
		"card", "create", "Fix", "login", "--list", testListID,
		"--due", "2026-12-10", "--labels", "Bug", "--desc", "details",
	}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if posted["name"] != "Fix login" {
		t.Fatalf("name not joined: %#v", posted)
	}
	if posted["due"] != "2026-12-10T12:00:00.000Z" {
		t.Fatalf("due not normalized: %#v", posted["due"])
	}
	if posted["idLabels"] != "lb1" {
		t.Fatalf("label not resolved: %#v", posted)
	}
	if out["id"] != testCardID {
		t.Fatalf("output: %#v", out)
	}
}

func TestCardCreateDedupes(t *testing.T) {
	m, srv := newMock(t)
	posted := 0
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/lists/"+testListID:
			m.writeJSON(w, map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID})
			return true
		case r.URL.Path == "/lists/"+testListID+"/cards" && r.Method == "GET":
			m.writeJSON(w, []any{map[string]any{"id": testCardID, "name": "Same task", "idList": testListID, "closed": false}})
			return true
		case r.URL.Path == "/cards" && r.Method == "POST":
			posted++
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"card", "create", "Same task", "--list", testListID}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if posted != 0 {
		t.Fatalf("posted %d cards, want 0", posted)
	}
	if out["deduped"] != true || out["id"] != testCardID {
		t.Fatalf("output: %#v", out)
	}
}

func TestDryRunDoesNotWrite(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/lists/"+testListID:
			m.writeJSON(w, map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID})
			return true
		case r.URL.Path == "/lists/"+testListID+"/cards" && r.Method == "GET":
			m.writeJSON(w, []any{})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"card", "create", "Plan", "--list", testListID, "--dry-run"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["dry_run"] != true {
		t.Fatalf("output: %#v", out)
	}
	for _, call := range m.calls {
		if strings.HasPrefix(call, "POST ") {
			t.Fatalf("dry run issued a write: %v", m.calls)
		}
	}
}

func TestDestructiveRequiresYes(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/cards/"+testCardID {
			m.writeJSON(w, map[string]any{"id": testCardID, "name": "x", "idBoard": testBoardID, "idList": testListID})
			return true
		}
		return false
	}
	code, _, _ := runCLI(t, srv, []string{"card", "rm", testCardID}, "")
	if code != exitPrecond {
		t.Fatalf("exit %d, want %d", code, exitPrecond)
	}
	for _, call := range m.calls {
		if strings.HasPrefix(call, "DELETE ") {
			t.Fatalf("deleted without --yes: %v", m.calls)
		}
	}
}

func TestAmbiguousNameReturnsCandidates(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{
				map[string]any{"id": "b1", "name": "Same"},
				map[string]any{"id": "b2", "name": "Same"},
			})
			return true
		}
		return false
	}
	code, out, _ := runCLI(t, srv, []string{"resolve", "board", "Same"}, "")
	if code != exitAmbiguous {
		t.Fatalf("exit %d", code)
	}
	inner := out["error"].(map[string]any)
	cands := inner["candidates"].([]any)
	if len(cands) != 2 {
		t.Fatalf("candidates: %#v", inner)
	}
}

func TestCommentFromStdin(t *testing.T) {
	m, srv := newMock(t)
	var posted map[string]any
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/cards/"+testCardID:
			m.writeJSON(w, map[string]any{"id": testCardID, "name": "x", "idBoard": testBoardID, "idList": testListID})
			return true
		case r.URL.Path == "/cards/"+testCardID+"/actions/comments" && r.Method == "POST":
			_ = decode(r, &posted)
			m.writeJSON(w, map[string]any{"id": "a1", "type": "commentCard", "date": "2026-01-01T00:00:00Z", "data": map[string]any{"text": posted["text"]}})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"card", "comment", testCardID, "--stdin"}, "hello from stdin")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if posted["text"] != "hello from stdin" {
		t.Fatalf("body: %#v", posted)
	}
	if out["text"] != "hello from stdin" {
		t.Fatalf("output: %#v", out)
	}
}

func TestFieldsProjectionOnList(t *testing.T) {
	m, srv := newMock(t)
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{map[string]any{"id": "b1", "name": "Alpha", "desc": "hidden", "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"board", "ls", "--fields", "id,name"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	item := out["items"].([]any)[0].(map[string]any)
	if len(item) != 2 || item["name"] != "Alpha" {
		t.Fatalf("projection: %#v", item)
	}
}

func TestUnknownFlagIsUsageError(t *testing.T) {
	_, srv := newMock(t)
	code, out, _ := runCLI(t, srv, []string{"board", "ls", "--bogus"}, "")
	if code != exitUsage {
		t.Fatalf("exit %d", code)
	}
	if out["error"].(map[string]any)["code"] != "usage" {
		t.Fatalf("output: %#v", out)
	}
}

func TestMissingCredentials(t *testing.T) {
	_, srv := newMock(t)
	t.Setenv("TRELLO_CLI_API_BASE", srv.URL)
	t.Setenv("TRELLO_API_KEY", "")
	t.Setenv("TRELLO_TOKEN", "")
	t.Setenv("TRELLO_API_TOKEN", "")
	t.Setenv("TRELLO_CLI_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	var out, errOut bytes.Buffer
	code := Main([]string{"board", "ls"}, strings.NewReader(""), &out, &errOut)
	if code != exitAuth {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 {
		t.Fatalf("errors must go to stderr, stdout=%s", out.String())
	}
	var parsed map[string]any
	if err := json.Unmarshal(errOut.Bytes(), &parsed); err != nil {
		t.Fatalf("not JSON: %s", errOut.String())
	}
}

func TestOverdueExcludesCompleted(t *testing.T) {
	due := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	card := map[string]any{"due": due, "dueComplete": true}
	if matchesDue(card, "overdue") {
		t.Fatal("completed card counted as overdue")
	}
	card["dueComplete"] = false
	if !matchesDue(card, "overdue") {
		t.Fatal("open past-due card not counted as overdue")
	}
}

func TestBoardCreateDryRunPlansLists(t *testing.T) {
	m, srv := newMock(t)
	code, out, errOut := runCLI(t, srv, []string{"board", "create", "Test board", "--lists", "Todo,Doing", "--dry-run"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	reqs := out["requests"].([]any)
	if len(reqs) != 3 {
		t.Fatalf("requests: %#v", reqs)
	}
	last := reqs[2].(map[string]any)["body"].(map[string]any)
	if last["name"] != "Doing" || last["idBoard"] != "<new-board-id>" {
		t.Fatalf("placeholder: %#v", last)
	}
	for _, call := range m.calls {
		if strings.HasPrefix(call, "POST ") {
			t.Fatalf("dry run wrote: %v", m.calls)
		}
	}
}

func writeLink(t *testing.T, path, boardID, name string) {
	t.Helper()
	data, err := json.Marshal(map[string]string{"board": boardID, "name": name})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLinkWritesAndDrivesDefaultBoard(t *testing.T) {
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	extra := map[string]string{"TRELLO_CLI_LINK": linkPath}
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/members/me/boards":
			m.writeJSON(w, []any{map[string]any{"id": testBoardID, "name": "Alpha", "closed": false}})
			return true
		case "/boards/" + testBoardID:
			m.writeJSON(w, map[string]any{"id": testBoardID, "name": "Alpha", "closed": false})
			return true
		case "/boards/" + testBoardID + "/lists":
			m.writeJSON(w, []any{map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID, "pos": 1.0, "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"link", "Alpha"}, "", extra)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["linked"] != true {
		t.Fatalf("output: %#v", out)
	}
	data, err := os.ReadFile(linkPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["board"] != testBoardID || saved["name"] != "Alpha" {
		t.Fatalf("link file: %#v", saved)
	}

	m.calls = nil
	code, out, errOut = runCLIEnv(t, srv, []string{"list", "ls"}, "", extra)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["name"] != "Todo" {
		t.Fatalf("items: %#v", items)
	}
	used := false
	for _, call := range m.calls {
		if call == "GET /boards/"+testBoardID+"/lists" {
			used = true
		}
	}
	if !used {
		t.Fatalf("linked board not used: %v", m.calls)
	}
}

func TestLinkWritesToWorkingDirectory(t *testing.T) {
	m, srv := newMock(t)
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{map[string]any{"id": testBoardID, "name": "Alpha", "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"link", "Alpha"}, "", map[string]string{"TRELLO_CLI_LINK": ""})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	path := filepath.Join(dir, ".trello-cli.json")
	if out["file"] != path {
		t.Fatalf("file: %#v, want %q", out["file"], path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("link file not written: %v", err)
	}
}

func TestDirectoryLinkBeatsEnvBoard(t *testing.T) {
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	writeLink(t, linkPath, testBoardID, "Alpha")
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/boards/" + testBoardID:
			m.writeJSON(w, map[string]any{"id": testBoardID, "name": "Alpha", "closed": false})
			return true
		case "/boards/" + testBoardID + "/lists":
			m.writeJSON(w, []any{map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID, "pos": 1.0, "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"list", "ls"}, "", map[string]string{
		"TRELLO_CLI_LINK":  linkPath,
		"TRELLO_CLI_BOARD": "Other",
	})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["items"].([]any)[0].(map[string]any)["name"] != "Todo" {
		t.Fatalf("output: %#v", out)
	}
	for _, call := range m.calls {
		if strings.Contains(call, "Other") {
			t.Fatalf("environment board used over link: %v", m.calls)
		}
	}
}

func TestBoardFlagOverridesLink(t *testing.T) {
	const otherID = "b00000000000000000000002"
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	writeLink(t, linkPath, testBoardID, "Alpha")
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/members/me/boards":
			m.writeJSON(w, []any{map[string]any{"id": otherID, "name": "Other", "closed": false}})
			return true
		case "/boards/" + otherID + "/lists":
			m.writeJSON(w, []any{map[string]any{"id": "a00000000000000000000002", "name": "Other list", "idBoard": otherID, "pos": 1.0, "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"list", "ls", "--board", "Other"}, "", map[string]string{"TRELLO_CLI_LINK": linkPath})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["items"].([]any)[0].(map[string]any)["name"] != "Other list" {
		t.Fatalf("output: %#v", out)
	}
	for _, call := range m.calls {
		if strings.Contains(call, testBoardID) {
			t.Fatalf("linked board used despite --board: %v", m.calls)
		}
	}
}

func TestLinkStatusAndUnlink(t *testing.T) {
	_, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	writeLink(t, linkPath, testBoardID, "Alpha")
	extra := map[string]string{"TRELLO_CLI_LINK": linkPath}
	code, out, errOut := runCLIEnv(t, srv, []string{"link"}, "", extra)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	board, ok := out["board"].(map[string]any)
	if out["linked"] != true || !ok || board["id"] != testBoardID || board["name"] != "Alpha" {
		t.Fatalf("status: %#v", out)
	}
	code, out, errOut = runCLIEnv(t, srv, []string{"unlink"}, "", extra)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["unlinked"] != true {
		t.Fatalf("unlink: %#v", out)
	}
	if _, err := os.Stat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("link file still exists: %v", err)
	}
	code, out, _ = runCLIEnv(t, srv, []string{"unlink"}, "", extra)
	if code != 0 || out["unlinked"] != false {
		t.Fatalf("second unlink: %d %#v", code, out)
	}
}

func TestLinkDryRunWritesNothing(t *testing.T) {
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{map[string]any{"id": testBoardID, "name": "Alpha", "closed": false}})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"link", "Alpha", "--dry-run"}, "", map[string]string{"TRELLO_CLI_LINK": linkPath})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if out["dry_run"] != true {
		t.Fatalf("output: %#v", out)
	}
	if _, err := os.Stat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote a link file: %v", err)
	}
}

func TestBoardLsMarksLinkedBoard(t *testing.T) {
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	writeLink(t, linkPath, testBoardID, "Alpha")
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/members/me/boards" {
			m.writeJSON(w, []any{
				map[string]any{"id": testBoardID, "name": "Alpha", "closed": false},
				map[string]any{"id": "b00000000000000000000002", "name": "Beta", "closed": false},
			})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"board", "ls"}, "", map[string]string{"TRELLO_CLI_LINK": linkPath})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	items := out["items"].([]any)
	if items[0].(map[string]any)["linked"] != true {
		t.Fatalf("linked board not marked: %#v", items[0])
	}
	if _, ok := items[1].(map[string]any)["linked"]; ok {
		t.Fatalf("unlinked board marked: %#v", items[1])
	}
}

func TestDoctorReportsDirectoryLink(t *testing.T) {
	m, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	writeLink(t, linkPath, testBoardID, "Alpha")
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/members/me":
			m.writeJSON(w, map[string]any{"id": "m1", "username": "bob"})
			return true
		case "/boards/" + testBoardID:
			m.writeJSON(w, map[string]any{"id": testBoardID, "name": "Alpha", "closed": false})
			return true
		}
		return false
	}
	code, out, errOut := runCLIEnv(t, srv, []string{"doctor"}, "", map[string]string{"TRELLO_CLI_LINK": linkPath})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var linkCheck, boardCheck map[string]any
	for _, raw := range out["checks"].([]any) {
		c := raw.(map[string]any)
		switch c["name"] {
		case "directory_link":
			linkCheck = c
		case "default_board":
			boardCheck = c
		}
	}
	if linkCheck["ok"] != true || linkCheck["file"] != linkPath {
		t.Fatalf("link check: %#v", linkCheck)
	}
	if boardCheck["source"] != "directory" || boardCheck["ok"] != true {
		t.Fatalf("board check: %#v", boardCheck)
	}
}

func TestInvalidLinkIsUsageError(t *testing.T) {
	_, srv := newMock(t)
	linkPath := filepath.Join(t.TempDir(), ".trello-cli.json")
	if err := os.WriteFile(linkPath, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLIEnv(t, srv, []string{"list", "ls"}, "", map[string]string{"TRELLO_CLI_LINK": linkPath})
	if code != exitUsage {
		t.Fatalf("exit %d", code)
	}
	inner := out["error"].(map[string]any)
	if inner["code"] != "usage" || !strings.Contains(inner["message"].(string), "invalid directory link file") {
		t.Fatalf("error: %#v", inner)
	}
}

func TestListCreateDedupes(t *testing.T) {
	m, srv := newMock(t)
	posted := 0
	m.route = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/boards/"+testBoardID:
			m.writeJSON(w, map[string]any{"id": testBoardID, "name": "Alpha"})
			return true
		case r.URL.Path == "/boards/"+testBoardID+"/lists":
			m.writeJSON(w, []any{map[string]any{"id": testListID, "name": "Todo", "idBoard": testBoardID, "closed": false}})
			return true
		case r.URL.Path == "/lists" && r.Method == "POST":
			posted++
			return true
		}
		return false
	}
	code, out, errOut := runCLI(t, srv, []string{"list", "create", "Todo", "--board", testBoardID}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if posted != 0 || out["deduped"] != true {
		t.Fatalf("posted=%d out=%#v", posted, out)
	}
}
