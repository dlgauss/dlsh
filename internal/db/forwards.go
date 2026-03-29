package db

import "fmt"

type PortForward struct {
	ID         int64
	HostID     int64
	Label      string
	LocalPort  int
	RemoteHost string
	RemotePort int
}

func (s *Store) CreateForward(f *PortForward) error {
	if f.RemoteHost == "" {
		f.RemoteHost = "127.0.0.1"
	}
	res, err := s.db.Exec(`
		INSERT INTO port_forwards (host_id, label, local_port, remote_host, remote_port)
		VALUES (?, ?, ?, ?, ?)`,
		f.HostID, f.Label, f.LocalPort, f.RemoteHost, f.RemotePort,
	)
	if err != nil {
		return fmt.Errorf("create forward: %w", err)
	}
	f.ID, _ = res.LastInsertId()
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
	rows, err := s.db.Query("SELECT id, host_id, label, local_port, remote_host, remote_port FROM port_forwards WHERE host_id=? ORDER BY label", hostID)
	if err != nil {
		return nil, fmt.Errorf("list forwards: %w", err)
	}
	defer rows.Close()

	var fwds []PortForward
	for rows.Next() {
		var f PortForward
		if err := rows.Scan(&f.ID, &f.HostID, &f.Label, &f.LocalPort, &f.RemoteHost, &f.RemotePort); err != nil {
			return nil, err
		}
		fwds = append(fwds, f)
	}
	return fwds, rows.Err()
}
