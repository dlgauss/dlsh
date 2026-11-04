package tunnel

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// TestMain lets the test binary act as a fake ssh: the supervisor runs it with
// FAKE_SSH set, and it behaves according to that value instead of running tests.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_SSH") {
	case "":
		os.Exit(m.Run())
	case "listen":
		ln, err := net.Listen("tcp", os.Getenv("FAKE_SSH_ADDR"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "bind:", err)
			os.Exit(255)
		}
		defer ln.Close()
		time.Sleep(time.Hour)
	case "denied":
		fmt.Fprintln(os.Stderr, "user@host: Permission denied (publickey).")
		os.Exit(255)
	case "unreachable":
		fmt.Fprintln(os.Stderr, "ssh: connect to host example port 22: Network is unreachable")
		os.Exit(255)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// startSupervisor runs a supervisor whose "ssh" is this test binary, and returns
// a stop function that waits for it to exit.
func startSupervisor(t *testing.T, dir string, spec Spec) (stop func()) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- Supervise(ctx, dir, spec, exe, func() { close(ready) }) }()

	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("supervisor exited early: %v", err)
	}

	stop = sync.OnceFunc(func() {
		cancel()
		<-done
	})
	t.Cleanup(stop)
	return stop
}

func waitFor(t *testing.T, m *Manager, id int64, want func(Status) bool, what string) Status {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if st := m.Status(id); want(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s, last status: %+v", what, m.Status(id))
	return Status{}
}

func hasState(state State) func(Status) bool {
	return func(st Status) bool { return st.State == state }
}

func TestSuperviseReachesUpAndStops(t *testing.T) {
	dir := t.TempDir()
	addr := freeAddr(t)
	t.Setenv("FAKE_SSH", "listen")
	t.Setenv("FAKE_SSH_ADDR", addr)
	m := NewManager(dir)

	stop := startSupervisor(t, dir, Spec{ID: 1, ProbeAddr: addr})
	st := waitFor(t, m, 1, hasState(Up), "up")
	if st.PID != os.Getpid() || !st.Running() {
		t.Errorf("unexpected status: %+v", st)
	}

	stop()
	if st := m.Status(1); st.State != Stopped {
		t.Errorf("expected stopped, got %+v", st)
	}
	if canConnect(addr) {
		t.Error("expected ssh to be terminated with the supervisor")
	}
}

func TestSuperviseReconnectsAfterDrop(t *testing.T) {
	dir := t.TempDir()
	addr := freeAddr(t)
	t.Setenv("FAKE_SSH", "listen")
	t.Setenv("FAKE_SSH_ADDR", addr)
	m := NewManager(dir)

	startSupervisor(t, dir, Spec{ID: 1, ProbeAddr: addr})
	waitFor(t, m, 1, hasState(Up), "up")

	killListener(t, addr)

	st := waitFor(t, m, 1, func(st Status) bool {
		return st.State == Up && st.Reconnects == 1
	}, "reconnect")
	if st.Error != "" {
		t.Errorf("expected error cleared once back up, got %q", st.Error)
	}
}

func TestSuperviseStopsRetryingOnAuthFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_SSH", "denied")
	m := NewManager(dir)

	startSupervisor(t, dir, Spec{ID: 1, ProbeAddr: freeAddr(t)})
	st := waitFor(t, m, 1, hasState(Failed), "failed")
	if st.Running() || st.Error != "user@host: Permission denied (publickey)." {
		t.Errorf("unexpected status: %+v", st)
	}
}

func TestSuperviseRetriesNetworkFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_SSH", "unreachable")
	m := NewManager(dir)

	stop := startSupervisor(t, dir, Spec{ID: 1, ProbeAddr: freeAddr(t)})
	st := waitFor(t, m, 1, hasState(Retrying), "retrying")
	if st.Error == "" || st.NextRetry.IsZero() {
		t.Errorf("expected retry details, got %+v", st)
	}

	stop()
	if st := m.Status(1); st.State != Stopped {
		t.Errorf("expected stopped during backoff, got %+v", st)
	}
}

func TestSuperviseRejectsSecondInstance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_SSH", "unreachable")

	startSupervisor(t, dir, Spec{ID: 1, ProbeAddr: freeAddr(t)})
	err := Supervise(context.Background(), dir, Spec{ID: 1}, "unused", func() {
		t.Error("second supervisor should not become ready")
	})
	if err == nil {
		t.Fatal("expected error for a tunnel that is already running")
	}
}

func TestStopClearsFailedState(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	if err := writeStatus(dir, 7, Status{State: Failed, PID: 0, Error: "nope"}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(7); st.State != Failed {
		t.Fatalf("expected failed, got %+v", st)
	}
	if err := m.Stop(7); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(7); st.State != Stopped {
		t.Errorf("expected stopped, got %+v", st)
	}
}

func TestStaleRunningStatusReadsAsStopped(t *testing.T) {
	dir := t.TempDir()
	if err := writeStatus(dir, 3, Status{State: Up, PID: 999999}); err != nil {
		t.Fatal(err)
	}
	if st := NewManager(dir).Status(3); st.State != Stopped {
		t.Errorf("no lock is held, expected stopped, got %+v", st)
	}
}

// killListener simulates a dropped connection by killing the fake ssh that
// currently owns addr.
func killListener(t *testing.T, addr string) {
	t.Helper()
	_, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	pid := findListenerPID(t, port)
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
}
