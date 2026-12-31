package rules

import (
	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"strings"
	"testing"
)

func expect(t *testing.T, fs []Finding, id string, state State) Finding {
	t.Helper()
	for _, f := range fs {
		if f.ID == id && f.State == state {
			if f.Title == "" || f.Source == "" || f.Description == "" || f.Severity == "" || f.Evidence == "" || f.Expected == "" || f.Verification == "" || f.Remediation == "" || f.Limitations == "" {
				t.Errorf("incomplete: %+v", f)
			}
			return f
		}
	}
	t.Fatalf("%s %s missing: %+v", id, state, fs)
	return Finding{}
}

func TestSystem(t *testing.T) {
	s := probe.Snapshot{Duplicates: []string{"PATH[3] repeats PATH[1]"}, Missing: []string{"PATH[2]"}, Unsafe: []string{"PATH[4]"}, Broken: []string{"PATH[1] python"}, Tools: map[string]probe.Tool{"node": {Hits: []probe.Hit{{Index: 1}, {Index: 4}}}}}
	fs := System(s)
	for _, id := range []string{"SYS001", "SYS002", "SYS003", "SYS004", "SYS005"} {
		expect(t, fs, id, Warning)
	}
	fs = System(probe.Snapshot{})
	for _, id := range []string{"SYS001", "SYS002", "SYS003", "SYS004"} {
		expect(t, fs, id, Pass)
	}
	expect(t, fs, "SYS005", Skipped)
	expect(t, System(probe.Snapshot{Partial: true}), "SYS001", Unknown)
	expect(t, Discovery(0, []string{"depth limit 12 (1)"}), "SCAN001", Unknown)
	expect(t, Discovery(1, nil), "SCAN001", Pass)
	expect(t, Discovery(0, nil), "SCAN001", Skipped)
}

func TestPythonAndNode(t *testing.T) {
	for _, tc := range []struct{ tool, pin, found, bad, ver, conflict string }{
		{"python", ".python-version", "PY001", "PY002", "3.11.1", "PY006"}, {"node", ".nvmrc", "JS001", "JS002", "20.1.0", "JS003"}} {
		var c config.Config
		c.Add(tc.pin, []byte("2"))
		s := probe.Snapshot{Tools: map[string]probe.Tool{}}
		fs := Runtime(tc.tool, c, s)
		expect(t, fs, tc.found, Error)
		expect(t, fs, tc.bad, Unknown)
		expect(t, fs, tc.conflict, Skipped)
		s.Tools[tc.tool] = probe.Tool{Hits: []probe.Hit{{Index: 2}, {Index: 4}}, Version: tc.ver}
		fs = Runtime(tc.tool, c, s)
		expect(t, fs, tc.found, Pass)
		expect(t, fs, tc.bad, Error)
		if tc.tool == "python" {
			expect(t, fs, "PY003", Warning)
		}
		c.Add(tc.pin, []byte(tc.ver))
		fs = Runtime(tc.tool, c, s)
		expect(t, fs, tc.bad, Pass)
		expect(t, fs, tc.conflict, Error)
		c.Declarations[0].Spec = ">=2"
		c.Declarations[0].Source = "package.json engines.node"
		if tc.tool == "python" {
			c.Declarations[0].Source = "pyproject.toml requires-python"
		}
		expect(t, Runtime(tc.tool, c, s), tc.conflict, Pass)
		c.Declarations[0].Spec = "secret-token"
		fs = Runtime(tc.tool, c, s)
		expect(t, fs, tc.conflict, Unknown)
		if f := expect(t, fs, tc.bad, Unknown); strings.Contains(f.Evidence, "secret") {
			t.Fatal(f)
		}
		expect(t, Runtime(tc.tool, config.Config{}, s), tc.bad, Skipped)
	}
}
func TestPythonTools(t *testing.T) {
	for rel, state := range map[probe.Relation]State{probe.Match: Pass, probe.Mismatch: Warning, probe.Unresolved: Unknown} {
		s := probe.Snapshot{Pip: rel, Tools: map[string]probe.Tool{"pip": {Hits: []probe.Hit{{Index: 1}}}}}
		expect(t, Runtime("python", config.Config{}, s), "PY004", state)
	}
	expect(t, Runtime("python", config.Config{}, probe.Snapshot{}), "PY004", Skipped)
	for a, state := range map[probe.Activation]State{probe.Active: Pass, probe.Inactive: Warning, probe.Broken: Error} {
		expect(t, Virtual(".venv/pyvenv.cfg", a), "PY005", state)
	}
}
func TestManagers(t *testing.T) {
	var c config.Config
	c.Add("package.json", []byte(`{"packageManager":"pnpm@9.1.0"}`))
	c.Add("package-lock.json", nil)
	s := probe.Snapshot{Tools: map[string]probe.Tool{}}
	fs := Managers(c, s)
	expect(t, fs, "JS004", Warning)
	expect(t, fs, "JS005", Error)
	expect(t, fs, "JS006", Unknown)
	c.Add("yarn.lock", nil)
	expect(t, Managers(c, s), "JS004", Warning)
	c.Locks = nil
	c.Add("pnpm-lock.yaml", nil)
	s.Tools["pnpm"] = probe.Tool{Hits: []probe.Hit{{Index: 4}}, Version: "9.0.0"}
	fs = Managers(c, s)
	expect(t, fs, "JS004", Pass)
	expect(t, fs, "JS005", Pass)
	expect(t, fs, "JS006", Warning)
	s.Tools["pnpm"] = probe.Tool{Hits: []probe.Hit{{Index: 4}}, Version: "9.1.0"}
	expect(t, Managers(c, s), "JS006", Pass)
	expect(t, Managers(config.Config{}, s), "JS005", Skipped)
}
func TestVariables(t *testing.T) {
	for _, tc := range []struct {
		env, local config.Presence
		want       State
	}{
		{0, 0, Error}, {0, 1, Warning}, {1, 2, Warning}, {0, 2, Pass}, {2, 0, Pass},
	} {
		expect(t, Environment(".env.required line 1", tc.env, tc.local, false), "ENV001", tc.want)
	}
	expect(t, Environment("line 1", 0, 0, true), "ENV001", Unknown)
	expect(t, Issues([]string{"package.json"}), "CFG001", Unknown)
	expect(t, Issues(nil), "CFG001", Pass)
}

func TestCIMatrix(t *testing.T) {
	var c config.Config
	c.Add("package.json", []byte(`{"engines":{"node":">=18 <23"}}`))
	rt := config.Runtime{Tool: "node", Versions: []string{"18", "20", "22"}, Line: 7}
	fs := CI("workflow #1", rt, &c)
	if len(fs) != 3 {
		t.Fatal(fs)
	}
	for _, f := range fs {
		if f.State != Pass {
			t.Fatal(f)
		}
	}
	rt.Versions = []string{"16", "18", "lts/*"}
	fs = CI("workflow #1", rt, &c)
	expect(t, fs, "CI001", Error)
	expect(t, fs, "CI001", Pass)
	expect(t, fs, "CI001", Unknown)
	rt.Unresolved = true
	expect(t, CI("workflow #1", rt, &c), "CI001", Unknown)
	rt.Unresolved = false
	expect(t, CI("workflow #1", rt, nil), "CI001", Unknown)
	expect(t, CI("workflow #1", rt, &config.Config{}), "CI001", Skipped)
}
func TestRegistryAndExit(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range All() {
		if seen[d.ID] || d.ID == "" {
			t.Fatal(d)
		}
		seen[d.ID] = true
	}
	if len(seen) < 20 {
		t.Fatal(seen)
	}
	if (Report{Findings: []Finding{{State: Warning}}}).ExitCode() != 0 || (Report{Findings: []Finding{{State: Error}}}).ExitCode() != 1 {
		t.Fatal("exit status")
	}
}
