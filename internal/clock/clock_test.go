package clock

import (
	"errors"
	"testing"
	"time"
)

func TestD1T2S2_RollbackDetection(t *testing.T) {
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		move     time.Duration
		rollback bool
	}{
		{"6-minute rollback", -6 * time.Minute, true},
		{"4-minute rollback is tolerated", -4 * time.Minute, false},
		{"forward jump is fine", 48 * time.Hour, false},
		{"no change", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fc := NewFake(base)
			var saved State
			g := NewGuard(fc, State{}, func(s State) error { saved = s; return nil })
			if err := g.Tick(); err != nil {
				t.Fatal(err)
			}
			fc.Set(base.Add(c.move))
			now, err := g.OfflineNow()
			if c.rollback {
				if !errors.Is(err, ErrClockRollback) {
					t.Fatalf("want rollback, got %v %v", now, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := base
			if c.move > 0 {
				want = base.Add(c.move)
			}
			if !now.Equal(want) {
				t.Fatalf("trusted now %v, want %v", now, want)
			}
			if !saved.HighWater.Equal(base) {
				t.Fatalf("high-water not persisted: %+v", saved)
			}
		})
	}
}

func TestD1T2S2_HighWaterSurvivesRestartAndServerTime(t *testing.T) {
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	fc := NewFake(base)
	var saved State
	g := NewGuard(fc, State{}, func(s State) error { saved = s; return nil })
	// Server is 10 minutes ahead of this PC.
	if err := g.ObserveServer(base.Add(10 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !g.SkewTooLarge() {
		t.Fatal("10-minute skew not flagged")
	}
	if got := g.TOTPTime(); !got.Equal(base.Add(10 * time.Minute)) {
		t.Fatalf("TOTP time %v", got)
	}
	// "Restart" with the persisted state, clock rolled back 6 minutes from the server time.
	fc2 := NewFake(base.Add(4 * time.Minute))
	g2 := NewGuard(fc2, saved, nil)
	if _, err := g2.OfflineNow(); !errors.Is(err, ErrClockRollback) {
		t.Fatalf("restart rollback not detected: %v", err)
	}
	// Small skew is not flagged.
	g3 := NewGuard(NewFake(base), State{}, nil)
	_ = g3.ObserveServer(base.Add(90 * time.Second))
	if g3.SkewTooLarge() {
		t.Fatal("90 s skew flagged")
	}
}
