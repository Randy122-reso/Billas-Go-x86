// migrate_test.go — idempotensi §11.3/§18.2: jalankan migrate 2 kali menghasilkan
// skema yang sama dan tidak mengubah data bisnis.
package store

import (
        "context"
        "path/filepath"
        "testing"

        _ "modernc.org/sqlite" // driver sqlite untuk test
)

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

        // Data bisnis tidak hilang dan seed tidak menimpa nilai admin.
        v, err := db.GetSettingString(ctx, "site.brand_name")
        if err != nil {
                t.Fatalf("get setting: %v", err)
        }
        if v != "R.NET WIFI UJI" {
                t.Fatalf("seed menimpa nilai admin: %q", v)
        }

        // Seed job_state 8 task.
        var n int
        if err := db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM job_state").Scan(&n); err != nil {
                t.Fatalf("count job_state: %v", err)
        }
        if n != 8 {
                t.Fatalf("job_state = %d baris, ingin 8", n)
        }

        // Semua 23 tabel ada.
        want := []string{"settings", "users", "routers", "packages", "customers", "invoices",
                "orders", "vouchers", "customer_payment_accounts", "payment_transactions",
                "webhook_events", "captive_portal_sessions", "customer_qris_codes",
                "manual_qris_payments", "simulator_runs", "api_tester_runs", "burst_presets",
                "burst_journal", "retry_queue", "sessions", "rate_limits", "job_state", "audit_trail"}
        if len(want) != 23 {
                t.Fatalf("daftar tabel harus 23, dapat %d", len(want))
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
