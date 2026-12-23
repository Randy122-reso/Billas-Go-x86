// Package store membuka SQLite dengan pragma §8.2 dan pool tulis serial (§11.4).
package store

import (
        "context"
        "database/sql"
        "fmt"
        "os"
        "path/filepath"

        // Driver pure Go §8.2: CGO_ENABLED=0 tetap bersih di image scratch.
        _ "modernc.org/sqlite"
)

// DSN normatif §8.2 — nilai pragma adalah keputusan v1.1, bukan contoh.
const dsnPragma = "_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_pragma=journal_size_limit(67108864)"

// DB pembungkus dua pool: tulis serial (1 koneksi), baca bebas (WAL).
type DB struct {
        Write *sql.DB
        Read  *sql.DB
        path  string
}

// TX alias transaksi untuk domain.
type TX = sql.Tx

// Open membuka (dan bila perlu membuat) file database.
func Open(path string) (*DB, error) {
        if dir := filepath.Dir(path); dir != "" && dir != "." {
                if err := os.MkdirAll(dir, 0o755); err != nil {
                        return nil, fmt.Errorf("buat folder database: %w", err)
                }
        }
        w, err := sql.Open("sqlite", fmt.Sprintf("file:%s?%s", path, dsnPragma))
        if err != nil {
                return nil, fmt.Errorf("buka database tulis: %w", err)
        }
        w.SetMaxOpenConns(1) // tulis serial §11.4
        w.SetMaxIdleConns(1)

        r, err := sql.Open("sqlite", fmt.Sprintf("file:%s?%s", path, dsnPragma))
        if err != nil {
                w.Close()
                return nil, fmt.Errorf("buka database baca: %w", err)
        }
        r.SetMaxOpenConns(4)
        r.SetMaxIdleConns(4)

        if err := w.Ping(); err != nil {
                w.Close()
                r.Close()
                return nil, fmt.Errorf("ping database: %w", err)
        }
        return &DB{Write: w, Read: r, path: path}, nil
}

// Close menutup kedua pool.
func (d *DB) Close() error {
        e1 := d.Read.Close()
        e2 := d.Write.Close()
        if e1 != nil {
                return e1
        }
        return e2
}

// WithTx menjalankan fn dalam 1 transaksi tulis. Gagal di tengah = rollback penuh (§11.4).
func (d *DB) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
        tx, err := d.Write.BeginTx(ctx, nil)
        if err != nil {
                return err
        }
        if err := fn(tx); err != nil {
                _ = tx.Rollback()
                return err
        }
        return tx.Commit()
}

// CreateInTx variant WithTx yang mengembalikan nilai dari dalam transaksi.
func CreateInTx[T any](d *DB, fn func(tx *sql.Tx) (T, error)) (T, error) {
        var zero T
        tx, err := d.Write.BeginTx(context.Background(), nil)
        if err != nil {
                return zero, err
        }
        v, err := fn(tx)
        if err != nil {
                _ = tx.Rollback()
                return zero, err
        }
        if err := tx.Commit(); err != nil {
                return zero, err
        }
        return v, nil
}

// Path lokasi file database.
func (d *DB) Path() string { return d.path }

// CheckpointTruncate melakukan wal_checkpoint(TRUNCATE) sebelum backup (§11.5).
func (d *DB) CheckpointTruncate(ctx context.Context) error {
        _, err := d.Write.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
        return err
}
