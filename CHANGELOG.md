# Changelog

## Unreleased

- On Windows, JS006 can read the pnpm version from a matching package behind a [static npm launcher](docs/PRIVACY.md#what-may-run). A version mismatch produces a warning.

## 0.1.0-beta.2 — GitHub Action beta

- Added a composite GitHub Action with a signed beta 2 CLI pin, optional beta 1 compatibility, architecture selection, per-state counts, policy thresholds and opt-in report uploads.
- Added a native CI exercise for report artifacts and a deliberate diagnostic failure. Added regression coverage for directory changes during verification.
- Documented contributor review, troubleshooting channels and the [beta 2 release notes](docs/BETA2.md).
- Added three standalone integration fixtures, a terminal recording and contributor links. Verified both control characters and links are rejected in Action paths.

## 0.1.0-beta.1 — first beta

- Adopted RuntimeTriage as the project name and `runtimetriage` as the executable.
- Added CI001 reasons for unsupported workflows, scoped literal environment references and safe root version file comparisons.
- Gated the manual artifact workflow on native Windows, Linux and macOS tests.

- Added read-only scans for nested Python, JavaScript, TypeScript and mixed projects.
- Added 21 stable diagnostics for discovery, configuration, PATH, runtimes, package managers, required variables and GitHub Actions.
- Added text, JSON and Markdown output, offline rule explanations, status codes and color controls.
- Added constrained native version probes, bounded configuration reads and redacted evidence.
- Added regression fixtures, cross-platform CI and a six-target release builder with SHA-256 verification.
- Audited all 21 rules and added scope labels, compact reports and linked package-manager evidence.
- Corrected version grammars, Windows lookup order, interpreter aliases, virtual environment checks and intentional CI matrix handling.
- Added configuration-only replay for 24 pinned public repositories, unsigned local provenance and optional hosted attestations.

No public distribution has been made. See the [name review](docs/NAMING.md), [release notes](docs/RELEASE_NOTES.md) and [verification report](docs/VERIFICATION.md).
