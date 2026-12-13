package apiclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestD5T2S3_EveryRouteIsMapped checks that every route in the backend's
// published OpenAPI file has a row in docs/api-integration.md, so a new
// backend route can't go unnoticed.
func TestD5T2S3_EveryRouteIsMapped(t *testing.T) {
	root := filepath.Join("..", "..", "docs")
	raw, err := os.ReadFile(filepath.Join(root, "reference", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(root, "api-integration.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(doc)
	var missing []string
	n := 0
	for p, ops := range spec.Paths {
		for m := range ops {
			switch m {
			case "get", "post", "put", "patch", "delete":
			default:
				continue
			}
			n++
			row := "| `" + strings.ToUpper(m) + " " + strings.TrimPrefix(p, "/v1") + "` |"
			if !strings.Contains(text, row) {
				missing = append(missing, row)
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d routes in openapi.json; the file looks truncated", n)
	}
	sort.Strings(missing)
	for _, r := range missing {
		t.Errorf("route not in docs/api-integration.md: %s", r)
	}
}
