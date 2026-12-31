package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
)

func TestWindowsPNPMMetadata(t *testing.T) {
	t.Setenv("PATHEXT", ".EXE;.CMD")
	const shim = `@ECHO off
GOTO start
:find_dp0
SET dp0=%~dp0
EXIT /b
:start
SETLOCAL
CALL :find_dp0

IF EXIST "%dp0%\node.exe" (
  SET "_prog=%dp0%\node.exe"
) ELSE (
  SET "_prog=node"
  SET PATHEXT=%PATHEXT:;.JS;=;%
)

endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "%_prog%"  "%dp0%\node_modules\pnpm\bin\pnpm.cjs" %*
`
	const manifest = `{"name":"pnpm","version":"9.1.0","bin":{"pnpm":"./bin/pnpm.cjs"},"description":"private-fixture-text"}`
	var project config.Config
	project.Add("package.json", []byte(`{"packageManager":"pnpm@10.0.0"}`))
	for _, tc := range []struct {
		name, launcher, pkg, want string
	}{
		{"npm shim", shim, manifest, "9.1.0"},
		{"string bin", shim, `{"name":"pnpm","version":"10.0.0","bin":"bin/pnpm.cjs"}`, "10.0.0"},
		{"dynamic target", strings.Replace(shim, "pnpm.cjs", "%chosen%", 1), manifest, ""},
		{"extra command", "@echo ran>\"%~dp0ran\"\n" + shim, manifest, ""},
		{"unrelated file", "rem " + `\node_modules\pnpm\bin\pnpm.cjs`, manifest, ""},
		{"escaping target", strings.Replace(shim, "pnpm.cjs", `..\pnpm.cjs`, 1), manifest, ""},
		{"different package", shim, strings.Replace(manifest, "pnpm", "other", 1), ""},
		{"bad version", shim, strings.Replace(manifest, "9.1.0", "latest", 1), ""},
		{"malformed package", shim, manifest[:len(manifest)-1], ""},
		{"oversized manifest", shim, manifest + strings.Repeat(" ", 256<<10), ""},
		{"malformed launcher", strings.Replace(shim, "IF EXIST", "IF", 1), manifest, ""},
		{"different bin", shim, strings.Replace(manifest, "pnpm.cjs", "pnpx.cjs", 1), ""},
		{"escaping bin", shim, strings.Replace(manifest, "./bin", "../bin", 1), ""},
		{"missing entry point", shim, manifest, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "private-pnpm-dir")
			pkg := filepath.Join(dir, "node_modules", "pnpm")
			if err := os.MkdirAll(filepath.Join(pkg, "bin"), 0700); err != nil {
				t.Fatal(err)
			}
			write := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(dir, "pnpm.cmd"), strings.ReplaceAll(tc.launcher, "\n", "\r\n"))
			write(filepath.Join(pkg, "package.json"), tc.pkg)
			if tc.name != "missing entry point" {
				write(filepath.Join(pkg, "bin", "pnpm.cjs"), `require("fs").writeFileSync(__dirname + "/../../../ran", "ran")`)
			}
			s := probe.Inspect(t.TempDir(), dir, false, true)
			if _, err := os.Stat(filepath.Join(dir, "ran")); !os.IsNotExist(err) {
				t.Fatal("launcher or entry point ran")
			}
			if tool := s.Tools["pnpm"]; len(tool.Hits) != 1 || tool.Version != tc.want {
				t.Fatalf("pnpm version = %q, want %q, hits = %d", tool.Version, tc.want, len(tool.Hits))
			}
			state := Unknown
			if tc.want == "9.1.0" {
				state = Warning
			} else if tc.want == "10.0.0" {
				state = Pass
			}
			f := expect(t, Managers(project, s), "JS006", state)
			data, err := json.Marshal(f)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), filepath.Base(dir)) || strings.Contains(string(data), "private-fixture-text") {
				t.Error("JS006 exposed a path or package description")
			}
			if tc.want != "" && f.Verification != "linked package metadata" {
				t.Errorf("unexpected verification %q", f.Verification)
			}
		})
	}
}
