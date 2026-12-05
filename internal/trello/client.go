// Package trello is a small, dependency-free client for the Trello REST API.
//
// It is deliberately thin: decode into generic JSON values so callers can
// project exactly the fields they need, and turn any non-2xx response into a
// typed *Error with a stable code the CLI can map to an exit status.
package trello

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.trello.com/1"

type Error struct {
	Status    int
	Code      string
	Message   string
	Retryable bool
}

func (e *Error) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("%s (HTTP %d): %s", e.Code, e.Status, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

type Trace struct {
	Method   string
	Path     string
	Status   int
	Duration time.Duration
	Attempt  int
}

type Client struct {
	BaseURL  string
	Key      string
	Token    string
	HTTP     *http.Client
	Attempts int
	Trace    func(Trace)
}

func New(key, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		BaseURL:  DefaultBaseURL,
		Key:      key,
		Token:    token,
		HTTP:     &http.Client{Timeout: timeout},
		Attempts: 4,
	}
}

func (c *Client) Get(ctx context.Context, path string, q url.Values) (any, error) {
	return c.Do(ctx, http.MethodGet, path, q, nil)
}

func (c *Client) Send(ctx context.Context, method, path string, q url.Values, body any) (any, error) {
	return c.Do(ctx, method, path, q, body)
}

// Do performs one logical request, retrying rate limits and transient failures.
func (c *Client) Do(ctx context.Context, method, path string, q url.Values, body any) (any, error) {
	attempts := c.Attempts
	if attempts <= 0 {
		attempts = 4
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	query := cloneValues(q != nil, q)

	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, &Error{Code: "invalid", Message: "encode request body: " + err.Error()}
		}
		payload = b
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		qq := cloneValues(true, query)
		qq.Set("key", c.Key)
		qq.Set("token", c.Token)

		req, err := http.NewRequestWithContext(ctx, method, base+"/"+strings.TrimLeft(path, "/")+"?"+qq.Encode(), bytes.NewReader(payload))
		if err != nil {
			return nil, &Error{Code: "invalid", Message: err.Error()}
		}
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		start := time.Now()
		resp, err := c.HTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, &Error{Code: "timeout", Message: ctx.Err().Error()}
			}
			lastErr = &Error{Code: "network", Message: err.Error(), Retryable: true}
			if attempt < attempts {
				sleep(ctx, backoff(attempt, 0))
				continue
			}
			return nil, lastErr
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if c.Trace != nil {
			c.Trace(Trace{Method: method, Path: path, Status: resp.StatusCode, Duration: time.Since(start), Attempt: attempt})
		}
		if readErr != nil {
			lastErr = &Error{Status: resp.StatusCode, Code: "network", Message: readErr.Error(), Retryable: true}
			if attempt < attempts {
				sleep(ctx, backoff(attempt, 0))
				continue
			}
			return nil, lastErr
		}

		if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			trimmed := bytes.TrimSpace(data)
			if len(trimmed) == 0 {
				return nil, nil
			}
			var v any
			if err := json.Unmarshal(trimmed, &v); err != nil {
				return string(trimmed), nil
			}
			return v, nil
		}

		apiErr := parseError(resp.StatusCode, data)
		if apiErr.Retryable && attempt < attempts {
			lastErr = apiErr
			sleep(ctx, backoff(attempt, retryAfter(resp.Header)))
			continue
		}
		return nil, apiErr
	}
	return nil, lastErr
}

func parseError(status int, body []byte) *Error {
	msg := strings.TrimSpace(string(body))
	var obj map[string]any
	if json.Unmarshal(body, &obj) == nil {
		if m, ok := obj["message"].(string); ok && m != "" {
			msg = m
		} else if m, ok := obj["error"].(string); ok && m != "" {
			msg = m
		}
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	e := &Error{Status: status, Message: msg}
	switch {
	case status == 401 || status == 403:
		e.Code = "auth"
	case status == 404:
		e.Code = "not_found"
	case status == 429:
		e.Code = "rate_limited"
		e.Retryable = true
	case status >= 500:
		e.Code = "upstream"
		e.Retryable = true
	case status == 400 || status == 422:
		e.Code = "invalid"
	default:
		e.Code = "http"
	}
	lower := strings.ToLower(msg)
	if e.Code == "invalid" && (strings.Contains(lower, "invalid key") || strings.Contains(lower, "invalid token") || strings.Contains(lower, "unauthorized")) {
		e.Code = "auth"
	}
	return e
}

func retryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		if secs > 30 {
			secs = 30
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		d := time.Until(t)
		if d > 0 && d < 30*time.Second {
			return d
		}
	}
	return 0
}

func backoff(attempt int, hint time.Duration) time.Duration {
	d := hint
	if d <= 0 {
		base := 300*time.Millisecond + time.Duration(rand.Intn(200))*time.Millisecond
		d = base << (attempt - 1)
	}
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func cloneValues(nonNil bool, in url.Values) url.Values {
	out := url.Values{}
	if in == nil {
		return out
	}
	for k, vs := range in {
		cp := make([]string, len(vs))
		copy(cp, vs)
		out[k] = cp
	}
	return out
}
