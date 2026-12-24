// migrate_test.go — idempotensi §11.3/§18.2: jalankan migrate 2 kali menghasilkan
// skema yang sama dan tidak mengubah data bisnis. Termasuk test migrasi v1→v2
// Modul 11 Nodara (forward reference odp_id, kolom baru, seed baru).
package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite" // driver sqlite untuk test
)

// v1Tables daftar 23 tabel v1.1.
var v1Tables = []string{"settings", "users", "routers", "packages", "customers", "invoices",
	"orders", "vouchers", "customer_payment_accounts", "payment_transactions",
	"webhook_events", "captive_portal_sessions", "customer_qris_codes",
	"manual_qris_payments", "simulator_runs", "api_tester_runs", "burst_presets",
	"burst_journal", "retry_queue", "sessions", "rate_limits", "job_state", "audit_trail"}

// nodaraTables daftar 10 tabel baru Modul 11 (§11.2 baris 1529-1698).
var nodaraTables = []string{"nodara_nodes", "nodara_events", "nodara_discovered_secrets",
	"nodara_olt_sources", "nodara_onu_status", "nodara_sync_runs",
	"nodara_notification_channels", "nodara_notification_outbox",
	"nodara_geocode_cache", "nodara_maintenance_windows"}

func TestMigrateIdempotent(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate 1: %v", err)
	}
	// Tulis data bisnis + settings custom.
	if err := db.SetSetting(ctx, "site.brand_name", "R.NET WIFI UJI", 0); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	var uv1 int
	if err := db.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv1); err != nil {
		t.Fatalf("user_version: %v", err)
	}

	// Migrate 2 kali.
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate 2: %v", err)
	}
	var uv2 int
	if err := db.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv2); err != nil {
		t.Fatalf("user_version 2: %v", err)
	}
	if uv1 != uv2 {
		t.Fatalf("user_version berubah: %d -> %d", uv1, uv2)
	}
	if uv2 != SchemaVersion {
		t.Fatalf("user_version = %d, ingin %d", uv2, SchemaVersion)
	}

	// Data bisnis tidak hilang dan seed tidak menimpa nilai admin.
	v, err := db.GetSettingString(ctx, "site.brand_name")
	if err != nil {
		t.Fatalf("get setting: %v", err)
	}
	if v != "R.NET WIFI UJI" {
		t.Fatalf("seed menimpa nilai admin: %q", v)
	}

	// Seed job_state 9 task (8 lama + nodara_cleanup).
	var n int
	if err := db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM job_state").Scan(&n); err != nil {
		t.Fatalf("count job_state: %v", err)
	}
	if n != 9 {
		t.Fatalf("job_state = %d baris, ingin 9", n)
	}

	// Semua 33 tabel ada (23 lama + 10 nodara).
	want := append(append([]string{}, v1Tables...), nodaraTables...)
	if len(want) != 33 {
		t.Fatalf("daftar tabel harus 33, dapat %d", len(want))
	}
	for _, tb := range want {
		var n int
		err := db.Read.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", tb).Scan(&n)
		if err != nil || n != 1 {
			t.Fatalf("tabel %s tidak ada", tb)
		}
	}
}

// Gerbang versi: database lebih baru dari binary ditolak (§11.3).
func TestMigrateVersiLebihBaruDitolak(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := db.Write.ExecContext(ctx, "PRAGMA user_version = 99"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	if err := db.Migrate(ctx); err == nil {
		t.Fatalf("migrate harus gagal karena database lebih baru dari binary")
	}
}

// tableColumns mengembalikan himpunan nama kolom sebuah tabel (PRAGMA table_info).
func tableColumns(t *testing.T, ctx context.Context, db *DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.Read.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info %s: %v", table, err)
		}
		out[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows table_info %s: %v", table, err)
	}
	return out
}

func mustHaveColumns(t *testing.T, cols map[string]bool, table string, want []string) {
	t.Helper()
	for _, c := range want {
		if !cols[c] {
			t.Fatalf("kolom %s.%s tidak ada setelah migrasi", table, c)
		}
	}
}

func TestMigrateFreshV2(t *testing.T) { // tetap nama lama; kini memverifikasi v3

	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var uv int
	if err := db.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if uv != 3 {
		t.Fatalf("user_version = %d, ingin 3", uv)
	}

	// Kolom v2 routers ada.
	rc := tableColumns(t, ctx, db, "routers")
	mustHaveColumns(t, rc, "routers", []string{
		"monitor_enabled", "monitor_username", "monitor_password_encrypted",
		"last_poll_at", "last_poll_ok_at", "last_poll_error"})

	// Kolom v2 customers ada.
	cc := tableColumns(t, ctx, db, "customers")
	mustHaveColumns(t, cc, "customers", []string{
		"odp_id", "wilayah", "wilayah_manual", "suffix", "alamat_auto",
		"latitude", "longitude", "point_updated_at", "point_updated_by",
		"monitor_enabled", "ikut_hitung", "secret_present", "secret_disabled",
		"secret_profile", "secret_comment", "secret_last_seen_at", "online",
		"last_ip", "last_caller_id", "last_online_at", "last_offline_at",
		"last_seen_at", "onu_serial", "onu_mac"})

	// Forward reference customers.odp_id → nodara_nodes bekerja: insert node
	// lalu customer dengan odp_id valid diterima, odp_id tidak valid ditolak.
	rid, err := CreateRouter(ctx, db, &Router{
		Name: "Router Uji", Host: "10.10.0.1", APIPort: 8728,
		APIUsername: "admin", APIPasswordEnc: "v1:uji",
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	nid, err := db.CreateNode(ctx, &NodaraNode{RouterID: rid, Type: "odp", Name: "ODP Uji"})
	if err != nil {
		t.Fatalf("create node: %v", err)
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if _, err := db.Write.ExecContext(ctx,
		`INSERT INTO customers(customer_code, full_name, odp_id, created_at, updated_at)
                 VALUES('PL-001', 'Pelanggan Uji', ?, ?, ?)`, nid, now, now); err != nil {
		t.Fatalf("insert customer odp_id valid harus diterima: %v", err)
	}
	if _, err := db.Write.ExecContext(ctx,
		`INSERT INTO customers(customer_code, full_name, odp_id, created_at, updated_at)
                 VALUES('PL-002', 'Pelanggan ODP Hilang', 999, ?, ?)`, now, now); err == nil {
		t.Fatalf("insert customer odp_id tidak valid harus ditolak FK")
	}
}

// v1DDL skema minimum database v1.1 (kolom persis v1.1) untuk test upgrade.
const v1DDL = `
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_by INTEGER REFERENCES users(id),
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS routers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  host TEXT NOT NULL,
  api_port INTEGER NOT NULL DEFAULT 8728 CHECK (api_port BETWEEN 1 AND 65535),
  api_username TEXT NOT NULL,
  api_password_encrypted TEXT NOT NULL,
  use_tls INTEGER NOT NULL DEFAULT 0 CHECK (use_tls IN (0,1)),
  tls_insecure INTEGER NOT NULL DEFAULT 0 CHECK (tls_insecure IN (0,1)),
  tls_pin_sha256 TEXT,
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_one_default
  ON routers(is_default) WHERE is_default = 1;
CREATE TABLE IF NOT EXISTS packages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL CHECK (service_type IN ('hotspot','pppoe')),
  price_idr INTEGER NOT NULL CHECK (price_idr > 0),
  duration_days INTEGER CHECK (duration_days IS NULL OR duration_days > 0),
  billing_period_months INTEGER CHECK (billing_period_months IS NULL OR billing_period_months > 0),
  profile_name TEXT NOT NULL DEFAULT '',
  rate_limit TEXT NOT NULL DEFAULT '',
  available_on_captive INTEGER NOT NULL DEFAULT 0 CHECK (available_on_captive IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_code TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pppoe_username TEXT UNIQUE,
  pppoe_password_encrypted TEXT,
  portal_password_hash TEXT,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','isolated','stopped')),
  billing_anchor_day INTEGER CHECK (billing_anchor_day BETWEEN 1 AND 31),
  paid_until TEXT,
  service_guaranteed_until TEXT,
  balance_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
  notes TEXT NOT NULL DEFAULT '',
  stopped_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_customers_status_paid_until
  ON customers(status, paid_until);
CREATE TABLE IF NOT EXISTS job_state (
  task_name TEXT PRIMARY KEY,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'never',
  next_run_at TEXT
);
`

// TestMigrateUpgradeV1KeV2: database v1.1 berisi data lama dinaikkan ke v2 tanpa
// kehilangan data; kolom baru bernilai default yang benar.
func TestMigrateUpgradeV1KeV2(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "upgrade.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if _, err := db.Write.ExecContext(ctx, v1DDL); err != nil {
		t.Fatalf("buat DDL v1: %v", err)
	}
	old := "2025-01-01 08:00:00"
	if _, err := db.Write.ExecContext(ctx, `
                INSERT INTO routers(name, host, api_port, api_username, api_password_encrypted, notes, created_at, updated_at)
                VALUES('RouterLama', '192.168.88.1', 8728, 'admin', 'v1:lama', 'catatan lama', ?, ?)`, old, old); err != nil {
		t.Fatalf("insert router lama: %v", err)
	}
	if _, err := db.Write.ExecContext(ctx, `
                INSERT INTO customers(customer_code, full_name, status, created_at, updated_at)
                VALUES('PL-LAMA', 'Pelanggan Lama', 'active', ?, ?)`, old, old); err != nil {
		t.Fatalf("insert customer lama: %v", err)
	}
	if _, err := db.Write.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
		t.Fatalf("set user_version 1: %v", err)
	}

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate upgrade: %v", err)
	}
	var uv int
	if err := db.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if uv != 3 {
		t.Fatalf("user_version = %d, ingin 3", uv)
	}

	// Kolom v2 ada setelah upgrade.
	rc := tableColumns(t, ctx, db, "routers")
	mustHaveColumns(t, rc, "routers", []string{
		"monitor_enabled", "monitor_username", "monitor_password_encrypted",
		"last_poll_at", "last_poll_ok_at", "last_poll_error"})
	cc := tableColumns(t, ctx, db, "customers")
	mustHaveColumns(t, cc, "customers", []string{
		"odp_id", "wilayah", "suffix", "online", "monitor_enabled",
		"ikut_hitung", "secret_present", "onu_serial", "onu_mac"})

	// Data lama utuh.
	var rname, rnotes string
	if err := db.Read.QueryRowContext(ctx, "SELECT name, notes FROM routers").Scan(&rname, &rnotes); err != nil {
		t.Fatalf("baca router lama: %v", err)
	}
	if rname != "RouterLama" || rnotes != "catatan lama" {
		t.Fatalf("data router lama rusak: %q / %q", rname, rnotes)
	}
	var cname, cstatus string
	if err := db.Read.QueryRowContext(ctx, "SELECT full_name, status FROM customers").Scan(&cname, &cstatus); err != nil {
		t.Fatalf("baca customer lama: %v", err)
	}
	if cname != "Pelanggan Lama" || cstatus != "active" {
		t.Fatalf("data customer lama rusak: %q / %q", cname, cstatus)
	}

	// Default kolom baru benar untuk baris lama.
	var mon int
	var pollErr string
	if err := db.Read.QueryRowContext(ctx,
		"SELECT monitor_enabled, last_poll_error FROM routers").Scan(&mon, &pollErr); err != nil {
		t.Fatalf("baca default router: %v", err)
	}
	if mon != 1 || pollErr != "" {
		t.Fatalf("default routers salah: monitor_enabled=%d last_poll_error=%q", mon, pollErr)
	}
	var monC, ikut, secretP, secretD, online int
	var odp any
	var wilayah, suffix, onuSerial, lastIP string
	if err := db.Read.QueryRowContext(ctx, `
                SELECT monitor_enabled, ikut_hitung, secret_present, secret_disabled, online,
                       odp_id, wilayah, suffix, onu_serial, last_ip
                FROM customers`).Scan(&monC, &ikut, &secretP, &secretD, &online, &odp, &wilayah, &suffix, &onuSerial, &lastIP); err != nil {
		t.Fatalf("baca default customer: %v", err)
	}
	if monC != 1 || ikut != 1 || secretP != 0 || secretD != 0 || online != 0 ||
		odp != nil || wilayah != "" || suffix != "" || onuSerial != "" || lastIP != "" {
		t.Fatalf("default customers salah: mon=%d ikut=%d secretP=%d secretD=%d online=%d odp=%v wil=%q suffix=%q onu=%q ip=%q",
			monC, ikut, secretP, secretD, online, odp, wilayah, suffix, onuSerial, lastIP)
	}

	// Migrate kedua tetap idempotent dan data tetap utuh.
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate ke-2 setelah upgrade: %v", err)
	}
	if err := db.Read.QueryRowContext(ctx, "SELECT name FROM routers").Scan(&rname); err != nil {
		t.Fatalf("baca router setelah migrate ke-2: %v", err)
	}
	if rname != "RouterLama" {
		t.Fatalf("data router hilang setelah migrate ke-2: %q", rname)
	}
}

// TestSeedNodara: seed settings dan job_state Modul 11 (§11.6).
func TestSeedNodara(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	want := map[string]string{
		"features.nodara":        "true",
		"features.nodara_notify": "false",
		"features.nodara_olt":    "false",
	}
	for k, v := range want {
		got, ok, err := db.GetSetting(ctx, k)
		if err != nil {
			t.Fatalf("get setting %s: %v", k, err)
		}
		if !ok {
			t.Fatalf("setting %s tidak di-seed", k)
		}
		if got != v {
			t.Fatalf("setting %s = %q, ingin %q", k, got, v)
		}
	}

	var status string
	if err := db.Read.QueryRowContext(ctx,
		"SELECT last_status FROM job_state WHERE task_name = 'nodara_cleanup'").Scan(&status); err != nil {
		t.Fatalf("job_state nodara_cleanup tidak ada: %v", err)
	}
	if status != "never" {
		t.Fatalf("job_state nodara_cleanup last_status = %q, ingin never", status)
	}
}
