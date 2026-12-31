package rules

import (
	"fmt"
	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"github.com/CristianFPS101/RuntimeTriage/internal/version"
	"slices"
	"strings"
)

func availability(id, name, source string, s probe.Snapshot) Finding {
	t := s.Tools[name]
	if t.Uncertain {
		return finding(id, Unknown, source, name+" resolution obscured by an earlier entry or alias")
	}
	if len(t.Hits) == 0 {
		if s.Partial || len(s.Unsafe) > 0 {
			return finding(id, Unknown, source, name+" unresolved in incomplete search")
		}
		return finding(id, Error, source, name+" absent from inspected PATH")
	}
	e := fmt.Sprintf("%s candidate at PATH[%d]", name, t.Hits[0].Index)
	if t.Version != "" {
		e += ", version " + t.Version
	}
	return finding(id, Pass, source, e)
}

func parseDeclaration(d config.Declaration) (version.Range, bool) {
	switch d.Source {
	case ".python-version", ".node-version", ".nvmrc", ".tool-versions":
		return version.ParsePin(d.Spec, d.Tool == "python")
	case "pyproject.toml requires-python", "uv.lock requires-python":
		return version.ParsePEP440(d.Spec)
	case "pyproject.toml python", "poetry.lock python-versions":
		return version.ParsePoetry(d.Spec)
	}
	return version.Parse(d.Spec, d.Tool == "python")
}

func comparison(id string, d config.Declaration, t probe.Tool) Finding {
	r, ok := parseDeclaration(d)
	if !ok {
		return finding(id, Unknown, d.Source, "Unsupported "+d.Tool+" version declaration")
	}
	if t.Version == "" {
		return finding(id, Unknown, d.Source, d.Tool+" version unresolved, requires "+r.String())
	}
	state := Pass
	if !r.Contains(t.Version) {
		state = Error
	}
	f := finding(id, state, d.Source, d.Tool+" "+t.Version+", requires "+r.String())
	if id == "JS006" && d.Tool != "bun" {
		if state == Error {
			f = finding(id, Warning, d.Source, f.Evidence)
		}
		f.Verification = "linked package metadata"
	}
	return f
}

type constraints struct {
	ranges           []version.Range
	sources, details []string
	unresolved       bool
}

func declarations(tool string, c config.Config) constraints {
	var result constraints
	for _, d := range c.Declarations {
		if d.Tool != tool {
			continue
		}
		result.sources = append(result.sources, d.Source)
		r, ok := parseDeclaration(d)
		if ok {
			result.ranges = append(result.ranges, r)
		} else {
			result.unresolved = true
		}
		result.details = append(result.details, d.Source+" "+r.String())
	}
	return result
}

func Runtime(tool string, c config.Config, s probe.Snapshot) []Finding {
	found, ver, conflict := "JS001", "JS002", "JS003"
	if tool == "python" {
		found, ver, conflict = "PY001", "PY002", "PY006"
	}
	t := s.Tools[tool]
	req := declarations(tool, c)
	runtime := availability(found, tool, "PATH", s)
	if tool == "node" && c.Manager == "bun" && len(req.sources) == 0 {
		runtime = finding(found, Skipped, "package.json packageManager", "Bun is declared and no Node.js requirement was found")
	}
	fs := []Finding{runtime}
	for _, d := range c.Declarations {
		if d.Tool == tool {
			fs = append(fs, comparison(ver, d, t))
		}
	}
	if len(req.sources) == 0 {
		fs = append(fs, finding(ver, Skipped, "project files", "No applicable version declaration"))
	}
	if len(req.sources) < 2 {
		fs = append(fs, finding(conflict, Skipped, "project files", "Fewer than two applicable declarations"))
	} else {
		state := Pass
		if !version.Compatible(req.ranges...) {
			state = Error
		} else if req.unresolved {
			state = Unknown
		}
		fs = append(fs, finding(conflict, state, strings.Join(req.sources, ", "), strings.Join(req.details, ". ")))
	}
	if tool == "python" {
		state, evidence := Skipped, "No candidate found"
		if len(t.Hits) > 0 {
			state = Pass
			evidence = indexes(t)
		}
		if t.MultipleExecutables() {
			state = Warning
		} else if t.Uncertain || s.Partial || len(s.Unsafe) > 0 {
			state = Unknown
			evidence = "The search did not verify how many Python executables are available"
		}
		fs = append(fs, finding("PY003", state, "PATH", evidence))
		state, evidence = Unknown, "No comparable direct reference"
		switch s.Pip {
		case probe.Match:
			state = Pass
			evidence = "Launcher references selected Python"
		case probe.Mismatch:
			state = Warning
			evidence = "Launcher references a different interpreter path"
		default:
			if len(s.Tools["pip"].Hits) == 0 && !s.Tools["pip"].Uncertain && !s.Partial && len(s.Unsafe) == 0 {
				state = Skipped
				evidence = "No pip candidate"
			}
		}
		fs = append(fs, finding("PY004", state, "PATH pip launcher", evidence))
	}
	return fs
}

func Managers(c config.Config, s probe.Snapshot) []Finding {
	state := Skipped
	var sources []string
	managers := map[string]bool{}
	for _, lock := range c.Locks {
		managers[lock.Tool] = true
		sources = append(sources, lock.Source)
	}
	evidence := "No recognized lockfiles"
	if len(sources) > 0 {
		state = Pass
		evidence = strings.Join(sources, ", ")
		if c.Manager != "" {
			evidence += ", declared " + c.Manager
		}
		// npm shares one format between its two lockfiles and lets the shrinkwrap win.
		npmOnly := len(managers) == 1 && managers["npm"]
		if len(c.Locks) > 1 && !npmOnly || c.Manager != "" && !managers[c.Manager] {
			state = Warning
		}
	}
	fs := []Finding{finding("JS004", state, "project lockfiles and package.json", evidence)}
	for _, name := range config.Managers {
		var ds []config.Declaration
		for _, d := range c.Declarations {
			if d.Tool == name {
				ds = append(ds, d)
			}
		}
		if len(ds) == 0 {
			continue
		}
		fs = append(fs, availability("JS005", name, ds[0].Source, s))
		for _, d := range ds {
			fs = append(fs, comparison("JS006", d, s.Tools[name]))
		}
	}
	if len(fs) == 1 {
		if slices.Contains(c.Issues, "package.json") {
			fs = append(fs, finding("JS005", Unknown, "package.json", "Package manager declaration is unreadable or unsupported"))
		} else {
			fs = append(fs, finding("JS005", Skipped, "package.json", "No declared manager"))
		}
	}
	return fs
}

func CI(workflow string, rt config.Runtime, c *config.Config) []Finding {
	source := workflow
	if rt.Line > 0 {
		source += fmt.Sprintf(" line %d", rt.Line)
	}
	if rt.VersionFile != "" {
		source += " / " + rt.VersionFile
	}
	reason := rt.Reason
	if reason == "" {
		switch {
		case rt.Unresolved:
			reason = "unresolved version declaration"
		case c == nil:
			reason = "no unique applicable project"
		case len(rt.Versions) == 0:
			reason = "missing or unsupported runtime selection"
		}
	}
	if reason != "" {
		return []Finding{finding("CI001", Unknown, source, reason)}
	}
	for _, issue := range c.Issues {
		if rt.Tool == "node" && issue == "package.json" || rt.Tool == "python" && (issue == "pyproject.toml" || issue == "uv.lock" || issue == "poetry.lock") {
			return []Finding{finding("CI001", Unknown, source, "Project runtime requirement is unreadable or unsupported")}
		}
	}
	// A local default does not constrain every leg of a supported CI matrix.
	var formal config.Config
	for _, d := range c.Declarations {
		if d.Tool == rt.Tool && !strings.HasPrefix(d.Source, ".") {
			formal.Declarations = append(formal.Declarations, d)
		}
	}
	if len(formal.Declarations) > 0 || len(rt.Versions) > 1 || rt.VersionFile != "" {
		c = &formal
	}
	req := declarations(rt.Tool, *c)
	if len(req.sources) == 0 {
		if rt.VersionFile != "" {
			if _, ok := version.ParsePin(rt.Versions[0], rt.Tool == "python"); !ok {
				return []Finding{finding("CI001", Unknown, source, "unsupported runtime selection")}
			}
		}
		return []Finding{finding("CI001", Skipped, source, "No applicable "+rt.Tool+" requirement")}
	}
	var fs []Finding
	for _, v := range rt.Versions {
		// Both setup actions use node-semver even for Python releases.
		r, ok := version.Parse(v, false)
		if rt.VersionFile != "" {
			r, ok = version.ParsePin(v, rt.Tool == "python")
		}
		state := Pass
		if !ok || req.unresolved {
			state = Unknown
		} else if !version.Compatible(append(req.ranges, r)...) {
			state = Error
		}
		selected := r.String()
		if rt.FromEnv {
			selected = "version from workflow environment"
		}
		evidence := rt.Tool + " " + selected + " compared with " + strings.Join(req.details, ", ")
		fs = append(fs, finding("CI001", state, source, evidence))
	}
	return fs
}
