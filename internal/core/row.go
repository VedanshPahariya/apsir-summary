package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type sqlDB = sql.DB

// Row is one database row keyed by column name. Values are normalised to
// int64, string or nil.
type Row map[string]any

var identRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

func ident(s string) string {
	if !identRe.MatchString(s) {
		panic("core: unsafe identifier " + strconv.Quote(s))
	}
	return s
}

func normalize(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	case *string:
		if x == nil {
			return nil
		}
		return *x
	case *int:
		if x == nil {
			return nil
		}
		return int64(*x)
	case string:
		return x
	}
	return v
}

func asInt(v any) int64 {
	switch x := normalize(v).(type) {
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}

func asStr(v any) string {
	switch x := normalize(v).(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return ""
}

func strPtr(v any) *string {
	if v == nil {
		return nil
	}
	s := asStr(v)
	return &s
}

func intPtr(v any) *int {
	if v == nil {
		return nil
	}
	n := int(asInt(v))
	return &n
}

func equalValues(a, b any) bool {
	a, b = normalize(a), normalize(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// loadRow reads one row by id; nil when absent.
func loadRow(ctx context.Context, q querier, table, id string) (Row, error) {
	rows, err := q.QueryContext(ctx, "SELECT * FROM "+ident(table)+" WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	all, err := scanRows(rows)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return all[0], nil
}

// scanRows reads every row into Rows and closes rows.
func scanRows(rows *sql.Rows) ([]Row, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []Row
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := make(Row, len(cols))
		for i, c := range cols {
			r[c] = normalize(vals[i])
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// queryRows runs a query and returns Rows.
func queryRows(ctx context.Context, q querier, query string, args ...any) ([]Row, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanRows(rows)
}

// recordJSON is the row without local l_* columns, for shadows and revisions.
func recordJSON(r Row) string {
	m := map[string]any{}
	for k, v := range r {
		if !strings.HasPrefix(k, "l_") {
			m[k] = v
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func subset(r Row, cols []string) map[string]any {
	m := make(map[string]any, len(cols))
	for _, c := range cols {
		m[c] = r[c]
	}
	return m
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
