# Coding Standards (Review Reference)

Mechanical checks (`gofmt`, `go vet`, unit tests, cross-compilation, and workflow linting) are enforced by `./scripts/verify.sh` and `actionlint` in CI. This file lists judgement-call rules for code review.

## Dependencies & Binary Footprint
- Keep `go.mod` at **zero external dependencies** (Go standard library + Win32 DLL syscalls only) to preserve the ~2.3 MB single-binary footprint and zero-CGO cross-compilation.

## Win32 Platform Safety (`internal/platform`)
- Bind any Win32 window-creation and `GetMessageW` loop to a single OS thread via `runtime.LockOSThread()`.
- Guard every `syscall.NewCallback` (`appWndProc`, `dlgWndProc`, or future callbacks) with `defer recover()` so Go panics never unwind across Win32 C stack frames.
- Acquire the single-instance mutex before opening shared user-level resources (`app.log`, registry mutations) so a second instance never collides with the running instance on Windows.
- Guard modal menus and dialogs against re-entrancy using `defer` to clear state flags.

## Logging (`internal/logging`)
- Keep logger operations nil-safe, concurrency-safe, and bounded on disk via rotation.
- Treat writes after `Close()` as strict no-ops (check `l.file == nil` before attempting rotation).
- Handle Windows file-sharing lock errors during rotation gracefully instead of leaving the logger permanently closed.

## CI/CD & Releases (`.github/workflows`)
- Treat published GitHub Releases as **immutable**: fail on duplicate tag/release rather than overwriting assets with `--clobber`.
- Separate read-only build/verify jobs (`contents: read`, `persist-credentials: false`) from write-scoped publish jobs (`contents: write`, explicit `GH_REPO`).
- Pin every third-party GitHub Action to a full 40-character commit SHA with a version comment.
- Add new cross-platform packages to `scripts/verify.sh` so pre-commit, CI, and Release stay aligned.
