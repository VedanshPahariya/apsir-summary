package overs

import "testing"

func TestD3T1S1_FromNotation(t *testing.T) {
	good := map[string]int{"0": 0, "0.5": 5, "1": 6, "1.0": 6, "12.3": 75, "999.5": MaxBalls}
	for in, want := range good {
		got, err := FromNotation(in)
		if err != nil || got != want {
			t.Errorf("FromNotation(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"12.6", "1.7", "1000", "", "-1", "1.", ".5", "1.23", "a"} {
		if _, err := FromNotation(bad); err == nil {
			t.Errorf("FromNotation(%q) accepted", bad)
		}
	}
}

func TestD3T1S1_RoundTrip(t *testing.T) {
	for b := range 6000 {
		s, err := ToNotation(b)
		if err != nil {
			t.Fatalf("ToNotation(%d): %v", b, err)
		}
		back, err := FromNotation(s)
		if err != nil || back != b {
			t.Fatalf("round trip %d -> %q -> %d (%v)", b, s, back, err)
		}
	}
	if _, err := ToNotation(-1); err == nil {
		t.Fatal("negative accepted")
	}
	if _, err := ToNotation(MaxBalls + 1); err == nil {
		t.Fatal("too large accepted")
	}
	if v := FromBalls(26); v.Overs != "4.2" || v.LegalBalls != 26 {
		t.Fatalf("FromBalls(26) = %+v", v)
	}
}
