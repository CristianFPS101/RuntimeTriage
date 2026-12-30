# Project discovery

RuntimeTriage starts at the requested directory and treats each nested directory with recognized markers as an independent project. The root has the relative name `.`. Python markers include `pyproject.toml`, `requirements.txt`, `.python-version`, `uv.lock`, `poetry.lock` and `pyvenv.cfg`. JavaScript markers include `package.json`, supported lockfiles including `npm-shrinkwrap.json`, `.nvmrc` and `.node-version`. A `tsconfig.json` also triggers Node diagnostics. A project can have markers for both ecosystems.

`.env.example` or `.env.required` can mark an environment-only project. A lone `.env` does not mark a project. The detector includes `.venv/pyvenv.cfg` and `venv/pyvenv.cfg` when present. It does not inspect the rest of those environments.

The scan skips symbolic links, hidden directories, and common output and dependency directory names such as `dist`, `build`, `node_modules` and `vendor`. The root's `.github/workflows` directory is inspected separately for direct `.yml` and `.yaml` files. Repository-local ignore rules do not govern discovery.

The scan visits up to 512 project directories, 12 levels below the root, and returns up to 128 projects and 64 workflows. Directory listings are limited to 2,048 entries each and 20,000 entries total. It skips an oversized directory listing in full so results do not depend on enumeration order. A traversal limit or read error marks discovery incomplete. `SCAN001` then names each limit it reached, such as `depth limit 12 (3)` for three directories whose subdirectories were left out. It counts unreadable directories and files without naming them. An excluded directory can still be scanned explicitly with `--path`.
