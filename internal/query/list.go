// Package query holds read models (Section 2.1): dashboard, lists, scorecard
// view and lookups. Every list is paginated with an opaque keyset cursor and
// uses whitelisted sort and filter keys; nothing here writes.
package query

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/store"
)

// Page limits (Section 2.5).
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// ListQuery is the common list input: {q, filters, sort, cursor, limit}.
type ListQuery struct {
	Q       string            `json:"q"`
	Filters map[string]string `json:"filters"`
	Sort    string            `json:"sort"`
	Cursor  string            `json:"cursor"`
	Limit   int               `json:"limit"`
}

// Page is the common list output.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

// Access is the record's access block as the UI sees it.
type Access struct {
	Level  string `json:"level"`
	Reason string `json:"reason"`
	IsStub bool   `json:"is_stub"`
}

// Ref is an id with its display name.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Queries wraps the reader pool of one user database.
type Queries struct {
	DB *store.DB
}

func clampLimit(n int) int {
	switch {
	case n <= 0:
		return DefaultLimit
	case n > MaxLimit:
		return MaxLimit
	}
	return n
}

// sortSpec is one whitelisted sort: SQL expression and direction. Sort
// columns are NOT NULL for the non-stub rows lists return, so the bare
// column is used and its index applies.
type sortSpec struct {
	expr string
	desc bool
	tie  string // unique tie-break column; "x.id" when empty
}

func (s sortSpec) tieCol() string {
	if s.tie == "" {
		return "x.id"
	}
	return s.tie
}

type cursor struct {
	K any    `json:"k"`
	I string `json:"i"`
}

func encodeCursor(k any, id string) string {
	b, _ := json.Marshal(cursor{K: k, I: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "The page cursor is not valid.")
	}
	var c cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "The page cursor is not valid.")
	}
	if f, ok := c.K.(float64); ok {
		c.K = int64(f)
	}
	return &c, nil
}

// pageSQL appends keyset paging to a WHERE clause: (sort, id) after the cursor.
func pageSQL(where []string, args []any, s sortSpec, c *cursor) ([]string, []any) {
	if c == nil {
		return where, args
	}
	op := ">"
	if s.desc {
		op = "<"
	}
	where = append(where, "("+s.expr+" "+op+" ? OR ("+s.expr+" = ? AND "+s.tieCol()+" "+op+" ?))")
	return where, append(args, c.K, c.K, c.I)
}

func orderSQL(s sortSpec) string {
	dir := "ASC"
	if s.desc {
		dir = "DESC"
	}
	return " ORDER BY " + s.expr + " " + dir + ", " + s.tieCol() + " " + dir
}

func pickSort(allowed map[string]sortSpec, key, def string) (sortSpec, string, error) {
	if key == "" {
		key = def
	}
	s, ok := allowed[key]
	if !ok {
		return sortSpec{}, "", apperr.WithMessage(apperr.ValidationFailed, "Sorting by %q is not supported.", key)
	}
	return s, key, nil
}

func checkFilters(f map[string]string, allowed ...string) error {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	for k := range f {
		if !ok[k] {
			return apperr.WithMessage(apperr.ValidationFailed, "Filtering by %q is not supported.", k)
		}
	}
	return nil
}

func likeArg(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(q)) + "%"
}

// runPage executes a paged query. sel must select x.id first and the sort key
// second (as "sort_key"); scan receives the rest.
func runPage[T any](ctx context.Context, db *store.DB, sel string, where []string, args []any, s sortSpec, q ListQuery,
	scan func(rows *sql.Rows) (T, any, string, error)) (Page[T], error) {
	c, err := decodeCursor(q.Cursor)
	if err != nil {
		return Page[T]{}, err
	}
	where, args = pageSQL(where, args, s, c)
	limit := clampLimit(q.Limit)
	stmt := sel
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += orderSQL(s) + " LIMIT " + strconv.Itoa(limit+1)
	out := Page[T]{Items: []T{}}
	err = db.Read(ctx, func(r *sql.DB) error {
		rows, err := r.QueryContext(ctx, stmt, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var lastK any
		var lastID string
		for rows.Next() {
			if len(out.Items) == limit {
				out.HasMore = true
				break
			}
			item, k, id, err := scan(rows)
			if err != nil {
				return err
			}
			out.Items = append(out.Items, item)
			lastK, lastID = k, id
		}
		if out.HasMore {
			out.NextCursor = encodeCursor(lastK, lastID)
		}
		return rows.Err()
	})
	return out, err
}

func ns(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := s.String
	return &v
}

func ni(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func refOf(id, name sql.NullString) *Ref {
	if !id.Valid {
		return nil
	}
	return &Ref{ID: id.String, Name: name.String}
}
