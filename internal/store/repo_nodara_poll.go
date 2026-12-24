// repo_nodara_poll.go — query router terpantau untuk poller Modul 11 (§14.13).
// Kolom monitor_* ditambahkan lewat migrasi v2; struct terpisah dari Router
// supaya jalur billing tidak berubah.
package store

import (
	"context"
	"time"
)

// MonitoredRouter router aktif dengan monitor_enabled=1 beserta kredensial polling.
type MonitoredRouter struct {
	ID                 int64
	Name               string
	Host               string
	APIPort            int
	APIUsername        string
	APIPasswordEnc     string
	UseTLS             bool
	TLSInsecure        bool
	TLSPinSHA256       *string
	MonitorUsername    string
	MonitorPasswordEnc string
	LastPollOkAt       *string
}

const monitoredRouterCols = `id, name, host, api_port, api_username, api_password_encrypted,
        use_tls, tls_insecure, tls_pin_sha256, monitor_username, monitor_password_encrypted, last_poll_ok_at`

// ListMonitoredRouters router aktif yang dipantau poller (§12.10: per router aktif
// dengan monitor_enabled=1).
func ListMonitoredRouters(ctx context.Context, d *DB) ([]*MonitoredRouter, error) {
	rows, err := d.Read.QueryContext(ctx, `SELECT `+monitoredRouterCols+`
                FROM routers WHERE is_active = 1 AND monitor_enabled = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*MonitoredRouter{}
	for rows.Next() {
		r, err := scanMonitoredRouter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetMonitoredRouter 1 router terpantau; nil bila tidak ada.
func GetMonitoredRouter(ctx context.Context, d *DB, id int64) (*MonitoredRouter, error) {
	row := d.Read.QueryRowContext(ctx, `SELECT `+monitoredRouterCols+`
                FROM routers WHERE id = ? AND is_active = 1 AND monitor_enabled = 1`, id)
	r, err := scanMonitoredRouter(row)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func scanMonitoredRouter(sc interface{ Scan(...any) error }) (*MonitoredRouter, error) {
	r := &MonitoredRouter{}
	var tls, insecure int
	var pin, lastOK interface{}
	if err := sc.Scan(&r.ID, &r.Name, &r.Host, &r.APIPort, &r.APIUsername, &r.APIPasswordEnc,
		&tls, &insecure, &pin, &r.MonitorUsername, &r.MonitorPasswordEnc, &lastOK); err != nil {
		return nil, err
	}
	r.UseTLS = tls == 1
	r.TLSInsecure = insecure == 1
	if s, ok := pin.(string); ok && s != "" {
		v := s
		r.TLSPinSHA256 = &v
	}
	if s, ok := lastOK.(string); ok && s != "" {
		v := s
		r.LastPollOkAt = &v
	}
	return r, nil
}

// MarkRouterPoll mencatat hasil polling terakhir (§12.10: umur data tampil di UI).
// ok=true menyetel last_poll_ok_at dan mengosongkan error; ok=false mempertahankan
// last_poll_ok_at supaya banner sync putus bisa menghitung sejak kapan.
func MarkRouterPoll(ctx context.Context, d *DB, id int64, ok bool, errMsg string, now time.Time) error {
	ts := now.Format("2006-01-02 15:04:05")
	if ok {
		_, err := d.Write.ExecContext(ctx, `UPDATE routers SET last_poll_at = ?, last_poll_ok_at = ?,
                last_poll_error = '', updated_at = ? WHERE id = ?`, ts, ts, ts, id)
		return err
	}
	if errMsg == "" {
		errMsg = "polling gagal"
	}
	_, err := d.Write.ExecContext(ctx, `UPDATE routers SET last_poll_at = ?, last_poll_error = ?,
                updated_at = ? WHERE id = ?`, ts, errMsg, ts, id)
	return err
}
