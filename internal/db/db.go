// Package db provides an encrypted SQLite store for host and port forward data.
// The database is stored encrypted on disk using AES-256-GCM and decrypted into
// a temporary file at runtime. On close, it is re-encrypted and persisted atomically.
package db

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/dlgauss/dlsh/internal/crypto"

	_ "modernc.org/sqlite"
)

type Store struct {
	db       *sql.DB
	key      []byte
	dbPath   string
	tempPath string
}

func Open(dbPath string, key []byte) (*Store, error) {
	s := &Store{
		key:    key,
		dbPath: dbPath,
	}

	if _, err := os.Stat(dbPath); err == nil {
		// Existing DB: decrypt and write to temp file
		encrypted, err := os.ReadFile(dbPath)
		if err != nil {
			return nil, fmt.Errorf("db open: %w", err)
		}
		plaintext, err := crypto.Decrypt(encrypted, key)
		if err != nil {
			return nil, fmt.Errorf("db open: %w", err)
		}
		tmpFile, err := os.CreateTemp("", "dlsh-*.db")
		if err != nil {
			return nil, fmt.Errorf("db open: %w", err)
		}
		s.tempPath = tmpFile.Name()
		if _, err := tmpFile.Write(plaintext); err != nil {
			tmpFile.Close()
			os.Remove(s.tempPath)
			return nil, fmt.Errorf("db open: %w", err)
		}
		tmpFile.Close()

		db, err := sql.Open("sqlite", s.tempPath)
		if err != nil {
			os.Remove(s.tempPath)
			return nil, fmt.Errorf("db open: %w", err)
		}
		s.db = db
	} else {
		// New DB: create temp file and open fresh
		tmpFile, err := os.CreateTemp("", "dlsh-*.db")
		if err != nil {
			return nil, fmt.Errorf("db open: %w", err)
		}
		s.tempPath = tmpFile.Name()
		tmpFile.Close()

		db, err := sql.Open("sqlite", s.tempPath)
		if err != nil {
			os.Remove(s.tempPath)
			return nil, fmt.Errorf("db open: %w", err)
		}
		s.db = db
	}

	if _, err := s.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		s.db.Close()
		os.Remove(s.tempPath)
		return nil, fmt.Errorf("db open: %w", err)
	}
	if _, err := s.db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		s.db.Close()
		os.Remove(s.tempPath)
		return nil, fmt.Errorf("db open: %w", err)
	}

	if err := s.migrate(); err != nil {
		s.db.Close()
		os.Remove(s.tempPath)
		return nil, fmt.Errorf("db open: %w", err)
	}

	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS hosts (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			name           TEXT NOT NULL UNIQUE,
			short_name     TEXT DEFAULT '',
			hostname       TEXT NOT NULL,
			port           INTEGER DEFAULT 22,
			username       TEXT NOT NULL,
			identity_key   TEXT DEFAULT '',
			proxy_jump     TEXT DEFAULT '',
			tags           TEXT DEFAULT '',
			notes          TEXT DEFAULT '',
			last_connected DATETIME,
			created_at     DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at     DATETIME DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS port_forwards (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id     INTEGER NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
			label       TEXT NOT NULL,
			bind_address TEXT DEFAULT '127.0.0.1',
			local_port  INTEGER NOT NULL,
			remote_host TEXT DEFAULT '127.0.0.1',
			remote_port INTEGER NOT NULL
		);

		CREATE INDEX IF NOT EXISTS idx_hosts_tags ON hosts(tags);
		CREATE INDEX IF NOT EXISTS idx_hosts_name ON hosts(name);
	`)
	if err != nil {
		return err
	}

	// Migration: add short_name column to existing databases
	s.db.Exec("ALTER TABLE hosts ADD COLUMN short_name TEXT DEFAULT ''")
	s.db.Exec("CREATE INDEX IF NOT EXISTS idx_hosts_short_name ON hosts(short_name)")

	// Migration: add bind_address column to existing databases
	s.db.Exec("ALTER TABLE port_forwards ADD COLUMN bind_address TEXT DEFAULT '127.0.0.1'")

	// Backfill short names for any hosts that don't have one
	rows, err := s.db.Query("SELECT id, name, tags FROM hosts WHERE short_name = '' OR short_name IS NULL")
	if err != nil {
		return nil // not fatal
	}
	defer rows.Close()
	type backfill struct {
		id   int64
		name string
		tags string
	}
	var toFill []backfill
	for rows.Next() {
		var b backfill
		rows.Scan(&b.id, &b.name, &b.tags)
		toFill = append(toFill, b)
	}
	for _, b := range toFill {
		sn := s.UniqueShortName(b.tags, b.name, b.id)
		s.db.Exec("UPDATE hosts SET short_name=? WHERE id=?", sn, b.id)
	}

	return nil
}

func (s *Store) Save() error {
	// Checkpoint WAL to ensure all data is in the main DB file
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("db save: checkpoint: %w", err)
	}

	data, err := os.ReadFile(s.tempPath)
	if err != nil {
		return fmt.Errorf("db save: read temp: %w", err)
	}
	encrypted, err := crypto.Encrypt(data, s.key)
	if err != nil {
		return fmt.Errorf("db save: encrypt: %w", err)
	}

	tmpOut := s.dbPath + ".tmp"
	if err := os.WriteFile(tmpOut, encrypted, 0o600); err != nil {
		return fmt.Errorf("db save: write: %w", err)
	}
	if err := os.Rename(tmpOut, s.dbPath); err != nil {
		os.Remove(tmpOut)
		return fmt.Errorf("db save: rename: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	if err := s.Save(); err != nil {
		s.db.Close()
		os.Remove(s.tempPath)
		return err
	}
	if err := s.db.Close(); err != nil {
		os.Remove(s.tempPath)
		return fmt.Errorf("db close: %w", err)
	}
	os.Remove(s.tempPath)
	// Clean up WAL/SHM files if they exist
	os.Remove(s.tempPath + "-wal")
	os.Remove(s.tempPath + "-shm")
	return nil
}

func (s *Store) DB() *sql.DB {
	return s.db
}
