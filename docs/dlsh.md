# dlsh — Design Document

## Overview

`dlsh` is a lightweight, personal SSH connection manager built as a terminal TUI in Go using bubbletea. It provides fast, encrypted access to all configured hosts with tagging, filtering, short names, and quick actions (SSH, SCP, port forwarding). It also syncs entries to `~/.ssh/config` for fallback usage.

**Target platform:** Linux ARM64 (NanoPi, Raspberry Pi), also builds for Linux/macOS amd64
**Language:** Go 1.22+ (pure Go, no CGo)
**TUI framework:** bubbletea + lipgloss + bubbles
**Storage:** SQLite (via `modernc.org/sqlite`, pure Go) with AES-256-GCM encryption at rest

---

## Architecture

```
┌─────────────────────────────────────────────┐
│  dlsh binary                                │
│                                             │
│  ┌──────────┐  ┌──────────┐  ┌───────────┐ │
│  │ CLI      │  │ TUI      │  │ SSH       │ │
│  │ (cobra)  │→ │(bubbletea│→ │ executor  │ │
│  │          │  │ lipgloss)│  │ (os/exec) │ │
│  └──────────┘  └──────────┘  └───────────┘ │
│       ↕              ↕                      │
│  ┌─────────────────────────────────────┐    │
│  │  Storage layer                      │    │
│  │  SQLite (modernc.org/sqlite)        │    │
│  │  + AES-256-GCM encryption at rest   │    │
│  └─────────────────────────────────────┘    │
│       ↕                                     │
│  ┌─────────────────────────────────────┐    │
│  │  SSH Config Sync                    │    │
│  │  ~/.ssh/config (managed block)      │    │
│  └─────────────────────────────────────┘    │
└─────────────────────────────────────────────┘
```

---

## Encryption Design

### Approach: Encrypted SQLite at rest (no CGo)

The SQLite database file (`~/.dlsh/dlsh.db`) is stored encrypted on disk using AES-256-GCM. On launch, dlsh prompts for a password, derives a key, decrypts the DB into a temporary file, operates on it, and re-encrypts on exit.

### Flow

1. **First run:** user sets a master password → derive key via Argon2id (salt stored in `~/.dlsh/salt`) → create SQLite DB → encrypt and write to `~/.dlsh/dlsh.db`
2. **Subsequent runs:** prompt for password → read salt → derive key → decrypt `dlsh.db` into temp file → open with SQLite driver → on exit, re-encrypt and persist
3. **Key derivation:** `argon2id` with params: time=3, memory=64MB, threads=2, keyLen=32
4. **Encryption:** AES-256-GCM, nonce prepended to ciphertext, stored as single binary blob

### File Layout

```
~/.dlsh/
├── dlsh.db        # AES-256-GCM encrypted SQLite blob
├── salt           # 16-byte random salt for Argon2id (not secret)
└── backups/       # optional timestamped backups before writes
```

---

## Database Schema

```sql
CREATE TABLE hosts (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT NOT NULL UNIQUE,
    short_name    TEXT DEFAULT '',
    hostname      TEXT NOT NULL,
    port          INTEGER DEFAULT 22,
    username      TEXT NOT NULL,
    identity_key  TEXT DEFAULT '',
    proxy_jump    TEXT DEFAULT '',
    tags          TEXT DEFAULT '',
    notes         TEXT DEFAULT '',
    last_connected DATETIME,
    created_at    DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE port_forwards (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    host_id    INTEGER NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    label      TEXT NOT NULL,
    bind_address TEXT DEFAULT '127.0.0.1',
    local_port INTEGER NOT NULL,
    remote_host TEXT DEFAULT '127.0.0.1',
    remote_port INTEGER NOT NULL
);

CREATE INDEX idx_hosts_tags ON hosts(tags);
CREATE INDEX idx_hosts_name ON hosts(name);
CREATE INDEX idx_hosts_short_name ON hosts(short_name);
```

---

## Short Names

Every host gets an auto-generated short name for quick access. The algorithm takes:
- First letter of each tag (comma-separated)
- First letter of each word in the host name (hyphen-separated)

Examples:
- tags=`work`, name=`web-prod` → `wwp`
- tags=`prod,api`, name=`backend-main` → `pabm`
- no tags, name=`my-server` → `ms`

Collisions are resolved by appending a number (`wwp`, `wwp2`, `wwp3`...).

Short names are regenerated on host create and edit.

---

## CLI Interface (cobra)

```
dlsh                          # launch TUI (default)
dlsh add (a)                  # interactive add host
dlsh edit (e) <name>          # interactive edit host
dlsh list (l)                 # list all hosts (table)
dlsh list --tag=prod          # filter by tag
dlsh connect (c) <name>      # direct SSH (by name or short name)
dlsh scp <name> <src> <dst>   # SCP (prefix remote path with :)
dlsh forward <name> <label>   # start a saved port forward
dlsh sync                     # force sync to ~/.ssh/config
dlsh export                   # export hosts as JSON (to stdout)
dlsh import <file>            # import hosts from JSON (- for stdin)
dlsh passwd                   # change master password
dlsh version
```

---

## TUI Design

### Views

#### 1. Password Prompt (on launch)

```
dlsh — first run setup / enter password to unlock

  Password: ********

  enter confirm  esc quit
```

First run: prompts twice for confirmation. Subsequent runs: single password entry with wrong-password retry.

#### 2. Host List (main view)

```
dlsh                                                personal
 ID    NAME                      HOST                  PORT USER     TAGS
 pdb   db-backup                 10.0.1.20               22 admin    personal
 pwp   web-prod                  10.0.1.10               22 dev      personal

 2 hosts

 j/k nav  / filter  t tag  enter connect  add  edit  del  ? help
```

**Interactions:**
- `j`/`k` or `↑`/`↓` — navigate
- `/` — focus search/filter input (matches name, hostname, username, tags)
- `t` — cycle tag filter (AND logic for multiple tags)
- `Enter` — SSH connect (suspends TUI, resumes on disconnect)
- `a` — add new host (opens form)
- `e` — edit selected host
- `d` — delete selected (with y/n confirmation)
- `Tab` — switch between the Hosts and Forwards tabs
- `p` — Forwards tab filtered to selected host
- `s` — SCP dialog
- `c` — copy SSH command to clipboard
- `?` — help overlay
- `q` / `Ctrl+C` — quit (re-encrypts DB and exits)

**Adaptive layout:** Hides TAGS column below 70 cols, hides PORT below 40 cols. Shows "terminal too narrow" below 30 cols.

#### 3. Add/Edit Host Form

```
Add Host

  Name:          [web-prod____________]
  Hostname:      [10.0.1.10___________]
  Port:          [22__________________]
  Username:      [admin_______________]
  Identity Key:  [~/.ssh/id_ed25519___]
  Proxy Jump:    [____________________]
  Tags:          [prod,api____________]
  Notes:         [____________________]

  tab next  shift+tab prev  enter/ctrl+s save  esc cancel
```

Validation: Name required (no spaces), Hostname required, Port 1-65535, Username required. Defaults: Port=22, Username=current OS user.

#### 4. Port Forward Manager

```
dlsh   Hosts   Forwards

  STATUS      LABEL        LISTEN                TARGET                VIA
  ● up        postgres     0.0.0.0:7432          127.0.0.1:7432        web-prod
  ○ stopped   redis        127.0.0.1:6379        127.0.0.1:6379        web-prod

  enter start/stop  add  edit  del  tab hosts  quit
```

Each running tunnel has a detached supervisor (`internal/tunnel`) that restarts `ssh` with backoff, outlives dlsh, and stops retrying after authentication or host key errors.

#### 5. SCP Dialog

```
SCP — web-prod

  Direction:   [Download]
  Remote path: [/var/log/app.log]
  Local path:  [./app.log]

  tab switch  enter start/toggle  esc back
```

---

## SSH Config Sync

### Managed Block

dlsh writes a clearly delimited block in `~/.ssh/config`:

```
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

### Sync Rules

- Only content between `BEGIN` and `END` markers is touched
- Existing content outside the block is never modified
- Sync runs automatically on: add, edit, delete, and on `dlsh sync`
- If no block exists, append it to the end of the file
- Back up `~/.ssh/config` to `~/.ssh/config.dlsh-backup` before first write
- Port 22 is omitted (SSH default)
- Empty IdentityFile is omitted
- Atomic write via temp file + rename

---

## SSH/SCP/Forward Execution

### TUI Mode

SSH connections use `tea.Exec` which suspends the TUI, runs the SSH session, and resumes the TUI on disconnect. This means users return to the host list after disconnecting.

```go
// TUI: suspends and resumes
tea.ExecProcess(executor.ConnectCmd(host), callback)
```

### CLI Mode

The `dlsh connect` command uses `syscall.Exec` to replace the process entirely (no TUI to return to).

```go
// CLI: replaces process
syscall.Exec(sshPath, args, os.Environ())
```

### SCP and Port Forwards

SCP and port forwards use standard `os/exec`:

```go
// SCP
cmd := exec.Command("scp", "-P", port, "-i", key, src, dst)

// Port forward (runs in background)
cmd := exec.Command("ssh", "-N", "-L", localPort+":"+remoteHost+":"+remotePort, ...)
```

---

## Project Structure

```
dlsh/
├── main.go
├── go.mod
├── go.sum
├── Makefile
├── LICENSE
├── README.md
├── CONTRIBUTING.md
├── CLAUDE.md
├── .gitignore
├── docs/
│   └── dlsh.md              # this design document
├── cmd/
│   ├── root.go              # cobra root, password prompt, TUI launch
│   ├── add.go               # dlsh add
│   ├── edit.go              # dlsh edit
│   ├── list.go              # dlsh list
│   ├── connect.go           # dlsh connect
│   ├── scp.go               # dlsh scp
│   ├── forward.go           # dlsh forward
│   ├── sync.go              # dlsh sync
│   ├── export.go            # dlsh export
│   ├── importcmd.go         # dlsh import
│   ├── passwd.go            # dlsh passwd
│   └── version.go
├── internal/
│   ├── crypto/
│   │   ├── encrypt.go       # AES-256-GCM encrypt/decrypt
│   │   ├── encrypt_test.go
│   │   ├── kdf.go           # Argon2id key derivation
│   │   └── kdf_test.go
│   ├── db/
│   │   ├── db.go            # open/close, migrations, encrypt lifecycle
│   │   ├── db_test.go
│   │   ├── hosts.go         # CRUD for hosts + short name generation
│   │   ├── hosts_test.go
│   │   ├── forwards.go      # CRUD for port_forwards
│   │   └── forwards_test.go
│   ├── tui/
│   │   ├── app.go           # top-level bubbletea state machine
│   │   ├── hostlist.go      # host list view + filtering
│   │   ├── form.go          # add/edit form
│   │   ├── password.go      # password prompt view
│   │   ├── forwarddialog.go # port forward manager
│   │   ├── scpdialog.go     # SCP dialog
│   │   ├── ssh.go           # SSH command builder + clipboard
│   │   ├── sshsync.go       # helper to trigger config sync
│   │   └── styles.go        # lipgloss styles/theme
│   ├── sshconfig/
│   │   ├── sync.go          # read/write managed block in ~/.ssh/config
│   │   └── sync_test.go
│   └── executor/
│       ├── ssh.go           # ConnectCmd + ExecSSH
│       ├── ssh_test.go
│       ├── scp.go           # SCPCmd + RunSCP
│       ├── scp_test.go
│       ├── forward.go       # ForwardCmd
│       └── forward_test.go
```

---

## Build & Cross-Compile

```makefile
VERSION := 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
    go build -ldflags "$(LDFLAGS)" -o dlsh .

build-arm64:
    GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dlsh-arm64 .

test:
    go test ./...

deploy: build-arm64
    scp dlsh-arm64 $(DEPLOY_HOST):$(DEPLOY_PATH)/dlsh
```

---

## Go Dependencies

```
github.com/charmbracelet/bubbletea    # TUI framework
github.com/charmbracelet/lipgloss     # styling
github.com/charmbracelet/bubbles      # text input, table, list components
github.com/spf13/cobra                # CLI framework
modernc.org/sqlite                    # pure Go SQLite (no CGo)
golang.org/x/crypto                   # argon2id
golang.org/x/term                     # terminal password input
```

---

## Security Considerations

- Pure Go only — no CGo, critical for easy ARM64 cross-compilation
- Encrypted DB approach means decrypted SQLite only exists in a temp file while dlsh is running
- On quit, re-encrypts and writes back; temp file is deleted
- Atomic writes via temp file + rename prevent data loss on crash
- All files in `~/.dlsh/` created with `0o600`/`0o700` permissions
- `last_connected` updates on every successful SSH connection
- Tag filtering supports AND logic: `prod+api` shows hosts tagged with both
- TUI gracefully handles small terminal sizes
