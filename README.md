# dlsh

A lightweight SSH connection manager with a terminal UI, encrypted storage, and SSH config sync. Built in pure Go — single binary, no dependencies.

![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Linux%20|%20macOS-lightgrey)
![Arch](https://img.shields.io/badge/Arch-amd64%20|%20arm64-blue)
![License](https://img.shields.io/badge/License-MIT-green)

## Features

- **TUI interface** — navigate, filter, and connect to hosts from a terminal UI
- **Encrypted storage** — all host data stored in AES-256-GCM encrypted SQLite, unlocked with a master password
- **Short names** — auto-generated 2-4 character aliases for quick access (e.g. `dlsh c pwp`)
- **Tag filtering** — organize hosts with tags, filter with AND logic (`prod+api`)
- **SSH config sync** — automatically syncs hosts to `~/.ssh/config` so they work with plain `ssh` too
- **Port forwarding** — a Forwards tab for tunnels across all hosts that keep running after you quit and reconnect automatically
- **SCP transfers** — built-in file transfer dialog
- **Single binary** — pure Go, no CGo, cross-compiles to ARM64

## Install

**Requirements:** Go 1.22+

### Build from source

```bash
git clone https://github.com/dlgauss/dlsh.git
cd dlsh
make build
sudo cp dlsh /usr/local/bin/
```

### Cross-compile for ARM64 (e.g. NanoPi, Raspberry Pi)

```bash
make build-arm64
scp dlsh-arm64 user@host:/usr/local/bin/dlsh
```

## Quick Start

```bash
# First run — sets up master password and encrypted database
dlsh

# Add a host
dlsh a

# List hosts (shows short names, tags, etc.)
dlsh l

# Connect by name or short name
dlsh c web-prod
dlsh c pwp
```

## Usage

### TUI Mode

Run `dlsh` with no arguments to launch the terminal UI.

```
dlsh ────────────────────────────────────────────────────────────
 ID    NAME                      HOST                  PORT USER     TAGS
 pdb   db-backup             10.0.1.20          22 admin    personal
 pwp   web-prod          10.0.1.10           22 dev      personal

 2 hosts

 j/k nav  / filter  t tag  enter connect  add  edit  del  ? help
```

#### Keybindings

| Key | Action |
|-----|--------|
| `j` / `k` / `Up` / `Down` | Navigate hosts |
| `Enter` | SSH connect to selected host |
| `/` | Filter hosts (fuzzy search on name, hostname, tags) |
| `t` | Cycle tag filter |
| `a` | Add new host |
| `e` | Edit selected host |
| `d` | Delete selected host (with confirmation) |
| `Tab` | Switch between the Hosts and Forwards tabs |
| `p` | Open the Forwards tab for selected host |
| `s` | SCP file transfer dialog |
| `c` | Copy SSH command to clipboard |
| `?` | Show help |
| `q` / `Ctrl+C` | Quit |

### CLI Commands

| Command | Alias | Description |
|---------|-------|-------------|
| `dlsh` | | Launch TUI |
| `dlsh add` | `dlsh a` | Add a host interactively |
| `dlsh edit <name>` | `dlsh e <name>` | Edit a host interactively |
| `dlsh list` | `dlsh l` | List all hosts |
| `dlsh list --tag=prod` | | Filter by tag |
| `dlsh connect <name>` | `dlsh c <name>` | SSH to a host |
| `dlsh scp <host> <src> <dst>` | | SCP file transfer |
| `dlsh forward <host> <label>` | | Start a saved port forward |
| `dlsh sync` | | Force sync to `~/.ssh/config` |
| `dlsh export` | | Export hosts as JSON to stdout |
| `dlsh import <file>` | | Import hosts from JSON (`-` for stdin) |
| `dlsh passwd` | | Change master password |
| `dlsh version` | | Print version info |

You can use the full host name or the short name anywhere:

```bash
dlsh c web-prod   # full name
dlsh c pwp                # short name
dlsh e pwp                # edit by short name
```

### Short Names

Every host gets an auto-generated short name based on its tags and name. The algorithm takes the first letter of each tag plus the first letter of each word in the host name (words separated by `-`).

| Tags | Host Name | Short Name |
|------|-----------|------------|
| `personal` | `web-prod` | `pwp` |
| `personal` | `db-backup` | `pdb` |
| `prod,api` | `web-backend` | `pawb` |
| | `my-server` | `ms` |

If a collision occurs, a number is appended (`pwp`, `pwp2`, `pwp3`...).

Short names are regenerated when you edit a host's name or tags.

### Tags

Hosts can have multiple comma-separated tags:

```bash
# When adding a host, enter tags like:
Tags: prod,api,canada
```

Filter by tag in the TUI with `t`, or on the CLI:

```bash
dlsh l --tag=prod          # all hosts tagged "prod"
dlsh l --tag=prod+api      # AND logic: both "prod" and "api"
```

### SCP

Prefix the remote path with `:` to indicate which side is remote:

```bash
# Download
dlsh scp myhost :/var/log/app.log ./app.log

# Upload
dlsh scp myhost ./config.yaml :/etc/app/config.yaml
```

### Port Forwarding

Press `Tab` to open the Forwards tab, then `a`, choose a host, type the forward, and press `enter`. It is saved and started right away.

The forward uses `ssh -L` syntax, and you can also paste a whole `ssh -L ...` command:

| You type | Listens on | Forwards to |
|----------|------------|-------------|
| `7432` | `127.0.0.1:7432` | `127.0.0.1:7432` |
| `0.0.0.0:7432` | `0.0.0.0:7432` | `127.0.0.1:7432` |
| `8080:80` | `127.0.0.1:8080` | `127.0.0.1:80` |
| `8080:db.internal:5432` | `127.0.0.1:8080` | `db.internal:5432` |
| `0.0.0.0:7432:127.0.0.1:7432` | `0.0.0.0:7432` | `127.0.0.1:7432` |

Tunnels started from the Forwards tab:

- keep running after you quit dlsh, until you stop them with `enter`
- detect a dead connection within 45 seconds and reconnect automatically
- need a key that works without a prompt (no passphrase, or loaded in `ssh-agent`), because they reconnect unattended
- stop retrying after an authentication or host key error, and show the error in the tab
- do not restart after a reboot

Listening on `0.0.0.0` exposes the port on every network interface, so check your firewall.

To run a saved forward in the foreground instead:

```bash
dlsh forward myhost postgres
# Forwarding 127.0.0.1:5432 -> 127.0.0.1:5432 (Ctrl+C to stop)
```

### Export / Import

```bash
# Backup all hosts to JSON
dlsh export > hosts.json

# Restore on another machine
dlsh import hosts.json

# Pipe directly between machines
dlsh export | ssh other-machine dlsh import -
```

### SSH Config Sync

dlsh automatically syncs your hosts into `~/.ssh/config` inside a managed block:

```ssh-config
# --- BEGIN dlsh managed block (do not edit) ---
Host web-prod
    HostName 10.0.1.10
    User dev
    IdentityFile ~/.ssh/id_ed25519

Host db-backup
    HostName 10.0.1.20
    User admin
# --- END dlsh managed block ---
```

- Content outside the block is never touched
- A backup is created at `~/.ssh/config.dlsh-backup` before the first write
- Sync runs automatically on add, edit, and delete

This means your dlsh hosts also work with plain `ssh`:

```bash
ssh web-prod  # works without dlsh
```

## Security

- Database encrypted at rest with **AES-256-GCM**
- Key derived from master password using **Argon2id** (time=3, memory=64MB, threads=2)
- Decrypted database exists only in a temporary file while dlsh is running
- Salt stored in `~/.dlsh/salt` (not secret, but unique per install)
- All files created with `0o600`/`0o700` permissions

```
~/.dlsh/
  dlsh.db    # AES-256-GCM encrypted SQLite
  salt       # 16-byte Argon2id salt
```

## Architecture

```
cmd/              CLI entry points (cobra)
internal/
  crypto/         AES-256-GCM encryption + Argon2id key derivation
  db/             Encrypted SQLite store (decrypt-on-open, encrypt-on-close)
  executor/       SSH/SCP/forward command builders
  sshconfig/      ~/.ssh/config managed block sync
  tui/            Bubbletea terminal UI (state machine + views)
```

Key design decisions:
- **Pure Go, no CGo** — enables easy cross-compilation to ARM64
- **modernc.org/sqlite** — pure Go SQLite driver, no C compiler needed
- **Temp file approach** — decrypted DB lives in a temp file during runtime, re-encrypted on exit
- **tea.Exec for SSH** — TUI suspends during SSH sessions and resumes on disconnect

## Building

```bash
make build        # build for current platform
make build-arm64  # cross-compile for Linux ARM64
make test         # run tests (35 tests across 4 packages)
make clean        # remove binaries
make update       # build ARM64 and deploy to server
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

[MIT](LICENSE)
