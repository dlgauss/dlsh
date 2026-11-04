// Package tunnel runs SSH port forwards under a small background supervisor
// that outlives dlsh and reconnects when the connection drops.
//
// Each forward has two files in the tunnel directory. The supervisor holds an
// flock on <id>.lock for as long as it runs, so a lock held means the tunnel is
// running. <id>.json holds its current status.
package tunnel

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// SuperviseCommand is the hidden dlsh subcommand that runs a supervisor.
const SuperviseCommand = "tunnel-supervise"

const stopTimeout = 3 * time.Second

type State string

const (
	Stopped    State = "stopped"
	Connecting State = "connecting"
	Up         State = "up"
	Retrying   State = "retrying"
	// Failed means retrying cannot help, such as an authentication error. The
	// supervisor has exited, so the host cannot be locked out by repeated tries.
	Failed State = "failed"
)

// Spec describes the tunnel a supervisor should keep running.
type Spec struct {
	ID        int64    `json:"id"`
	Args      []string `json:"args"`
	ProbeAddr string   `json:"probe_addr"`
}

// Status is a tunnel's current state.
type Status struct {
	State      State     `json:"state"`
	PID        int       `json:"pid"`
	Args       []string  `json:"args"`
	Error      string    `json:"error,omitempty"`
	Since      time.Time `json:"since"`
	NextRetry  time.Time `json:"next_retry,omitzero"`
	Reconnects int       `json:"reconnects"`
}

// Running reports whether a supervisor is keeping the tunnel alive.
func (s Status) Running() bool {
	return s.State == Connecting || s.State == Up || s.State == Retrying
}

// Manager starts, stops, and inspects tunnels.
type Manager struct {
	dir string
}

func NewManager(dir string) *Manager {
	return &Manager{dir: dir}
}

// Start launches a detached supervisor for spec. It does nothing if the tunnel
// is already running.
func (m *Manager) Start(spec Spec) error {
	if m.Status(spec.ID).Running() {
		return nil
	}
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return fmt.Errorf("start tunnel: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("start tunnel: %w", err)
	}
	payload, err := json.Marshal(spec)
	if err != nil {
		return fmt.Errorf("start tunnel: %w", err)
	}

	cmd := exec.Command(exe, SuperviseCommand, m.dir)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("start tunnel: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start tunnel: %w", err)
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	go cmd.Wait() // reap the supervisor if it exits while dlsh is still open

	line = strings.TrimSpace(line)
	if line != readyLine {
		if line == "" {
			line = "supervisor exited during startup"
		}
		return fmt.Errorf("start tunnel: %s", line)
	}
	return nil
}

// Stop ends a tunnel and clears its state. Stopping a tunnel that is not
// running only clears the state.
func (m *Manager) Stop(id int64) error {
	st := m.Status(id)
	if st.Running() && st.PID > 0 {
		if err := syscall.Kill(st.PID, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("stop tunnel: %w", err)
		}
		deadline := time.Now().Add(stopTimeout)
		for m.locked(id) && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if m.locked(id) {
			syscall.Kill(st.PID, syscall.SIGKILL)
		}
	}
	os.Remove(statusPath(m.dir, id))
	os.Remove(lockPath(m.dir, id))
	return nil
}

// Status returns a tunnel's state, which is Stopped if it has no supervisor and
// did not end in failure.
func (m *Manager) Status(id int64) Status {
	st, err := readStatus(m.dir, id)
	if m.locked(id) {
		if err != nil {
			return Status{State: Connecting}
		}
		return st
	}
	if err == nil && st.State == Failed {
		return st
	}
	return Status{State: Stopped}
}

func (m *Manager) locked(id int64) bool {
	f, err := os.Open(lockPath(m.dir, id))
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func lockPath(dir string, id int64) string {
	return filepath.Join(dir, strconv.FormatInt(id, 10)+".lock")
}

func statusPath(dir string, id int64) string {
	return filepath.Join(dir, strconv.FormatInt(id, 10)+".json")
}

func readStatus(dir string, id int64) (Status, error) {
	var st Status
	data, err := os.ReadFile(statusPath(dir, id))
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(data, &st)
	return st, err
}

func writeStatus(dir string, id int64, st Status) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	path := statusPath(dir, id)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
