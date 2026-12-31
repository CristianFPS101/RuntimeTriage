// Package detect discovers project markers without reading their contents.
package detect

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

const (
	maxDepth            = 12
	maxDirectories      = 512
	maxDirectoryEntries = 2048
	maxTotalEntries     = 20000
	maxProjects         = 128
	maxWorkflows        = 64
)

// Project describes one directory that owns recognized configuration files.
// Dir is slash-separated and relative to the scan root. Files are relative to Dir.
type Project struct {
	Dir                      string
	Files                    []string
	Python, Node, TypeScript bool
}

// Discovery includes rooted workflow paths and whether scanning was curtailed.
// Causes says why, as fixed labels in a fixed order. It never contains a name.
type Discovery struct {
	Projects   []Project
	Workflows  []string
	Incomplete bool
	Causes     []string
}

// Discover scans the provided root without following links into child directories.
func Discover(root *os.Root) Discovery {
	scan := scanner{}
	scan.findWorkflows(root)
	scan.walk(root, ".", 0)
	sort.Slice(scan.Projects, func(i, j int) bool { return scan.Projects[i].Dir < scan.Projects[j].Dir })
	scan.explain()
	return scan.Discovery
}

type scanner struct {
	Discovery
	directories int
	entries     int
	// Directories that were cut off at the depth limit, too large to list or unreadable.
	deep, oversized, unreadable int
	// Limits that stopped the scan.
	fullDirectories, fullEntries, fullProjects, fullWorkflows bool
}

func (s *scanner) explain() {
	add := func(hit bool, format string, args ...any) {
		if hit {
			s.Causes = append(s.Causes, fmt.Sprintf(format, args...))
		}
	}
	add(s.deep > 0, "depth limit %d (%d)", maxDepth, s.deep)
	add(s.oversized > 0, "directory entry limit %d (%d)", maxDirectoryEntries, s.oversized)
	add(s.fullEntries, "total entry limit %d", maxTotalEntries)
	add(s.fullDirectories, "directory limit %d", maxDirectories)
	add(s.fullProjects, "project limit %d", maxProjects)
	add(s.fullWorkflows, "workflow limit %d", maxWorkflows)
	add(s.unreadable > 0, "unreadable directories (%d)", s.unreadable)
	s.Incomplete = len(s.Causes) > 0
}

func (s *scanner) list(root *os.Root) []os.DirEntry {
	file, err := root.Open(".")
	if err != nil {
		s.unreadable++
		return nil
	}
	defer file.Close()
	limit := min(maxDirectoryEntries, maxTotalEntries-s.entries)
	entries, err := file.ReadDir(limit + 1)
	s.entries += min(limit, len(entries))
	// Process whole listings so filesystem iteration order cannot change which files are used.
	switch {
	case err != nil && !errors.Is(err, io.EOF):
		s.unreadable++
		return nil
	case len(entries) > maxDirectoryEntries:
		s.oversized++
		return nil
	case len(entries) > limit:
		s.fullEntries = true
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries
}

func (s *scanner) walk(root *os.Root, dir string, depth int) {
	s.directories++
	entries := s.list(root)
	project := Project{Dir: dir}
	hasEnvDeclaration := false
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case entry.IsDir() && (name == ".venv" || name == "venv"):
			if s.hasVenvConfig(root, name) {
				project.Python = true
				project.Files = append(project.Files, path.Join(name, "pyvenv.cfg"))
			}
		case entry.Type().IsRegular():
			switch name {
			case "pyproject.toml", "requirements.txt", ".python-version", "uv.lock", "poetry.lock", "pyvenv.cfg":
				project.Python = true
			case "package.json", "npm-shrinkwrap.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", ".nvmrc", ".node-version":
				project.Node = true
			case "tsconfig.json":
				project.TypeScript = true
				project.Node = true
			case ".env.example", ".env.required":
				hasEnvDeclaration = true
			case ".tool-versions", ".env":
			default:
				continue
			}
			project.Files = append(project.Files, name)
		}
	}
	if project.Python || project.Node || hasEnvDeclaration {
		sort.Strings(project.Files)
		s.Projects = append(s.Projects, project)
	}
	for _, entry := range entries {
		if !entry.IsDir() || excluded(entry.Name()) {
			continue
		}
		if depth == maxDepth || s.directories == maxDirectories || s.entries == maxTotalEntries || len(s.Projects) == maxProjects {
			if depth == maxDepth {
				s.deep++
			}
			s.fullDirectories = s.fullDirectories || s.directories == maxDirectories
			s.fullEntries = s.fullEntries || s.entries == maxTotalEntries
			s.fullProjects = s.fullProjects || len(s.Projects) == maxProjects
			break
		}
		unreadable := s.unreadable
		child := s.openChild(root, entry.Name())
		if child == nil {
			// Also count a directory that was removed or replaced after the listing.
			s.unreadable = unreadable + 1
			continue
		}
		s.walk(child, path.Join(dir, entry.Name()), depth+1)
		child.Close()
	}
}

func excluded(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "bower_components", "vendor", "venv", "site-packages", "__pycache__", "build", "dist", "out", "coverage", "target":
		return true
	}
	return false
}

func (s *scanner) openChild(root *os.Root, name string) *os.Root {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		s.unreadable++
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	child, err := root.OpenRoot(name)
	if err != nil {
		s.unreadable++
		return nil
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		child.Close()
		s.unreadable++
		return nil
	}
	return child
}

func (s *scanner) hasVenvConfig(root *os.Root, dir string) bool {
	venv := s.openChild(root, dir)
	if venv == nil {
		return false
	}
	defer venv.Close()
	info, err := venv.Lstat("pyvenv.cfg")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.unreadable++
		}
		return false
	}
	return info.Mode().IsRegular()
}

func (s *scanner) findWorkflows(root *os.Root) {
	github := s.openChild(root, ".github")
	if github == nil {
		return
	}
	defer github.Close()
	workflows := s.openChild(github, "workflows")
	if workflows == nil {
		return
	}
	defer workflows.Close()
	for _, entry := range s.list(workflows) {
		ext := path.Ext(entry.Name())
		if !entry.Type().IsRegular() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		if len(s.Workflows) == maxWorkflows {
			s.fullWorkflows = true
			break
		}
		s.Workflows = append(s.Workflows, path.Join(".github/workflows", entry.Name()))
	}
}
