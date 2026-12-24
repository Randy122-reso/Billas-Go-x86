// repo_nodara_extra.go — query tambahan Modul 11 yang dipakai domain service:
// penanda waktu offline, antrean belum terpetakan §15.5.5, dan pembersihan
// event sesuai NODARA_EVENT_RETENTION_DAYS.
package store

import (
	"context"
	"database/sql"
)

// MarkCustomerOffline mencatat waktu offline terakhir pelanggan (sumber jendela
// burst NODARA_RED_BURST_SECONDS §12.10).
func (d *DB) MarkCustomerOffline(ctx context.Context, customerID int64, lastOfflineAt string) error {
	_, err := d.Write.ExecContext(ctx,
		`UPDATE customers SET last_offline_at = ? WHERE id = ?`, lastOfflineAt, customerID)
	return err
}

// CountUnmappedEligible pelanggan eligible monitoring yang belum di-assign ODP
// (antrean 1 Belum Terpetakan §15.5.5).
func (d *DB) CountUnmappedEligible(ctx context.Context) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM customers c
                WHERE c.status='active' AND c.monitor_enabled=1 AND c.ikut_hitung=1
                  AND c.secret_present=1 AND c.secret_disabled=0 AND c.odp_id IS NULL`).Scan(&n)
	return n, err
}

// CountUnpointed pelanggan monitoring bertitik belum (antrean 2 §15.5.5).
func (d *DB) CountUnpointed(ctx context.Context) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM customers c
                WHERE c.monitor_enabled=1 AND c.ikut_hitung=1
                  AND c.odp_id IS NOT NULL AND c.latitude IS NULL`).Scan(&n)
	return n, err
}

// ListActiveMaintenance jendela perawatan aktif per node saat `now`
// (route GET /api/admin/nodara/maintenance §13).
func (d *DB) ListActiveMaintenance(ctx context.Context, now string) ([]*NodaraMaintenanceWindow, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, node_id, starts_at, ends_at, reason, created_by, created_at
                FROM nodara_maintenance_windows
                WHERE starts_at <= ? AND ends_at > ?
                ORDER BY starts_at`, now, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraMaintenanceWindow{}
	for rows.Next() {
		w, err := scanMaintenance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// DeleteNodaraEventsBefore menghapus event lebih tua dari cutoff (§10
// NODARA_EVENT_RETENTION_DAYS). Mengembalikan jumlah baris terhapus.
func (d *DB) DeleteNodaraEventsBefore(ctx context.Context, cutoff string) (int64, error) {
	res, err := d.Write.ExecContext(ctx,
		`DELETE FROM nodara_events WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GetCustomerMonitorByUsername 1 pelanggan monitoring berdasarkan username PPPoE;
// nil (tanpa error) bila tidak ada — dipakai validasi import CSV §12.10.
func (d *DB) GetCustomerMonitorByUsername(ctx context.Context, username string) (*CustomerMonitor, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+customerMonitorCols+`
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id
                WHERE c.pppoe_username = ? LIMIT 1`, username)
	m, err := scanCustomerMonitor(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return m, nil
}
