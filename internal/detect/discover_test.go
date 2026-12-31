package detect

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, names ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "mixed Ω workspace")
	for _, name := range names {
		addFile(t, dir, name)
	}
	return dir
}

func addFile(t *testing.T, dir, name string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func openDirectory(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestDiscoverNested(t *testing.T) {
	dir := fixture(t,
		"package.json", "tsconfig.json", "package-lock.json", ".nvmrc", ".node-version", ".tool-versions",
		"pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "npm-shrinkwrap.json", "pyproject.toml",
		".env", ".env.example", ".env.required", ".venv/pyvenv.cfg",
		".venv/Lib/package.json", "venv/package.json", "tools/requirements.txt",
		"tools/.python-version", "tools/uv.lock", "tools/poetry.lock", "tools/venv/pyvenv.cfg",
		"node_modules/pkg/package.json", "nested/dist/package.json", "build/pyproject.toml",
		".git/requirements.txt", "nested/.cache/package.json", "notes/.env",
		"deploy/.env.required", "typings/tsconfig.json", "isolated/pyvenv.cfg",
		".github/workflows/b.yaml", ".github/workflows/a.yml", ".github/workflows/readme.md",
		".github/workflows/dir.yml/ignored.yml", "tools/.github/workflows/local.yml")
	root := openDirectory(t, dir)
	want := Discovery{
		Projects: []Project{
			{Dir: ".", Python: true, Node: true, TypeScript: true, Files: []string{
				".env", ".env.example", ".env.required", ".node-version", ".nvmrc", ".tool-versions",
				".venv/pyvenv.cfg", "bun.lock", "bun.lockb", "npm-shrinkwrap.json", "package-lock.json", "package.json",
				"pnpm-lock.yaml", "pyproject.toml", "tsconfig.json", "yarn.lock",
			}},
			{Dir: "deploy", Files: []string{".env.required"}},
			{Dir: "isolated", Python: true, Files: []string{"pyvenv.cfg"}},
			{Dir: "tools", Python: true, Files: []string{
				".python-version", "poetry.lock", "requirements.txt", "uv.lock", "venv/pyvenv.cfg",
			}},
			{Dir: "typings", Node: true, TypeScript: true, Files: []string{"tsconfig.json"}},
		},
		Workflows: []string{".github/workflows/a.yml", ".github/workflows/b.yaml"},
	}
	for i := 0; i < 2; i++ {
		if got := Discover(root); !reflect.DeepEqual(got, want) {
			t.Fatalf("Discover() = %#v\nwant %#v", got, want)
		}
	}
}

func TestDiscoverShrinkwrapOnly(t *testing.T) {
	got := Discover(openDirectory(t, fixture(t, "npm-shrinkwrap.json")))
	want := []Project{{Dir: ".", Node: true, Files: []string{"npm-shrinkwrap.json"}}}
	if got.Incomplete || !reflect.DeepEqual(got.Projects, want) {
		t.Fatalf("unexpected discovery: %#v", got)
	}
}

func TestDiscoverEmptyOrEnvOnly(t *testing.T) {
	dir := fixture(t, ".env", "nested/.env", "package.json/child", "venv/pyvenv.cfg/child")
	if got := Discover(openDirectory(t, dir)); len(got.Projects) != 0 || len(got.Workflows) != 0 || got.Incomplete {
		t.Fatalf("expected empty discovery, got %#v", got)
	}
}

func TestDiscoverSymlinks(t *testing.T) {
	dir := fixture(t, "requirements.txt", "real/package.json", "real/pyvenv.cfg", "real/ci.yaml")
	outside := fixture(t, "package.json")
	if err := os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, link := range []struct{ target, name string }{
		{outside, "external"},
		{filepath.Join(dir, "real"), "internal"},
		{filepath.Join(dir, "real"), ".venv"},
		{filepath.Join(outside, "package.json"), "package.json"},
		{filepath.Join(dir, "real", "ci.yaml"), ".github/workflows/link.yml"},
	} {
		if err := os.Symlink(link.target, filepath.Join(dir, filepath.FromSlash(link.name))); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
	}
	got := Discover(openDirectory(t, dir))
	if got.Incomplete || len(got.Workflows) != 0 || len(got.Projects) != 2 ||
		got.Projects[0].Dir != "." || !reflect.DeepEqual(got.Projects[0].Files, []string{"requirements.txt"}) ||
		got.Projects[1].Dir != "real" {
		t.Fatalf("unexpected linked files or directories: %#v", got)
	}
}

func TestDiscoverBlockedWorkflowDirectories(t *testing.T) {
	for _, path := range []string{".github", ".github/workflows"} {
		t.Run(path, func(t *testing.T) {
			dir := fixture(t, path)
			got := Discover(openDirectory(t, dir))
			if got.Incomplete || len(got.Workflows) != 0 {
				t.Fatalf("unexpected workflows or incomplete scan: %#v", got)
			}
		})
	}
}

func TestDiscoverLimits(t *testing.T) {
	t.Run("depth", func(t *testing.T) {
		dir := fixture(t, "package.json")
		path := ""
		for i := 0; i <= maxDepth; i++ {
			path += "nested/"
		}
		addFile(t, dir, path+"requirements.txt")
		got := Discover(openDirectory(t, dir))
		if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"depth limit 12 (1)"}) || len(got.Projects) != 1 {
			t.Fatalf("expected scan with pruned depth: %#v", got)
		}
	})
	t.Run("projects", func(t *testing.T) {
		dir := fixture(t, "package.json")
		for i := 0; i < maxProjects; i++ {
			addFile(t, dir, fmt.Sprintf("p%03d/package.json", i))
		}
		got := Discover(openDirectory(t, dir))
		if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"project limit 128"}) || len(got.Projects) != maxProjects {
			t.Fatalf("project limit not enforced: %d, incomplete %t", len(got.Projects), got.Incomplete)
		}
	})
	t.Run("directories", func(t *testing.T) {
		dir := fixture(t, "package.json")
		for i := 0; i < maxDirectories; i++ {
			if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("d%03d", i)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		got := Discover(openDirectory(t, dir))
		if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"directory limit 512"}) || len(got.Projects) != 1 {
			t.Fatalf("expected scan with pruned directories: %#v", got)
		}
	})
	t.Run("directory entries", func(t *testing.T) {
		dir := fixture(t, "package.json")
		for i := 0; i < maxDirectoryEntries; i++ {
			addFile(t, dir, fmt.Sprintf("file%04d", i))
		}
		got := Discover(openDirectory(t, dir))
		if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"directory entry limit 2048 (1)"}) || len(got.Projects) != 0 {
			t.Fatalf("expected oversized listing skipped: %#v", got)
		}
	})
	t.Run("workflows", func(t *testing.T) {
		dir := fixture(t, "package.json")
		for i := 0; i <= maxWorkflows; i++ {
			addFile(t, dir, fmt.Sprintf(".github/workflows/w%03d.yml", i))
		}
		got := Discover(openDirectory(t, dir))
		if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"workflow limit 64"}) || len(got.Workflows) != maxWorkflows || got.Workflows[0] != ".github/workflows/w000.yml" {
			t.Fatalf("workflow limit not enforced: %d, incomplete %t", len(got.Workflows), got.Incomplete)
		}
	})
}

func TestDiscoverClosedRoot(t *testing.T) {
	root := openDirectory(t, fixture(t, "package.json"))
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if got := Discover(root); !got.Incomplete || len(got.Projects) != 0 {
		t.Fatalf("expected incomplete scan on unreadable root: %#v", got)
	}
}

func TestDiscoverCauseOrder(t *testing.T) {
	dir := fixture(t, "package.json", strings.Repeat("a/", maxDepth+1)+"package.json", strings.Repeat("b/", maxDepth+1)+"package.json")
	for i := 0; i <= maxDirectoryEntries; i++ {
		addFile(t, dir, fmt.Sprintf("crowded/file%04d", i))
	}
	for i := 0; i <= maxWorkflows; i++ {
		addFile(t, dir, fmt.Sprintf(".github/workflows/w%03d.yml", i))
	}
	want := []string{"depth limit 12 (2)", "directory entry limit 2048 (1)", "workflow limit 64"}
	for i := 0; i < 2; i++ {
		if got := Discover(openDirectory(t, dir)); !got.Incomplete || !reflect.DeepEqual(got.Causes, want) {
			t.Fatalf("causes %q, incomplete %t", got.Causes, got.Incomplete)
		}
	}
}

func TestDiscoverTotalEntries(t *testing.T) {
	root := openDirectory(t, fixture(t, "package.json", "child/package.json", "file"))
	for _, test := range []struct {
		left     int // entries the scan may still list
		projects int
	}{{2, 0}, {3, 1}} {
		s := scanner{entries: maxTotalEntries - test.left}
		s.walk(root, ".", 0)
		s.explain()
		if !s.Incomplete || !reflect.DeepEqual(s.Causes, []string{"total entry limit 20000"}) || len(s.Projects) != test.projects {
			t.Errorf("%d left: %#v", test.left, s.Discovery)
		}
	}
}

func TestDiscoverUnreadableDirectory(t *testing.T) {
	dir := fixture(t, "package.json", "locked/package.json")
	locked := filepath.Join(dir, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("this user can read every directory")
	}
	got := Discover(openDirectory(t, dir))
	if !got.Incomplete || !reflect.DeepEqual(got.Causes, []string{"unreadable directories (1)"}) || len(got.Projects) != 1 {
		t.Fatalf("unexpected discovery: %#v", got)
	}
}
