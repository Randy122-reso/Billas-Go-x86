package store

import (
        "context"
        "database/sql"
        "embed"
        "fmt"
        "log/slog"
)

//go:embed schema.sql
var schemaFS embed.FS

// SchemaVersion dikenal binary ini. Jika user_version database lebih besar,
// boot gagal: binary lama tidak boleh menulis database skema lebih baru (§11.3).
const SchemaVersion = 1

// Migrate menjalankan DDL §11.2 idempotent, mengisi seed §11.6, lalu menyetel
// PRAGMA user_version = 1. Menjalankan 2 kali menghasilkan skema yang sama.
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
        if err := d.WithTx(ctx, func(tx *sql.Tx) error {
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
                return err
        }
        slog.Info("migrate selesai", "user_version", SchemaVersion)
        return nil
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
        tasks := []string{"invoices", "isolir", "vouchers", "order_expire", "invoice_expire", "backup", "logs", "captive_sessions"}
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
