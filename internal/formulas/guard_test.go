package formulas

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Patterns that mean cricket arithmetic is being done outside this package
// (Section 8.7): dividing by the overs base, scaling by 100 for a rate, or
// defining a statistic function.
var suspicious = []*regexp.Regexp{
	regexp.MustCompile(`[^/*]/\s*6\b`),
	regexp.MustCompile(`\*\s*100\b`),
	regexp.MustCompile(`\bfunc\b.*\b(RunRate|Average|Economy|StrikeRate)\s*\(`),
}

func scanArithmetic(root string) ([]string, error) {
	var hits []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "formulas", "node_modules", "frontend", "build", ".git", "bin", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if strings.Contains(line, "//formulas:allow") || strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, re := range suspicious {
				if re.MatchString(line) {
					hits = append(hits, path+":"+itoa(n)+": "+strings.TrimSpace(line))
				}
			}
		}
		return sc.Err()
	})
	return hits, err
}

func itoa(n int) string {
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// TestNoCricketArithmeticOutsideFormulas fails the build when a cricket
// calculation appears outside internal/formulas (D4.T1.S4). A justified
// exception carries //formulas:allow <reason> and a DECISIONS.md entry.
func TestNoCricketArithmeticOutsideFormulas(t *testing.T) {
	hits, err := scanArithmetic(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("cricket arithmetic outside internal/formulas:\n%s", strings.Join(hits, "\n"))
	}
}

func TestD4T1S4_GuardCatchesAPlantedDivision(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "x.go")
	if err := os.WriteFile(bad, []byte("package x\nfunc rate(r, b int) int { return r * 6 / b }\nfunc o(b int) int { return b / 6 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hits, _ := scanArithmetic(dir)
	if len(hits) != 1 {
		t.Fatalf("guard found %d hits, want 1: %v", len(hits), hits)
	}
	if err := os.WriteFile(bad, []byte("package x\nfunc o(b int) int { return b / 6 } //formulas:allow test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hits, _ := scanArithmetic(dir); len(hits) != 0 {
		t.Fatalf("allow comment ignored: %v", hits)
	}
}
