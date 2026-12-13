package apiclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// APIError is a BE error envelope (BE §10.1) plus transport facts.
type APIError struct {
	Status     int
	Code       string
	Message    string
	Details    map[string][]string
	RetryAfter time.Duration
	// Wipe is set on 401 SESSION_REVOKED when the Super Admin ordered a wipe.
	Wipe bool
	// Extra keeps every other key of the error object (device list on
	// DEVICE_LIMIT_REACHED, lock holder on MATCH_LOCKED, current record on
	// VERSION_CONFLICT, …).
	Extra map[string]any
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api %d %s: %s", e.Status, e.Code, e.Message)
}

// NetError is a transport failure: the server may or may not have processed
// the request.
type NetError struct {
	Op  string
	Err error
}

func (e *NetError) Error() string { return "network: " + e.Op + ": " + e.Err.Error() }
func (e *NetError) Unwrap() error { return e.Err }

// IsNetwork reports a transport failure.
func IsNetwork(err error) bool {
	var ne *NetError
	return errors.As(err, &ne)
}

// NotSent reports whether a network error happened before the request could
// reach the server: no server address, a failed DNS lookup, or a refused or
// unreachable connection. Anything else (a timeout or a dropped connection
// after the request was written) may have been processed by the server.
func NotSent(err error) bool {
	var ne *NetError
	if !errors.As(err, &ne) {
		return false
	}
	if ne.Op == "config" {
		return true
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

// AsAPI returns the *APIError in err, or nil.
func AsAPI(err error) *APIError {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	return nil
}

// HasCode reports whether err is an APIError with code.
func HasCode(err error, code string) bool {
	ae := AsAPI(err)
	return ae != nil && ae.Code == code
}

func decodeError(resp *http.Response, raw json.RawMessage) *APIError {
	ae := &APIError{Status: resp.StatusCode, Code: statusCode(resp.StatusCode)}
	if s := resp.Header.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			ae.RetryAfter = time.Duration(n) * time.Second
		}
	}
	var m map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &m) == nil {
		if c, ok := m["code"].(string); ok && c != "" {
			ae.Code = c
		}
		if s, ok := m["message"].(string); ok {
			ae.Message = s
		}
		if d, ok := m["details"]; ok {
			ae.Details = flattenDetails(d)
			if dm, ok := d.(map[string]any); ok {
				if w, ok := dm["wipe"].(bool); ok && w {
					ae.Wipe = true
				}
			}
		}
		if w, ok := m["wipe"].(bool); ok && w {
			ae.Wipe = true
		}
		for k, v := range m {
			switch k {
			case "code", "message", "details":
			default:
				if ae.Extra == nil {
					ae.Extra = map[string]any{}
				}
				ae.Extra[k] = v
			}
		}
		if d, ok := m["details"].(map[string]any); ok {
			for k, v := range d {
				if _, isList := v.([]any); isList {
					continue
				}
				if ae.Extra == nil {
					ae.Extra = map[string]any{}
				}
				ae.Extra[k] = v
			}
		}
	}
	if ae.Message == "" {
		ae.Message = http.StatusText(resp.StatusCode)
	}
	return ae
}

// flattenDetails keeps field → messages; non-list values are left in Extra.
func flattenDetails(d any) map[string][]string {
	m, ok := d.(map[string]any)
	if !ok {
		return nil
	}
	out := map[string][]string{}
	for k, v := range m {
		switch t := v.(type) {
		case []any:
			for _, x := range t {
				if s, ok := x.(string); ok {
					out[k] = append(out[k], s)
				}
			}
		case string:
			out[k] = []string{t}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
