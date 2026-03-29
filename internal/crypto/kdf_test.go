package crypto

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateSalt(t *testing.T) {
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatal(err)
	}
	if len(salt) != SaltLen {
		t.Fatalf("expected salt length %d, got %d", SaltLen, len(salt))
	}

	salt2, err := GenerateSalt()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(salt, salt2) {
		t.Fatal("two generated salts should not be equal")
	}
}

func TestDeriveKey(t *testing.T) {
	salt := make([]byte, SaltLen)
	key1 := DeriveKey("password", salt)
	if len(key1) != ArgonKeyLen {
		t.Fatalf("expected key length %d, got %d", ArgonKeyLen, len(key1))
	}

	// Deterministic for same inputs
	key2 := DeriveKey("password", salt)
	if !bytes.Equal(key1, key2) {
		t.Fatal("same password+salt should produce same key")
	}

	// Different password → different key
	key3 := DeriveKey("different", salt)
	if bytes.Equal(key1, key3) {
		t.Fatal("different passwords should produce different keys")
	}

	// Different salt → different key
	salt2 := make([]byte, SaltLen)
	salt2[0] = 1
	key4 := DeriveKey("password", salt2)
	if bytes.Equal(key1, key4) {
		t.Fatal("different salts should produce different keys")
	}
}

func TestSaveLoadSalt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "salt")

	salt, _ := GenerateSalt()
	if err := SaveSalt(path, salt); err != nil {
		t.Fatal(err)
	}

	// Verify file permissions
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}

	loaded, err := LoadSalt(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(salt, loaded) {
		t.Fatal("loaded salt does not match saved salt")
	}
}
