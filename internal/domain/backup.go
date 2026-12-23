// domain/backup.go — backup database cara aman WAL: checkpoint, lalu VACUUM INTO
// (§11.5). Nama file billas-<YYYYMMDD-HHMMSS>.db di /data/backups/.
package domain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// BackupService backup + restore helper.
type BackupService struct {
	db        *store.DB
	backupDir string
	keepDays  int
	keepMin   int
}

func NewBackupService(db *store.DB, backupDir string) *BackupService {
	return &BackupService{db: db, backupDir: backupDir, keepDays: 30, keepMin: 7}
}

// CreateBackup checkpoint + VACUUM INTO. Copy file mentah saat WAL aktif dilarang.
func (b *BackupService) CreateBackup(ctx context.Context) (string, error) {
	if err := os.MkdirAll(b.backupDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("billas-%s.db", support.Now().Format("20060102-150405"))
	dest := filepath.Join(b.backupDir, name)
	if err := b.db.CheckpointTruncate(ctx); err != nil {
		return "", fmt.Errorf("wal_checkpoint: %w", err)
	}
	if _, err := b.db.Write.ExecContext(ctx, fmt.Sprintf("VACUUM INTO %s", quoteSQLPath(dest))); err != nil {
		return "", fmt.Errorf("vacuum into: %w", err)
	}
	if err := store.InsertAudit(ctx, b.db, store.AuditEntry{
		ActorType: "system", Action: ActionBackupCreate,
		Entity: "backup", EntityID: name,
	}); err != nil {
		return dest, err
	}
	return dest, nil
}

func quoteSQLPath(p string) string {
	return "'" + strings.ReplaceAll(p, "'", "''") + "'"
}

// CleanupOld hapus backup lebih tua dari 30 hari, sisakan minimal 7 file terakhir (§11.5).
func (b *BackupService) CleanupOld(ctx context.Context) error {
	entries, err := filepath.Glob(filepath.Join(b.backupDir, "billas-*.db"))
	if err != nil {
		return err
	}
	sort.Strings(entries) // nama timestamp: urut = terlama dulu
	cutoff := support.Now().AddDate(0, 0, -b.keepDays).Format("20060102")
	removed := 0
	for _, f := range entries {
		base := filepath.Base(f) // billas-YYYYMMDD-HHMMSS.db
		if len(base) < 22 {
			continue
		}
		datePart := base[7:15]
		if datePart < cutoff {
			// jaga minimal 7 file terakhir
			if len(entries)-removed <= b.keepMin {
				break
			}
			if err := os.Remove(f); err == nil {
				removed++
			}
		}
	}
	return nil
}
