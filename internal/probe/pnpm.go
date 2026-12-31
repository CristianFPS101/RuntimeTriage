package probe

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/CristianFPS101/RuntimeTriage/internal/security"
	"github.com/CristianFPS101/RuntimeTriage/internal/version"
)

// Match the entire npm cmd-shim layout for a Node entry point with no extra
// arguments. A target mentioned in a comment or an alternate branch is not evidence.
const pnpmShim = `@ECHO off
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

endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "%_prog%"  "%dp0%\node_modules\pnpm\bin\pnpm.cjs" %*`

func pnpmShimVersion(dir string) string {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer root.Close()
	body, ok := security.Read(root, "pnpm.cmd", 16<<10)
	if !ok || strings.TrimSuffix(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") != pnpmShim {
		return ""
	}
	// Anchor the manifest and entry point to the launcher's directory.
	pkg := filepath.Join("node_modules", "pnpm")
	entry, raw := packageBin(root, filepath.Join(pkg, "package.json"), "pnpm")
	if strings.TrimPrefix(filepath.ToSlash(entry), "./") != "bin/pnpm.cjs" {
		return ""
	}
	if st, err := root.Lstat(filepath.Join(pkg, "bin")); err != nil || !st.IsDir() {
		return ""
	}
	if st, err := root.Lstat(filepath.Join(pkg, "bin", "pnpm.cjs")); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	v, _ := version.Normalize(raw)
	return v
}
