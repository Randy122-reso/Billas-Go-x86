package store

import (
	"context"
	"database/sql"
	"errors"
)

// ==== users ====

type User struct {
	ID           int64
	Username     string
	DisplayName  string
	PasswordHash string
	Role         string // admin|viewer (viewer hanya Modul 11 §13)
	IsActive     bool
	LastLoginAt  *string
	CreatedAt    string
	UpdatedAt    string
}

func CreateUser(ctx context.Context, d *DB, u *User) (int64, error) {
	now := clockNow()
	role := u.Role
	if role == "" {
		role = "admin"
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO users(username, display_name, password_hash, role, is_active, created_at, updated_at)
                VALUES(?, ?, ?, ?, 1, ?, ?)`,
		u.Username, u.DisplayName, u.PasswordHash, role, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UserByUsername(ctx context.Context, d *DB, username string) (*User, error) {
	u := &User{}
	err := d.Read.QueryRowContext(ctx, `
                SELECT id, username, display_name, password_hash, role, is_active, last_login_at, created_at, updated_at
                FROM users WHERE username = ?`, username).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

// UserByID 1 user per ID; role dibaca guard viewer Modul 11.
func UserByID(ctx context.Context, d *DB, id int64) (*User, error) {
	u := &User{}
	err := d.Read.QueryRowContext(ctx, `
                SELECT id, username, display_name, password_hash, role, is_active, last_login_at, created_at, updated_at
                FROM users WHERE id = ?`, id).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func TouchUserLogin(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?", clockNow(), clockNow(), id)
	return err
}

// ==== sessions ====

type Session struct {
	ID         int64
	TokenHash  string
	UserType   string // admin|customer
	UserID     int64
	CSRFHash   string
	ExpiresAt  string
	CreatedAt  string
	LastSeenAt string
}

func CreateSession(ctx context.Context, d *DB, tokenHash, csrfHash, userType string, userID int64, expiresAt string) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO sessions(token_hash, user_type, user_id, csrf_hash, expires_at, created_at, last_seen_at)
                VALUES(?, ?, ?, ?, ?, ?, ?)`,
		tokenHash, userType, userID, csrfHash, expiresAt, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func SessionByTokenHash(ctx context.Context, d *DB, tokenHash string) (*Session, error) {
	s := &Session{}
	err := d.Read.QueryRowContext(ctx, `
                SELECT id, token_hash, user_type, user_id, csrf_hash, expires_at, created_at, last_seen_at
                FROM sessions WHERE token_hash = ?`, tokenHash).Scan(
		&s.ID, &s.TokenHash, &s.UserType, &s.UserID, &s.CSRFHash, &s.ExpiresAt, &s.CreatedAt, &s.LastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

func TouchSession(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx, "UPDATE sessions SET last_seen_at = ? WHERE id = ?", clockNow(), id)
	return err
}

// RotateSession mengganti token + csrf hash sesudah login (§16).
func RotateSession(ctx context.Context, d *DB, id int64, newTokenHash, newCSRFHash, newExpiresAt string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE sessions SET token_hash = ?, csrf_hash = ?, expires_at = ?, last_seen_at = ? WHERE id = ?",
		newTokenHash, newCSRFHash, newExpiresAt, clockNow(), id)
	return err
}

func DeleteSession(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	return err
}

func DeleteExpiredSessions(ctx context.Context, d *DB) (int64, error) {
	res, err := d.Write.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", clockNow())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ==== audit_trail ====

type AuditEntry struct {
	ActorType  string
	ActorID    int64
	Action     string
	Entity     string
	EntityID   string
	DetailJSON string
	IPAddress  string
}

func InsertAudit(ctx context.Context, d *DB, e AuditEntry) error {
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO audit_trail(actor_type, actor_id, action, entity, entity_id, detail_json, ip_address, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ActorType, nullID(e.ActorID), e.Action, e.Entity, e.EntityID, e.DetailJSON, e.IPAddress, clockNow())
	return err
}

func InsertAuditTx(ctx context.Context, tx *sql.Tx, e AuditEntry) error {
	_, err := tx.ExecContext(ctx, `
                INSERT INTO audit_trail(actor_type, actor_id, action, entity, entity_id, detail_json, ip_address, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ActorType, nullID(e.ActorID), e.Action, e.Entity, e.EntityID, e.DetailJSON, e.IPAddress, clockNow())
	return err
}

func ListAudit(ctx context.Context, d *DB, action string, limit, offset int) ([]map[string]any, error) {
	q := `SELECT id, actor_type, actor_id, action, entity, entity_id, detail_json, ip_address, created_at
              FROM audit_trail`
	args := []any{}
	if action != "" {
		q += " WHERE action = ?"
		args = append(args, action)
	}
	q += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMaps(rows, 9)
}

// ==== rate_limits ====

// IncrementRateLimit menambah hitungan bucket pada jendela tetap dan mengembalikan
// nilai terbaru. Dipakai middleware rate limit §16.1 (429 + Retry-After).
func IncrementRateLimit(ctx context.Context, d *DB, bucketKey, windowStart string) (int64, error) {
	var count int64
	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
                        INSERT INTO rate_limits(bucket_key, window_start, count) VALUES(?, ?, 1)
                        ON CONFLICT(bucket_key, window_start) DO UPDATE SET count = count + 1`,
			bucketKey, windowStart)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx,
			"SELECT count FROM rate_limits WHERE bucket_key = ? AND window_start = ?",
			bucketKey, windowStart).Scan(&count)
	})
	return count, err
}

// ClearLoginBucket menghapus bucket login username itu saat login sukses (§16.1).
func ClearRateLimitBucket(ctx context.Context, d *DB, bucketKey string) error {
	_, err := d.Write.ExecContext(ctx, "DELETE FROM rate_limits WHERE bucket_key = ?", bucketKey)
	return err
}

// CleanRateLimitWindow menghapus window lama (cron logs).
func CleanRateLimits(ctx context.Context, d *DB, beforeWindow string) (int64, error) {
	res, err := d.Write.ExecContext(ctx, "DELETE FROM rate_limits WHERE window_start < ?", beforeWindow)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ==== job_state ====

// ClaimJob memeriksa dan mengunci task cron dalam 1 transaksi (§14.6):
// task yang belum waktunya tidak jalan; mencegah dobel jalan jika 2 pemicu aktif.
func ClaimJob(ctx context.Context, d *DB, task string, intervalSec int) (bool, error) {
	now := clockNow()
	due := false
	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		var nextRun sql.NullString
		var status string
		err := tx.QueryRowContext(ctx,
			"SELECT last_status, next_run_at FROM job_state WHERE task_name = ?", task).
			Scan(&status, &nextRun)
		if errors.Is(err, sql.ErrNoRows) {
			due = true
		} else if err != nil {
			return err
		} else {
			if !nextRun.Valid || nextRun.String == "" {
				due = true // next_run_at kosong berarti boleh jalan pada pemicu pertama
			} else if nextRun.String <= now {
				due = true
			}
		}
		if !due {
			return nil
		}
		_, err = tx.ExecContext(ctx, `
                        INSERT INTO job_state(task_name, last_started_at, last_status, next_run_at)
                        VALUES(?, ?, 'running', ?)
                        ON CONFLICT(task_name) DO UPDATE SET last_started_at = excluded.last_started_at,
                                last_status = 'running', next_run_at = excluded.next_run_at`,
			task, now, clockNowPlus(intervalSec))
		return err
	})
	return due, err
}

// FinishJob menyimpan hasil task; task yang gagal tidak memblokir task lain.
func FinishJob(ctx context.Context, d *DB, task, status string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE job_state SET last_finished_at = ?, last_status = ? WHERE task_name = ?",
		clockNow(), status, task)
	return err
}

func ListJobState(ctx context.Context, d *DB) ([]map[string]any, error) {
	rows, err := d.Read.QueryContext(ctx,
		"SELECT task_name, last_started_at, last_finished_at, last_status, next_run_at FROM job_state ORDER BY task_name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMaps(rows, 5)
}

func nullID(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}
