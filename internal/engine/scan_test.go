package engine

import (
	"encoding/json"
	"fmt"
	"github.com/CristianFPS101/RuntimeTriage/internal/rules"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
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
func TestENV001ProcessKeyCase(t *testing.T) {
	const key = "RT_TEST_CASE_KEY"
	const lower = "rt_test_case_key"
	const value = "synthetic-case-test-value"
	d := t.TempDir()
	write(t, d, "package.json", "{}")
	write(t, d, ".env.required", key+"\n")
	t.Setenv("PATH", t.TempDir())
	for _, name := range []string{key, lower} {
		t.Setenv(name, "") // Register cleanup before removing any inherited value.
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}

	lowerState := rules.Error
	if runtime.GOOS == "windows" {
		lowerState = rules.Pass
	}
	for _, tc := range []struct {
		name, spelling string
		want           rules.State
	}{
		{"exact", key, rules.Pass},
		{"lowercase", lower, lowerState},
		{"absent", "", rules.Error},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.spelling != "" {
				t.Setenv(tc.spelling, value)
			}
			r := scanFixture(t, d)
			has(t, r, "ENV001", tc.want)
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{key, lower, value} {
				if strings.Contains(string(b), private) {
					t.Fatal("JSON report exposed process environment data")
				}
			}
		})
	}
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
func TestENV001OncePerProjectKey(t *testing.T) {
	const shared, second, value = "RT_TEST_SHARED_KEY", "RT_TEST_SECOND_KEY", "synthetic-shared-value"
	d := t.TempDir()
	for _, dir := range []string{"one", "two"} {
		write(t, d, dir+"/.env.required", shared+"\n")
		write(t, d, dir+"/.env.example", shared+"= # required\n"+second+"= # required\n")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv(second, value)
	for _, tc := range []struct {
		name string
		set  bool
		text string
		want rules.State
		exit int
	}{
		{"missing", false, "", rules.Error, 1},
		{"empty", true, "", rules.Warning, 0},
		{"set", true, value, rules.Pass, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(shared, tc.text) // Register cleanup before removing any inherited value.
			if !tc.set {
				if err := os.Unsetenv(shared); err != nil {
					t.Fatal(err)
				}
			}
			r := scanFixture(t, d)
			got := map[string]rules.State{}
			count := 0
			for _, f := range r.Findings {
				if f.ID == "ENV001" {
					got[f.Source] = f.State
					count++
				}
			}
			want := map[string]rules.State{
				"project #1 / .env.required line 1": tc.want, "project #1 / .env.example line 2": rules.Pass,
				"project #2 / .env.required line 1": tc.want, "project #2 / .env.example line 2": rules.Pass,
			}
			if count != 4 || !reflect.DeepEqual(got, want) || r.ExitCode() != tc.exit {
				t.Fatalf("%d findings, exit %d: %v", count, r.ExitCode(), got)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{shared, second, value} {
				if strings.Contains(string(b), private) {
					t.Fatal("JSON report exposed a name or value")
				}
			}
		})
	}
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

func TestIncompleteScanCauses(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	const private = "private-directory-name"
	deep := func(d string) { write(t, d, private+strings.Repeat("/nested", 12)+"/package.json", "{}") }
	crowded := func(d string) {
		for i := range 2049 {
			write(t, d, fmt.Sprintf("%s-2/file%04d", private, i), "")
		}
	}
	oversized := func(d string) { write(t, d, private+"-3/package.json", strings.Repeat(" ", maxFile+1)) }
	for _, tc := range []struct {
		name     string
		trees    []func(string)
		state    rules.State
		evidence string
	}{
		{"complete", nil, rules.Pass, "1 project scopes detected"},
		{"depth", []func(string){deep}, rules.Unknown, "1 project scopes detected, scan incomplete: depth limit 12 (1)"},
		{"entries", []func(string){crowded}, rules.Unknown, "1 project scopes detected, scan incomplete: directory entry limit 2048 (1)"},
		{"all", []func(string){oversized, crowded, deep}, rules.Unknown,
			"2 project scopes detected, scan incomplete: depth limit 12 (1), directory entry limit 2048 (1), unreadable or oversized files (1)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			write(t, d, "package.json", "{}")
			for _, add := range tc.trees {
				add(d)
			}
			r := scanFixture(t, d)
			if f := r.Findings[0]; f.ID != "SCAN001" || f.State != tc.state || f.Evidence != tc.evidence {
				t.Errorf("%+v", f)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), private) {
				t.Error("JSON report exposed a directory name")
			}
		})
	}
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

func TestConfigEncodingFindings(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TRIAGE_TEST_KEY", "present")
	for _, file := range []struct {
		name, lf, id string
		state        rules.State
	}{
		{"package.json", "{\n  \"engines\": {\"node\": \">=18\"}\n}\n", "JS002", rules.Unknown},
		{"pyproject.toml", "[project]\nrequires-python = '>=3.10'\n", "PY002", rules.Unknown},
		{".env.required", "TRIAGE_TEST_KEY\n", "ENV001", rules.Pass},
	} {
		t.Run(file.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, file.name, file.lf)
			baseline := scanFixture(t, dir)
			has(t, baseline, file.id, file.state)
			crlf := strings.ReplaceAll(file.lf, "\n", "\r\n")
			for _, tc := range []struct{ name, body string }{
				{"CRLF", crlf}, {"BOM-LF", "\ufeff" + file.lf}, {"BOM-CRLF", "\ufeff" + crlf},
			} {
				t.Run(tc.name, func(t *testing.T) {
					write(t, dir, file.name, tc.body)
					got := scanFixture(t, dir)
					if !reflect.DeepEqual(got.Findings, baseline.Findings) {
						t.Errorf("findings = %+v, want LF findings %+v", got.Findings, baseline.Findings)
					}
				})
			}
		})
	}
}
