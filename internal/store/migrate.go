package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"strings"
)

//go:embed schema.sql
var schemaFS embed.FS

// SchemaVersion dikenal binary ini. Jika user_version database lebih besar,
// boot gagal: binary lama tidak boleh menulis database skema lebih baru (§11.3).
const SchemaVersion = 3

// alterCol pasangan nama kolom dan pernyataan ALTER TABLE ADD COLUMN untuk
// jalur upgrade v1.1 → v2 (Modul 11 Nodara). Kolom diperiksa dulu lewat
// PRAGMA table_info supaya migrate tetap idempotent pada database yang sudah v2.
type alterCol struct {
	col string
	ddl string
}

// upgradeRoutersCols: kolom Modul 11 pada routers (§11.2 baris 1203-1208).
var upgradeRoutersCols = []alterCol{
	{"monitor_enabled", "ALTER TABLE routers ADD COLUMN monitor_enabled INTEGER NOT NULL DEFAULT 1 CHECK (monitor_enabled IN (0,1))"},
	{"monitor_username", "ALTER TABLE routers ADD COLUMN monitor_username TEXT NOT NULL DEFAULT ''"},
	{"monitor_password_encrypted", "ALTER TABLE routers ADD COLUMN monitor_password_encrypted TEXT"},
	{"last_poll_at", "ALTER TABLE routers ADD COLUMN last_poll_at TEXT"},
	{"last_poll_ok_at", "ALTER TABLE routers ADD COLUMN last_poll_ok_at TEXT"},
	{"last_poll_error", "ALTER TABLE routers ADD COLUMN last_poll_error TEXT NOT NULL DEFAULT ''"},
}

// upgradeCustomersCols: kolom Modul 11 pada customers (§11.2 baris 1253-1276).
// odp_id memakai clause REFERENCES nodara_nodes(id) yang valid untuk ALTER TABLE
// ADD COLUMN di SQLite (default NULL), termasuk ketika tabel target dibuat
// sesudahnya oleh schema.sql (referensi maju).
var upgradeCustomersCols = []alterCol{
	{"odp_id", "ALTER TABLE customers ADD COLUMN odp_id INTEGER REFERENCES nodara_nodes(id)"},
	{"wilayah", "ALTER TABLE customers ADD COLUMN wilayah TEXT NOT NULL DEFAULT ''"},
	{"wilayah_manual", "ALTER TABLE customers ADD COLUMN wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1))"},
	{"suffix", "ALTER TABLE customers ADD COLUMN suffix TEXT NOT NULL DEFAULT ''"},
	{"alamat_auto", "ALTER TABLE customers ADD COLUMN alamat_auto TEXT NOT NULL DEFAULT ''"},
	{"latitude", "ALTER TABLE customers ADD COLUMN latitude REAL CHECK (latitude IS NULL OR latitude BETWEEN -90 AND 90)"},
	{"longitude", "ALTER TABLE customers ADD COLUMN longitude REAL CHECK (longitude IS NULL OR longitude BETWEEN -180 AND 180)"},
	{"point_updated_at", "ALTER TABLE customers ADD COLUMN point_updated_at TEXT"},
	{"point_updated_by", "ALTER TABLE customers ADD COLUMN point_updated_by INTEGER REFERENCES users(id)"},
	{"monitor_enabled", "ALTER TABLE customers ADD COLUMN monitor_enabled INTEGER NOT NULL DEFAULT 1 CHECK (monitor_enabled IN (0,1))"},
	{"ikut_hitung", "ALTER TABLE customers ADD COLUMN ikut_hitung INTEGER NOT NULL DEFAULT 1 CHECK (ikut_hitung IN (0,1))"},
	{"secret_present", "ALTER TABLE customers ADD COLUMN secret_present INTEGER NOT NULL DEFAULT 0 CHECK (secret_present IN (0,1))"},
	{"secret_disabled", "ALTER TABLE customers ADD COLUMN secret_disabled INTEGER NOT NULL DEFAULT 0 CHECK (secret_disabled IN (0,1))"},
	{"secret_profile", "ALTER TABLE customers ADD COLUMN secret_profile TEXT NOT NULL DEFAULT ''"},
	{"secret_comment", "ALTER TABLE customers ADD COLUMN secret_comment TEXT NOT NULL DEFAULT ''"},
	{"secret_last_seen_at", "ALTER TABLE customers ADD COLUMN secret_last_seen_at TEXT"},
	{"online", "ALTER TABLE customers ADD COLUMN online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1))"},
	{"last_ip", "ALTER TABLE customers ADD COLUMN last_ip TEXT NOT NULL DEFAULT ''"},
	{"last_caller_id", "ALTER TABLE customers ADD COLUMN last_caller_id TEXT NOT NULL DEFAULT ''"},
	{"last_online_at", "ALTER TABLE customers ADD COLUMN last_online_at TEXT"},
	{"last_offline_at", "ALTER TABLE customers ADD COLUMN last_offline_at TEXT"},
	{"last_seen_at", "ALTER TABLE customers ADD COLUMN last_seen_at TEXT"},
	{"onu_serial", "ALTER TABLE customers ADD COLUMN onu_serial TEXT NOT NULL DEFAULT ''"},
	{"onu_mac", "ALTER TABLE customers ADD COLUMN onu_mac TEXT NOT NULL DEFAULT ''"},
}

// Migrate menjalankan DDL §11.2 idempotent, mengisi seed §11.6, lalu menyetel
// PRAGMA user_version = 2. Menjalankan 2 kali menghasilkan skema yang sama.
// Untuk database v1.1, kolom Modul 11 ditambahkan lewat ALTER TABLE sebelum
// DDL utuh dijalankan supaya CREATE INDEX idx_customers_* menemukan kolomnya.
func (d *DB) Migrate(ctx context.Context) error {
	// Gerbang versi: binary lama tidak menulis database yang lebih baru.
	var uv int
	if err := d.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv); err != nil {
		return fmt.Errorf("baca user_version: %w", err)
	}
	if uv > SchemaVersion {
		return fmt.Errorf("database versi %d lebih baru dari binary (dikenal %d); upgrade binary sebelum pakai database ini", uv, SchemaVersion)
	}

	raw, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("baca schema.sql: %w", err)
	}
	// Jalur v2→v3 (role viewer) membangun ulang tabel users; CHECK constraint
	// tidak bisa diubah lewat ALTER TABLE, dan DROP users menuntut foreign_keys
	// OFF di luar transaksi (PRAGMA di dalam tx adalah no-op).
	fkWasOn := false
	if uv >= 2 && uv < SchemaVersion {
		var fk int
		if err := d.Write.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err == nil && fk == 1 {
			fkWasOn = true
			if _, err := d.Write.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
				return fmt.Errorf("matikan foreign_keys untuk rebuild users: %w", err)
			}
		}
	}
	if err := d.WithTx(ctx, func(tx *sql.Tx) error {
		// Jalur upgrade v1→v2: tambah kolom baru pada tabel lama dulu,
		// baru DDL utuh (tabel nodara_* dibuat CREATE TABLE IF NOT EXISTS).
		if err := upgradeV2Columns(ctx, tx); err != nil {
			return err
		}
		// Jalur v2→v3: CHECK users.role diperluas ke ('admin','viewer') untuk
		// peran viewer Modul 11 §13. Idempotent: dilewati jika CHECK sudah baru.
		if err := upgradeV3UserRole(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			return fmt.Errorf("exec DDL: %w", err)
		}
		if err := seedSettings(ctx, tx); err != nil {
			return err
		}
		if err := seedJobState(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion)); err != nil {
			return fmt.Errorf("set user_version: %w", err)
		}
		return nil
	}); err != nil {
		if fkWasOn {
			_, _ = d.Write.ExecContext(context.Background(), "PRAGMA foreign_keys=ON")
		}
		return err
	}
	if fkWasOn {
		if _, err := d.Write.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
			return fmt.Errorf("nyalakan kembali foreign_keys: %w", err)
		}
	}
	slog.Info("migrate selesai", "user_version", SchemaVersion)
	return nil
}

// upgradeV3UserRole membangun ulang tabel users agar CHECK role menerima
// 'viewer' (Modul 11 §13). Dipanggil hanya saat CHECK lama masih terpasang;
// database baru yang langsung dibuat dari schema.sql v3 tidak dijalankan.
// Data dipindahkan utuh: id, username, hash password, dan role tidak berubah.
func upgradeV3UserRole(ctx context.Context, tx *sql.Tx) error {
	if !tableExists(ctx, tx, "users") {
		return nil
	}
	var sqlText string
	if err := tx.QueryRowContext(ctx,
		"SELECT sql FROM sqlite_master WHERE type='table' AND name='users'").Scan(&sqlText); err != nil {
		return fmt.Errorf("baca definisi users: %w", err)
	}
	if strings.Contains(sqlText, "'admin','viewer'") {
		return nil
	}
	statements := []string{
		`CREATE TABLE users_v3 (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin','viewer')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`,
		`INSERT INTO users_v3(id, username, display_name, password_hash, role, is_active, last_login_at, created_at, updated_at)
   SELECT id, username, display_name, password_hash,
          CASE WHEN role NOT IN ('admin','viewer') THEN 'admin' ELSE role END,
          is_active, last_login_at, created_at, updated_at
   FROM users`,
		`DROP TABLE users`,
		`ALTER TABLE users_v3 RENAME TO users`,
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("rebuild users ke v3: %w", err)
		}
	}
	return nil
}

// upgradeV2Columns menambah kolom Modul 11 pada routers/customers yang dibuat
// oleh binary v1.1. Untuk database baru (tabel belum ada) langkah ini dilewati
// karena schema.sql sudah membuat tabel lengkap bentuk v2.
func upgradeV2Columns(ctx context.Context, tx *sql.Tx) error {
	steps := []struct {
		table string
		cols  []alterCol
	}{
		{"routers", upgradeRoutersCols},
		{"customers", upgradeCustomersCols},
	}
	for _, s := range steps {
		if !tableExists(ctx, tx, s.table) {
			continue
		}
		for _, c := range s.cols {
			if columnExists(ctx, tx, s.table, c.col) {
				continue
			}
			if _, err := tx.ExecContext(ctx, c.ddl); err != nil {
				return fmt.Errorf("upgrade kolom %s.%s: %w", s.table, c.col, err)
			}
		}
	}
	return nil
}

// tableExists memeriksa keberadaan tabel lewat sqlite_master.
func tableExists(ctx context.Context, tx *sql.Tx, table string) bool {
	var n int
	err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n)
	return err == nil && n > 0
}

// columnExists memeriksa keberadaan kolom lewat PRAGMA table_info.
func columnExists(ctx context.Context, tx *sql.Tx, table, column string) bool {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

func seedSettings(ctx context.Context, tx *sql.Tx) error {
	now := tsNow()
	seed := [][2]string{
		{"features.persistent_account", "false"},
		{"features.pppoe_qris_unique", "true"},
		{"features.wifi_captive_portal", "true"},
		{"features.webhook_simulator", "false"},
		{"features.api_tester", "false"},
		{"features.qris_dynamic_poster", "true"},
		{"features.qris_notification_listener", "false"},
		{"features.burstcalc", "true"},
		{"features.burst_apply", "false"},
		{"features.zerotier_remote_test", "false"},
		{"features.nodara", "true"},
		{"features.nodara_notify", "false"},
		{"features.nodara_olt", "false"},
		{"qris.fixed_code_enabled", "true"},
		{"qris.claim_enabled", "true"},
		{"site.brand_name", "R.NET WIFI"},
		{"site.wifi_brand_name", "RTRWNET"},
		{"remote.zerotier_last_spike", ""},
		{"remote.wireguard_last_handshake", ""},
	}
	for _, kv := range seed {
		// Hanya jika key belum ada (idempotent, tidak menimpa nilai admin).
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
                         ON CONFLICT(key) DO NOTHING`, kv[0], kv[1], now); err != nil {
			return fmt.Errorf("seed settings %s: %w", kv[0], err)
		}
	}
	return nil
}

func seedJobState(ctx context.Context, tx *sql.Tx) error {
	tasks := []string{"invoices", "isolir", "vouchers", "order_expire", "invoice_expire", "backup", "logs", "captive_sessions", "nodara_cleanup"}
	for _, t := range tasks {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_state(task_name, last_status, next_run_at) VALUES(?, 'never', NULL)
                         ON CONFLICT(task_name) DO NOTHING`, t); err != nil {
			return fmt.Errorf("seed job_state %s: %w", t, err)
		}
	}
	return nil
}

func tsNow() string { return clockNow() }

// GetSetting membaca 1 key dari pool baca.
func (d *DB) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := d.Read.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// GetSettingString variant sederhana (fallback kosong).
func (d *DB) GetSettingString(ctx context.Context, key string) (string, error) {
	v, _, err := d.GetSetting(ctx, key)
	return v, err
}

// SetSetting menulis key settings (dipakai handler + kategori resmi divalidasi pemanggil).
func (d *DB) SetSetting(ctx context.Context, key, value string, updatedBy int64) error {
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO settings(key, value, updated_by, updated_at) VALUES(?, ?, ?, ?)
                ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		key, value, nullID(updatedBy), tsNow())
	return err
}

// ListSettings mengembalikan semua settings.
func (d *DB) ListSettings(ctx context.Context) (map[string]string, error) {
	rows, err := d.Read.QueryContext(ctx, "SELECT key, value FROM settings ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SettingsGetter dipakai config.Resolver.
func (d *DB) SettingsGetter(ctx context.Context) func(key string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok, err := d.GetSetting(ctx, key)
		if err != nil || !ok {
			return "", false
		}
		return v, true
	}
}
