# RuntimeTriage

**Find the version mismatch behind a failing CI job.** Compare Python and Node.js requirements with the tools on PATH, package managers, environment declarations and GitHub Actions. The CLI runs locally, reads configuration and never runs repository scripts. Incomplete evidence stays `UNKNOWN`.

**[Download v0.1.0-beta.2](https://github.com/CristianFPS101/RuntimeTriage/releases/tag/v0.1.0-beta.2)** · [Install](#quick-install) · [GitHub Marketplace](https://github.com/marketplace/actions/runtimetriage) · [Action setup](#add-a-github-actions-step) · [Discussions](https://github.com/CristianFPS101/RuntimeTriage/discussions) · [Contribute](#make-a-first-contribution)

[![A Node 18 pin conflicts with the required Node 24–26 range. Correcting the pin clears JS002 and JS003.](docs/media/runtimetriage.gif)](https://github.com/CristianFPS101/RuntimeTriage/raw/refs/heads/main/docs/media/runtimetriage.mp4)

[Download the 30-second MP4](https://github.com/CristianFPS101/RuntimeTriage/raw/refs/heads/main/docs/media/runtimetriage.mp4) · [Reproduce the scan](docs/DEMO.md). The recording uses beta 1. The version checks shown here are unchanged in beta 2.

## Why does only Node 18 fail?

The [example project](testdata/conflicts) tests Node 18, 20 and 22. Its local pin selects 18. Its package requires 20 through 22. Run this from a checkout with RuntimeTriage on PATH.

```console
$ runtimetriage scan --path testdata/conflicts --no-color
  JS003 · Node.js declaration agreement
    A runtime pin can disagree with engines.node.
    Severity: error
    Observed: .nvmrc >=18.0.0 <19.0.0. package.json engines.node >=20.0.0 <23.0.0
    Expected: All Node.js declarations share a possible release.
    Source: root / .nvmrc, package.json engines.node
    Remediation: Align .nvmrc, .node-version and package.json.
    Verification: observed
```

This is one finding from the Windows AMD64 beta. The fixture deliberately exits 1. The [workflow](testdata/conflicts/.github/workflows/test.yml#L12) produces a separate `CI001` result for each matrix entry.

| Node version | 18 | 20 | 22 |
| --- | --- | --- | --- |
| Compatible with `engines.node` | ERROR | PASS | PASS |

If Node 18 is still supported, review the declared range. Otherwise, align the pin and matrix with the intended versions. Run `runtimetriage explain CI001` for the evidence and limits.

[30-second demo](docs/DEMO.md) · [Release notes](docs/RELEASE_NOTES.md) · [24 public configuration samples](docs/VALIDATION.md) · [CI findings](docs/CI_AUDIT.md)

## Quick install

**With Go 1.25 or newer**, install the pinned beta. Put `GOBIN` (by default `GOPATH/bin`) on PATH.

```sh
go install github.com/CristianFPS101/RuntimeTriage/cmd/runtimetriage@v0.1.0-beta.2
runtimetriage version
runtimetriage scan --summary
```

**Without Go**, choose the standalone binary for your OS and CPU.

Download the binary and [SHA256SUMS](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/SHA256SUMS). [Verify the checksum and GitHub attestation](docs/RELEASE.md#verify-a-download) before running it. Rename the binary to `runtimetriage` or `runtimetriage.exe`. On Linux and macOS, run `chmod +x runtimetriage`.

From the download directory, run `./runtimetriage scan --path /path/to/project --summary`. In PowerShell, use `.\runtimetriage.exe scan --path . --summary` and change `.` to the project directory.

| Download platform | Native source tests and CLI smoke test | Additional cross-compiled target |
| --- | --- | --- |
| Windows | [AMD64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_windows_amd64.exe) | [ARM64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_windows_arm64.exe) |
| Linux | [AMD64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_linux_amd64) | [ARM64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_linux_arm64) |
| macOS (`darwin`) | [ARM64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_darwin_arm64) | [AMD64](https://github.com/CristianFPS101/RuntimeTriage/releases/download/v0.1.0-beta.2/runtimetriage_0.1.0-beta.2_darwin_amd64) |

The release workflow runs native source checks on Linux AMD64, Windows AMD64 and macOS ARM64. A separate Linux job cross-compiles the six downloadable binaries. See [release verification](docs/RELEASE.md) and the [beta 1 verification report](docs/VERIFICATION.md).

## Build from source

Use Go 1.25 or later. There are no third-party Go modules. The [release build](docs/RELEASE.md) uses Go 1.27.5.

```sh
git clone --branch v0.1.0-beta.2 --depth 1 https://github.com/CristianFPS101/RuntimeTriage.git
cd RuntimeTriage
go build ./cmd/runtimetriage
./runtimetriage version
./runtimetriage scan --path testdata/conflicts --summary --no-color
./runtimetriage explain JS003
```

Use `go install ./cmd/runtimetriage` to install into your Go binary directory. Make sure that directory is on PATH. The [mixed example](examples/mixed) has four compatible CI legs. Its environment check expects a nonempty `DEMO_ENDPOINT`.

## Commands

| Command | Result |
| --- | --- |
| `runtimetriage scan` | Scan the current directory and recognized nested projects |
| `runtimetriage scan --path "path with spaces"` | Start discovery at another directory |
| `runtimetriage scan --json` | Emit deterministic JSON to stdout |
| `runtimetriage scan --markdown` | Emit a Markdown report to stdout |
| `runtimetriage scan --summary` | Show totals and one line per error, warning or unknown |
| `runtimetriage scan --no-color` | Disable terminal colors. A nonempty NO_COLOR works too |
| `runtimetriage rules` | List stable rule IDs |
| `runtimetriage explain PY004` | Read evidence requirements, causes, fixes and limits |
| `runtimetriage version` | Show release, platform and Go version |
| `runtimetriage help scan` | Show scan options |

Choose at most one structured format. Redirect stdout to a file outside the project when saving a report. Review it before sharing. RuntimeTriage does not create report files itself.

**Exit codes** are 0 for no confirmed errors, 1 for one or more ERROR findings and 2 for a usage, scan or output failure. PASS records a successful check. WARNING flags an ambiguity or concern. SKIPPED indicates a check with no applicable input. UNKNOWN identifies insufficient evidence. A zero exit can include UNKNOWN. Automation requiring full verification should also check `findings[].state`.

### Keep the JSON report in a shell job

This POSIX shell example needs `jq` and `mktemp`. Run it from the project root with the binary at `./runtimetriage`. The scan saves stdout and stderr separately outside the project. Capturing the status immediately lets `set -e` stay on while the job counts UNKNOWN findings, even when a confirmed error makes the scan fail.

```sh
set -e
report_dir=$(mktemp -d)
printf 'Scan output in %s\n' "$report_dir"
status=0
./runtimetriage scan --json --path . >"$report_dir/report.json" 2>"$report_dir/scan.err" || status=$?
case $status in
  0|1) jq '[.findings[] | select(.state == "UNKNOWN")] | length' "$report_dir/report.json" ;;
  2)   echo "RuntimeTriage failed to run or write the report" >&2
       cat "$report_dir/scan.err" >&2 ;;
  *)   echo "Unexpected RuntimeTriage status $status" >&2 ;;
esac
exit "$status"
```

To check all three cases, build with `go build ./cmd/runtimetriage` and use two empty temporary directories. Set `PATH` to one **only for the scan command** so the shell still finds `jq`. Scan the other directory (exit 0), then `testdata/conflicts` (exit 1). Replace `--path .` with `--invalid-flag` for exit 2. Only the first two runs should print a count.

## Add a GitHub Actions step

Start with a report on one pull request. Give your GitHub-hosted job `contents: read` and keep any runtime setup steps between checkout and RuntimeTriage. The Action downloads and verifies the CLI automatically.

```yaml
steps:
  - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
    with:
      persist-credentials: false
  - uses: CristianFPS101/RuntimeTriage@0988dae1605e5d1821d486d7d3f6546ebddd9efb
    with:
      path: '.'
      mode: report
```

Open the workflow run’s **Summary** to review findings. In report mode, even a confirmed conflict leaves the job running. Remove `mode: report` to fail on errors by default. `UNKNOWN` means the scanner lacks enough evidence. Download or verification failures stop the step in either mode.

[Copy a complete workflow](docs/ACTION.md#pull-request-report) · [Inputs and outputs](docs/ACTION.md) · [Python, JavaScript and TypeScript examples](examples/action/README.md)

## What it checks

| Rules | Evidence |
| --- | --- |
| SCAN001, CFG001 | Discovery bounds, unreadable files and unsupported configuration |
| SYS001–SYS005 | Duplicate, missing and unsafe PATH entries, broken references and command candidates in search order |
| PY001–PY006 | Interpreter availability, numeric versions, competing candidates, pip binding, virtual environment layout and conflicting declarations |
| JS001–JS006 | Node availability, versions, declaration conflicts, lockfile ownership and npm, pnpm, yarn or bun requirements |
| ENV001 | Explicitly required variables in the process and project .env |
| CI001 | Static setup-node and setup-python versions, including literal matrix axes |

The [discovery guide](docs/DISCOVERY.md) lists markers and limits. Each nested project owns its declarations. Reports use `root`, numbered project scopes and numbered workflows in sorted relative-path order. PATH entries are one-based. Rerun with a narrower `--path` to isolate a project. Private paths and variable names are intentionally omitted.

Python reads `[project].requires-python`, simple `[tool.poetry.dependencies].python`, uv's top-level `requires-python`, Poetry lock metadata, pins and virtual environment metadata. Requirements files indicate Python projects. Package dependencies are never resolved. JavaScript reads `engines`, `packageManager`, numeric pins and lockfile names. A TypeScript config selects the Node checks. See [supported versions](docs/VERSIONS.md).

The [workflow parser](docs/WORKFLOWS.md) compares each matrix leg independently against formal project requirements. A single setup version may fall back to a local pin. A multi-version matrix with only a local default is skipped. Unknown job-to-project mappings, conditional declarations and dynamic expressions stay unresolved. An overlap means that a compatible version exists in the declared range. It does not prove which patch CI installs.

## Environment declarations

List one required name per line in `.env.required`, optionally followed by `=`. Alternatively, annotate an empty assignment in `.env.example` exactly as shown.

```dotenv
SERVICE_ENDPOINT= # required
OPTIONAL_LABEL=
```

Ordinary examples are optional. RuntimeTriage reads `.env` only when explicit requirements exist. It checks required names against the process and the project's `.env` separately. Missing from both is an error. An empty value in either source is a warning. Presence in a file does not imply that the application loads it. RuntimeTriage does not evaluate substitutions, run shell syntax or load environment files into the process. A name that both files require is reported once, at its line in `.env.required`. Reports cite declaration lines instead of exposing names or values.

## Limits and trust

The parser supports a subset of TOML, dotenv, version expressions and GitHub Actions YAML. It does not interpret arbitrary source code, build scripts, general YAML aliases, dynamic version managers, custom shell functions or every Windows launcher. Only recognized external native installations can receive a version probe. Unverified versions remain UNKNOWN. Read the [privacy and execution boundaries](docs/PRIVACY.md) before scanning an untrusted checkout.

## Make a first contribution

Did a finding explain a failure or flag an intentional difference? [Share feedback](https://github.com/CristianFPS101/RuntimeTriage/discussions/categories/showcase-and-feedback) with the rule ID, expected result and a small synthetic example. Omit secrets, private paths and environment values. You can also [ask a question](https://github.com/CristianFPS101/RuntimeTriage/discussions/categories/questions-and-troubleshooting) or [suggest a feature](https://github.com/CristianFPS101/RuntimeTriage/discussions/categories/feature-requests).

Browse [open first issues](https://github.com/CristianFPS101/RuntimeTriage/issues?q=is%3Aissue%20is%3Aopen%20label%3A%22good%20first%20issue%22). You can [document how to keep JSON when a scan fails](https://github.com/CristianFPS101/RuntimeTriage/issues/4) or [test Unicode paths and JSON redaction](https://github.com/CristianFPS101/RuntimeTriage/issues/2). Check the thread before starting. Use synthetic data and follow the [contributing guide](CONTRIBUTING.md).

## Project

- [Beta 2 release notes](docs/BETA2.md) and [review workflow](docs/REVIEW.md) and [welcome thread](https://github.com/CristianFPS101/RuntimeTriage/discussions/7)

- [Technical specification](docs/ARCHITECTURE.md) and [implementation checklist](docs/IMPLEMENTATION.md)
- [Verification report](docs/VERIFICATION.md), [release instructions](docs/RELEASE.md) and [comparison with other tools](docs/RESEARCH.md)
- [Contribution guide](CONTRIBUTING.md), [adding a rule](docs/ADDING_A_RULE.md), [contribution backlog](docs/ISSUES.md) and [roadmap](ROADMAP.md)
- [Security reporting](SECURITY.md), [conduct](CODE_OF_CONDUCT.md), [changelog](CHANGELOG.md) and [MIT license](LICENSE)
