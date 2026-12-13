package bindings

import (
	"time"

	"context"
	"encoding/json"
	"github.com/google/uuid"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/export"
	"github.com/upca/cricketsummary/internal/logging"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/query"
)

func kernel(t *testing.T) *app.Kernel {
	t.Helper()
	paths := platform.Paths{Root: t.TempDir()}
	settings, err := platform.LoadSettings(paths.Settings())
	if err != nil {
		t.Fatal(err)
	}
	k := app.NewKernel(paths, settings, secretstore.NewMemory(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	t.Cleanup(k.Shutdown)
	return k
}

// scanType walks a DTO type and reports fields whose JSON name looks secret.
func scanType(t reflect.Type, path string, seen map[reflect.Type]bool, bad *[]string) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "" {
			name = f.Name
		}
		if secretField(name) {
			*bad = append(*bad, path+"."+name)
		}
		scanType(f.Type, path+"."+name, seen, bad)
	}
}

// shownOnPurpose are reviewed names that are not secrets leaking by
// accident: flags and grant metadata, plus the two values BE hands out to be
// shown exactly once (the 2FA setup URI for the QR code, and a temporary
// password the Super Admin reads out). Neither is ever stored by the app.
var shownOnPurpose = map[string]bool{"must_change_password": true, "granted_by": true, "granted_at": true,
	"otpauth_uri": true, "temporary_password": true}

// secretField flags names that would carry a secret out of Go. Bare "code"
// is not on the list: reference codes and finding codes are not secrets.
func secretField(name string) bool {
	n := strings.ToLower(name)
	if n == "code" || shownOnPurpose[n] {
		return false
	}
	for _, s := range []string{"token", "password", "secret", "private_key", "grant", "otp", "recovery_code", "authorization"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return logging.IsSensitiveKey(n)
}

func TestD10T2S1_NoDTOCarriesASecret(t *testing.T) {
	var bad []string
	seen := map[reflect.Type]bool{}
	for _, svc := range All(kernel(t)) {
		st := reflect.TypeOf(svc)
		for i := 0; i < st.NumMethod(); i++ {
			m := st.Method(i)
			for j := 0; j < m.Type.NumOut(); j++ {
				scanType(m.Type.Out(j), st.Elem().Name()+"."+m.Name+".out", seen, &bad)
			}
		}
	}
	if len(bad) > 0 {
		t.Fatalf("DTO fields named like secrets: %v", bad)
	}
	// The scanner itself catches a planted field.
	type planted struct {
		Token string `json:"token"`
	}
	var b2 []string
	scanType(reflect.TypeOf(planted{}), "planted", map[reflect.Type]bool{}, &b2)
	if len(b2) != 1 {
		t.Fatal("scanner missed a field named token")
	}
}

func TestD10T3S2_EveryMethodHasDocAndExample(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	services := map[string]bool{}
	for _, svc := range All(kernel(t)) {
		services[reflect.TypeOf(svc).Elem().Name()] = true
	}
	n := 0
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || !fn.Name.IsExported() {
					continue
				}
				recv := fn.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				id, ok := recv.(*ast.Ident)
				if !ok || !services[id.Name] {
					continue
				}
				n++
				doc := fn.Doc.Text()
				if !strings.HasPrefix(doc, fn.Name.Name+" ") {
					t.Errorf("%s.%s lacks a doc comment starting with its name", id.Name, fn.Name.Name)
				}
				if !strings.Contains(doc, "Example:") {
					t.Errorf("%s.%s lacks an Example line", id.Name, fn.Name.Name)
				}
			}
		}
	}
	if n < 60 {
		t.Fatalf("only %d binding methods found", n)
	}
}

func TestD10T2S2_ServicesEndToEnd(t *testing.T) {
	ctx := context.Background()
	k := kernel(t)
	b := base{k: k}
	ms := &MatchService{b}
	if _, err := ms.List(ctx, query.ListQuery{}); apperr.From(err).Code != apperr.NotReady {
		t.Fatalf("before sign-in: %v", err)
	}
	r := openSample(t, k, ctx)
	sc, err := ms.Get(ctx, r.MatchID)
	if err != nil || len(sc.Findings) != 0 || len(sc.Innings) != 2 {
		t.Fatalf("scorecard: %v %+v", err, sc)
	}
	page, err := ms.List(ctx, query.ListQuery{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("list %v %d", err, len(page.Items))
	}
	ps := &PlayerService{b}
	_, err = ps.Create(ctx, core.PlayerInput{Name: "X"})
	ae := apperr.From(err)
	if ae.Code != apperr.LocalValidation || ae.Details["name"] == nil {
		t.Fatalf("validation error shape %+v", ae)
	}
	// The error crossing to JS is plain English JSON, never Go or SQL text.
	var js map[string]any
	if err := json.Unmarshal(MarshalError(err), &js); err != nil || js["code"] != "LOCAL_VALIDATION" {
		t.Fatalf("marshalled error %v %v", js, err)
	}
	if strings.Contains(err.Error(), "sql") || strings.Contains(err.Error(), ".go") {
		t.Fatalf("internal text leaked: %s", err.Error())
	}
	st, err := (&SyncService{b}).Status(ctx)
	if err != nil || st.PendingCount == 0 || st.State != "pending" {
		t.Fatalf("sync status %+v %v", st, err)
	}
	if m, err := (&SettingsService{b}).BackupNow(ctx); err != nil || m.VerifyResult != "ok" {
		t.Fatalf("backup now %+v %v", m, err)
	}
	if err := ms.Finalize(ctx, r.MatchID, "override"); apperr.From(err).Code != apperr.Forbidden {
		t.Fatalf("user override must be refused before the network: %v", err)
	}
	ref, err := (&ReferenceService{b}).All(ctx, false)
	if err != nil || len(ref.ResultTypes) != 6 {
		t.Fatalf("reference %v", err)
	}
}

func TestExportServiceWritesAndCancels(t *testing.T) {
	ctx := context.Background()
	k := kernel(t)
	b := base{k: k}
	r := openSample(t, k, ctx)
	dir := t.TempDir()
	old := saveDialog
	defer func() { saveDialog = old }()
	saveDialog = func(name, _, _ string) (string, error) { return filepath.Join(dir, name), nil }
	es := &ExportService{b}
	res, err := es.ExportMatchPDF(ctx, r.MatchID)
	if err != nil || res.Cancelled || !strings.HasSuffix(res.Path, ".pdf") {
		t.Fatalf("pdf export %+v %v", res, err)
	}
	if st, err := os.Stat(res.Path); err != nil || st.Size() < 1000 {
		t.Fatalf("pdf not written: %v", err)
	}
	res, err = es.Export(ctx, export.Request{Dataset: "batting"}, "xlsx")
	if err != nil || res.Rows == 0 {
		t.Fatalf("xlsx export %+v %v", res, err)
	}
	saveDialog = func(string, string, string) (string, error) { return "", nil }
	if res, err := es.Export(ctx, export.Request{Dataset: "matches"}, "pdf"); err != nil || !res.Cancelled {
		t.Fatalf("cancel %+v %v", res, err)
	}
	if err := (&SettingsService{b}).SetUIPrefs(ctx, UIPrefs{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := (&SettingsService{b}).UIPrefs(ctx); p.Theme != "dark" {
		t.Fatalf("theme %+v", p)
	}
}

// openSample opens a seeded user database with the sample match, as if
// sign-in succeeded (tests only).
func openSample(t *testing.T, k *app.Kernel, ctx context.Context) sample.Result {
	t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if err := k.OpenUser(ctx, id, core.Session{UserID: id, Roles: []string{"user"}}); err != nil {
		t.Fatal(err)
	}
	u, _ := k.User()
	if err := devseed.Seed(ctx, u.DB, devseed.Options{UserID: id, UserName: "Tester"}); err != nil {
		t.Fatal(err)
	}
	r, err := sample.Enter(ctx, u.Env, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return r
}
