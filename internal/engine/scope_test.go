package engine

import (
	"encoding/json"
	"github.com/CristianFPS101/RuntimeTriage/internal/rules"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSkipUnneededDotenv(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	write(t, d, "package.json", "{}")
	write(t, d, ".env.example", "OPTIONAL_KEY=\n")
	write(t, d, ".env", strings.Repeat("x", maxFile+1))
	r := scanFixture(t, d)
	has(t, r, "CFG001", rules.Pass)
	has(t, r, "SCAN001", rules.Pass)
	for _, f := range r.Findings {
		if f.ID == "ENV001" {
			t.Fatal("ordinary examples must stay optional")
		}
	}
	write(t, d, ".env.required", "NEEDED\n")
	r = scanFixture(t, d)
	has(t, r, "CFG001", rules.Unknown)
	has(t, r, "ENV001", rules.Unknown)
}

func TestScopeLabels(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	write(t, d, "requirements.txt", "")
	write(t, d, "tsconfig.json", "{}")
	write(t, d, "secret-name/package.json", "{}")
	write(t, d, "zzz/.env.required", "KEY_NAME")
	r := scanFixture(t, d)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Scopes []struct {
			Source string
			Types  []string
		}
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Scopes) != 3 || got.Scopes[0].Source != "root" || strings.Join(got.Scopes[0].Types, ",") != "Python,TypeScript" || got.Scopes[1].Source != "project #2" || got.Scopes[1].Types[0] != "JavaScript" || got.Scopes[2].Types[0] != "Environment" || strings.Contains(string(data), "secret-name") {
		t.Fatalf("missing or unsafe scope labels %+v", got)
	}
}

func TestUnicodeEquivalentProjectPaths(t *testing.T) {
	composed, decomposed := "caf\u00e9", "cafe\u0301"
	t.Setenv("PATH", t.TempDir())
	private := []string{composed, decomposed}
	var encoded []string
	var decoded []map[string]any
	for _, name := range []string{composed, decomposed} {
		// Separate parents, because a normalizing filesystem would merge the two names.
		root := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
		private = append(private, root)
		write(t, root, "package.json", "{}")
		write(t, root, "nested/package.json", "{}")
		r := scanFixture(t, root)
		if len(r.Findings) == 0 || len(r.Scopes) != 2 || r.Scopes[1].Source != "project #2" {
			t.Fatalf("expected findings and a nested project, got %+v", r)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		encoded = append(encoded, string(data))
		decoded = append(decoded, got)
	}
	// Findings include their states.
	for _, key := range []string{"scopes", "findings"} {
		if decoded[0][key] == nil || !reflect.DeepEqual(decoded[0][key], decoded[1][key]) {
			t.Errorf("%s differ between equivalent paths:\n%v\n%v", key, decoded[0][key], decoded[1][key])
		}
	}
	for i := range encoded {
		for _, p := range private {
			if strings.Contains(encoded[i], p) {
				t.Errorf("serialized report contains %+q", p)
			}
		}
		// Decoding undoes JSON escapes such as \u00e9 and \\.
		rejectText(t, decoded[i], private)
	}
}

// rejectText fails if any string or object key in decoded JSON contains private text.
func rejectText(t *testing.T, value any, private []string) {
	t.Helper()
	switch v := value.(type) {
	case string:
		for _, p := range private {
			if strings.Contains(v, p) {
				t.Errorf("decoded report contains %+q", p)
			}
		}
	case []any:
		for _, item := range v {
			rejectText(t, item, private)
		}
	case map[string]any:
		for key, item := range v {
			rejectText(t, key, private)
			rejectText(t, item, private)
		}
	}
}
