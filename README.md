# Script Runner

Minimal web UI to browse directories of shell scripts and run them with optional password protection. Logs for each run are stored under `outputs/`.

![screenshot](doc/screenshot.png)

Quick start:

1. Edit `config.conf` (set `git_root`, `output_dir`).
2. Optionally set a password: `go run ./cmd/scriptrunner -config config.conf -p yourpassword`.
3. Run: `make run` or `go run ./cmd/scriptrunner -config config.conf`.
4. Visit http://localhost:9999
5. Execute a script, then open `/status` and click stdout/stderr.

Build binaries:

- `make build-mac` (darwin amd64/arm64)
- `make build-linux` (linux amd64/arm64)
- `make build-all` (linux/darwin/windows amd64/arm64)

Tests: `make test`

Git updates:

- In the UI, open `/git` to fetch latest changes and fast-forward to the tracked upstream. This runs `git fetch --all --tags --prune` and a fast-forward merge if possible. If a password is configured, the action requires it.

Docker builds:

- Build Linux images: `make docker-build-all` (produces `scriptrunner:latest-amd64` and `scriptrunner:latest-arm64`).
- Override tags: `make docker-build-linux-amd64 VERSION=v0.1.0 IMAGE=your/repo`.
- Run container: `docker run --rm -p 9999:9999 -v "$(pwd)/config.conf:/data/config.conf:ro" -v "$(pwd)/scripts:/scripts:ro" -v "$(pwd)/outputs:/outputs" scriptrunner:latest-amd64` (adjust volumes and image tag as needed).
