// domain/analytics.go — agregasi dashboard §12.8 dan export CSV §12.8
// (BOM UTF-8, prefix apostrof anti formula injection).
package domain

import (
	"context"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// AnalyticsService dashboard.
type AnalyticsService struct {
	db *store.DB
}

func NewAnalyticsService(db *store.DB) *AnalyticsService { return &AnalyticsService{db: db} }

// Summary angka dashboard (query agregasi, bukan hitung di template).
type Summary struct {
	RevenueToday       int64
	Revenue7Days       int64
	Revenue30Days      int64
	CustomersActive    int64
	CustomersIsolated  int64
	CustomersStopped   int64
	InvoicesUnpaid     int64
	InvoicesOverdue    int64
	VouchersActive     int64
	OrdersCaptiveToday int64
	ClaimsPending      int64
	RetryFailed        int64
	BurstApplyFailed7d int64
}

func (s *AnalyticsService) Summarize(ctx context.Context) (*Summary, error) {
	out := &Summary{}
	queries := []struct {
		q    string
		dest *int64
		args []any
	}{
		{"SELECT COALESCE(SUM(payable_amount),0) FROM invoices WHERE status='paid' AND paid_at >= ?", &out.RevenueToday, []any{support.Now().Format("2006-01-02") + " 00:00:00"}},
		{"SELECT COALESCE(SUM(payable_amount),0) FROM invoices WHERE status='paid' AND paid_at >= ?", &out.Revenue7Days, []any{support.FormatTS(support.Now().AddDate(0, 0, -7))}},
		{"SELECT COALESCE(SUM(payable_amount),0) FROM invoices WHERE status='paid' AND paid_at >= ?", &out.Revenue30Days, []any{support.FormatTS(support.Now().AddDate(0, 0, -30))}},
		{"SELECT COUNT(*) FROM customers WHERE status='active'", &out.CustomersActive, nil},
		{"SELECT COUNT(*) FROM customers WHERE status='isolated'", &out.CustomersIsolated, nil},
		{"SELECT COUNT(*) FROM customers WHERE status='stopped'", &out.CustomersStopped, nil},
		{"SELECT COUNT(*) FROM invoices WHERE status='unpaid'", &out.InvoicesUnpaid, nil},
		{"SELECT COUNT(*) FROM invoices WHERE status='unpaid' AND due_at IS NOT NULL AND due_at <= ?", &out.InvoicesOverdue, []any{support.FormatTS(support.Now())}},
		{"SELECT COUNT(*) FROM vouchers WHERE revoked_at IS NULL AND expires_at > ?", &out.VouchersActive, []any{support.FormatTS(support.Now())}},
		{"SELECT COUNT(*) FROM orders WHERE source='captive_portal' AND created_at >= ?", &out.OrdersCaptiveToday, []any{support.Now().Format("2006-01-02") + " 00:00:00"}},
		{"SELECT COUNT(*) FROM manual_qris_payments WHERE status='claim'", &out.ClaimsPending, nil},
		{"SELECT COUNT(*) FROM retry_queue WHERE status='dead'", &out.RetryFailed, nil},
		{"SELECT COUNT(*) FROM burst_journal WHERE kind='apply' AND status='failed' AND created_at >= ?", &out.BurstApplyFailed7d, []any{support.FormatTS(support.Now().AddDate(0, 0, -7))}},
	}
	for _, q := range queries {
		row := s.db.Read.QueryRowContext(ctx, q.q, q.args...)
		if err := row.Scan(q.dest); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CSV kolom persis §12.8.
const csvHeader = "tanggal,jenis,referensi,pelanggan,paket,base_amount,unique_code,payable_amount,paid_amount,metode,provider,status"

// ExportCSV menghasilkan isi CSV untuk rentang tanggal.
func (s *AnalyticsService) ExportCSV(ctx context.Context, from, to string) ([]byte, error) {
	type row12 [12]string
	var rows []row12
	appendRows := func(q string, args []any) error {
		r, err := s.db.Read.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var out row12
			ptrs := make([]any, 12)
			for i := range ptrs {
				ptrs[i] = new(string)
			}
			if err := r.Scan(ptrs...); err != nil {
				return err
			}
			for i := range ptrs {
				out[i] = *(ptrs[i].(*string))
			}
			rows = append(rows, out)
		}
		return r.Err()
	}
	end := to + " 23:59:59"
	err := appendRows(`
                SELECT COALESCE(SUBSTR(i.created_at,1,10),''), 'invoice', i.invoice_number,
                        COALESCE(c.full_name,''), COALESCE(p.name,''),
                        CAST(i.base_amount AS TEXT), CAST(i.unique_code AS TEXT), CAST(i.payable_amount AS TEXT), CAST(i.paid_amount AS TEXT),
                        'qris_static', 'invoice', i.status
                FROM invoices i
                LEFT JOIN customers c ON c.id = i.customer_id
                LEFT JOIN packages p ON p.id = i.package_id
                WHERE i.created_at >= ? AND i.created_at <= ?
                ORDER BY i.created_at`, []any{from + " 00:00:00", end})
	if err != nil {
		return nil, err
	}
	err = appendRows(`
                SELECT COALESCE(SUBSTR(o.created_at,1,10),''), 'order', o.public_token, COALESCE(c.full_name,''), COALESCE(p.name,''),
                        CAST(o.base_amount AS TEXT), CAST(o.unique_code AS TEXT), CAST(o.payable_amount AS TEXT),
                        CASE WHEN o.status='paid' THEN CAST(o.payable_amount AS TEXT) ELSE '0' END,
                        'hotspot', COALESCE((SELECT provider FROM payment_transactions t WHERE t.order_id=o.id LIMIT 1),''), o.status
                FROM orders o
                LEFT JOIN customers c ON c.id = o.customer_id
                LEFT JOIN packages p ON p.id = o.package_id
                WHERE o.created_at >= ? AND o.created_at <= ?`, []any{from + " 00:00:00", end})
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	b.WriteString("\uFEFF") // BOM UTF-8 supaya Excel membaca benar
	b.WriteString(csvHeader + "\n")
	for _, row := range rows {
		fields := make([]string, 0, 12)
		for _, sv := range row {
			// Nilai yang diawali = + - @ di-prefix apostrof (anti formula injection).
			if len(sv) > 0 && (sv[0] == '=' || sv[0] == '+' || sv[0] == '-' || sv[0] == '@') {
				sv = "'" + sv
			}
			sv = strings.ReplaceAll(sv, "\"", "\"\"")
			if strings.ContainsAny(sv, ",\"\n") {
				sv = "\"" + sv + "\""
			}
			fields = append(fields, sv)
		}
		b.WriteString(strings.Join(fields, ",") + "\n")
	}
	return []byte(b.String()), nil
}
