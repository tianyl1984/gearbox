# Repository Guidelines

## User Confirmation for New CLI Commands

When adding a CLI command or subcommand, first describe its proposed usage and behavior to the user. Wait for explicit user confirmation before writing or modifying any code for the command, including tests.

## Project Structure

Gearbox is a Go CLI. `main.go` dispatches commands and writes JSON. Keep Driller argument parsing, API calls, and rule and group operations in `internal/driller/`. Shared errors live in `internal/cli/`, configuration loading in `internal/config/`, and CLI and Skill updates in `internal/update/`.

The release workflow packages `skill/` with its reference docs and installation scripts. Preserve the `__VERSION__` placeholder in `skill/SKILL.md`. The workflow replaces it during packaging.

## Build and Development

Run these commands from the repository root with Go 1.22 or later.

- `go run . driller rule --help` shows rule usage without contacting Driller.
- `go build -o gearbox .` builds the local CLI.
- `go test ./...` runs all package tests.
- `go vet ./...` checks for common Go mistakes.
- `go test -race ./...` runs the suite with the race detector, as the release workflow does.

## Coding Style and CLI Behavior

Format changed Go files with `gofmt`. Use tabs for indentation, mixedCase for unexported names, and PascalCase for exported names. Follow existing conventions for Chinese help and error messages and snake_case JSON fields.

On success, write one JSON value to stdout and exit 0. For command errors, use `cli.Errorf` with a stable code such as `invalid_argument`. The CLI writes `code` and `error` to stderr as JSON and exits 1.

## Testing Guidelines

Use Go’s `testing` package and name tests `TestXxx` in `*_test.go` files. Put CLI tests in the root and updater tests in `internal/update/`. Run a focused test with `go test -run '^TestRuleWrites$' .`.

Reuse `invoke` to check exit codes and output streams. Use `expectRequests` for temporary configuration and a local HTTP server. Verify that previews and unchanged requests skip writes and that successful writes trigger a read to confirm the result. No coverage percentage is enforced.

## Commits and Pull Requests

Follow the short, lowercase subjects in Git history, such as `add group` and `fix update`. In pull requests, describe the behavior change, link relevant issues, and list checks run. For CLI changes, include sample JSON with secrets removed and update `README.md` and `skill/references/driller.md` where applicable.
