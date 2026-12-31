package engine

import (
	"github.com/CristianFPS101/RuntimeTriage/internal/rules"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidActiveAndReadLimits(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	t.Setenv("VIRTUAL_ENV", filepath.Join(d, "missing"))
	write(t, d, "requirements.txt", "")
	write(t, d, ".env.required", "EXPLICIT_KEY\n")
	write(t, d, ".env", "EXPLICIT_KEY=\n")
	r := scanFixture(t, d)
	has(t, r, "PY005", rules.Error)
	has(t, r, "ENV001", rules.Warning)
	root, e := os.OpenRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	s := scan{root: root, remaining: 2}
	if _, ok := s.read(".env", maxFile); ok || s.unread != 1 {
		t.Fatal("scan byte budget ignored")
	}
	s.report.Findings = make([]rules.Finding, maxFindings)
	s.add("root", rules.Discovery(1, nil))
	if len(s.report.Findings) != maxFindings || !s.full {
		t.Fatal("finding cap ignored")
	}
}
