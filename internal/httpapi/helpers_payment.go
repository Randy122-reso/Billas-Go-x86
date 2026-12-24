// helpers_payment.go — helper pembayaran, cron deps, QR data URI.
package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

func qrisWithAmount(payload string, amount int64) (string, error) {
	return qris.WithAmount(payload, amount)
}

// qrDataURI PNG data URI via skip2/go-qrcode (§8.1).
func (s *Server) qrDataURI(payload string) (string, error) {
	if payload == "" {
		return "", errors.New("payload QR kosong")
	}
	return webQRDataURI(payload)
}

func mustReadBody(r *http.Request) []byte {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	return b
}

// cronIntervals interval per task dari env (§10).
func (s *Server) cronIntervals() map[string]int {
	return map[string]int{
		"invoices":            s.cfg.CronIntervalInvoices,
		"isolir":              s.cfg.CronIntervalIsolir,
		"vouchers":            s.cfg.CronIntervalVouchers,
		"order_expire":        s.cfg.CronIntervalOrderExpire,
		"invoice_expire":      s.cfg.CronIntervalInvoiceExpire,
		"backup":              s.cfg.CronIntervalBackup,
		"logs":                s.cfg.CronIntervalLogs,
		"captive_sessions":    s.cfg.CronIntervalCaptiveSessions,
		"nodara_notify":       60,
		"nodara_purge_events": 86400,
	}
}

// cronDeps kumpulan service untuk RunAll.
func (s *Server) cronDeps() domain.CronDeps {
	d := domain.CronDeps{
		DB:               s.db,
		Invoices:         s.invoices,
		Vouchers:         s.vouchers,
		Captive:          s.captive,
		Backup:           s.backup,
		QrisFixed:        s.qrisFixed,
		IsolirFn:         s.invoices.IsolirDue,
		GraceIsolirDays:  s.cfg.CronGraceIsolirDays,
		QrisFixedEnabled: s.resolver.FixedCodeEnabled() && s.cfg.PPPoEEnabled,
	}
	if s.nodara != nil {
		d.NodaraDispatchFn = s.nodara.DispatchOutbox
		d.NodaraPurgeFn = s.nodara.PurgeOldEvents
	}
	return d
}

// RunTaskOnce dipakai subcommand cron-run: menjalankan semua task due sekali.
func (s *Server) RunTaskOnce(ctx context.Context) []map[string]any {
	return domain.RunAll(ctx, s.cronDeps(), s.cronIntervals())
}

// ResolveOrder untuk handler lain.
func (s *Server) ResolveOrder(ctx context.Context, token string) (*store.Order, error) {
	return store.GetOrderByToken(ctx, s.db, token)
}

var _ = time.Now
