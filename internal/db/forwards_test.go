package db

import "testing"

func TestForwardCRUD(t *testing.T) {
	store, _ := testStore(t)
	defer store.Close()

	h := &Host{Name: "test", Hostname: "10.0.0.1", Port: 22, Username: "u"}
	store.CreateHost(h)

	// Create
	f := &PortForward{HostID: h.ID, Label: "postgres", LocalPort: 5432, RemotePort: 5432}
	if err := store.CreateForward(f); err != nil {
		t.Fatal(err)
	}
	if f.ID == 0 {
		t.Fatal("expected ID to be set")
	}
	if f.RemoteHost != "127.0.0.1" {
		t.Fatalf("expected default remote host, got %s", f.RemoteHost)
	}

	// List
	fwds, err := store.ListForwards(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(fwds) != 1 || fwds[0].Label != "postgres" {
		t.Fatalf("unexpected forwards: %v", fwds)
	}

	// Add another
	f2 := &PortForward{HostID: h.ID, Label: "redis", LocalPort: 6379, RemoteHost: "127.0.0.1", RemotePort: 6379}
	store.CreateForward(f2)

	fwds, _ = store.ListForwards(h.ID)
	if len(fwds) != 2 {
		t.Fatalf("expected 2 forwards, got %d", len(fwds))
	}

	// Delete
	store.DeleteForward(f.ID)
	fwds, _ = store.ListForwards(h.ID)
	if len(fwds) != 1 {
		t.Fatalf("expected 1 forward after delete, got %d", len(fwds))
	}
}

func TestForwardCascadeDelete(t *testing.T) {
	store, _ := testStore(t)
	defer store.Close()

	h := &Host{Name: "test", Hostname: "10.0.0.1", Port: 22, Username: "u"}
	store.CreateHost(h)

	store.CreateForward(&PortForward{HostID: h.ID, Label: "pg", LocalPort: 5432, RemotePort: 5432})
	store.CreateForward(&PortForward{HostID: h.ID, Label: "redis", LocalPort: 6379, RemotePort: 6379})

	// Delete host should cascade to forwards
	store.DeleteHost(h.ID)

	fwds, _ := store.ListForwards(h.ID)
	if len(fwds) != 0 {
		t.Fatalf("expected 0 forwards after host delete, got %d", len(fwds))
	}
}

func TestForwardBindAddress(t *testing.T) {
	store, _ := testStore(t)
	defer store.Close()

	h := &Host{Name: "h", Hostname: "10.0.0.1", Port: 22, Username: "u"}
	store.CreateHost(h)

	defaulted := &PortForward{HostID: h.ID, Label: "a", LocalPort: 1000, RemotePort: 1000}
	if err := store.CreateForward(defaulted); err != nil {
		t.Fatal(err)
	}
	if defaulted.BindAddress != "127.0.0.1" {
		t.Errorf("expected loopback default, got %q", defaulted.BindAddress)
	}

	defaulted.BindAddress = "0.0.0.0"
	defaulted.Label = "renamed"
	if err := store.UpdateForward(defaulted); err != nil {
		t.Fatal(err)
	}

	other := &Host{Name: "h2", Hostname: "10.0.0.2", Port: 22, Username: "u"}
	store.CreateHost(other)
	store.CreateForward(&PortForward{HostID: other.ID, Label: "b", LocalPort: 2000, RemotePort: 2000})

	all, err := store.ListAllForwards()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[1].Label != "renamed" || all[1].BindAddress != "0.0.0.0" {
		t.Errorf("unexpected forwards: %+v", all)
	}
}
