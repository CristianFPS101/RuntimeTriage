// Package engine coordinates one bounded, read-only scan.
package engine

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/detect"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"github.com/CristianFPS101/RuntimeTriage/internal/rules"
	"github.com/CristianFPS101/RuntimeTriage/internal/security"
)

const (
	maxFile     = 1 << 20
	maxTotal    = 16 << 20
	maxFindings = 4096
)

type scan struct {
	root      *os.Root
	base      string
	remaining int64
	unread    int  // files that could not be read in full
	full      bool // the finding limit was reached
	host      probe.Snapshot
	report    rules.Report
}

func Scan(dir string) (rules.Report, error) {
	invalid := errors.New("choose an accessible local directory")
	if dir == "" {
		return rules.Report{}, invalid
	}
	base, err := filepath.Abs(dir)
	if err != nil || !security.LocalPath(base) {
		return rules.Report{}, invalid
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil || !security.LocalPath(base) {
		return rules.Report{}, invalid
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return rules.Report{}, invalid
	}
	defer root.Close()
	found := detect.Discover(root)
	s := scan{root: root, base: base, remaining: maxTotal}
	var py, js int
	s.report.Scopes = make([]rules.Scope, 0, len(found.Projects))
	for i, p := range found.Projects {
		scope := rules.Scope{Source: fmt.Sprintf("project #%d", i+1)}
		if p.Dir == "." {
			scope.Source = "root"
		}
		if p.Python {
			py++
			scope.Types = append(scope.Types, "Python")
		}
		if p.Node {
			js++
			if p.TypeScript {
				scope.Types = append(scope.Types, "TypeScript")
			} else {
				scope.Types = append(scope.Types, "JavaScript")
			}
		}
		if len(scope.Types) == 0 {
			scope.Types = []string{"Environment"}
		}
		s.report.Scopes = append(s.report.Scopes, scope)
	}
	s.report.Projects = len(found.Projects)
	s.host = probe.Inspect(base, os.Getenv("PATH"), py > 0, js > 0)
	s.add("", rules.System(s.host))
	if py > 0 && s.host.ActiveEnv != "" {
		s.add("", rules.Virtual("VIRTUAL_ENV", probe.ActiveMarker(s.host.ActiveEnv)))
	}
	scopes := map[string]*config.Config{}
	var rootConfig *config.Config
	for i, p := range found.Projects {
		if len(s.report.Findings) >= maxFindings {
			s.full = true
			break
		}
		c := s.project(s.report.Scopes[i].Source, p)
		if p.Dir == "." {
			rootConfig = c
		}
		if !found.Incomplete && p.Python && py == 1 {
			scopes["python"] = c
		}
		if !found.Incomplete && p.Node && js == 1 {
			scopes["node"] = c
		}
	}
	for i, workflow := range found.Workflows {
		if len(s.report.Findings) >= maxFindings {
			s.full = true
			break
		}
		data, ok := s.read(workflow, 512<<10)
		runtimes := []config.Runtime{{Tool: "unknown", Unresolved: true, Reason: "unreadable workflow or input limit"}}
		if ok {
			runtimes = config.Workflow(data)
		}
		for _, rt := range runtimes {
			if len(s.report.Findings) >= maxFindings {
				s.full = true
				break
			}
			if rt.VersionFile != "" && rootConfig != nil {
				for _, d := range rootConfig.Declarations {
					if d.Tool == rt.Tool && d.Source == rt.VersionFile {
						rt.Versions = []string{d.Spec}
						break
					}
				}
			}
			s.add("", rules.CI(fmt.Sprintf("workflow #%d", i+1), rt, scopes[rt.Tool]))
		}
	}
	causes := found.Causes
	if s.unread > 0 {
		causes = append(causes, fmt.Sprintf("unreadable or oversized files (%d)", s.unread))
	}
	if s.full {
		causes = append(causes, fmt.Sprintf("finding limit %d", maxFindings))
	}
	s.report.Findings = append(rules.Discovery(len(found.Projects), causes), s.report.Findings...)
	return s.report, nil
}

func (s *scan) add(label string, fs []rules.Finding) {
	for _, f := range fs {
		if len(s.report.Findings) >= maxFindings {
			s.full = true
			return
		}
		if label != "" {
			f.Source = label + " / " + f.Source
		}
		s.report.Findings = append(s.report.Findings, f)
	}
}

func (s *scan) read(name string, limit int64) ([]byte, bool) {
	b, ok := security.Read(s.root, name, min(limit, s.remaining))
	s.remaining -= int64(len(b))
	if !ok {
		s.unread++
	}
	return b, ok
}

func (s *scan) project(label string, p detect.Project) *config.Config {
	c := &config.Config{}
	for _, name := range p.Files {
		if name == ".env" {
			continue
		}
		var data []byte
		if config.NeedsContent(name) {
			b, ok := s.read(path.Join(p.Dir, name), maxFile)
			if !ok {
				c.Issues = append(c.Issues, name)
				continue
			}
			data = b
		}
		c.Add(name, data)
	}
	// Only inspect private assignments when the project declares required keys.
	if len(c.Required) > 0 && slices.Contains(p.Files, ".env") {
		if b, ok := s.read(path.Join(p.Dir, ".env"), maxFile); ok {
			c.Add(".env", b)
		} else {
			c.Issues = append(c.Issues, ".env")
		}
	}
	s.add(label, rules.Issues(c.Issues))
	if p.Python {
		s.add(label, rules.Runtime("python", *c, s.host))
		for _, v := range c.Venvs {
			a := probe.Broken
			if v.Valid {
				a = probe.Venv(filepath.Join(s.base, p.Dir), v.Source, s.host.ActiveEnv)
			}
			s.add(label, rules.Virtual(v.Source, a))
		}
	}
	if p.Node {
		s.add(label, rules.Runtime("node", *c, s.host))
		s.add(label, rules.Managers(*c, s.host))
	}
	malformed := slices.ContainsFunc(c.Issues, func(name string) bool { return strings.HasPrefix(name, ".env") })
	for _, req := range c.Required {
		if len(s.report.Findings) >= maxFindings {
			s.full = true
			break
		}
		state := config.Missing
		if val, set := os.LookupEnv(req.Key); set {
			state = config.Present
			if val == "" {
				state = config.Empty
			}
		}
		s.add(label, rules.Environment(req.Source, state, c.Env[req.Key], malformed))
	}
	return c
}
