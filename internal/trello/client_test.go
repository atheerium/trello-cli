package trello

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRetriesRateLimit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("slow down"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	c := New("k", "t", 2*time.Second)
	c.BaseURL = srv.URL
	c.Attempts = 3
	c.Trace = func(tr Trace) {
		if tr.Path != "/ping" {
			t.Fatalf("trace path: %s", tr.Path)
		}
	}
	start := time.Now()
	v, err := c.Get(context.Background(), "/ping", nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls: %d", calls)
	}
	if v.(map[string]any)["ok"] != true {
		t.Fatalf("value: %#v", v)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("retry took too long: %v", time.Since(start))
	}
}

func TestAuthErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid token"))
	}))
	defer srv.Close()

	c := New("k", "bad", time.Second)
	c.BaseURL = srv.URL
	_, err := c.Get(context.Background(), "/members/me", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	te := err.(*Error)
	if te.Code != "auth" {
		t.Fatalf("code: %s", te.Code)
	}
}

func TestNotFoundMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer srv.Close()

	c := New("k", "t", time.Second)
	c.BaseURL = srv.URL
	_, err := c.Get(context.Background(), "/boards/none", nil)
	if err == nil || err.(*Error).Code != "not_found" {
		t.Fatalf("err: %v", err)
	}
}

func TestSendsJSONBodyAndCredentials(t *testing.T) {
	var got map[string]any
	var key, token string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.URL.Query().Get("key")
		token = r.URL.Query().Get("token")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "x"})
	}))
	defer srv.Close()

	c := New("the-key", "the-token", time.Second)
	c.BaseURL = srv.URL
	if _, err := c.Send(context.Background(), http.MethodPost, "/cards", nil, map[string]any{"name": "n"}); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "n" {
		t.Fatalf("body: %#v", got)
	}
	if key != "the-key" || token != "the-token" {
		t.Fatalf("credentials: %q %q", key, token)
	}
}

func TestEmptySuccessBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New("k", "t", time.Second)
	c.BaseURL = srv.URL
	v, err := c.Send(context.Background(), http.MethodDelete, "/cards/x", nil, nil)
	if err != nil || v != nil {
		t.Fatalf("v=%v err=%v", v, err)
	}
}
