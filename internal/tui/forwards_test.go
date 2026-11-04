package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/tunnel"

	tea "github.com/charmbracelet/bubbletea"
)

func newTestForwardModel(t *testing.T, hostNames ...string) ForwardModel {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	for _, name := range hostNames {
		if err := store.CreateHost(&db.Host{Name: name, Hostname: name + ".example", Port: 22, Username: "u"}); err != nil {
			t.Fatal(err)
		}
	}
	m := NewForwardModel(store, tunnel.NewManager(filepath.Join(dir, "fwd")), 100, 30)
	return loadForwards(t, m)
}

func loadForwards(t *testing.T, m ForwardModel) ForwardModel {
	t.Helper()
	m, _ = m.Update(m.load()())
	return m
}

func typeText(m ForwardModel, text string) ForwardModel {
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	return m
}

func press(m ForwardModel, key tea.KeyType) ForwardModel {
	m, _ = m.Update(tea.KeyMsg{Type: key})
	return m
}

func TestAddSkipsPickerForSingleHost(t *testing.T) {
	m := newTestForwardModel(t, "only")
	m = typeText(m, "a")
	if m.mode != forwardModeForm || m.formHost.Name != "only" {
		t.Fatalf("expected form for the only host, got mode %v host %q", m.mode, m.formHost.Name)
	}
}

func TestAddWithoutHostsExplainsWhatToDo(t *testing.T) {
	m := newTestForwardModel(t)
	m = typeText(m, "a")
	if m.mode != forwardModeList || m.err == nil || !strings.Contains(m.err.Error(), "Hosts tab") {
		t.Fatalf("expected a pointer to the Hosts tab, got mode %v err %v", m.mode, m.err)
	}
}

func TestPickerFiltersAndChoosesHost(t *testing.T) {
	m := newTestForwardModel(t, "alpha", "beta")
	m = typeText(m, "a")
	if m.mode != forwardModePickHost {
		t.Fatalf("expected picker, got %v", m.mode)
	}
	m = typeText(m, "bet")
	m = press(m, tea.KeyEnter)
	if m.mode != forwardModeForm || m.formHost.Name != "beta" {
		t.Fatalf("expected form for beta, got mode %v host %q", m.mode, m.formHost.Name)
	}
}

func TestSaveFormRejectsInvalidSpec(t *testing.T) {
	m := newTestForwardModel(t, "only")
	m = typeText(m, "a")
	m = typeText(m, "not-a-port")
	m = press(m, tea.KeyEnter)
	if m.mode != forwardModeForm || m.err == nil {
		t.Fatalf("expected to stay on the form with an error, got mode %v err %v", m.mode, m.err)
	}
	if fwds, _ := m.store.ListAllForwards(); len(fwds) != 0 {
		t.Errorf("nothing should be saved, got %+v", fwds)
	}
}

func TestSaveFormStoresForwardWithDefaultLabel(t *testing.T) {
	m := newTestForwardModel(t, "only")
	m = typeText(m, "a")
	m = typeText(m, "0.0.0.0:7432:127.0.0.1:7432")
	m, _ = m.saveForm()
	if m.mode != forwardModeList || m.err != nil {
		t.Fatalf("expected list after save, got mode %v err %v", m.mode, m.err)
	}

	fwds, err := m.store.ListAllForwards()
	if err != nil || len(fwds) != 1 {
		t.Fatalf("expected 1 forward, got %+v (%v)", fwds, err)
	}
	if fwds[0].Label != "7432" || fwds[0].BindAddress != "0.0.0.0" {
		t.Errorf("unexpected forward: %+v", fwds[0])
	}

	m = loadForwards(t, m)
	view := m.View()
	for _, want := range []string{"0.0.0.0:7432", "Listening on all network interfaces", "only"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected %q in view:\n%s", want, view)
		}
	}
}

func TestFilterShowsOnlySelectedHost(t *testing.T) {
	m := newTestForwardModel(t, "alpha", "beta")
	hosts, _ := m.store.ListHosts()
	for _, h := range hosts {
		m.store.CreateForward(&db.PortForward{HostID: h.ID, Label: h.Name + "-fwd", LocalPort: 1000, RemotePort: 1000})
	}
	m = loadForwards(t, m)
	if len(m.visibleRows()) != 2 {
		t.Fatalf("expected both forwards, got %d", len(m.visibleRows()))
	}

	m.filterHost = hosts[0].ID
	visible := m.visibleRows()
	if len(visible) != 1 || visible[0].host.ID != hosts[0].ID {
		t.Fatalf("unexpected filtered rows: %+v", visible)
	}

	m = press(m, tea.KeyEsc)
	if m.filterHost != 0 {
		t.Error("esc should clear the host filter first")
	}
}

func TestStalePollIsDropped(t *testing.T) {
	m := newTestForwardModel(t, "only")
	m.pollGen = 2
	if _, cmd := m.Update(forwardPollMsg{gen: 1}); cmd != nil {
		t.Error("a poll from an earlier visit should not reschedule itself")
	}
	if _, cmd := m.Update(forwardPollMsg{gen: 2}); cmd == nil {
		t.Error("the current poll should reschedule itself")
	}
}

func TestValidateIdentityKey(t *testing.T) {
	if err := validateIdentityKey(""); err != nil {
		t.Errorf("empty should mean default: %v", err)
	}
	if err := validateIdentityKey("/definitely/not/here"); err == nil {
		t.Error("expected error for a missing key")
	}
	if err := validateIdentityKey(t.TempDir()); err == nil {
		t.Error("expected error for a directory")
	}
}
