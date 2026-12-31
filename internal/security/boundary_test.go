package security

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWorkspaceOutermostCheckout(t *testing.T) {
	// Relative paths stop at "." so checkouts above the temp directory cannot affect the fixture.
	t.Chdir(t.TempDir())
	outer := "outer"
	inner := filepath.Join(outer, "inner")
	project := filepath.Join(inner, "project")
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	if got := workspace(project); got != project {
		t.Fatalf("no checkout: got %q, want %q", got, project)
	}
	if err := os.WriteFile(filepath.Join(inner, ".git"), []byte("gitdir: elsewhere\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := workspace(project); got != inner {
		t.Fatalf("worktree file: got %q, want %q", got, inner)
	}
	if err := os.Mkdir(filepath.Join(outer, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := workspace(project); got != outer {
		t.Fatalf("nested checkout: got %q, want %q", got, outer)
	}
}

func TestInstallBoundary(t *testing.T) {
	d := t.TempDir()
	sub := filepath.Join(d, "nested")
	if err := os.MkdirAll(filepath.Join(d, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	// TEMP itself may be inside a checkout. The boundary must cover at least d.
	if root := workspace(sub); !inside(root, d) {
		t.Fatal("workspace excludes the ancestor checkout")
	}
	if trusted("node", filepath.Join(d, "node")) {
		t.Fatal("untrusted installation")
	}
	if runtime.GOOS == "windows" {
		if !trusted("node", filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "node.exe")) {
			t.Fatal("official node path")
		}
	} else if !trusted("node", "/usr/bin/node") {
		t.Fatal("system node")
	}
	for _, name := range []string{"python", "node", "bun", "npm"} {
		if _, ok := Version(name, filepath.Join(d, "node"), sub); ok {
			t.Fatal(name)
		}
	}
}
