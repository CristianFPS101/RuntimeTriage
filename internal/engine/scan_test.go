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

func scanFixture(t *testing.T, d string) rules.Report {
	t.Helper()
	r, e := Scan(d)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func has(t *testing.T, r rules.Report, id string, state rules.State) {
	t.Helper()
	for _, f := range r.Findings {
		if f.ID == id && f.State == state {
			return
		}
	}
	t.Errorf("missing %s %s", id, state)
}
func TestFixture(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("RUNTIMETRIAGE_FIXTURE_UNSET", "")
	r := scanFixture(t, "../../testdata/conflicts")
	if r.Projects != 1 || r.ExitCode() != 1 {
		t.Fatal(r)
	}
	for _, id := range []string{"JS001", "PY001", "JS003", "PY006", "JS005", "CI001"} {
		has(t, r, id, rules.Error)
	}
	has(t, r, "JS004", rules.Warning)
	has(t, r, "ENV001", rules.Warning)
	has(t, r, "CI001", rules.Pass)
	t.Setenv("DEMO_ENDPOINT", "secret_example_321")
	r = scanFixture(t, "../../examples/mixed")
	count := 0
	for _, f := range r.Findings {
		if f.ID == "CI001" {
			count++
			if f.State != rules.Pass {
				t.Error(f)
			}
		}
	}
	if count != 4 {
		t.Errorf("matrix legs %d", count)
	}
	has(t, r, "ENV001", rules.Pass)
}
func write(t *testing.T, d, n, body string) {
	t.Helper()
	p := filepath.Join(d, n)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
}
func snapshot(t *testing.T, d string) map[string]string {
	result := map[string]string{}
	if e := filepath.WalkDir(d, func(p string, f os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if f.IsDir() {
			result[p] = ""
			return nil
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		s, e := f.Info()
		if e != nil {
			return e
		}
		result[p] = string(b) + s.ModTime().String() + s.Mode().String()
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	return result
}
func TestReadOnlyAndPrivate(t *testing.T) {
	d := filepath.Join(t.TempDir(), "private-user 空")
	token := "fixture_" + strings.Repeat("private", 3)
	t.Setenv("PATH", d)
	t.Setenv("DEV_SECRET", token)
	for n, b := range map[string]string{
		".env.required": "DEV_SECRET\nDEV_FILE\n", ".env": "DEV_FILE=" + token,
		"package.json": `{"engines":{"node":"` + token + `"},"scripts":{"postinstall":"` + token + `"}}`,
		"node":         "#!/bin/sh\ntouch EXECUTED\n", "node.cmd": "@echo yes > EXECUTED", "node.exe": "MZfake",
		"private-client 名/pyproject.toml":      "[project]\nrequires-python=" + token,
		"private-client 名/.venv/pyvenv.cfg":    "home = /private-user\n",
		".github/workflows/private-client.yml": "jobs:\n  build:\n    steps:\n      - uses: actions/setup-node@v4\n        with:\n          node-version: ${{ secrets." + token + " }}",
		"node_modules/ignored/package.json":    "{}",
	} {
		write(t, d, n, b)
	}
	before := snapshot(t, d)
	r := scanFixture(t, d)
	if !reflect.DeepEqual(r, scanFixture(t, d)) || !reflect.DeepEqual(before, snapshot(t, d)) {
		t.Fatal("scan mutated tree or changed report")
	}
	if r.Projects != 2 {
		t.Fatal(r.Projects)
	}
	has(t, r, "PY005", rules.Error)
	has(t, r, "CFG001", rules.Unknown)
	has(t, r, "CI001", rules.Unknown)
	has(t, r, "ENV001", rules.Pass)
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{token, "private-user", "private-client", "DEV_SECRET", "DEV_FILE", d, "名", "EXECUTED"} {
		if strings.Contains(string(b), s) {
			t.Errorf("leaked %s", s)
		}
	}
}
func TestPartialAndAmbiguous(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	if _, e := Scan(filepath.Join(d, "absent")); e == nil {
		t.Fatal("invalid scan root")
	}
	has(t, scanFixture(t, d), "SCAN001", rules.Skipped)
	write(t, d, "package.json", strings.Repeat("x", 1048577))
	write(t, d, "other/package.json", "{}")
	write(t, d, ".env.required", "SOME_KEY\n")
	write(t, d, ".env", "not valid")
	write(t, d, ".github/workflows/ci.yml", "jobs:\n  run:\n    steps:\n      - uses: actions/setup-node@v4\n        with:\n          node-version: 22")
	r := scanFixture(t, d)
	has(t, r, "CFG001", rules.Unknown)
	has(t, r, "CI001", rules.Unknown)
	has(t, r, "ENV001", rules.Unknown)
}

func TestInvalidUTF8CannotVerifyRequirement(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TRIAGE_TEST_KEY", "present")
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.required")
	for _, suffix := range []string{"", "\xff"} {
		if err := os.WriteFile(path, []byte("\ufeffTRIAGE_TEST_KEY\r\n"+suffix), 0600); err != nil {
			t.Fatal(err)
		}
		r := scanFixture(t, dir)
		if suffix == "" {
			has(t, r, "ENV001", rules.Pass)
			continue
		}
		has(t, r, "CFG001", rules.Unknown)
		for _, f := range r.Findings {
			if f.ID == "ENV001" && f.State == rules.Pass {
				t.Fatal("invalid requirement reported as verified")
			}
		}
	}
}
