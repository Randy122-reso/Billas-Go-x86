package store

import (
	"context"
	"database/sql"
	"errors"
)

// ==== payment_transactions ====

type PaymentTxn struct {
	ID          int64
	Provider    string
	MerchantRef string
	ProviderRef string
	OrderID     *int64
	InvoiceID   *int64
	CustomerID  *int64
	Amount      int64
	PaidAmount  *int64
	Status      string // pending|paid|expired|failed|mismatch|unmatched
	PaymentURL  string
	QRString    string
	ExpiresAt   *string
	PaidAt      *string
	CreatedAt   string
	UpdatedAt   string
}

const txnCols = `id, provider, merchant_ref, provider_ref, order_id, invoice_id, customer_id,
        amount, paid_amount, status, payment_url, qr_string, expires_at, paid_at, created_at, updated_at`

// TxnCols / ScanTxn dipakai domain.
const TxnCols = txnCols

func ScanTxn(sc interface{ Scan(...any) error }) (*PaymentTxn, error) { return scanTxn(sc) }

func scanTxn(sc interface{ Scan(...any) error }) (*PaymentTxn, error) {
	t := &PaymentTxn{}
	var order, inv, cust sql.NullInt64
	var paidAmt sql.NullInt64
	var expires, paidAt sql.NullString
	err := sc.Scan(&t.ID, &t.Provider, &t.MerchantRef, &t.ProviderRef, &order, &inv, &cust,
		&t.Amount, &paidAmt, &t.Status, &t.PaymentURL, &t.QRString, &expires, &paidAt,
		&t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if order.Valid {
		v := order.Int64
		t.OrderID = &v
	}
	if inv.Valid {
		v := inv.Int64
		t.InvoiceID = &v
	}
	if cust.Valid {
		v := cust.Int64
		t.CustomerID = &v
	}
	if paidAmt.Valid {
		v := paidAmt.Int64
		t.PaidAmount = &v
	}
	if expires.Valid && expires.String != "" {
		s := expires.String
		t.ExpiresAt = &s
	}
	if paidAt.Valid && paidAt.String != "" {
		s := paidAt.String
		t.PaidAt = &s
	}
	return t, nil
}

// InsertPaymentTxnTx membuat transaksi gateway; merchant_ref unik (§13).
func InsertPaymentTxnTx(ctx context.Context, tx *sql.Tx, t *PaymentTxn) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO payment_transactions(provider, merchant_ref, provider_ref, order_id, invoice_id, customer_id,
                        amount, status, payment_url, qr_string, expires_at, created_at, updated_at)
                VALUES(?, ?, '', ?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?)`,
		t.Provider, t.MerchantRef, nullIntPtr(t.OrderID), nullIntPtr(t.InvoiceID), nullIntPtr(t.CustomerID),
		t.Amount, t.PaymentURL, t.QRString, nullStrPtr(t.ExpiresAt), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func TxnByMerchantRef(ctx context.Context, d *DB, ref string) (*PaymentTxn, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+txnCols+" FROM payment_transactions WHERE merchant_ref=?", ref)
	t, err := scanTxn(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

// TxnByOrder mengambil transaksi terbaru milik order (poster QR halaman
// pembayaran wifi §15.2).
func TxnByOrder(ctx context.Context, d *DB, orderID int64) (*PaymentTxn, error) {
	row := d.Read.QueryRowContext(ctx,
		"SELECT "+txnCols+" FROM payment_transactions WHERE order_id=? ORDER BY id DESC LIMIT 1", orderID)
	t, err := scanTxn(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

// TxnByMerchantRefTx versi transaksi (pipeline webhook §14.5).
func TxnByMerchantRefTx(ctx context.Context, tx *sql.Tx, ref string) (*PaymentTxn, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+txnCols+" FROM payment_transactions WHERE merchant_ref=?", ref)
	t, err := scanTxn(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

func UpdateTxnStatusTx(ctx context.Context, tx *sql.Tx, id int64, status string, providerRef string, paidAmount *int64) error {
	_, err := tx.ExecContext(ctx, `
                UPDATE payment_transactions SET status=?, provider_ref=CASE WHEN ? <> '' THEN ? ELSE provider_ref END,
                        paid_amount=?, paid_at=CASE WHEN ?='paid' THEN ? ELSE paid_at END, updated_at=? WHERE id=?`,
		status, providerRef, providerRef, nullIntPtr(paidAmount), status, clockNow(), clockNow(), id)
	return err
}

func ListTxnProblem(ctx context.Context, d *DB, limit int) ([]*PaymentTxn, error) {
	rows, err := d.Read.QueryContext(ctx,
		"SELECT "+txnCols+" FROM payment_transactions WHERE status IN ('mismatch','unmatched') ORDER BY id DESC LIMIT ?",
		limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*PaymentTxn{}
	for rows.Next() {
		t, err := scanTxn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ==== webhook_events ====

type WebhookEvent struct {
	ID          int64
	Provider    string
	EventKey    string
	MerchantRef string
	Amount      *int64
	Status      string // received|processed|duplicate|mismatch|unmatched|simulated
	RawBodyHash string
	ProcessedAt *string
	CreatedAt   string
}

// InsertWebhookEventTx idempotency kunci (provider, event_key) §12.5-5:
// tabrakan unik berarti event dobel, handler menjawab 200 tanpa efek kedua.
func InsertWebhookEventTx(ctx context.Context, tx *sql.Tx, e *WebhookEvent) (int64, bool, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO webhook_events(provider, event_key, merchant_ref, amount, status, raw_body_hash, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(provider, event_key) DO NOTHING`,
		e.Provider, e.EventKey, e.MerchantRef, nullIntPtr(e.Amount), e.Status, e.RawBodyHash, now)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if n == 0 {
		return 0, true, nil // duplicate
	}
	id, err := res.LastInsertId()
	return id, false, err
}

func UpdateWebhookEventStatusTx(ctx context.Context, tx *sql.Tx, id int64, status string) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE webhook_events SET status=?, processed_at=? WHERE id=?", status, clockNow(), id)
	return err
}

func ListWebhookProblem(ctx context.Context, d *DB, limit int) ([]*WebhookEvent, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, provider, event_key, merchant_ref, amount, status, raw_body_hash, processed_at, created_at
                FROM webhook_events WHERE status IN ('mismatch','unmatched') ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*WebhookEvent{}
	for rows.Next() {
		var e WebhookEvent
		var amt sql.NullInt64
		var proc sql.NullString
		if err := rows.Scan(&e.ID, &e.Provider, &e.EventKey, &e.MerchantRef, &amt, &e.Status, &e.RawBodyHash, &proc, &e.CreatedAt); err != nil {
			return nil, err
		}
		if amt.Valid {
			v := amt.Int64
			e.Amount = &v
		}
		if proc.Valid {
			v := proc.String
			e.ProcessedAt = &v
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// ==== customer_payment_accounts ====

type PaymentAccount struct {
	ID            int64
	CustomerID    int64
	Provider      string
	AccountRef    string
	QrisUniqueRef *string
	IsActive      bool
	CreatedAt     string
	UpdatedAt     string
}

func GetPaymentAccount(ctx context.Context, d *DB, customerID int64, provider string) (*PaymentAccount, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, customer_id, provider, account_ref, qris_unique_ref, is_active, created_at, updated_at
                FROM customer_payment_accounts WHERE customer_id=? AND provider=?`, customerID, provider)
	a := &PaymentAccount{}
	var qr sql.NullString
	var active int
	err := row.Scan(&a.ID, &a.CustomerID, &a.Provider, &a.AccountRef, &qr, &active, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if qr.Valid && qr.String != "" {
		s := qr.String
		a.QrisUniqueRef = &s
	}
	a.IsActive = active == 1
	return a, nil
}

// GetOrCreateAccountTx idempotent: dipanggil 2 kali menghasilkan 1 baris (§4.2).
// Dijaga constraint UNIQUE(customer_id, provider) + transaksi, bukan cek-then-insert tanpa kunci.
func GetOrCreateAccountTx(ctx context.Context, tx *sql.Tx, customerID int64, provider, accountRef string) (int64, bool, error) {
	res, err := tx.ExecContext(ctx, `
                INSERT INTO customer_payment_accounts(customer_id, provider, account_ref, is_active, created_at, updated_at)
                VALUES(?, ?, ?, 1, ?, ?)
                ON CONFLICT(customer_id, provider) DO NOTHING`,
		customerID, provider, accountRef, clockNow(), clockNow())
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		row := tx.QueryRowContext(ctx,
			"SELECT id FROM customer_payment_accounts WHERE customer_id=? AND provider=?", customerID, provider)
		var id int64
		if err := row.Scan(&id); err != nil {
			return 0, false, err
		}
		return id, false, nil
	}
	id, err := res.LastInsertId()
	return id, true, err
}

func SetAccountQrisRef(ctx context.Context, d *DB, id int64, ref string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customer_payment_accounts SET qris_unique_ref=?, updated_at=? WHERE id=?", ref, clockNow(), id)
	return err
}

func DeactivateAccount(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customer_payment_accounts SET is_active=0, updated_at=? WHERE id=?", clockNow(), id)
	return err
}

func ListAccountsByCustomer(ctx context.Context, d *DB, customerID int64) ([]*PaymentAccount, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, customer_id, provider, account_ref, qris_unique_ref, is_active, created_at, updated_at
                FROM customer_payment_accounts WHERE customer_id=? ORDER BY id`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*PaymentAccount{}
	for rows.Next() {
		a := &PaymentAccount{}
		var qr sql.NullString
		var active int
		if err := rows.Scan(&a.ID, &a.CustomerID, &a.Provider, &a.AccountRef, &qr, &active, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if qr.Valid && qr.String != "" {
			s := qr.String
			a.QrisUniqueRef = &s
		}
		a.IsActive = active == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

// ==== customer_qris_codes ====

type QrisCode struct {
	ID              int64
	CustomerID      int64
	FixedCode       int64
	BaseAmount      int64
	PayableAmount   int64
	Status          string // active|quarantine|released
	QuarantineUntil *string
	CreatedAt       string
	UpdatedAt       string
}

// ActivePayables mengembalikan payable aktif semua pelanggan (anti-tabrakan §12.6).
func ActivePayables(ctx context.Context, d *DB) (map[int64]int64, error) {
	rows, err := d.Read.QueryContext(ctx,
		"SELECT customer_id, payable_amount FROM customer_qris_codes WHERE status='active'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var cid, amt int64
		if err := rows.Scan(&cid, &amt); err != nil {
			return nil, err
		}
		out[amt] = cid
	}
	return out, rows.Err()
}

// ActivePayablesTx versi transaksi (dipakai dalam assign + order acak).
func ActivePayablesTx(ctx context.Context, tx *sql.Tx) (map[int64]int64, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT payable_amount FROM customer_qris_codes WHERE status='active'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var amt int64
		if err := rows.Scan(&amt); err != nil {
			return nil, err
		}
		out[amt] = 1
	}
	return out, rows.Err()
}

// QuarantinedPayables: payable karantina yang belum lewat tidak boleh dipakai (§4.8).
func QuarantinedPayablesTx(ctx context.Context, tx *sql.Tx, today string) (map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT payable_amount FROM customer_qris_codes WHERE status='quarantine' AND quarantine_until >= ?", today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var amt int64
		if err := rows.Scan(&amt); err != nil {
			return nil, err
		}
		out[amt] = true
	}
	return out, rows.Err()
}

func GetQrisCodeByCustomer(ctx context.Context, d *DB, customerID int64) (*QrisCode, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, customer_id, fixed_code, base_amount, payable_amount, status, quarantine_until, created_at, updated_at
                FROM customer_qris_codes WHERE customer_id=? AND status='active' ORDER BY id DESC LIMIT 1`, customerID)
	return scanQrisCode(row)
}

// GetQrisCodeByCustomerTx versi transaksi (assign idempotent §12.6).
func GetQrisCodeByCustomerTx(ctx context.Context, tx *sql.Tx, customerID int64) (*QrisCode, error) {
	row := tx.QueryRowContext(ctx, `
                SELECT id, customer_id, fixed_code, base_amount, payable_amount, status, quarantine_until, created_at, updated_at
                FROM customer_qris_codes WHERE customer_id=? AND status='active' ORDER BY id DESC LIMIT 1`, customerID)
	return scanQrisCode(row)
}

// PendingOrderPayablesTx payable order pending aktif — bagian anti-tabrakan §12.6.
func PendingOrderPayablesTx(ctx context.Context, tx *sql.Tx) (map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT payable_amount FROM orders WHERE status='pending' AND expires_at > ?", clockNow())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var amt int64
		if err := rows.Scan(&amt); err != nil {
			return nil, err
		}
		out[amt] = true
	}
	return out, rows.Err()
}

func scanQrisCode(row *sql.Row) (*QrisCode, error) {
	q := &QrisCode{}
	var qU sql.NullString
	err := row.Scan(&q.ID, &q.CustomerID, &q.FixedCode, &q.BaseAmount, &q.PayableAmount, &q.Status, &qU, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if qU.Valid && qU.String != "" {
		s := qU.String
		q.QuarantineUntil = &s
	}
	return q, nil
}

// InsertQrisCodeTx menambah kode tetap aktif; UNIQUE(payable_amount) aktif menjaga anti-tabrakan.
func InsertQrisCodeTx(ctx context.Context, tx *sql.Tx, q *QrisCode) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO customer_qris_codes(customer_id, fixed_code, base_amount, payable_amount, status, created_at, updated_at)
                VALUES(?, ?, ?, ?, 'active', ?, ?)`,
		q.CustomerID, q.FixedCode, q.BaseAmount, q.PayableAmount, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// QuarantineQrisCodeTx mengkarantina baris aktif pelanggan (regenerate / berhenti).
func QuarantineQrisCodeTx(ctx context.Context, tx *sql.Tx, customerID int64, quarantineUntil string) error {
	_, err := tx.ExecContext(ctx, `
                UPDATE customer_qris_codes SET status='quarantine', quarantine_until=?, updated_at=?
                WHERE customer_id=? AND status='active'`, quarantineUntil, clockNow(), customerID)
	return err
}

// ==== manual_qris_payments ====

type ManualQrisPayment struct {
	ID          int64
	CustomerID  *int64
	InvoiceID   *int64
	Amount      int64
	PaidAt      *string
	Reference   string
	Status      string // claim|confirmed|rejected|unmatched
	ConfirmedBy *int64
	ConfirmedAt *string
	CreatedAt   string
	UpdatedAt   string
}

const manualQrisCols = `id, customer_id, invoice_id, amount, paid_at, reference, status, confirmed_by, confirmed_at, created_at, updated_at`

func scanManualQris(sc interface{ Scan(...any) error }) (*ManualQrisPayment, error) {
	m := &ManualQrisPayment{}
	var cust, inv sql.NullInt64
	var paidAt, confAt sql.NullString
	var confBy sql.NullInt64
	err := sc.Scan(&m.ID, &cust, &inv, &m.Amount, &paidAt, &m.Reference, &m.Status, &confBy, &confAt, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if cust.Valid {
		v := cust.Int64
		m.CustomerID = &v
	}
	if inv.Valid {
		v := inv.Int64
		m.InvoiceID = &v
	}
	if paidAt.Valid && paidAt.String != "" {
		s := paidAt.String
		m.PaidAt = &s
	}
	if confBy.Valid {
		v := confBy.Int64
		m.ConfirmedBy = &v
	}
	if confAt.Valid && confAt.String != "" {
		s := confAt.String
		m.ConfirmedAt = &s
	}
	return m, nil
}

func GetManualQris(ctx context.Context, d *DB, id int64) (*ManualQrisPayment, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+manualQrisCols+" FROM manual_qris_payments WHERE id=?", id)
	m, err := scanManualQris(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

// GetManualQrisTx versi transaksi (konfirmasi claim §4.8).
func GetManualQrisTx(ctx context.Context, tx *sql.Tx, id int64) (*ManualQrisPayment, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+manualQrisCols+" FROM manual_qris_payments WHERE id=?", id)
	m, err := scanManualQris(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

func ListManualQris(ctx context.Context, d *DB, statuses []string, limit int) ([]*ManualQrisPayment, error) {
	q := "SELECT " + manualQrisCols + " FROM manual_qris_payments WHERE 1=1"
	args := []any{}
	if len(statuses) > 0 {
		q += " AND status IN ("
		for i, s := range statuses {
			if i > 0 {
				q += ","
			}
			q += "?"
			args = append(args, s)
		}
		q += ")"
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ManualQrisPayment{}
	for rows.Next() {
		m, err := scanManualQris(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ConfirmClaimTx mengunci claim hanya jika masih 'claim' — konfirmasi kedua tidak
// memajukan tempo 2 kali (§4.8, §12.5-7). Mengembalikan false jika bukan claim.
func ConfirmClaimTx(ctx context.Context, tx *sql.Tx, id int64, adminID int64) (bool, error) {
	res, err := tx.ExecContext(ctx,
		"UPDATE manual_qris_payments SET status='confirmed', confirmed_by=?, confirmed_at=?, updated_at=? WHERE id=? AND status='claim'",
		adminID, clockNow(), clockNow(), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// RejectClaimTx menolak claim berstatus 'claim' atau 'unmatched' (nominal salah
// wajib ditolak §4.8/§12.5-7). Mengembalikan false jika status bukan keduanya —
// pemanggil wajib error, bukan diam-diam menulis audit tanpa efek.
func RejectClaimTx(ctx context.Context, tx *sql.Tx, id int64, adminID int64) (bool, error) {
	res, err := tx.ExecContext(ctx,
		"UPDATE manual_qris_payments SET status='rejected', confirmed_by=?, confirmed_at=?, updated_at=? WHERE id=? AND status IN ('claim','unmatched')",
		adminID, clockNow(), clockNow(), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func InsertManualQrisTx(ctx context.Context, tx *sql.Tx, m *ManualQrisPayment) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO manual_qris_payments(customer_id, invoice_id, amount, paid_at, reference, status, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		nullIntPtr(m.CustomerID), nullIntPtr(m.InvoiceID), m.Amount, nullStrPtr(m.PaidAt),
		m.Reference, m.Status, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ==== captive_portal_sessions ====

type CaptiveSession struct {
	ID        int64
	RouterID  *int64
	SSID      string
	ClientIP  string
	ClientMAC string
	TokenHash string
	OrderID   *int64
	Status    string // pending|ordered|paid|expired
	ExpiresAt string
	CreatedAt string
	UpdatedAt string
}

func CreateCaptiveSession(ctx context.Context, d *DB, s *CaptiveSession) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO captive_portal_sessions(router_id, ssid, client_ip, client_mac, session_token_hash, status, expires_at, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, 'pending', ?, ?, ?)`,
		nullIntPtr(s.RouterID), s.SSID, s.ClientIP, s.ClientMAC, s.TokenHash, s.ExpiresAt, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func CaptiveSessionByTokenHash(ctx context.Context, d *DB, hash string) (*CaptiveSession, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, router_id, ssid, client_ip, client_mac, session_token_hash, order_id, status, expires_at, created_at, updated_at
                FROM captive_portal_sessions WHERE session_token_hash=?`, hash)
	s := &CaptiveSession{}
	var rtr, order sql.NullInt64
	err := row.Scan(&s.ID, &rtr, &s.SSID, &s.ClientIP, &s.ClientMAC, &s.TokenHash, &order, &s.Status, &s.ExpiresAt, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rtr.Valid {
		v := rtr.Int64
		s.RouterID = &v
	}
	if order.Valid {
		v := order.Int64
		s.OrderID = &v
	}
	return s, nil
}

func UpdateCaptiveSessionStatusTx(ctx context.Context, tx *sql.Tx, id int64, status string, orderID int64) error {
	_, err := tx.ExecContext(ctx, `
                UPDATE captive_portal_sessions SET status=?, order_id=CASE WHEN ? > 0 THEN ? ELSE order_id END, updated_at=? WHERE id=?`,
		status, orderID, orderID, clockNow(), id)
	return err
}

// UpdateCaptiveSessionStatus versi non-transaksi (handler captive).
func UpdateCaptiveSessionStatus(ctx context.Context, d *DB, id int64, status string, orderID int64) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE captive_portal_sessions SET status=?, order_id=CASE WHEN ? > 0 THEN ? ELSE order_id END, updated_at=? WHERE id=?`,
		status, orderID, orderID, clockNow(), id)
	return err
}

// ExpireDueCaptiveSessions cron captive_sessions (§14.6).
func ExpireDueCaptiveSessions(ctx context.Context, d *DB) (int64, error) {
	res, err := d.Write.ExecContext(ctx,
		"UPDATE captive_portal_sessions SET status='expired', updated_at=? WHERE status IN ('pending','ordered') AND expires_at <= ?",
		clockNow(), clockNow())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func ListCaptiveSessions(ctx context.Context, d *DB, limit, offset int) ([]map[string]any, error) {
	rows, err := d.Read.QueryContext(ctx, `
                SELECT id, router_id, ssid, client_ip, client_mac, order_id, status, expires_at, created_at, updated_at
                FROM captive_portal_sessions ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMaps(rows, 10)
}

// CountPendingByMAC batas pending order per MAC (§4.5).
func CountPendingByMAC(ctx context.Context, d *DB, mac string) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM captive_portal_sessions
                WHERE client_mac=? AND status IN ('pending','ordered') AND expires_at > ?`,
		mac, clockNow()).Scan(&n)
	return n, err
}
