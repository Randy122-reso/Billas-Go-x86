package store

import (
	"context"
	"database/sql"
	"errors"
)

// ==== routers ====

type Router struct {
	ID             int64
	Name           string
	Host           string
	APIPort        int
	APIUsername    string
	APIPasswordEnc string
	UseTLS         bool
	TLSInsecure    bool
	TLSPinSHA256   *string
	IsDefault      bool
	IsActive       bool
	Notes          string
	CreatedAt      string
	UpdatedAt      string
}

const routerCols = `id, name, host, api_port, api_username, api_password_encrypted, use_tls, tls_insecure,
        tls_pin_sha256, is_default, is_active, notes, created_at, updated_at`

// RouterCols / ScanRouter dipakai domain.
const RouterCols = routerCols

func ScanRouter(sc interface{ Scan(...any) error }) (*Router, error) { return scanRouter(sc) }

func scanRouter(sc interface{ Scan(...any) error }) (*Router, error) {
	r := &Router{}
	var pin sql.NullString
	var tls, insecure, def, active int
	err := sc.Scan(&r.ID, &r.Name, &r.Host, &r.APIPort, &r.APIUsername, &r.APIPasswordEnc,
		&tls, &insecure, &pin, &def, &active, &r.Notes, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.UseTLS = tls == 1
	r.TLSInsecure = insecure == 1
	r.IsDefault = def == 1
	r.IsActive = active == 1
	if pin.Valid && pin.String != "" {
		s := pin.String
		r.TLSPinSHA256 = &s
	}
	return r, nil
}

func CreateRouter(ctx context.Context, d *DB, r *Router) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO routers(name, host, api_port, api_username, api_password_encrypted, use_tls, tls_insecure,
                        tls_pin_sha256, is_default, is_active, notes, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
		r.Name, r.Host, r.APIPort, r.APIUsername, r.APIPasswordEnc, boolInt(r.UseTLS), boolInt(r.TLSInsecure),
		nullStrPtr(r.TLSPinSHA256), boolInt(r.IsDefault), r.Notes, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateRouter(ctx context.Context, d *DB, r *Router) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE routers SET name=?, host=?, api_port=?, api_username=?, use_tls=?, tls_insecure=?,
                        tls_pin_sha256=?, is_default=?, notes=?, updated_at=? WHERE id=?`,
		r.Name, r.Host, r.APIPort, r.APIUsername, boolInt(r.UseTLS), boolInt(r.TLSInsecure),
		nullStrPtr(r.TLSPinSHA256), boolInt(r.IsDefault), r.Notes, clockNow(), r.ID)
	return err
}

// UpdateRouterPassword hanya dipanggil saat admin mengisi password baru (tidak pernah ditampilkan kembali).
func UpdateRouterPassword(ctx context.Context, d *DB, id int64, enc string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE routers SET api_password_encrypted=?, updated_at=? WHERE id=?", enc, clockNow(), id)
	return err
}

func DeactivateRouter(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx, "UPDATE routers SET is_active=0, is_default=0, updated_at=? WHERE id=?", clockNow(), id)
	return err
}

func GetRouter(ctx context.Context, d *DB, id int64) (*Router, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+routerCols+" FROM routers WHERE id=?", id)
	r, err := scanRouter(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func ListRouters(ctx context.Context, d *DB) ([]*Router, error) {
	rows, err := d.Read.QueryContext(ctx, "SELECT "+routerCols+" FROM routers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Router{}
	for rows.Next() {
		r, err := scanRouter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRoutersTx versi transaksi (antre push hotspot dalam transaksi webhook).
func ListRoutersTx(ctx context.Context, tx *sql.Tx) ([]*Router, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+routerCols+" FROM routers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Router{}
	for rows.Next() {
		r, err := scanRouter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func DefaultRouter(ctx context.Context, d *DB) (*Router, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+routerCols+" FROM routers WHERE is_active=1 AND is_default=1 LIMIT 1")
	r, err := scanRouter(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

// ==== retry_queue ====

type RetryJob struct {
	ID        int64
	JobType   string
	RouterID  *int64
	Payload   string
	Status    string // pending|running|done|dead
	Attempts  int
	NextRunAt string
	LastError string
	CreatedAt string
	UpdatedAt string
}

// EnqueueRetryTx menambah job dalam transaksi bisnis yang sama (§6 arsitektur 5).
func EnqueueRetryTx(ctx context.Context, tx *sql.Tx, jobType string, routerID int64, payload string, delaySec int) error {
	_, err := tx.ExecContext(ctx, `
                INSERT INTO retry_queue(job_type, router_id, payload_json, status, attempts, next_run_at, created_at, updated_at)
                VALUES(?, ?, ?, 'pending', 0, ?, ?, ?)`,
		jobType, nullIntPtr(&routerID), payload, clockNowPlus(delaySec), clockNow(), clockNow())
	return err
}

// ClaimNextRetry atomik: update status bersyarat dalam transaksi, bukan select
// lalu update terpisah yang bisa diambil 2 goroutine (§6 alur retry).
func ClaimNextRetry(ctx context.Context, d *DB) (*RetryJob, error) {
	var claimed *RetryJob
	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `
                        SELECT id, job_type, router_id, payload_json, attempts FROM retry_queue
                        WHERE status='pending' AND next_run_at <= ? ORDER BY next_run_at, id LIMIT 1`, clockNow())
		j := &RetryJob{}
		var rid sql.NullInt64
		err := row.Scan(&j.ID, &j.JobType, &rid, &j.Payload, &j.Attempts)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if rid.Valid {
			v := rid.Int64
			j.RouterID = &v
		}
		res, err := tx.ExecContext(ctx,
			"UPDATE retry_queue SET status='running', updated_at=? WHERE id=? AND status='pending'",
			clockNow(), j.ID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			claimed = j
		}
		return nil
	})
	return claimed, err
}

// FinishRetry menyelesaikan job: done, atau kembali pending dengan backoff, atau dead.
func FinishRetry(ctx context.Context, d *DB, id int64, attempts int, ok bool, errMsg string, maxAttempts int, backoffBase int) error {
	now := clockNow()
	if ok {
		_, err := d.Write.ExecContext(ctx,
			"UPDATE retry_queue SET status='done', attempts=?, last_error='', updated_at=? WHERE id=?",
			attempts, now, id)
		return err
	}
	if attempts >= maxAttempts {
		_, err := d.Write.ExecContext(ctx,
			"UPDATE retry_queue SET status='dead', attempts=?, last_error=?, updated_at=? WHERE id=?",
			attempts, errMsg, now, id)
		return err
	}
	// Backoff eksponensial dari RETRY_BACKOFF_BASE: base * 2^attempts dengan jitter ±20%.
	delay := backoffDelay(backoffBase, attempts)
	_, err := d.Write.ExecContext(ctx,
		"UPDATE retry_queue SET status='pending', attempts=?, last_error=?, next_run_at=?, updated_at=? WHERE id=?",
		attempts, errMsg, clockNowPlus(delay), now, id)
	return err
}

func CountDeadRetry(ctx context.Context, d *DB) (int64, error) {
	var n int64
	err := d.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM retry_queue WHERE status='dead'").Scan(&n)
	return n, err
}

func ListRetryFailed(ctx context.Context, d *DB, limit int) ([]*RetryJob, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, job_type, router_id, payload_json, status, attempts, next_run_at, last_error, created_at, updated_at
                FROM retry_queue WHERE status IN ('dead','pending') AND attempts > 0 ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*RetryJob{}
	for rows.Next() {
		j := &RetryJob{}
		var rid sql.NullInt64
		var status string
		var attempts int
		var next, lastErr sql.NullString
		if err := rows.Scan(&j.ID, &j.JobType, &rid, &j.Payload, &status, &attempts, &next, &lastErr, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		if rid.Valid {
			v := rid.Int64
			j.RouterID = &v
		}
		if next.Valid {
			s := next.String
			j.NextRunAt = s
		}
		if lastErr.Valid {
			s := lastErr.String
			j.LastError = s
		}
		j.Status = status
		j.Attempts = attempts
		out = append(out, j)
	}
	return out, rows.Err()
}

// ==== burst_presets & burst_journal ====

type BurstPreset struct {
	ID          int64
	AdminUserID int64
	PackageID   *int64
	Name        string
	NameKey     string
	InputJSON   string
	RateLimit   string
	CreatedAt   string
	UpdatedAt   string
}

func InsertBurstPreset(ctx context.Context, d *DB, p *BurstPreset) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO burst_presets(admin_user_id, package_id, name, name_key, input_json, rate_limit, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		p.AdminUserID, nullIntPtr(p.PackageID), p.Name, p.NameKey, p.InputJSON, p.RateLimit, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateBurstPreset(ctx context.Context, d *DB, p *BurstPreset) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE burst_presets SET name=?, name_key=?, input_json=?, rate_limit=?, package_id=?, updated_at=?
                WHERE id=? AND admin_user_id=?`,
		p.Name, p.NameKey, p.InputJSON, p.RateLimit, nullIntPtr(p.PackageID), clockNow(), p.ID, p.AdminUserID)
	return err
}

// DeleteBurstPreset hard delete boleh karena bukan data uang (§13).
func DeleteBurstPreset(ctx context.Context, d *DB, id, adminID int64) error {
	_, err := d.Write.ExecContext(ctx,
		"DELETE FROM burst_presets WHERE id=? AND admin_user_id=?", id, adminID)
	return err
}

func GetBurstPreset(ctx context.Context, d *DB, id, adminID int64) (*BurstPreset, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, admin_user_id, package_id, name, name_key, input_json, rate_limit, created_at, updated_at
                FROM burst_presets WHERE id=? AND admin_user_id=?`, id, adminID)
	p := &BurstPreset{}
	var pkg sql.NullInt64
	err := row.Scan(&p.ID, &p.AdminUserID, &pkg, &p.Name, &p.NameKey, &p.InputJSON, &p.RateLimit, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if pkg.Valid {
		v := pkg.Int64
		p.PackageID = &v
	}
	return p, nil
}

func ListBurstPresets(ctx context.Context, d *DB, adminID int64) ([]*BurstPreset, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, admin_user_id, package_id, name, name_key, input_json, rate_limit, created_at, updated_at
                FROM burst_presets WHERE admin_user_id=? ORDER BY name`, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BurstPreset{}
	for rows.Next() {
		p := &BurstPreset{}
		var pkg sql.NullInt64
		if err := rows.Scan(&p.ID, &p.AdminUserID, &pkg, &p.Name, &p.NameKey, &p.InputJSON, &p.RateLimit, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if pkg.Valid {
			v := pkg.Int64
			p.PackageID = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func CountBurstPresets(ctx context.Context, d *DB, adminID int64) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM burst_presets WHERE admin_user_id=?", adminID).Scan(&n)
	return n, err
}

type BurstJournalEntry struct {
	ID              int64
	AdminUserID     int64
	RouterID        *int64
	Kind            string // calc|apply|restore
	TargetKind      *string
	TargetName      string
	TargetID        string
	InputJSON       string
	OldValue        string
	NewValue        string
	Status          string // ok|failed|conflict
	ClientRequestID *string
	Message         string
	CreatedAt       string
}

func InsertBurstJournal(ctx context.Context, d *DB, e *BurstJournalEntry) (int64, error) {
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO burst_journal(admin_user_id, router_id, kind, target_kind, target_name, target_id,
                        input_json, old_value, new_value, status, client_request_id, message, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.AdminUserID, nullIntPtr(e.RouterID), e.Kind, nullStrPtr(e.TargetKind), e.TargetName, e.TargetID,
		e.InputJSON, e.OldValue, e.NewValue, e.Status, nullStrPtr(e.ClientRequestID), e.Message, clockNow())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertBurstJournalTx versi transaksi untuk apply/restore.
func InsertBurstJournalTx(ctx context.Context, tx *sql.Tx, e *BurstJournalEntry) (int64, error) {
	res, err := tx.ExecContext(ctx, `
                INSERT INTO burst_journal(admin_user_id, router_id, kind, target_kind, target_name, target_id,
                        input_json, old_value, new_value, status, client_request_id, message, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.AdminUserID, nullIntPtr(e.RouterID), e.Kind, nullStrPtr(e.TargetKind), e.TargetName, e.TargetID,
		e.InputJSON, e.OldValue, e.NewValue, e.Status, nullStrPtr(e.ClientRequestID), e.Message, clockNow())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// FindJournalByClientRequest untuk idempotensi klik ganda §12.9-2.
func FindJournalByClientRequest(ctx context.Context, d *DB, adminID int64, crID string) (*BurstJournalEntry, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, admin_user_id, router_id, kind, target_kind, target_name, target_id, input_json,
                        old_value, new_value, status, client_request_id, message, created_at
                FROM burst_journal WHERE admin_user_id=? AND client_request_id=?`, adminID, crID)
	return scanJournal(row)
}

func scanJournal(row *sql.Row) (*BurstJournalEntry, error) {
	e := &BurstJournalEntry{}
	var rid sql.NullInt64
	var tk, crid sql.NullString
	err := row.Scan(&e.ID, &e.AdminUserID, &rid, &e.Kind, &tk, &e.TargetName, &e.TargetID,
		&e.InputJSON, &e.OldValue, &e.NewValue, &e.Status, &crid, &e.Message, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rid.Valid {
		v := rid.Int64
		e.RouterID = &v
	}
	if tk.Valid && tk.String != "" {
		s := tk.String
		e.TargetKind = &s
	}
	if crid.Valid && crid.String != "" {
		s := crid.String
		e.ClientRequestID = &s
	}
	return e, nil
}

func GetBurstJournal(ctx context.Context, d *DB, id, adminID int64) (*BurstJournalEntry, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, admin_user_id, router_id, kind, target_kind, target_name, target_id, input_json,
                        old_value, new_value, status, client_request_id, message, created_at
                FROM burst_journal WHERE id=? AND admin_user_id=?`, id, adminID)
	return scanJournal(row)
}

func ListBurstJournal(ctx context.Context, d *DB, adminID int64, limit int) ([]*BurstJournalEntry, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, admin_user_id, router_id, kind, target_kind, target_name, target_id, input_json,
                        old_value, new_value, status, client_request_id, message, created_at
                FROM burst_journal WHERE admin_user_id=? ORDER BY id DESC LIMIT ?`, adminID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BurstJournalEntry{}
	for rows.Next() {
		e := &BurstJournalEntry{}
		var rid sql.NullInt64
		var tk, crid sql.NullString
		if err := rows.Scan(&e.ID, &e.AdminUserID, &rid, &e.Kind, &tk, &e.TargetName, &e.TargetID,
			&e.InputJSON, &e.OldValue, &e.NewValue, &e.Status, &crid, &e.Message, &e.CreatedAt); err != nil {
			return nil, err
		}
		if rid.Valid {
			v := rid.Int64
			e.RouterID = &v
		}
		if tk.Valid && tk.String != "" {
			s := tk.String
			e.TargetKind = &s
		}
		if crid.Valid && crid.String != "" {
			s := crid.String
			e.ClientRequestID = &s
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// TrimBurstJournal FIFO maksimum 200 entri per admin (§4.9).
func TrimBurstJournal(ctx context.Context, d *DB, adminID int64, maxEntries int) error {
	_, err := d.Write.ExecContext(ctx, `
                DELETE FROM burst_journal WHERE admin_user_id=? AND kind='calc' AND id NOT IN (
                        SELECT id FROM burst_journal WHERE admin_user_id=? ORDER BY id DESC LIMIT ?)`,
		adminID, adminID, maxEntries)
	return err
}

// ==== varian Tx burst (dipakai domain dengan batas di dalam transaksi) ====

func CountBurstPresetsTx(ctx context.Context, tx *sql.Tx, adminID int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM burst_presets WHERE admin_user_id=?", adminID).Scan(&n)
	return n, err
}

// PresetNameExistsTx nama unik case-insensitive per admin (§4.9).
func PresetNameExistsTx(ctx context.Context, tx *sql.Tx, adminID int64, nameKey string, excludeID int64) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx,
		"SELECT 1 FROM burst_presets WHERE admin_user_id=? AND name_key=? AND id<>? LIMIT 1",
		adminID, nameKey, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func InsertBurstPresetTx(ctx context.Context, tx *sql.Tx, p *BurstPreset) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO burst_presets(admin_user_id, package_id, name, name_key, input_json, rate_limit, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		p.AdminUserID, nullIntPtr(p.PackageID), p.Name, p.NameKey, p.InputJSON, p.RateLimit, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateBurstPresetTx(ctx context.Context, tx *sql.Tx, p *BurstPreset) error {
	_, err := tx.ExecContext(ctx, `
                UPDATE burst_presets SET name=?, name_key=?, input_json=?, rate_limit=?, package_id=?, updated_at=?
                WHERE id=? AND admin_user_id=?`,
		p.Name, p.NameKey, p.InputJSON, p.RateLimit, nullIntPtr(p.PackageID), clockNow(), p.ID, p.AdminUserID)
	return err
}

func DeleteBurstPresetTx(ctx context.Context, tx *sql.Tx, id, adminID int64) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM burst_presets WHERE id=? AND admin_user_id=?", id, adminID)
	return err
}

func CountBurstJournalTx(ctx context.Context, tx *sql.Tx, adminID int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM burst_journal WHERE admin_user_id=?", adminID).Scan(&n)
	return n, err
}

func TrimBurstJournalTx(ctx context.Context, tx *sql.Tx, adminID int64, maxEntries int) error {
	_, err := tx.ExecContext(ctx, `
                DELETE FROM burst_journal WHERE admin_user_id=? AND kind='calc' AND id NOT IN (
                        SELECT id FROM burst_journal WHERE admin_user_id=? ORDER BY id DESC LIMIT ?)`,
		adminID, adminID, maxEntries)
	return err
}

// ==== simulator_runs & api_tester_runs ====

func InsertSimulatorRun(ctx context.Context, d *DB, adminID int64, provider, mode, targetRef, signatureMasked, result string) (int64, error) {
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO simulator_runs(admin_user_id, provider, mode, target_ref, signature_masked, result, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?)`,
		adminID, provider, mode, targetRef, signatureMasked, result, clockNow())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func ListSimulatorRuns(ctx context.Context, d *DB, limit int) ([]map[string]any, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, admin_user_id, provider, mode, target_ref, signature_masked, result, created_at
                FROM simulator_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMaps(rows, 8)
}

func InsertAPITesterRun(ctx context.Context, d *DB, adminID int64, provider, method, path string, statusCode *int, reqMasked, respMasked string) (int64, error) {
	var code any
	if statusCode != nil {
		code = *statusCode
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO api_tester_runs(admin_user_id, provider, method, path, status_code, request_masked, response_masked, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		adminID, provider, method, path, code, reqMasked, respMasked, clockNow())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func ListAPITesterRuns(ctx context.Context, d *DB, limit int) ([]map[string]any, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, admin_user_id, provider, method, path, status_code, request_masked, response_masked, created_at
                FROM api_tester_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMaps(rows, 9)
}
