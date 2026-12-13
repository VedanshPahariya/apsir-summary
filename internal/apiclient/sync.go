package apiclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SnapshotType is one resource type with its visible row count.
type SnapshotType struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// SnapshotStart is POST /sync/snapshot.
type SnapshotStart struct {
	SnapshotID    string         `json:"snapshot_id"`
	CursorSeq     int64          `json:"cursor_seq"`
	ExpiresAt     string         `json:"expires_at"`
	ResourceTypes []SnapshotType `json:"resource_types"`
}

// StartSnapshot is POST /sync/snapshot.
func (c *Client) StartSnapshot(ctx context.Context) (SnapshotStart, error) {
	var out SnapshotStart
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/sync/snapshot", Auth: true}, &out)
	return out, err
}

// SnapshotPage is one keyset page of raw rows.
type SnapshotPage struct {
	Rows        []map[string]any
	NextAfterID string
	HasMore     bool
}

// SnapshotPage is GET /sync/snapshot/{id}/{type}?after_id=&limit=.
func (c *Client) SnapshotPage(ctx context.Context, snapshotID, typ, afterID string, limit int) (SnapshotPage, error) {
	q := url.Values{"limit": {strconv.Itoa(limit)}}
	if afterID != "" {
		q.Set("after_id", afterID)
	}
	var rows []map[string]any
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/sync/snapshot/" + url.PathEscape(snapshotID) + "/" + url.PathEscape(typ),
		Query: q, Auth: true, Idempotent: true}, &rows)
	p := SnapshotPage{Rows: rows}
	if m.NextAfterID != nil {
		p.NextAfterID = *m.NextAfterID
	}
	if m.HasMore != nil {
		p.HasMore = *m.HasMore
	}
	return p, err
}

// CompleteSnapshot is POST /sync/snapshot/{id}/complete.
func (c *Client) CompleteSnapshot(ctx context.Context, snapshotID string) (int64, error) {
	var out struct {
		Cursor int64 `json:"cursor"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/sync/snapshot/" + url.PathEscape(snapshotID) + "/complete", Auth: true, Idempotent: true}, &out)
	return out.Cursor, err
}

// Change is one pull change.
type Change struct {
	Seq     int64          `json:"seq"`
	Type    string         `json:"type"`
	ID      string         `json:"id"`
	Op      string         `json:"op"` // upsert | delete | revoke | stub
	Version int64          `json:"version"`
	Record  map[string]any `json:"record"`
}

// PullPage is GET /sync/pull.
type PullPage struct {
	Changes    []Change `json:"changes"`
	NextCursor int64    `json:"next_cursor"`
	HasMore    bool     `json:"has_more"`
	ServerSeq  int64    `json:"server_seq"`
}

// Pull is GET /sync/pull?cursor=&limit=.
func (c *Client) Pull(ctx context.Context, cursor int64, limit int) (PullPage, Meta, error) {
	var out PullPage
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/sync/pull", Auth: true, Idempotent: true,
		Query: url.Values{"cursor": {strconv.FormatInt(cursor, 10)}, "limit": {strconv.Itoa(limit)}}}, &out)
	return out, m, err
}

// PushMutation is one mutation in a push batch (BE §8.5).
type PushMutation struct {
	MutationID      string         `json:"mutation_id"`
	Type            string         `json:"type"`
	ID              string         `json:"id"`
	Op              string         `json:"op"`
	BaseVersion     *int64         `json:"base_version"`
	Fields          map[string]any `json:"fields,omitempty"`
	ClientChangedAt string         `json:"client_changed_at"`
}

// PushBody is the push request.
type PushBody struct {
	BatchID       string         `json:"batch_id"`
	SchemaVersion int            `json:"schema_version"`
	Mutations     []PushMutation `json:"mutations"`
}

// PushResult is one per-mutation result.
type PushResult struct {
	MutationID       string              `json:"mutation_id"`
	Status           string              `json:"status"`
	ID               string              `json:"id,omitempty"`
	ResultingVersion *int64              `json:"resulting_version,omitempty"`
	Record           map[string]any      `json:"record,omitempty"`
	ErrorCode        string              `json:"error_code,omitempty"`
	Message          string              `json:"message,omitempty"`
	Details          json.RawMessage     `json:"details,omitempty"`
	Duplicate        bool                `json:"duplicate,omitempty"`
	ConflictID       string              `json:"conflict_id,omitempty"`
	LostFields       json.RawMessage     `json:"lost_fields,omitempty"`
	Errors           map[string][]string `json:"errors,omitempty"`
}

// Push sends the exact JSON body of a frozen batch (POST /sync/push).
func (c *Client) Push(ctx context.Context, body []byte) ([]PushResult, Meta, error) {
	var out struct {
		Results []PushResult `json:"results"`
		BatchID string       `json:"batch_id"`
	}
	m, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/sync/push", Auth: true, Idempotent: true, RawBody: body}, &out)
	return out.Results, m, err
}

// Ack is POST /sync/ack.
func (c *Client) Ack(ctx context.Context, cursor int64) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/sync/ack", Auth: true, Idempotent: true, Body: map[string]any{"cursor": cursor}}, nil)
	return err
}

// SyncStatus is GET /sync/status.
type SyncStatus struct {
	ServerSeq         int64  `json:"server_seq"`
	Cursor            int64  `json:"cursor"`
	AckedSeq          int64  `json:"acked_seq"`
	Lag               int64  `json:"lag"`
	PendingConflicts  int    `json:"pending_conflicts"`
	OldestRetainedSeq *int64 `json:"oldest_retained_seq"`
	ServerTime        string `json:"server_time"`
	OfflineGrant      string `json:"offline_grant"`
}

// SyncStatus is GET /sync/status.
func (c *Client) SyncStatus(ctx context.Context) (SyncStatus, error) {
	var out SyncStatus
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/sync/status", Auth: true, Idempotent: true}, &out)
	return out, err
}

// MutationOutcome is GET /sync/mutations/{id}.
type MutationOutcome struct {
	MutationID string         `json:"mutation_id"`
	Status     string         `json:"status"`
	Result     map[string]any `json:"result"`
	ErrorCode  *string        `json:"error_code"`
}

// Mutation is GET /sync/mutations/{id}.
func (c *Client) Mutation(ctx context.Context, id string) (MutationOutcome, error) {
	var out MutationOutcome
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/sync/mutations/" + url.PathEscape(id), Auth: true, Idempotent: true}, &out)
	return out, err
}

// ── Match control (online REST, desktop §9.2) ──────────────────────────

// AcquireLock is POST /matches/{id}/lock; it returns the match record.
func (c *Client) AcquireLock(ctx context.Context, matchID string) (map[string]any, error) {
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/matches/" + url.PathEscape(matchID) + "/lock", Auth: true}, &out)
	return out, err
}

// ReleaseLock is DELETE /matches/{id}/lock.
func (c *Client) ReleaseLock(ctx context.Context, matchID string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/matches/" + url.PathEscape(matchID) + "/lock", Auth: true}, nil)
	return err
}

// DeleteMatch is DELETE /matches/{id} (push refuses match deletes).
func (c *Client) DeleteMatch(ctx context.Context, matchID string, version int64) error {
	h := map[string]string{}
	if version > 0 {
		h["If-Match"] = strconv.FormatInt(version, 10)
	}
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/matches/" + url.PathEscape(matchID), Auth: true, Headers: h}, nil)
	return err
}

// Finding is one server consistency finding.
type Finding struct {
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	Severity string         `json:"severity,omitempty"`
	Context  map[string]any `json:"context,omitempty"`
}

// Validation is GET /matches/{id}/validation.
type Validation struct {
	Findings   []map[string]any `json:"findings"`
	Consistent bool             `json:"consistent"`
}

// MatchValidation is GET /matches/{id}/validation.
func (c *Client) MatchValidation(ctx context.Context, matchID string) (Validation, error) {
	var out Validation
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/matches/" + url.PathEscape(matchID) + "/validation", Auth: true, Idempotent: true}, &out)
	return out, err
}

// Finalize is POST /matches/{id}/finalize.
func (c *Client) Finalize(ctx context.Context, matchID, overrideReason string) (map[string]any, error) {
	body := map[string]any{}
	if overrideReason != "" {
		body["override_reason"] = overrideReason
	}
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/matches/" + url.PathEscape(matchID) + "/finalize", Auth: true, Body: body}, &out)
	return out, err
}

// Revision is a server match revision.
type Revision struct {
	ID              int64          `json:"id"`
	EntityType      string         `json:"entity_type"`
	EntityID        string         `json:"entity_id"`
	Operation       string         `json:"operation"`
	ChangedFields   any            `json:"changed_fields"`
	Before          map[string]any `json:"before"`
	After           map[string]any `json:"after"`
	UserID          *string        `json:"user_id"`
	DeviceID        *string        `json:"device_id"`
	ApprovedBy      *string        `json:"approved_by"`
	Source          *string        `json:"source"`
	ClientChangedAt *string        `json:"client_changed_at"`
	ServerChangedAt *string        `json:"server_changed_at"`
	MatchVersion    int64          `json:"match_version"`
	MutationID      *string        `json:"mutation_id,omitempty"`
}

// Revisions is GET /matches/{id}/revisions (cursor paged).
func (c *Client) Revisions(ctx context.Context, matchID, cursor string, limit int) ([]Revision, string, bool, error) {
	q := url.Values{"limit": {strconv.Itoa(limit)}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var out []Revision
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/matches/" + url.PathEscape(matchID) + "/revisions", Query: q, Auth: true, Idempotent: true}, &out)
	return out, m.Cursor(), m.HasMore != nil && *m.HasMore, err
}

// PutSection sends a whole section through its REST endpoint (desktop
// decision: section flush). path is e.g. "/innings/{id}/batting".
func (c *Client) PutSection(ctx context.Context, path string, body any) (map[string]any, error) {
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPut, Path: path, Auth: true, Body: body}, &out)
	return out, err
}

// GetSection reads a section through its REST endpoint.
func (c *Client) GetSection(ctx context.Context, path string) ([]map[string]any, error) {
	var out []map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: path, Auth: true, Idempotent: true}, &out)
	return out, err
}

// History is GET /{resource}/{id}/history.
func (c *Client) History(ctx context.Context, resource, id, cursor string) ([]map[string]any, string, bool, error) {
	q := url.Values{"limit": {"50"}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var out []map[string]any
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/" + url.PathEscape(resource) + "/" + url.PathEscape(id) + "/history", Query: q, Auth: true, Idempotent: true}, &out)
	return out, m.Cursor(), m.HasMore != nil && *m.HasMore, err
}

// Cursor returns a list meta's next_cursor as a string.
func (m Meta) Cursor() string {
	if len(m.NextCursor) == 0 || string(m.NextCursor) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(m.NextCursor, &s) == nil {
		return s
	}
	return strings.Trim(string(m.NextCursor), `"`)
}
