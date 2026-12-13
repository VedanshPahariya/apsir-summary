package store

import (
	"context"
	"strings"
	"testing"
)

// The local database must never become a credential store: there is no
// users table (accounts live only on the server; local_user is the signed-in
// profile mirror), and no column may hold passwords, tokens or secrets.
// The single allowed exception is local_user.must_change_password, a boolean
// flag mirrored from the server payload.
func TestLocalSchemaHoldsNoCredentials(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	rows, err := db.Reader().QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if table == "users" {
			t.Fatal("local database has a users table; accounts must stay server-only")
		}
		cols, err := db.Reader().QueryContext(ctx, "SELECT name FROM pragma_table_info(?)", table)
		if err != nil {
			t.Fatal(err)
		}
		for cols.Next() {
			var col string
			if err := cols.Scan(&col); err != nil {
				cols.Close()
				t.Fatal(err)
			}
			lower := strings.ToLower(col)
			sensitive := strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token")
			if sensitive && !(table == "local_user" && col == "must_change_password") {
				t.Errorf("table %s has credential-like column %s", table, col)
			}
		}
		cols.Close()
		if err := cols.Err(); err != nil {
			t.Fatal(err)
		}
	}
}
