package db

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Host struct {
	ID            int64
	Name          string
	ShortName     string
	Hostname      string
	Port          int
	Username      string
	IdentityKey   string
	ProxyJump     string
	Tags          string
	Notes         string
	LastConnected *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// generateShortNameLevel creates a short alias from tags and name.
// level controls how many letters per name word: 1 = first letter, 2 = first two, etc.
// Tags always contribute their first letter only.
// Example: tags="personal", name="web-prod", level=1 → "pwp"
// Example: tags="personal", name="post-server", level=2 → "ppos"
func generateShortNameLevel(tags, name string, level int) string {
	var s strings.Builder
	for _, t := range strings.Split(tags, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			s.WriteByte(strings.ToLower(t)[0])
		}
	}
	for _, w := range strings.Split(name, "-") {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		w = strings.ToLower(w)
		n := level
		if n > len(w) {
			n = len(w)
		}
		s.WriteString(w[:n])
	}
	return s.String()
}

// GenerateShortName creates a short alias using first letter of each tag
// and first letter of each word in the name.
func GenerateShortName(tags, name string) string {
	return generateShortNameLevel(tags, name, 1)
}

// UniqueShortName generates a short name, expanding letters on collision.
// First tries 1 letter per word, then 2, then 3, then falls back to numbers.
func (s *Store) UniqueShortName(tags, name string, excludeID int64) string {
	for level := 1; level <= 3; level++ {
		candidate := generateShortNameLevel(tags, name, level)
		var count int
		s.db.QueryRow("SELECT COUNT(*) FROM hosts WHERE short_name=? AND id!=?", candidate, excludeID).Scan(&count)
		if count == 0 {
			return candidate
		}
	}
	// Fall back to number suffix on the base
	base := generateShortNameLevel(tags, name, 1)
	n := 2
	for {
		candidate := fmt.Sprintf("%s%d", base, n)
		var count int
		s.db.QueryRow("SELECT COUNT(*) FROM hosts WHERE short_name=? AND id!=?", candidate, excludeID).Scan(&count)
		if count == 0 {
			return candidate
		}
		n++
	}
}

func (s *Store) CreateHost(h *Host) error {
	h.ShortName = s.UniqueShortName(h.Tags, h.Name, 0)
	res, err := s.db.Exec(`
		INSERT INTO hosts (name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Name, h.ShortName, h.Hostname, h.Port, h.Username, h.IdentityKey, h.ProxyJump, h.Tags, h.Notes,
	)
	if err != nil {
		return fmt.Errorf("create host: %w", err)
	}
	h.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) UpdateHost(h *Host) error {
	h.ShortName = s.UniqueShortName(h.Tags, h.Name, h.ID)
	_, err := s.db.Exec(`
		UPDATE hosts SET name=?, short_name=?, hostname=?, port=?, username=?, identity_key=?, proxy_jump=?, tags=?, notes=?, updated_at=CURRENT_TIMESTAMP
		WHERE id=?`,
		h.Name, h.ShortName, h.Hostname, h.Port, h.Username, h.IdentityKey, h.ProxyJump, h.Tags, h.Notes, h.ID,
	)
	if err != nil {
		return fmt.Errorf("update host: %w", err)
	}
	return nil
}

func (s *Store) DeleteHost(id int64) error {
	_, err := s.db.Exec("DELETE FROM hosts WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("delete host: %w", err)
	}
	return nil
}

func (s *Store) GetHost(id int64) (*Host, error) {
	h := &Host{}
	var lastConn sql.NullTime
	err := s.db.QueryRow(`
		SELECT id, name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes, last_connected, created_at, updated_at
		FROM hosts WHERE id=?`, id,
	).Scan(&h.ID, &h.Name, &h.ShortName, &h.Hostname, &h.Port, &h.Username, &h.IdentityKey, &h.ProxyJump, &h.Tags, &h.Notes, &lastConn, &h.CreatedAt, &h.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get host: %w", err)
	}
	if lastConn.Valid {
		h.LastConnected = &lastConn.Time
	}
	return h, nil
}

// GetHostByName looks up by name first, then by short_name as fallback.
func (s *Store) GetHostByName(name string) (*Host, error) {
	h := &Host{}
	var lastConn sql.NullTime
	err := s.db.QueryRow(`
		SELECT id, name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes, last_connected, created_at, updated_at
		FROM hosts WHERE name=? OR short_name=? ORDER BY CASE WHEN name=? THEN 0 ELSE 1 END LIMIT 1`, name, name, name,
	).Scan(&h.ID, &h.Name, &h.ShortName, &h.Hostname, &h.Port, &h.Username, &h.IdentityKey, &h.ProxyJump, &h.Tags, &h.Notes, &lastConn, &h.CreatedAt, &h.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("host '%s' not found", name)
	}
	if lastConn.Valid {
		h.LastConnected = &lastConn.Time
	}
	return h, nil
}

func (s *Store) ListHosts() ([]Host, error) {
	return s.queryHosts("SELECT id, name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes, last_connected, created_at, updated_at FROM hosts ORDER BY name")
}

func (s *Store) ListHostsByTag(tagExpr string) ([]Host, error) {
	tags := strings.Split(tagExpr, "+")
	where := make([]string, len(tags))
	args := make([]interface{}, len(tags))
	for i, tag := range tags {
		tag = strings.TrimSpace(tag)
		where[i] = "tags LIKE ?"
		args[i] = "%" + tag + "%"
	}
	query := "SELECT id, name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes, last_connected, created_at, updated_at FROM hosts WHERE " + strings.Join(where, " AND ") + " ORDER BY name"
	return s.queryHostsArgs(query, args...)
}

func (s *Store) SearchHosts(query string) ([]Host, error) {
	q := "%" + query + "%"
	return s.queryHostsArgs(
		"SELECT id, name, short_name, hostname, port, username, identity_key, proxy_jump, tags, notes, last_connected, created_at, updated_at FROM hosts WHERE name LIKE ? OR short_name LIKE ? OR hostname LIKE ? OR tags LIKE ? ORDER BY name",
		q, q, q, q,
	)
}

func (s *Store) UpdateLastConnected(id int64) error {
	_, err := s.db.Exec("UPDATE hosts SET last_connected=CURRENT_TIMESTAMP WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("update last connected: %w", err)
	}
	return nil
}

func (s *Store) AllTags() ([]string, error) {
	rows, err := s.db.Query("SELECT tags FROM hosts WHERE tags != ''")
	if err != nil {
		return nil, fmt.Errorf("all tags: %w", err)
	}
	defer rows.Close()

	seen := map[string]bool{}
	for rows.Next() {
		var tags string
		if err := rows.Scan(&tags); err != nil {
			return nil, fmt.Errorf("all tags: %w", err)
		}
		for _, t := range strings.Split(tags, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				seen[t] = true
			}
		}
	}

	result := make([]string, 0, len(seen))
	for t := range seen {
		result = append(result, t)
	}
	sort.Strings(result)
	return result, rows.Err()
}

func (s *Store) queryHosts(query string) ([]Host, error) {
	return s.queryHostsArgs(query)
}

func (s *Store) queryHostsArgs(query string, args ...interface{}) ([]Host, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hosts []Host
	for rows.Next() {
		var h Host
		var lastConn sql.NullTime
		if err := rows.Scan(&h.ID, &h.Name, &h.ShortName, &h.Hostname, &h.Port, &h.Username, &h.IdentityKey, &h.ProxyJump, &h.Tags, &h.Notes, &lastConn, &h.CreatedAt, &h.UpdatedAt); err != nil {
			return nil, err
		}
		if lastConn.Valid {
			h.LastConnected = &lastConn.Time
		}
		hosts = append(hosts, h)
	}
	return hosts, rows.Err()
}
