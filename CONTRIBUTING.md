# Contributing to dlsh

Thanks for your interest in contributing to dlsh!

## Development Setup

```bash
git clone https://github.com/dlgauss/dlsh.git
cd dlsh
make build
make test
```

**Requirements:** Go 1.22+

## Project Structure

```
cmd/              CLI commands (cobra)
internal/
  crypto/         AES-256-GCM encryption + Argon2id key derivation
  db/             SQLite store with encrypted-at-rest lifecycle
  executor/       SSH/SCP/forward command builders
  sshconfig/      ~/.ssh/config managed block sync
  tui/            Bubbletea TUI views and state machine
```

## Guidelines

- **Pure Go only** — no CGo. This is critical for ARM64 cross-compilation.
- Run `go test ./...` and `go vet ./...` before submitting.
- Keep the single-binary philosophy — avoid adding external runtime dependencies.
- Follow existing patterns in the codebase.

## Submitting Changes

1. Fork the repository
2. Create a branch (`git checkout -b my-feature`)
3. Make your changes
4. Run tests (`make test`)
5. Commit and push
6. Open a pull request

## Reporting Issues

Open an issue with:
- What you expected to happen
- What actually happened
- Steps to reproduce
- Your OS and architecture (`dlsh version`)
