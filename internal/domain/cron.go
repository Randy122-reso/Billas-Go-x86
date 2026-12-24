// domain/cron.go — 8 task cron §14.6: 2 pemicu, 1 pintu logika, dijaga job_state.
// Task yang belum waktunya tidak jalan; dobel pemicu tidak menjalankan task dobel.
package domain

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// CronTasks nama task resmi (kontrak §14.6) + 2 task Modul 11: dispatcher
// outbox notifikasi dan pembersihan event sesuai NODARA_EVENT_RETENTION_DAYS.
var CronTasks = []string{"invoices", "isolir", "vouchers", "order_expire",
	"invoice_expire", "backup", "logs", "captive_sessions",
	"nodara_notify", "nodara_purge_events"}

// CronDeps kumpulan service yang dibutuhkan task.
type CronDeps struct {
	DB        *store.DB
	Invoices  *InvoiceService
	Vouchers  *VoucherService
	Captive   *CaptiveService
	Backup    *BackupService
	QrisFixed *QrisFixedService
	// IsolirFn dipanggil task isolir (grace hari dari env).
	IsolirFn         func(ctx context.Context, graceDays int) (int, error)
	GraceIsolirDays  int
	QrisFixedEnabled bool
	// Modul 11 Nodara (dipakai bila service tersedia).
	NodaraDispatchFn func(ctx context.Context) (int, error)
	NodaraPurgeFn    func(ctx context.Context) (int64, error)
}

// RunTask menjalankan 1 task dengan claim job_state.
func RunTask(ctx context.Context, task string, d CronDeps, intervals map[string]int) (status string, count int, err error) {
	claimed, err := store.ClaimJob(ctx, d.DB, task, intervals[task])
	if err != nil {
		return "failed", 0, err
	}
	if !claimed {
		return "skipped", 0, nil
	}
	var runErr error
	switch task {
	case "invoices":
		count, runErr = d.Invoices.IssueDueInvoices(ctx, d.QrisFixedEnabled, d.QrisFixed.AssignSmallestTx)
		if runErr == nil {
			runErr = store.InsertAudit(ctx, d.DB, store.AuditEntry{
				ActorType: "system", Action: ActionCronRun,
				Entity: "job_state", EntityID: "invoices",
				DetailJSON: jsonObj(map[string]any{"issued": count}),
			})
		}
	case "isolir":
		count, runErr = d.IsolirFn(ctx, d.GraceIsolirDays)
	case "vouchers":
		count, runErr = d.Vouchers.RevokeDue(ctx)
	case "order_expire":
		var n int64
		n, runErr = store.ExpireDueOrders(ctx, d.DB)
		count = int(n)
	case "invoice_expire":
		var n int64
		n, runErr = d.Invoices.ExpireDueInvoices(ctx)
		count = int(n)
	case "backup":
		var path string
		path, runErr = d.Backup.CreateBackup(ctx)
		if runErr == nil {
			count = 1
			slog.Info("backup cron selesai", "path", path)
			runErr = d.Backup.CleanupOld(ctx)
		}
	case "logs":
		var n1, n2 int64
		n1, runErr = store.CleanRateLimits(ctx, d.DB, support.FormatTS(support.Now().AddDate(0, 0, -1)))
		if runErr == nil {
			n2, runErr = store.DeleteExpiredSessions(ctx, d.DB)
		}
		count = int(n1 + n2)
	case "captive_sessions":
		var n int64
		n, runErr = d.Captive.ExpireDue(ctx)
		count = int(n)
	case "nodara_notify":
		if d.NodaraDispatchFn != nil {
			count, runErr = d.NodaraDispatchFn(ctx)
		} else {
			runErr = fmt.Errorf("NodaraService tidak tersedia")
		}
	case "nodara_purge_events":
		if d.NodaraPurgeFn != nil {
			var n int64
			n, runErr = d.NodaraPurgeFn(ctx)
			count = int(n)
		} else {
			runErr = fmt.Errorf("NodaraService tidak tersedia")
		}
	default:
		runErr = fmt.Errorf("task cron tidak dikenal: %s", task)
	}
	if runErr != nil {
		_ = store.FinishJob(ctx, d.DB, task, "failed")
		return "failed", count, runErr
	}
	_ = store.FinishJob(ctx, d.DB, task, "ok")
	return "ok", count, nil
}

// RunAll menjalankan semua task yang waktunya tiba; task gagal tidak memblokir task lain.
func RunAll(ctx context.Context, d CronDeps, intervals map[string]int) []map[string]any {
	out := []map[string]any{}
	for _, task := range CronTasks {
		status, count, err := RunTask(ctx, task, d, intervals)
		if err != nil {
			slog.Error("cron task gagal", "task", task, "err", err)
		}
		out = append(out, map[string]any{"name": task, "status": status, "count": count})
	}
	return out
}
