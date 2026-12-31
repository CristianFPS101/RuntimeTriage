# Host and runtime rule audit

Reviewed host discovery, executable lookup, version and launcher evidence, virtual environments, package managers and workflow compatibility. Regression fixtures use synthetic files and do not execute their contents.

| Rule | Findings and disposition |
| --- | --- |
| SYS001 | Duplicate entries use cleaned absolute spellings, with case folding on Windows. Distinct spellings through links can resolve to one directory without a duplicate warning. |
| SYS002 | Existing directories, missing entries, and non-directory entries take separate paths. Inspection errors leave the count incomplete. An empty PATH does not establish how a shell or wrapper resolves commands. |
| SYS003 | Relative entries and Windows UNC or device spellings leave resolution uncertain. Host-mounted and mapped filesystems can still involve filesystem traffic. |
| SYS004 | Broken or non-executable references are limited to recognized tools and extensions. Existing Windows script candidates do not establish that their interpreter is usable. |
| SYS005 | Fixed Windows extension order gave a misleading first candidate. Lookup now uses validated PATHEXT in order, up to 32 extensions. Unsupported launcher extensions that actually match a file are unresolved. Shell aliases, current-directory precedence and command functions remain outside scan scope. |
| PY001 | Discovery reports a candidate at a PATH index. Windows Store aliases and ambiguous earlier entries stay unresolved. The py launcher and nonstandard interpreter names are outside the lookup. |
| PY002 | The interpreter version is compared to each configured constraint. Poetry constraints now use the Poetry parser. Per-user installations, shims, prereleases and other runtime forms can leave versions unresolved. |
| PY003 | Two hard-linked Python paths incorrectly triggered a multiple-installation warning. The rule now compares file identities and keeps the original resolution indexes. Duplicate names and independent virtual environment prefixes can still need user interpretation. |
| PY004 | Direct pip launcher references can establish a path match or discrepancy. A different reference path does not establish a different executable identity across all directories. Dynamic shims remain unresolved. |
| PY005 | A malformed VIRTUAL_ENV configuration with no home setting could report a valid layout. The probe now reads the bounded configuration and checks the home field before checking interpreter layout. VIRTUAL_ENV reports the shell marker. It does not establish which interpreter an arbitrary command uses. |
| PY006 | The same Poetry parser now applies to Python declaration intersections. Separate local pins and formal requirements can disagree even when the documented support range is intentional. |
| JS001 | Explicit Bun projects could report a missing Node.js error without a Node declaration. They now skip the check when no Node requirement is found. Node.js inference from generic JS and TS markers remains a limitation for other runtime ecosystems. |
| JS002 | A supported numeric declaration is compared against the version of a trusted native probe. Missing and unresolved versions do not produce a mismatch error. |
| JS003 | Numeric Node declarations are intersected. Dynamic and unsupported declarations require different evidence. |
| JS004 | Competing lockfiles produce a warning. The original manager-only count missed simultaneous bun.lock and bun.lockb. A regression covers this [Bun migration](https://bun.sh/docs/pm/lockfile) case. Multiple lockfiles can be intentional. This check uses file names only. |
| JS005 | A malformed packageManager declaration could appear to be absent. The availability check now returns UNKNOWN for the unreadable or unsupported package.json. Availability checks establish a candidate and do not run package manager commands. |
| JS006 | An unrelated manifest beside a shim previously supplied a false installed version. Static inspection now requires a package bin entry linked to the located file or a recognized npm.cmd or pnpm.cmd layout. Static version mismatches warn because a wrapper can select different code. Confirmed Bun versions keep the direct version check. |
| CI001 | A local default could cause false failures for deliberate multi-version matrices, and malformed formal input could appear inapplicable. Resolved multi-version matrices now compare against formal project constraints. A malformed relevant manifest produces UNKNOWN. |

References for the Windows lookup and Python environment behavior are available in the Windows command and Python library documentation. [Windows where and PATHEXT](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/where) · [Python venv](https://docs.python.org/3/library/venv.html)

## Execution and privacy review

The scanner uses fixed version arguments, a separate working directory and a restricted environment for selected native executables. PATH launchers and discovered repository scripts are inspected as data. The release platform still needs native verification on Linux and macOS. The trust boundary assumes standard system installation paths are controlled by the host. Concurrent replacement of a trusted executable and remote or redirected filesystem locations remain outside that guarantee. See [privacy and execution boundaries](PRIVACY.md).

## Local evidence

On Windows AMD64 with Go 1.27.5, targeted probe, rule, security and engine tests passed. The same packages passed vet and the race detector. Regression cases cover PATHEXT ordering and malformed values, Python file aliases, malformed virtual environment metadata, Bun projects, unrelated manifests, static manager mismatches, unreadable manager declarations, Poetry constraints and matrix handling.

A native CLI smoke scan of a synthetic package with `engines.node: ">=1"` and `packageManager: "npm@1.0.0"` observed Node 26.15.0 and linked npm metadata 11.21.3. JS002 passed, JS005 found the npm candidate and JS006 warned with linked metadata verification. The scan exited 0. No downloaded project scripts ran.
