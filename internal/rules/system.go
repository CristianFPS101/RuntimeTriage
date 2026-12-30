package rules

import (
	"fmt"
	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"strings"
)

// Discovery takes the causes of an incomplete scan. They must be fixed labels
// without names, paths or system errors.
func Discovery(count int, causes []string) []Finding {
	state := Pass
	if len(causes) > 0 {
		state = Unknown
	} else if count == 0 {
		state = Skipped
	}
	evidence := fmt.Sprintf("%d project scopes detected", count)
	if len(causes) > 0 {
		evidence += ", scan incomplete: " + strings.Join(causes, ", ")
	}
	return []Finding{finding("SCAN001", state, "scan root", evidence)}
}

func Issues(files []string) []Finding {
	if len(files) == 0 {
		return []Finding{finding("CFG001", Pass, "project files", "No unsupported file reads or syntax detected")}
	}
	return []Finding{finding("CFG001", Unknown, strings.Join(files, ", "), "Unreadable, malformed, oversized or unsupported input")}
}

func indexes(t probe.Tool) string {
	var idx []string
	for _, h := range t.Hits {
		idx = append(idx, fmt.Sprintf("PATH[%d]", h.Index))
	}
	return strings.Join(idx, ", ")
}

func System(s probe.Snapshot) []Finding {
	var fs []Finding
	for i, entries := range [][]string{s.Duplicates, s.Missing, s.Unsafe, s.Broken} {
		state, evidence := Pass, "No issues in inspected entries"
		if len(entries) > 0 {
			state = Warning
			evidence = strings.Join(entries, ", ")
		} else if s.Partial {
			state = Unknown
			evidence = "Some entries could not be checked"
		}
		fs = append(fs, finding(fmt.Sprintf("SYS%03d", i+1), state, "PATH", evidence))
	}
	var evidence []string
	state := Skipped
	for _, name := range []string{"python", "pip", "node", "npm", "pnpm", "yarn", "bun"} {
		t := s.Tools[name]
		if len(t.Hits) == 0 {
			continue
		}
		if state == Skipped {
			state = Pass
		}
		if len(t.Hits) > 1 {
			state = Warning
		}
		evidence = append(evidence, name+" "+indexes(t))
	}
	if len(evidence) == 0 {
		evidence = append(evidence, "No known command candidates")
	}
	if s.Partial {
		evidence = append(evidence, "Resolution incomplete")
		if state != Warning {
			state = Unknown
		}
	}
	return append(fs, finding("SYS005", state, "PATH", strings.Join(evidence, ". ")))
}

func Environment(source string, process, local config.Presence, unresolved bool) []Finding {
	labels := []string{"missing", "empty", "present"}
	state := Pass
	evidence := "Process " + labels[process] + ", .env " + labels[local]
	if unresolved {
		state = Unknown
		evidence = "Process " + labels[process] + ", .env unresolved"
	} else if process == config.Empty || local == config.Empty {
		state = Warning
	} else if process == config.Missing && local == config.Missing {
		state = Error
	}
	return []Finding{finding("ENV001", state, source, evidence)}
}

func Virtual(source string, a probe.Activation) []Finding {
	state, evidence := Pass, "Layout present and VIRTUAL_ENV points here"
	switch a {
	case probe.Indeterminate:
		state = Unknown
		evidence = "Environment layout could not be verified safely"
	case probe.Broken:
		state = Error
		evidence = "Invalid configuration or missing environment interpreter"
	case probe.Inactive:
		state = Warning
		evidence = "Layout present but VIRTUAL_ENV does not select this environment"
	}
	return []Finding{finding("PY005", state, source, evidence)}
}
