# Agent Environment Notes

- **SHA-256 Git repo**: This repository uses `extensions.objectformat=sha256`. Keep `actions/checkout` at `v7+` (SHA-pinned); importing history from SHA-1 repos requires `git fast-export | git fast-import`.
- **Verification**: Run `./scripts/verify.sh` as the single source of truth for `gofmt`, `go vet`, unit tests, and Windows `amd64`/`arm64` builds. Enable local hooks once per clone via `git config core.hooksPath .githooks`.
- **Windows GUI affinity**: `internal/platform` uses native Win32 APIs (`//go:build windows`). Keep `runtime.LockOSThread()` on the message-loop goroutine and `recover()` inside every `syscall.NewCallback` (`WndProc`).
- **Code review**: When reviewing a diff or PR, read [CODING_STANDARDS.md](CODING_STANDARDS.md) for repo-specific judgement rules.

## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues (`huiyeo/standup-reminder-win`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default canonical triage labels (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/` at repo root). See `docs/agents/domain.md`.
