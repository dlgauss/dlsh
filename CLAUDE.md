# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

dlsh is an SSH connection manager TUI built in Go using bubbletea. It targets Linux ARM64 (NanoPi R2S) and also builds for Linux/macOS amd64. The full design spec is in `docs/dlsh.md`.

**Critical constraint:** Pure Go only — no CGo. This is required for ARM64 cross-compilation.

## Build Commands

```bash
make build                                    # build for current platform
make build-arm64                              # cross-compile for ARM64
make test                                     # run all tests
go test ./internal/crypto/ -run TestEncrypt   # single test example
go vet ./...                                  # lint
```

## Architecture

- **`cmd/`** — Cobra CLI commands (root, add, list, connect, scp, forward, sync, export, import, passwd, version). Shared `openStore()` in `root.go` handles password prompt + DB unlock for all subcommands.
- **`internal/crypto/`** — AES-256-GCM encryption (`encrypt.go`) + Argon2id key derivation (`kdf.go`). The SQLite DB is stored encrypted on disk (`~/.dlsh/dlsh.db`) and decrypted into a temp file at runtime.
- **`internal/db/`** — SQLite via `modernc.org/sqlite` (pure Go, no CGo). `Store` manages decrypt-on-open/encrypt-on-close lifecycle. Schema: `hosts` and `port_forwards` tables.
- **`internal/tui/`** — Bubbletea app state machine (`app.go`) delegates to views: password prompt, host list with fuzzy/tag filtering, add/edit form, Forwards tab (`forwards.go`), SCP dialog, help overlay. Styles in `styles.go`. SSH config sync helper in `sshsync.go`.
- **`internal/sshconfig/`** — Syncs hosts to a managed block in `~/.ssh/config` (between BEGIN/END markers, never touches content outside). Atomic writes via temp file + rename.
- **`internal/tunnel/`** — Keeps forwards alive. `Manager` starts a detached supervisor (hidden `dlsh tunnel-supervise` command) per forward. It restarts `ssh` with backoff and publishes state in `~/.dlsh/fwd/` (`<id>.lock` flock held while running, `<id>.json` status).
- **`internal/executor/`** — Builds `ssh`/`scp` commands. `ConnectCmd` returns `*exec.Cmd` for TUI use with `tea.Exec`. `ExecSSH` uses `syscall.Exec` for CLI mode.

### Key design decisions

- Encrypted DB: temp file approach — decrypt to `os.CreateTemp`, open SQLite from temp, checkpoint WAL + encrypt + atomic write on Save/Close.
- TUI SSH uses `tea.ExecProcess` to suspend TUI, run SSH, resume on disconnect. CLI `connect` uses `syscall.Exec` (replaces process).
- Tag filtering supports AND logic (`prod+api` = both tags).
- Adaptive table layout: hides columns on narrow terminals (<60 hides TAGS, <40 hides PORT). Shows "terminal too narrow" at <30 cols.
- SSH config sync runs automatically on host create/update/delete.
- Tunnels use `BatchMode=yes` because they reconnect unattended, so they never prompt. Authentication and host key errors end the supervisor rather than retrying, to avoid server lockouts like fail2ban.

## Dependencies

- `bubbletea` / `lipgloss` / `bubbles` — TUI framework and components
- `cobra` — CLI framework
- `modernc.org/sqlite` — pure Go SQLite driver
- `golang.org/x/crypto` — Argon2id key derivation
- `golang.org/x/term` — terminal password input for CLI subcommands
