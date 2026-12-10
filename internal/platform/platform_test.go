package platform

import (
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestD1T1S1_PathsRejectNonUUID(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	for _, bad := range []string{"..", "../x", "abc", "0193", `..\..\Windows`} {
		if _, err := p.UserDB(bad); err == nil {
			t.Errorf("user id %q accepted", bad)
		}
	}
	id := "0193b5e8-7c1a-7f00-8000-000000000001"
	if err := p.EnsureUser(id); err != nil {
		t.Fatal(err)
	}
	db, _ := p.UserDB(id)
	if !strings.HasPrefix(db, p.Root) || filepath.Base(db) != "upca.db" {
		t.Fatalf("db path %s", db)
	}
	for _, f := range []func(string) (string, error){p.Backups, p.Quarantine} {
		d, _ := f(id)
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			t.Fatalf("%s not created", d)
		}
	}
}

func TestD1T1S2_SettingsRoundTripAndCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s, err := LoadSettings(path)
	if err != nil || s.Get().SchemaVersion != 1 {
		t.Fatalf("defaults: %+v %v", s.Get(), err)
	}
	if err := s.Update(func(g *GlobalSettings) { g.LastUserID = "u1"; g.Window = &WindowPlacement{Width: 1200, Height: 800} }); err != nil {
		t.Fatal(err)
	}
	s2, _ := LoadSettings(path)
	if g := s2.Get(); g.LastUserID != "u1" || g.Window.Width != 1200 {
		t.Fatalf("reload %+v", g)
	}
	_ = os.WriteFile(path, []byte("{not json"), 0o600)
	s3, err := LoadSettings(path)
	if err != nil || s3.Recovered == "" || s3.Get().LastUserID != "" {
		t.Fatalf("corrupt file not handled: %v %+v", err, s3)
	}
	if b, _ := os.ReadFile(s3.Recovered); string(b) != "{not json" {
		t.Fatal("corrupt file not kept aside")
	}
}

// The child process rewrites settings.json in a tight loop until killed.
func TestHelperSettingsWriter(t *testing.T) {
	path := os.Getenv("UPCA_SETTINGS_WRITER")
	if path == "" {
		t.Skip("helper")
	}
	s, err := LoadSettings(path)
	if err != nil {
		os.Exit(2)
	}
	for i := 0; ; i++ {
		_ = s.Update(func(g *GlobalSettings) {
			g.LastUserID = strings.Repeat("x", i%500) // vary the size
			g.LogLevel = "debug"
		})
	}
}

func TestD1T1S2_SettingsSurviveKills(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	s, _ := LoadSettings(path)
	_ = s.Update(func(g *GlobalSettings) { g.LastUserID = "start" })
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 100; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSettingsWriter$")
		cmd.Env = append(os.Environ(), "UPCA_SETTINGS_WRITER="+path)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(20+rng.Intn(60)) * time.Millisecond)
		_ = cmd.Process.Kill() // TerminateProcess on Windows
		_ = cmd.Wait()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("kill %d: settings unreadable: %v", i, err)
		}
		var g GlobalSettings
		if err := json.Unmarshal(b, &g); err != nil || g.SchemaVersion != 1 {
			t.Fatalf("kill %d: settings do not parse: %v", i, err)
		}
	}
}
