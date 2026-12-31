// Package config reads a deliberately small, non-executing configuration subset.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Declaration struct{ Tool, Spec, Source string }
type Requirement struct{ Key, Source string }
type Venv struct {
	Source string
	Valid  bool
}
type Presence int

const (
	Missing Presence = iota
	Empty
	Present
)

type Config struct {
	Declarations []Declaration
	Manager      string
	Locks        []Declaration
	Venvs        []Venv
	Required     []Requirement
	Env          map[string]Presence
	Issues       []string
}

var Managers = []string{"npm", "pnpm", "yarn", "bun"}
var locks = map[string]string{"npm-shrinkwrap.json": "npm", "package-lock.json": "npm", "pnpm-lock.yaml": "pnpm", "yarn.lock": "yarn", "bun.lock": "bun", "bun.lockb": "bun"}

// NeedsContent separates existence markers from files whose contents we inspect.
func NeedsContent(name string) bool {
	return locks[name] == "" && name != "requirements.txt" && name != "tsconfig.json"
}

func (c *Config) Add(name string, b []byte) {
	if manager := locks[name]; manager != "" {
		c.Locks = append(c.Locks, Declaration{Tool: manager, Source: name})
		return
	}
	if !NeedsContent(name) {
		return
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		c.Issues = append(c.Issues, name)
		return
	}
	text := string(b)
	ok := true
	switch name {
	case "package.json":
		ok = c.pkg(b)
	case ".nvmrc", ".node-version", ".python-version":
		tool := "node"
		if name == ".python-version" {
			tool = "python"
		}
		pin := strings.TrimSpace(text)
		ok = pin != "" && !strings.ContainsAny(pin, "\r\n")
		if name == ".nvmrc" {
			pin, ok = nvmPin(text)
		}
		if ok {
			c.Declarations = append(c.Declarations, Declaration{tool, pin, name})
		}
	case ".tool-versions":
		ok = c.toolVersions(text)
	case "pyproject.toml", "poetry.lock", "uv.lock":
		ok = c.python(name, text)
	case ".env", ".env.required", ".env.example":
		ok = c.environment(name, text)
	case "pyvenv.cfg", ".venv/pyvenv.cfg", "venv/pyvenv.cfg":
		home := false
		for line := range strings.SplitSeq(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, found := strings.Cut(line, "=")
			if !found {
				ok = false
				break
			}
			if strings.TrimSpace(key) == "home" {
				home = strings.TrimSpace(value) != ""
			}
		}
		ok = ok && home
		c.Venvs = append(c.Venvs, Venv{name, ok})
	}
	if !ok {
		c.Issues = append(c.Issues, name)
	}
}

// toolVersions reads one asdf/mise pin per supported tool. Other tools are
// ignored. A second version, "system" or a malformed entry stays in the
// declaration so the rules report it unresolved instead of guessing; only
// the version tokens are kept, never the raw line.
func (c *Config) toolVersions(text string) bool {
	index := map[string]int{}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		var tool string
		switch fields[0] {
		case "nodejs":
			tool = "node"
		case "python":
			tool = "python"
		default:
			continue
		}
		var versions []string
		for _, field := range fields[1:] {
			if strings.HasPrefix(field, "#") {
				break
			}
			versions = append(versions, field)
		}
		spec := strings.Join(versions, " ")
		if i, seen := index[tool]; seen {
			c.Declarations[i].Spec += " " + spec
			continue
		}
		index[tool] = len(c.Declarations)
		c.Declarations = append(c.Declarations, Declaration{tool, spec, ".tool-versions"})
	}
	return true
}

func nvmPin(text string) (string, bool) {
	pin := ""
	keys := map[string]bool{}
	for raw := range strings.SplitSeq(text, "\n") {
		value, _, _ := strings.Cut(raw, "#")
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f }) {
			return "", false
		}
		if key, _, ok := strings.Cut(value, "="); ok && key != "" {
			key = strings.TrimSpace(key)
			if key == "node" || keys[key] {
				return "", false
			}
			keys[key] = true
			continue
		}
		if pin != "" || strings.ContainsAny(value, " \t") {
			return "", false
		}
		pin = value
	}
	return pin, pin != ""
}

// Decode one object without silently accepting duplicate keys.
func object(data []byte) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	t, e := dec.Token()
	if e != nil || t != json.Delim('{') {
		return nil, false
	}
	m := make(map[string]json.RawMessage)
	for dec.More() {
		key, e := dec.Token()
		k, ok := key.(string)
		if !ok || e != nil || m[k] != nil || len(m) >= 4096 {
			return nil, false
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return nil, false
		}
		m[k] = v
	}
	if _, e = dec.Token(); e != nil {
		return nil, false
	}
	_, e = dec.Token()
	return m, e == io.EOF
}

var managerPattern = regexp.MustCompile(`^(npm|pnpm|yarn|bun)@([^+]+)(?:\+sha[0-9]+\.[0-9A-Fa-f]+)?$`)

func (c *Config) pkg(b []byte) bool {
	pkg, ok := object(b)
	if !ok {
		return false
	}
	valid := true
	if raw := pkg["engines"]; raw != nil {
		engines, ok := object(raw)
		if !ok {
			valid = false
		}
		for _, tool := range append([]string{"node"}, Managers...) {
			if val := engines[tool]; val != nil {
				var spec string
				if json.Unmarshal(val, &spec) != nil || spec == "" {
					valid = false
					continue
				}
				c.Declarations = append(c.Declarations, Declaration{tool, spec, "package.json engines." + tool})
			}
		}
	}
	if raw := pkg["packageManager"]; raw != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return false
		}
		m := managerPattern.FindStringSubmatch(s)
		if m == nil {
			return false
		}
		c.Manager = m[1]
		c.Declarations = append(c.Declarations, Declaration{c.Manager, m[2], "package.json packageManager"})
	}
	return valid
}

var quotedValue = regexp.MustCompile(`^(?:"([^"\\]*)"|'([^']*)')\s*(?:#.*)?$`)

func (c *Config) python(name, text string) bool {
	section := ""
	var ds []Declaration
	seen := map[string]bool{}
	var nesting tomlNesting
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if nesting.depth != 0 || nesting.multiline != "" {
			if !nesting.consume(line) {
				return false
			}
			continue
		}
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			header, _, _ := strings.Cut(line, "#")
			header = strings.TrimSpace(header)
			if !strings.HasSuffix(header, "]") || len(header) < 3 {
				return false
			}
			section = tomlName(header[1 : len(header)-1])
			continue
		}
		key, v, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		v = strings.TrimSpace(v)
		if !ok || key == "" || v == "" {
			return false
		}
		qualified := tomlName(key)
		if section != "" {
			qualified = section + "." + qualified
		}
		var setting string
		switch {
		case name == "pyproject.toml" && qualified == "project.requires-python", name == "uv.lock" && qualified == "requires-python":
			setting = "requires-python"
		case name == "pyproject.toml" && qualified == "tool.poetry.dependencies.python":
			setting = "python"
		case name == "poetry.lock" && qualified == "metadata.python-versions":
			setting = "python-versions"
		default:
			if !nesting.consume(v) {
				return false
			}
			continue
		}
		m := quotedValue.FindStringSubmatch(v)
		if m == nil || seen[qualified] {
			return false
		}
		seen[qualified] = true
		ds = append(ds, Declaration{"python", m[1] + m[2], name + " " + setting})
	}
	if nesting.depth != 0 || nesting.multiline != "" {
		return false
	}
	c.Declarations = append(c.Declarations, ds...)
	return true
}

func tomlName(s string) string {
	parts := strings.Split(s, ".")
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) >= 2 && (part[0] == '\'' || part[0] == '"') && part[0] == part[len(part)-1] {
			part = part[1 : len(part)-1]
		}
		if part == "" || strings.ContainsFunc(part, func(r rune) bool {
			return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '-' || r == '_')
		}) {
			return "\x00"
		}
		parts[i] = part
	}
	return strings.Join(parts, ".")
}

type tomlNesting struct {
	depth     int
	multiline string
}

// consume tracks unrelated multiline values so their contents cannot act as settings.
func (n *tomlNesting) consume(s string) bool {
	var quote byte
	for len(s) > 0 {
		ch := s[0]
		switch {
		case n.multiline != "":
			if strings.HasPrefix(s, n.multiline) {
				s = strings.TrimLeft(s[3:], n.multiline[:1])
				n.multiline = ""
				continue
			}
			if ch == '\\' && n.multiline[0] == '"' && len(s) > 1 {
				s = s[1:]
			}
		case quote != 0:
			if ch == quote {
				quote = 0
			} else if ch == '\\' && quote == '"' && len(s) > 1 {
				s = s[1:]
			}
		default:
			switch ch {
			case '#':
				return true
			case '"', '\'':
				if len(s) >= 3 && s[1] == ch && s[2] == ch {
					n.multiline = s[:3]
					s = s[3:]
					continue
				}
				quote = ch
			case '[', '{':
				n.depth++
			case ']', '}':
				n.depth--
				if n.depth < 0 {
					return false
				}
			}
		}
		s = s[1:]
	}
	return quote == 0
}

var envKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]{0,127}$`)

func (c *Config) environment(name, text string) bool {
	values := map[string]Presence{}
	var required []Requirement
	lines := strings.Split(text, "\n")
	for n := 0; n < len(lines); n++ {
		line := strings.TrimSpace(lines[n])
		if line == "" || line[0] == '#' {
			continue
		}
		key, v, eq := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		key = strings.TrimSpace(key)
		v = strings.TrimSpace(v)
		if !envKey.MatchString(key) || (!eq && name != ".env.required") || values[key] != Missing || len(values) >= 1024 {
			return false
		}
		if name == ".env.required" || name == ".env.example" && v == "# required" {
			required = append(required, Requirement{key, fmt.Sprintf("%s line %d", name, n+1)})
		}
		state := Present
		switch {
		case v == "" || v[0] == '#':
			state = Empty
		case v[0] == '"' || v[0] == '\'' || v[0] == 0x60:
			last, empty, ok := dotenvQuote(lines, n, v)
			if !ok {
				return false
			}
			n = last
			if empty {
				state = Empty
			}
		}
		values[key] = state
	}
	if name == ".env" {
		c.Env = values
	}
	c.require(name, required)
	return true
}

// require keeps one requirement per key. A key in both files is reported at its
// line in .env.required, whatever order the files are read in.
func (c *Config) require(name string, required []Requirement) {
	index := make(map[string]int, len(c.Required))
	for i, r := range c.Required {
		index[r.Key] = i
	}
	for _, r := range required {
		if i, ok := index[r.Key]; !ok {
			c.Required = append(c.Required, r)
		} else if name == ".env.required" {
			c.Required[i] = r
		}
	}
}

func dotenvQuote(lines []string, n int, v string) (last int, empty, ok bool) {
	quote := v[0]
	empty = true
	v = v[1:]
	for {
		for i := 0; i < len(v); i++ {
			switch v[i] {
			case quote:
				tail := strings.TrimSpace(v[i+1:])
				return n, empty, tail == "" || tail[0] == '#'
			case '\\':
				if i+1 < len(v) && (v[i+1] == quote || v[i+1] == '\\') {
					i++
				}
			}
			empty = false
		}
		n++
		if n == len(lines) {
			return n, false, false
		}
		empty = false
		v = lines[n]
	}
}
