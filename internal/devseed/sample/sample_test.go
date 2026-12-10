package sample

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
)

func TestSampleMatchIsConsistent(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "upca.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(ctx, store.MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	uid := "0193b5e8-7c1a-7f00-8000-0000000000aa"
	if err := devseed.Seed(ctx, db, devseed.Options{UserID: uid, UserName: "T"}); err != nil {
		t.Fatal(err)
	}
	env := core.NewEnv(db, func() (core.Session, error) { return core.Session{UserID: uid, Roles: []string{"user"}}, nil })
	r, err := Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := query.Queries{DB: db}.Scorecard(ctx, r.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Findings) != 0 {
		t.Fatalf("sample has findings: %+v", sc.Findings)
	}
	if sc.Match.Status != "completed" || sc.Innings[0].Summary.GrandTotal.Display != "155" || sc.Innings[1].Summary.GrandTotal.Display != "156" {
		t.Fatalf("sample totals %s %s %s", sc.Match.Status, sc.Innings[0].Summary.GrandTotal.Display, sc.Innings[1].Summary.GrandTotal.Display)
	}
	if sc.Innings[1].Summary.OversForRate.Overs != "19.2" || sc.Innings[1].Summary.RunRate.Display != "8.07" {
		t.Fatalf("innings 2 rate %+v", sc.Innings[1].Summary)
	}
}
