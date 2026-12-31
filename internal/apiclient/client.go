// Package apiclient is the only HTTP client of the Laravel backend (desktop
// §9.1). One Do call decodes BE's envelope {success, data, meta, error};
// a failure becomes *APIError, a transport failure *NetError. Bodies are
// never logged; only method, path, status and timing are.
package apiclient

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Meta is the envelope's meta block plus transport facts.
type Meta struct {
	RequestID    string          `json:"request_id"`
	ServerTime   string          `json:"server_time,omitempty"`
	OfflineGrant string          `json:"offline_grant,omitempty"`
	NextAfterID  *string         `json:"next_after_id,omitempty"`
	HasMore      *bool           `json:"has_more,omitempty"`
	NextCursor   json.RawMessage `json:"next_cursor,omitempty"`
	// Date is the HTTP Date header (fallback trusted time, BACKEND_GAPS #10).
	Date time.Time `json:"-"`
	// Status is the HTTP status code.
	Status int `json:"-"`
	// sentToken is the bearer token this request carried.
	sentToken string
}

// Credentials supplies the bearer token and device id for authenticated
// calls, and refreshes once on 401 UNAUTHENTICATED (desktop §3.4).
type Credentials interface {
	AccessToken(ctx context.Context) (string, error)
	ServerDeviceID() string
	// RefreshAfter401 refreshes the access token after a 401; it is
	// single-flight in the implementation.
	RefreshAfter401(ctx context.Context, rejected string) error
}

// Config configures a Client.
type Config struct {
	BaseURL    func() string // ".../api/v1", read per request so Settings changes apply
	AppVersion string
	SyncSchema int
	HTTP       *http.Client
	Log        *slog.Logger
	// OnResponse observes every decoded response (server time, grants).
	OnResponse func(Meta)
	// RetryTries, RetryMin, RetryMax bound idempotent retries.
	RetryTries         int
	RetryMin, RetryMax time.Duration
	Sleep              func(ctx context.Context, d time.Duration) error // test hook
}

// Client talks to BE.
type Client struct {
	cfg   Config
	creds Credentials
}

// New builds a client. creds may be set later with SetCredentials.
func New(cfg Config) *Client {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			MaxIdleConns:          4,
			IdleConnTimeout:       90 * time.Second,
			DisableCompression:    true, // we ask for gzip ourselves and decode it
		}}
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.RetryTries <= 0 {
		cfg.RetryTries = 3
	}
	if cfg.RetryMin <= 0 {
		cfg.RetryMin = time.Second
	}
	if cfg.RetryMax <= 0 {
		cfg.RetryMax = 30 * time.Second
	}
	if cfg.Sleep == nil {
		cfg.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	return &Client{cfg: cfg}
}

// SetCredentials installs the session keeper.
func (c *Client) SetCredentials(cr Credentials) { c.creds = cr }

// BaseURL is the current base URL.
func (c *Client) BaseURL() string { return strings.TrimRight(c.cfg.BaseURL(), "/") }

// Request describes one call.
type Request struct {
	Method string
	Path   string // "/auth/login"
	Query  url.Values
	Body   any
	// RawBody is a pre-built JSON body (push resends the exact bytes). BE does
	// not decode gzipped requests (BACKEND_GAPS #15), so bodies go plain.
	RawBody []byte
	// Auth sends the bearer token and X-Device-Id.
	Auth bool
	// Idempotent allows automatic retries on network errors, 429, 502–504.
	Idempotent bool
	Headers    map[string]string
	Timeout    time.Duration
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Meta    json.RawMessage `json:"meta"`
	Error   json.RawMessage `json:"error"`
}

// Do performs req and decodes data into out (nil to discard).
func (c *Client) Do(ctx context.Context, req Request, out any) (Meta, error) {
	refreshed := false
	refused := "" // the token answered with 401
	attempt := 0
	for {
		attempt++
		meta, err := c.once(ctx, req, out)
		if err == nil {
			return meta, nil
		}
		var ae *APIError
		if req.Auth && errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
			c.cfg.Log.Warn("the server answered 401", "method", req.Method, "path", req.Path, "reason", ae.Code, "renewed", refreshed)
		}
		// SESSION_REVOKED goes the same way: renewing asks the server for its
		// final word, and a refusal there signs the user out (or wipes).
		if req.Auth && !refreshed && c.creds != nil && sessionRefused(err) && !(req.Path == "/auth/logout" && ae.Code == "SESSION_REVOKED") {
			// Report the token that was sent: another request may have renewed
			// it meanwhile, and the new one must not be thrown away.
			refreshed, refused = true, meta.sentToken
			if rerr := c.creds.RefreshAfter401(ctx, refused); rerr != nil {
				return meta, rerr
			}
			continue
		}
		if refreshed && errors.As(err, &ae) && ae.Status == http.StatusUnauthorized && ae.Code == "UNAUTHENTICATED" && meta.sentToken != refused {
			c.cfg.Log.Warn("the server refused a token it had just issued", "path", req.Path)
			ae.Message = "The server refused a sign-in it had just renewed. Its web server is probably not passing the Authorization header to the application. Your data is safe on this computer; the server needs correcting."
		}
		if !req.Idempotent || attempt >= c.cfg.RetryTries || !retryable(err) {
			return meta, err
		}
		wait := backoff(c.cfg.RetryMin, c.cfg.RetryMax, attempt)
		if errors.As(err, &ae) && ae.RetryAfter > 0 {
			wait = ae.RetryAfter
		}
		if serr := c.cfg.Sleep(ctx, wait); serr != nil {
			return meta, err
		}
	}
}

// sessionRefused reports a 401 about the sign-in itself. Other 401 codes (a
// wrong password when confirming a change) are answers for the user.
func sessionRefused(err error) bool {
	ae := AsAPI(err)
	return ae != nil && ae.Status == http.StatusUnauthorized && (ae.Code == "UNAUTHENTICATED" || ae.Code == "SESSION_REVOKED")
}

func backoff(min, max time.Duration, attempt int) time.Duration {
	d := min << (attempt - 1)
	if d > max || d <= 0 {
		d = max
	}
	return d
}

func retryable(err error) bool {
	var ne *NetError
	if errors.As(err, &ne) {
		return true
	}
	var ae *APIError
	if errors.As(err, &ae) {
		switch ae.Status {
		case 429, 502, 503, 504:
			return true
		}
	}
	return false
}

func (c *Client) once(ctx context.Context, req Request, out any) (Meta, error) {
	var meta Meta
	base := c.BaseURL()
	if base == "" {
		return meta, &NetError{Op: "config", Err: errors.New("no server address configured")}
	}
	u := base + req.Path
	if len(req.Query) > 0 {
		u += "?" + req.Query.Encode()
	}
	var body io.Reader
	switch {
	case req.RawBody != nil:
		body = bytes.NewReader(req.RawBody)
	case req.Body != nil:
		b, err := json.Marshal(req.Body)
		if err != nil {
			return meta, fmt.Errorf("apiclient: encode %s: %w", req.Path, err)
		}
		body = bytes.NewReader(b)
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	hr, err := http.NewRequestWithContext(ctx, req.Method, u, body)
	if err != nil {
		return meta, fmt.Errorf("apiclient: %w", err)
	}
	rid := uuid.Must(uuid.NewV7()).String()
	hr.Header.Set("Accept", "application/json")
	hr.Header.Set("Accept-Encoding", "gzip")
	hr.Header.Set("X-Request-Id", rid)
	hr.Header.Set("X-App-Version", c.cfg.AppVersion)
	hr.Header.Set("X-Sync-Schema", strconv.Itoa(c.cfg.SyncSchema))
	if body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		hr.Header.Set(k, v)
	}
	if req.Auth {
		if c.creds == nil {
			return meta, &APIError{Status: 401, Code: "UNAUTHENTICATED", Message: "Not signed in."}
		}
		tok, err := c.creds.AccessToken(ctx)
		if err != nil {
			return meta, err
		}
		meta.sentToken = tok
		hr.Header.Set("Authorization", "Bearer "+tok)
		if d := c.creds.ServerDeviceID(); d != "" {
			hr.Header.Set("X-Device-Id", d)
		}
	}
	start := time.Now()
	resp, err := c.cfg.HTTP.Do(hr)
	if err != nil {
		c.cfg.Log.Debug("api", "method", req.Method, "path", req.Path, "request_id", rid, "err", err.Error(), "ms", time.Since(start).Milliseconds())
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			return meta, ctx.Err()
		}
		return meta, &NetError{Op: req.Method + " " + req.Path, Err: err}
	}
	defer resp.Body.Close()
	meta.Status = resp.StatusCode
	if d, perr := http.ParseTime(resp.Header.Get("Date")); perr == nil {
		meta.Date = d
	}
	var rd io.Reader = io.LimitReader(resp.Body, 64<<20)
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		zr, zerr := gzip.NewReader(rd)
		if zerr != nil {
			return meta, &NetError{Op: req.Path, Err: zerr}
		}
		defer zr.Close()
		rd = zr
	}
	raw, err := io.ReadAll(rd)
	if err != nil {
		return meta, &NetError{Op: req.Path, Err: err}
	}
	c.cfg.Log.Debug("api", "method", req.Method, "path", req.Path, "status", resp.StatusCode, "request_id", rid, "ms", time.Since(start).Milliseconds())

	if resp.StatusCode == http.StatusNoContent || (len(bytes.TrimSpace(raw)) == 0 && resp.StatusCode < 300) {
		c.observe(meta)
		return meta, nil
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 500 || resp.StatusCode == 404 && !json.Valid(raw) {
			return meta, &APIError{Status: resp.StatusCode, Code: statusCode(resp.StatusCode), Message: http.StatusText(resp.StatusCode)}
		}
		return meta, &APIError{Status: resp.StatusCode, Code: statusCode(resp.StatusCode), Message: "The server sent a response the app could not read."}
	}
	if len(env.Meta) > 0 {
		_ = json.Unmarshal(env.Meta, &meta)
	}
	if !env.Success || resp.StatusCode >= 400 {
		ae := decodeError(resp, env.Error)
		c.observe(meta)
		return meta, ae
	}
	c.observe(meta)
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return meta, fmt.Errorf("apiclient: decode %s: %w", req.Path, err)
		}
	}
	return meta, nil
}

func (c *Client) observe(m Meta) {
	if c.cfg.OnResponse != nil {
		c.cfg.OnResponse(m)
	}
}

func statusCode(status int) string {
	switch status {
	case 401:
		return "UNAUTHENTICATED"
	case 403:
		return "FORBIDDEN"
	case 404:
		return "NOT_FOUND"
	case 413:
		return "PAYLOAD_TOO_LARGE"
	case 426:
		return "CLIENT_UPGRADE_REQUIRED"
	case 429:
		return "RATE_LIMITED"
	}
	if status >= 500 {
		return "SERVER_ERROR"
	}
	return "MALFORMED_REQUEST"
}

// ServerTime returns the best server time from meta (server_time, else Date).
func (m Meta) ServerTimeOrDate() (time.Time, bool) {
	if m.ServerTime != "" {
		if t, err := time.Parse(time.RFC3339, m.ServerTime); err == nil {
			return t, true
		}
	}
	if !m.Date.IsZero() {
		return m.Date, true
	}
	return time.Time{}, false
}
