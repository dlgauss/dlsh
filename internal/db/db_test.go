package db

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dlgauss/dlsh/internal/crypto"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	key := crypto.DeriveKey("test", make([]byte, crypto.SaltLen))
	store, err := Open(dbPath, key)
	if err != nil {
		t.Fatal(err)
	}
	return store, dbPath
}

func TestOpenCloseRoundTrip(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	key := crypto.DeriveKey("test", make([]byte, crypto.SaltLen))

	// First open: new DB
	store, err := Open(dbPath, key)
	if err != nil {
		t.Fatal(err)
	}

	err = store.CreateHost(&Host{Name: "test-host", Hostname: "10.0.0.1", Port: 22, Username: "user"})
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Encrypted file should exist
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatal("encrypted DB file should exist after close")
	}

	// Reopen: decrypt
	store2, err := Open(dbPath, key)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()

	hosts, err := store2.ListHosts()
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].Name != "test-host" {
		t.Fatalf("expected 1 host 'test-host', got %v", hosts)
	}
}

func TestOpenWrongKey(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	key := crypto.DeriveKey("correct", make([]byte, crypto.SaltLen))

	store, err := Open(dbPath, key)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()

	wrongKey := crypto.DeriveKey("wrong", make([]byte, crypto.SaltLen))
	_, err = Open(dbPath, wrongKey)
	if err == nil {
		t.Fatal("expected error with wrong key")
	}
}
