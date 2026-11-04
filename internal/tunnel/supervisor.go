package tunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const readyLine = "ready"

const (
	minBackoff    = time.Second
	maxBackoff    = 30 * time.Second
	stableAfter   = time.Minute
	probeInterval = 300 * time.Millisecond
	maxStderr     = 8 << 10
)

// fatalErrors are ssh failures that retrying cannot fix. Retrying them would
// also risk tripping login rate limits such as fail2ban on the server.
var fatalErrors = []string{
	"Permission denied",
	"Host key verification failed",
	"Too many authentication failures",
}

// ServeProcess runs one supervisor for the dlsh tunnel-supervise subcommand. It
// reports readiness on stdout, then closes stdout so the parent is not tied to it.
func ServeProcess(ctx context.Context, dir string, spec Spec) error {
	err := Supervise(ctx, dir, spec, "ssh", func() {
		fmt.Fprintln(os.Stdout, readyLine)
		os.Stdout.Close()
	})
	if err != nil {
		fmt.Fprintln(os.Stdout, err)
	}
	return err
}

// Supervise keeps sshPath running with spec.Args until ctx is cancelled or ssh
// fails in a way retrying cannot fix. It calls ready once it owns the tunnel.
func Supervise(ctx context.Context, dir string, spec Spec, sshPath string, ready func()) error {
	lock, err := acquireLock(dir, spec.ID)
	if err != nil {
		return err
	}
	defer lock.Close()

	s := supervisor{dir: dir, spec: spec, sshPath: sshPath}
	s.set(Status{State: Connecting})
	ready()

	backoff := minBackoff
	everUp := false
	for {
		if s.status.State != Connecting {
			s.set(Status{State: Connecting, Error: s.status.Error})
		}

		res := s.connectOnce(ctx, everUp)
		everUp = everUp || res.wasUp

		if ctx.Err() != nil {
			os.Remove(statusPath(dir, spec.ID))
			return nil
		}
		if res.fatal {
			s.set(Status{State: Failed, Error: res.message})
			return nil
		}

		if res.upFor >= stableAfter {
			backoff = minBackoff
		}
		s.set(Status{State: Retrying, Error: res.message, NextRetry: time.Now().Add(backoff)})

		select {
		case <-ctx.Done():
			os.Remove(statusPath(dir, spec.ID))
			return nil
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

type supervisor struct {
	dir        string
	spec       Spec
	sshPath    string
	status     Status
	reconnects int
}

// set publishes a status. A failed write is ignored: status is informational,
// and the tunnel itself should keep running.
func (s *supervisor) set(st Status) {
	st.PID = os.Getpid()
	st.Args = s.spec.Args
	st.Since = time.Now()
	st.Reconnects = s.reconnects
	s.status = st
	writeStatus(s.dir, s.spec.ID, st)
}

type connectResult struct {
	wasUp   bool
	upFor   time.Duration
	fatal   bool
	message string
}

// connectOnce runs ssh until it exits or ctx is cancelled.
func (s *supervisor) connectOnce(ctx context.Context, everUp bool) connectResult {
	var stderr cappedBuffer
	cmd := exec.Command(s.sshPath, s.spec.Args...)
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second

	if err := cmd.Start(); err != nil {
		return connectResult{fatal: true, message: err.Error()}
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	probe := time.NewTicker(probeInterval)
	defer probe.Stop()

	var res connectResult
	var upAt time.Time
	for {
		select {
		case <-ctx.Done():
			cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				cmd.Process.Kill()
				<-done
			}
			return res

		case err := <-done:
			if res.wasUp {
				res.upFor = time.Since(upAt)
			}
			res.message = exitMessage(stderr.String(), err)
			res.fatal = isFatal(stderr.String())
			return res

		case <-probe.C:
			if res.wasUp || !canConnect(s.spec.ProbeAddr) {
				continue
			}
			res.wasUp = true
			upAt = time.Now()
			probe.Stop()
			if everUp {
				s.reconnects++
			}
			s.set(Status{State: Up})
		}
	}
}

func canConnect(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func isFatal(stderr string) bool {
	for _, text := range fatalErrors {
		if strings.Contains(stderr, text) {
			return true
		}
	}
	return false
}

func exitMessage(stderr string, err error) string {
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 200 {
				line = line[:200]
			}
			return line
		}
	}
	if err != nil {
		return "connection lost: " + err.Error()
	}
	return "connection closed"
}

func acquireLock(dir string, id int64) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath(dir, id), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	// Status checks hold a shared lock for an instant, so allow a few attempts.
	for attempt := 0; attempt < 10; attempt++ {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.Close()
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, fmt.Errorf("tunnel %d is already running", id)
	}
	return nil, fmt.Errorf("lock tunnel %d: %w", id, err)
}

// cappedBuffer keeps the first maxStderr bytes and discards the rest.
type cappedBuffer struct {
	bytes.Buffer
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := maxStderr - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
