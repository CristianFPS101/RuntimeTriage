// Package probe collects host facts. Paths stay internal to the scan.
package probe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/security"
	"github.com/CristianFPS101/RuntimeTriage/internal/version"
)

type Hit struct {
	Path  string
	Index int
}
type Tool struct {
	Hits      []Hit
	Version   string
	Uncertain bool
}

// MultipleExecutables distinguishes separate files from aliases of one file.
func (t Tool) MultipleExecutables() bool {
	if len(t.Hits) < 2 {
		return false
	}
	first := t.Hits[0].Path
	for _, hit := range t.Hits[1:] {
		if first == "" || hit.Path == "" || !same(first, hit.Path) {
			return true
		}
	}
	return false
}

type Relation int

const (
	Unresolved Relation = iota
	Match
	Mismatch
)

type Activation int

const (
	Broken Activation = iota
	Inactive
	Active
	Indeterminate
)

type Snapshot struct {
	Tools                               map[string]Tool
	Duplicates, Missing, Unsafe, Broken []string
	Partial                             bool
	Pip                                 Relation
	ActiveEnv                           string
}

func key(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func Inspect(project, path string, python, node bool) Snapshot {
	s := Snapshot{Tools: map[string]Tool{}, ActiveEnv: os.Getenv("VIRTUAL_ENV")}
	names := []string{"python", "python3", "pip", "pip3", "node", "npm", "pnpm", "yarn", "bun"}
	seen := map[string]int{}
	ambiguous := false
	extensions := []string{""}
	if runtime.GOOS == "windows" {
		extensions, ambiguous = pathExtensions(os.Getenv("PATHEXT"))
		s.Partial = ambiguous
	}
	dirs := filepath.SplitList(path)
	if len(dirs) > 256 {
		s.Partial = true
		dirs = dirs[:256]
	}
	for n, d := range dirs {
		index := n + 1
		label := fmt.Sprintf("PATH[%d]", index)
		if !security.LocalPath(d) {
			s.Unsafe = append(s.Unsafe, label)
			ambiguous = true
			continue
		}
		if prior := seen[key(d)]; prior != 0 {
			s.Duplicates = append(s.Duplicates, fmt.Sprintf("%s repeats PATH[%d]", label, prior))
			continue
		}
		seen[key(d)] = index
		info, err := os.Stat(d)
		if os.IsNotExist(err) || err == nil && !info.IsDir() {
			s.Missing = append(s.Missing, label)
			continue
		}
		if err != nil {
			s.Partial = true
			ambiguous = true
			continue
		}
		for _, name := range names {
			hit, broken, unknown := resolve(d, name, extensions)
			if unknown {
				t := s.Tools[name]
				if len(t.Hits) == 0 {
					t.Uncertain = true
				}
				s.Tools[name] = t
			}
			if broken {
				s.Broken = append(s.Broken, label+" "+name)
			}
			if hit != "" {
				t := s.Tools[name]
				if len(t.Hits) == 0 && ambiguous {
					t.Uncertain = true
				}
				t.Hits = append(t.Hits, Hit{hit, index})
				s.Tools[name] = t
			}
		}
	}
	for _, name := range []string{"python", "pip"} {
		t := s.Tools[name]
		if len(t.Hits) == 0 && s.Tools[name+"3"].Uncertain {
			t.Uncertain = true
		}
		for _, alias := range s.Tools[name+"3"].Hits {
			duplicate := false
			for _, hit := range t.Hits {
				if same(hit.Path, alias.Path) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				t.Hits = append(t.Hits, alias)
			}
		}
		s.Tools[name] = t
		delete(s.Tools, name+"3")
	}
	for _, name := range []string{"python", "node", "npm", "pnpm", "yarn", "bun"} {
		t := s.Tools[name]
		if len(t.Hits) == 0 || t.Uncertain || name == "python" && !python || name != "python" && !node {
			continue
		}
		p := t.Hits[0].Path
		if name == "python" || name == "node" || name == "bun" {
			if raw, ok := security.Version(name, p, project); ok {
				t.Version = numeric(raw)
			}
		} else {
			t.Version = managerVersion(name, p)
		}
		s.Tools[name] = t
	}
	if python && !s.Tools["pip"].Uncertain && !s.Tools["python"].Uncertain && len(s.Tools["pip"].Hits) > 0 && len(s.Tools["python"].Hits) > 0 {
		s.Pip = pipBinding(s.Tools["pip"].Hits[0].Path, s.Tools["python"].Hits[0].Path)
	}
	return s
}

var windowsExtension = regexp.MustCompile(`^\.[A-Z0-9]{1,8}$`)

func pathExtensions(raw string) ([]string, bool) {
	if raw == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}, false
	}
	var result []string
	seen := map[string]bool{}
	partial := false
	for s := range strings.SplitSeq(raw, ";") {
		s = strings.ToUpper(strings.TrimSpace(s))
		if !windowsExtension.MatchString(s) {
			partial = true
			continue
		}
		if !seen[s] {
			if len(result) == 32 {
				return result, true
			}
			result = append(result, strings.ToLower(s))
			seen[s] = true
		}
	}
	return result, partial
}

func resolve(dir, name string, extensions []string) (string, bool, bool) {
	broken := false
	for _, ext := range extensions {
		p := filepath.Join(dir, name+ext)
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", broken, true
		}
		if info.Mode()&os.ModeSymlink != 0 {
			info, err = os.Stat(p)
			if os.IsNotExist(err) {
				broken = true
				continue
			}
			if err != nil {
				return "", broken, true
			}
		}
		if runtime.GOOS == "windows" && strings.Contains(strings.ToLower(p), `\microsoft\windowsapps\`) {
			return "", broken, true
		}
		if info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0) {
			if runtime.GOOS == "windows" && ext != ".exe" && ext != ".com" && ext != ".cmd" && ext != ".bat" {
				return "", broken, true
			}
			return p, broken, false
		}
		broken = true
	}
	return "", broken, false
}

func numeric(raw string) string {
	v, ok := version.Normalize(strings.TrimPrefix(raw, "Python "))
	if !ok {
		return ""
	}
	return v
}

func same(a, b string) bool {
	if key(a) == key(b) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// Read linked package metadata without invoking shims or Corepack.
func managerVersion(name, path string) string {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !security.LocalPath(real) {
		return ""
	}
	if runtime.GOOS == "windows" && name == "pnpm" && strings.EqualFold(filepath.Base(path), "pnpm.cmd") {
		return pnpmShimVersion(filepath.Dir(path))
	}
	dir := filepath.Dir(real)
	packageDir := filepath.Dir(dir)
	if name == "npm" && strings.EqualFold(filepath.Base(real), "npm.cmd") {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return ""
		}
		body, ok := security.Read(root, "npm.cmd", 16<<10)
		root.Close()
		if !ok || !bytes.Contains(bytes.ToLower(body), []byte(`\node_modules\npm\bin\npm-cli.js`)) {
			return ""
		}
		packageDir = filepath.Join(dir, "node_modules", name)
		real = filepath.Join(packageDir, "bin", "npm-cli.js")
	}
	root, err := os.OpenRoot(packageDir)
	if err != nil {
		return ""
	}
	defer root.Close()
	entry, raw := packageBin(root, "package.json", name)
	if entry == "" || !filepath.IsLocal(entry) || key(filepath.Join(packageDir, entry)) != key(real) {
		return ""
	}
	if st, err := root.Lstat(entry); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return numeric(raw)
}

func packageBin(root *os.Root, manifest, name string) (entry, rawVersion string) {
	data, ok := security.Read(root, manifest, 256<<10)
	if !ok {
		return "", ""
	}
	var pkg struct {
		Name, Version string
		Bin           json.RawMessage
	}
	if json.Unmarshal(data, &pkg) != nil || pkg.Name != name {
		return "", ""
	}
	if json.Unmarshal(pkg.Bin, &entry) != nil {
		var entries map[string]string
		if json.Unmarshal(pkg.Bin, &entries) != nil {
			return "", ""
		}
		entry = entries[name]
	}
	return entry, pkg.Version
}

var directPython = regexp.MustCompile(`(?i)^python(?:[0-9]+(?:\.[0-9]+)?)?(?:\.exe)?$`)

func pipBinding(pip, python string) Relation {
	real, err := filepath.EvalSymlinks(pip)
	if err != nil || !security.LocalPath(real) {
		return Unresolved
	}
	root, err := os.OpenRoot(filepath.Dir(real))
	if err != nil {
		return Unresolved
	}
	defer root.Close()
	data, ok := security.Read(root, filepath.Base(real), 256<<10)
	if !ok {
		return Unresolved
	}
	start := 0
	if bytes.HasPrefix(data, []byte("MZ")) {
		start = bytes.Index(data, []byte("#!"))
		if start < 0 {
			return Unresolved
		}
	}
	line, _, ok := bytes.Cut(data[start:], []byte("\n"))
	if !ok || !bytes.HasPrefix(line, []byte("#!")) {
		return Unresolved
	}
	p := strings.Trim(strings.TrimSpace(string(line[2:])), "\"")
	if !security.LocalPath(p) || !directPython.MatchString(filepath.Base(p)) {
		return Unresolved
	}
	// Compare aliases only within the already inspected interpreter directory.
	if key(p) == key(python) {
		return Match
	}
	if key(filepath.Dir(p)) == key(filepath.Dir(python)) && same(p, python) {
		return Match
	}
	return Mismatch
}

func ActiveMarker(active string) Activation {
	if active == "" {
		return Inactive
	}
	if !security.LocalPath(active) {
		return Indeterminate
	}
	root, err := os.OpenRoot(active)
	if os.IsNotExist(err) {
		return Broken
	}
	if err != nil {
		return Indeterminate
	}
	defer root.Close()
	if _, err := root.Lstat("pyvenv.cfg"); os.IsNotExist(err) {
		return Broken
	}
	data, ok := security.Read(root, "pyvenv.cfg", 64<<10)
	if !ok {
		return Indeterminate
	}
	var c config.Config
	c.Add("pyvenv.cfg", data)
	if len(c.Venvs) != 1 || !c.Venvs[0].Valid {
		return Broken
	}
	return Venv(active, "pyvenv.cfg", active)
}

func Venv(project, source, active string) Activation {
	base := filepath.Join(project, filepath.Dir(source))
	dir := "bin"
	if runtime.GOOS == "windows" {
		dir = "Scripts"
	}
	folder := filepath.Join(base, dir)
	if st, err := os.Lstat(folder); err != nil || !st.IsDir() {
		if os.IsNotExist(err) {
			return Broken
		}
		return Indeterminate
	}
	extensions := []string{""}
	if runtime.GOOS == "windows" {
		extensions = []string{".exe"}
	}
	p, _, unknown := resolve(folder, "python", extensions)
	if unknown {
		return Indeterminate
	}
	if p == "" {
		return Broken
	}
	if security.LocalPath(active) && same(active, base) {
		return Active
	}
	return Inactive
}
