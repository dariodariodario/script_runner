# Repository Guidelines

## Project Structure & Module Organization
- `cmd/scriptrunner/`: CLI entrypoint (`main.go`).
- `internal/config/`: Config loading, saving, and password hashing.
- `internal/server/`: HTTP handlers, template rendering, and script runner.
- `internal/server/templates/`: Minimal HTML templates (no Node tooling).
- `scripts/`: Example script directories containing `.sh` files and optional `README.md`.
- `outputs/`: Generated logs for each run (`*-stdout.log`, `*-stderr.log`).
- `Makefile`, `config.conf`, `README.md`.

## Build, Test, and Development Commands
- Run locally: `go run ./cmd/scriptrunner -config config.conf`
- Set password: `go run ./cmd/scriptrunner -config config.conf -p yourpassword`
- Build (current platform): `make build`
- Cross-build (Darwin/Linux x64/arm64): `make build-mac`, `make build-linux`
- Tests: `make test` (runs `go test ./...`)

## Coding Style & Naming Conventions
- Language: Go 1.22+. Use standard library first; avoid unnecessary deps.
- Formatting: `go fmt ./...` (enforced by CI if added). Prefer `go vet` before PRs.
- Structure: Keep packages small and focused; avoid cyclic deps. Public types/functions only when needed.
- Naming: Follows Go conventions (exported identifiers are CamelCase; tests `TestXxx`).

## Testing Guidelines
- Framework: `testing` from stdlib.
- File names: `*_test.go`; test functions `TestXxx(t *testing.T)`.
- Scope: Unit tests for config hashing/verification and server helpers (e.g., script discovery). Avoid running external scripts in tests.
- Run: `go test ./...` with fast, deterministic tests. Add table tests where helpful.

## Commit & Pull Request Guidelines
- Commits: Small, focused, imperative subject line (e.g., "add server status page"). Reference issues with `#id` when applicable.
- PRs: Include description, rationale, how to test, and screenshots of UI when relevant. Link related issues. Keep diffs minimal; update `README.md` and `config.conf` examples when behavior changes.

## Security & Configuration Tips
- Never commit real passwords; use `-p` to write a salted hash into `config.conf`.
- Treat `outputs/` as sensitive (stdout/stderr may contain secrets). Consider adding it to `.gitignore` if committing logs is not desired.
- Prefer running behind a reverse proxy with TLS. The app blocks path traversal under `git_root`, but script content remains your responsibility.

  - I want this to usually listen on port 9999, but it should be configuratble from the config file. 
  - there should be an init option in the tool so that it generates the config file with comments for instructions. 
  - 
