package db

import "fmt"

const forwardColumns = "id, host_id, label, bind_address, local_port, remote_host, remote_port"

type PortForward struct {
	ID          int64
	HostID      int64
	Label       string
	BindAddress string
	LocalPort   int
	RemoteHost  string
	RemotePort  int
}

func (f *PortForward) applyDefaults() {
	if f.BindAddress == "" {
		f.BindAddress = "127.0.0.1"
	}
	if f.RemoteHost == "" {
		f.RemoteHost = "127.0.0.1"
	}
}

func (s *Store) CreateForward(f *PortForward) error {
	f.applyDefaults()
	res, err := s.db.Exec(`
		INSERT INTO port_forwards (host_id, label, bind_address, local_port, remote_host, remote_port)
		VALUES (?, ?, ?, ?, ?, ?)`,
		f.HostID, f.Label, f.BindAddress, f.LocalPort, f.RemoteHost, f.RemotePort,
	)
	if err != nil {
		return fmt.Errorf("create forward: %w", err)
	}
	f.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) UpdateForward(f *PortForward) error {
	f.applyDefaults()
	_, err := s.db.Exec(`
		UPDATE port_forwards SET label=?, bind_address=?, local_port=?, remote_host=?, remote_port=?
		WHERE id=?`,
		f.Label, f.BindAddress, f.LocalPort, f.RemoteHost, f.RemotePort, f.ID,
	)
	if err != nil {
		return fmt.Errorf("update forward: %w", err)
	}
	return nil
}

func (s *Store) DeleteForward(id int64) error {
	_, err := s.db.Exec("DELETE FROM port_forwards WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("delete forward: %w", err)
	}
	return nil
}

func (s *Store) ListForwards(hostID int64) ([]PortForward, error) {
	return s.queryForwards("SELECT "+forwardColumns+" FROM port_forwards WHERE host_id=? ORDER BY label", hostID)
}

// ListAllForwards returns the forwards of every host.
func (s *Store) ListAllForwards() ([]PortForward, error) {
	return s.queryForwards("SELECT " + forwardColumns + " FROM port_forwards ORDER BY label, id")
}

func (s *Store) queryForwards(query string, args ...any) ([]PortForward, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list forwards: %w", err)
	}
	defer rows.Close()

	var fwds []PortForward
	for rows.Next() {
		var f PortForward
		if err := rows.Scan(&f.ID, &f.HostID, &f.Label, &f.BindAddress, &f.LocalPort, &f.RemoteHost, &f.RemotePort); err != nil {
			return nil, err
		}
		fwds = append(fwds, f)
	}
	return fwds, rows.Err()
}
