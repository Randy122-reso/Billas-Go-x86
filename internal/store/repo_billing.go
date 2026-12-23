package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

func clockNowPlus(sec int) string {
	return support.FormatTS(support.Now().Add(time.Duration(sec) * time.Second))
}

// scanMaps generik untuk list sederhana.
func scanMaps(rows *sql.Rows, cols int) ([]map[string]any, error) {
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, cols)
		ptrs := make([]any, cols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		names, _ := rows.Columns()
		for i, n := range names {
			if v, ok := vals[i].([]byte); ok {
				m[n] = string(v)
			} else {
				m[n] = vals[i]
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ==== packages ====

type Package struct {
	ID                  int64
	Code                string
	Name                string
	ServiceType         string // hotspot|pppoe
	PriceIDR            int64
	DurationDays        *int64 // hotspot
	BillingPeriodMonths *int64 // pppoe
	ProfileName         string
	RateLimit           string
	AvailableOnCaptive  bool
	IsActive            bool
	SortOrder           int
	Description         string
	CreatedAt           string
	UpdatedAt           string
}

func CreatePackage(ctx context.Context, d *DB, p *Package) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO packages(code, name, service_type, price_idr, duration_days, billing_period_months,
                        profile_name, rate_limit, available_on_captive, is_active, sort_order, description, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		p.Code, p.Name, p.ServiceType, p.PriceIDR, nullInt(p.DurationDays), nullInt(p.BillingPeriodMonths),
		p.ProfileName, p.RateLimit, boolInt(p.AvailableOnCaptive), p.SortOrder, p.Description, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdatePackage(ctx context.Context, d *DB, p *Package) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE packages SET code=?, name=?, service_type=?, price_idr=?, duration_days=?, billing_period_months=?,
                        profile_name=?, rate_limit=?, available_on_captive=?, sort_order=?, description=?, updated_at=?
                WHERE id=?`,
		p.Code, p.Name, p.ServiceType, p.PriceIDR, nullInt(p.DurationDays), nullInt(p.BillingPeriodMonths),
		p.ProfileName, p.RateLimit, boolInt(p.AvailableOnCaptive), p.SortOrder, p.Description, clockNow(), p.ID)
	return err
}

func DeactivatePackage(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx, "UPDATE packages SET is_active=0, updated_at=? WHERE id=?", clockNow(), id)
	return err
}

const packageCols = `id, code, name, service_type, price_idr, duration_days, billing_period_months,
        profile_name, rate_limit, available_on_captive, is_active, sort_order, description, created_at, updated_at`

// PackageCols / ScanPackage dipakai domain.
const PackageCols = packageCols

func ScanPackage(sc interface{ Scan(...any) error }) (*Package, error) { return scanPackage(sc) }

func scanPackage(sc interface{ Scan(...any) error }) (*Package, error) {
	p := &Package{}
	var dur, bpm sql.NullInt64
	var active, captive int
	err := sc.Scan(&p.ID, &p.Code, &p.Name, &p.ServiceType, &p.PriceIDR, &dur, &bpm,
		&p.ProfileName, &p.RateLimit, &captive, &active, &p.SortOrder, &p.Description, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if dur.Valid {
		v := dur.Int64
		p.DurationDays = &v
	}
	if bpm.Valid {
		v := bpm.Int64
		p.BillingPeriodMonths = &v
	}
	p.AvailableOnCaptive = captive == 1
	p.IsActive = active == 1
	return p, nil
}

func GetPackage(ctx context.Context, d *DB, id int64) (*Package, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+packageCols+" FROM packages WHERE id = ?", id)
	p, err := scanPackage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func ListPackages(ctx context.Context, d *DB, onlyActive bool) ([]*Package, error) {
	q := "SELECT " + packageCols + " FROM packages"
	if onlyActive {
		q += " WHERE is_active = 1"
	}
	q += " ORDER BY sort_order, id"
	rows, err := d.Read.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Package{}
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanPackageRows(rows *sql.Rows) ([]*Package, error) {
	out := []*Package{}
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ==== customers ====

type Customer struct {
	ID                     int64
	CustomerCode           string
	FullName               string
	Phone                  string
	Email                  string
	Address                string
	PPPoEUsername          *string
	PPPoEPassEnc           *string
	PortalPassHash         *string
	PackageID              *int64
	RouterID               *int64
	Status                 string // active|isolated|stopped
	AnchorDay              *int64
	PaidUntil              *string
	ServiceGuaranteedUntil *string
	BalanceIDR             int64
	Notes                  string
	StoppedAt              *string
	CreatedAt              string
	UpdatedAt              string
}

const customerCols = `id, customer_code, full_name, phone, email, address, pppoe_username, pppoe_password_encrypted,
        portal_password_hash, package_id, router_id, status, billing_anchor_day, paid_until,
        service_guaranteed_until, balance_idr, notes, stopped_at, created_at, updated_at`

// CustomerCols dipakai domain untuk query lintas transaksi (SELECT tanpa FROM).
const CustomerCols = customerCols

// ScanCustomer dipakai domain untuk scan hasil query sendiri.
func ScanCustomer(sc interface{ Scan(...any) error }) (*Customer, error) { return scanCustomer(sc) }

func scanCustomer(sc interface{ Scan(...any) error }) (*Customer, error) {
	c := &Customer{}
	var pppoeU sql.NullString
	var pppoeP sql.NullString
	var portal sql.NullString
	var pkg, rtr, anchor sql.NullInt64
	var paid, guar sql.NullString
	var stopped sql.NullString
	err := sc.Scan(&c.ID, &c.CustomerCode, &c.FullName, &c.Phone, &c.Email, &c.Address,
		&pppoeU, &pppoeP, &portal, &pkg, &rtr, &c.Status, &anchor, &paid, &guar,
		&c.BalanceIDR, &c.Notes, &stopped, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if pppoeU.Valid && pppoeU.String != "" {
		s := pppoeU.String
		c.PPPoEUsername = &s
	}
	if pppoeP.Valid && pppoeP.String != "" {
		s := pppoeP.String
		c.PPPoEPassEnc = &s
	}
	if portal.Valid && portal.String != "" {
		s := portal.String
		c.PortalPassHash = &s
	}
	if pkg.Valid {
		v := pkg.Int64
		c.PackageID = &v
	}
	if rtr.Valid {
		v := rtr.Int64
		c.RouterID = &v
	}
	if anchor.Valid {
		v := anchor.Int64
		c.AnchorDay = &v
	}
	if paid.Valid && paid.String != "" {
		s := paid.String
		c.PaidUntil = &s
	}
	if guar.Valid && guar.String != "" {
		s := guar.String
		c.ServiceGuaranteedUntil = &s
	}
	if stopped.Valid && stopped.String != "" {
		s := stopped.String
		c.StoppedAt = &s
	}
	return c, nil
}

func CreateCustomer(ctx context.Context, d *DB, c *Customer) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO customers(customer_code, full_name, phone, email, address, pppoe_username, pppoe_password_encrypted,
                        portal_password_hash, package_id, router_id, status, billing_anchor_day, paid_until,
                        service_guaranteed_until, balance_idr, notes, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		c.CustomerCode, c.FullName, c.Phone, c.Email, c.Address,
		nullStrPtr(c.PPPoEUsername), nullStrPtr(c.PPPoEPassEnc), nullStrPtr(c.PortalPassHash),
		nullIntPtr(c.PackageID), nullIntPtr(c.RouterID), c.Status, nullIntPtr(c.AnchorDay),
		nullStrPtr(c.PaidUntil), nullStrPtr(c.ServiceGuaranteedUntil), c.Notes, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateCustomer(ctx context.Context, d *DB, c *Customer) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE customers SET customer_code=?, full_name=?, phone=?, email=?, address=?, pppoe_username=?,
                        pppoe_password_encrypted=?, package_id=?, router_id=?, status=?, billing_anchor_day=?,
                        notes=?, updated_at=? WHERE id=?`,
		c.CustomerCode, c.FullName, c.Phone, c.Email, c.Address, nullStrPtr(c.PPPoEUsername),
		nullStrPtr(c.PPPoEPassEnc), nullIntPtr(c.PackageID), nullIntPtr(c.RouterID), c.Status,
		nullIntPtr(c.AnchorDay), c.Notes, clockNow(), c.ID)
	return err
}

func StopCustomer(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customers SET status='stopped', stopped_at=?, updated_at=? WHERE id=?",
		clockNow(), clockNow(), id)
	return err
}

func SetCustomerPortalPassword(ctx context.Context, d *DB, id int64, hash string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customers SET portal_password_hash=?, updated_at=? WHERE id=?", hash, clockNow(), id)
	return err
}

// UpdateCustomerIsolation mengubah status isolir dalam transaksi (dipakai cron isolir).
func UpdateCustomerStatusTx(ctx context.Context, tx *sql.Tx, id int64, status string) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE customers SET status=?, updated_at=? WHERE id=?", status, clockNow(), id)
	return err
}

func AdjustBalanceTx(ctx context.Context, tx *sql.Tx, id int64, delta int64) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE customers SET balance_idr = balance_idr + ?, updated_at=? WHERE id=? AND balance_idr + ? >= 0",
		delta, clockNow(), id, delta)
	return err
}

func GetCustomer(ctx context.Context, d *DB, id int64) (*Customer, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+customerCols+" FROM customers WHERE id=?", id)
	c, err := scanCustomer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func CustomerByCode(ctx context.Context, d *DB, code string) (*Customer, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+customerCols+" FROM customers WHERE customer_code=?", code)
	c, err := scanCustomer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func CustomerByPPPoE(ctx context.Context, d *DB, username string) (*Customer, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+customerCols+" FROM customers WHERE pppoe_username=?", username)
	c, err := scanCustomer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func ListCustomers(ctx context.Context, d *DB, status string, limit, offset int) ([]*Customer, error) {
	q := "SELECT " + customerCols + " FROM customers"
	args := []any{}
	if status != "" {
		q += " WHERE status = ?"
		args = append(args, status)
	}
	q += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ==== invoices ====

type Invoice struct {
	ID            int64
	InvoiceNumber string
	CustomerID    int64
	PackageID     *int64
	PeriodStart   string
	PeriodEnd     string
	BaseAmount    int64
	UniqueCode    int64
	PayableAmount int64
	PaidAmount    int64
	Status        string // unpaid|paid|expired|cancelled
	QRString      *string
	DueAt         *string
	PaidAt        *string
	CreatedAt     string
	UpdatedAt     string
}

const invoiceCols = `id, invoice_number, customer_id, package_id, period_start, period_end,
        base_amount, unique_code, payable_amount, paid_amount, status, qr_string, due_at, paid_at,
        created_at, updated_at`

// InvoiceCols / ScanInvoice dipakai domain.
const InvoiceCols = invoiceCols

func ScanInvoice(sc interface{ Scan(...any) error }) (*Invoice, error) { return scanInvoice(sc) }

func scanInvoice(sc interface{ Scan(...any) error }) (*Invoice, error) {
	i := &Invoice{}
	var pkg sql.NullInt64
	var qr, due, paidAt sql.NullString
	err := sc.Scan(&i.ID, &i.InvoiceNumber, &i.CustomerID, &pkg, &i.PeriodStart, &i.PeriodEnd,
		&i.BaseAmount, &i.UniqueCode, &i.PayableAmount, &i.PaidAmount, &i.Status, &qr, &due, &paidAt,
		&i.CreatedAt, &i.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if pkg.Valid {
		v := pkg.Int64
		i.PackageID = &v
	}
	if qr.Valid && qr.String != "" {
		s := qr.String
		i.QRString = &s
	}
	if due.Valid && due.String != "" {
		s := due.String
		i.DueAt = &s
	}
	if paidAt.Valid && paidAt.String != "" {
		s := paidAt.String
		i.PaidAt = &s
	}
	return i, nil
}

// InsertInvoiceTx menambah invoice dengan retry jika invoice_number tabrakan unik (§13).
func InsertInvoiceTx(ctx context.Context, tx *sql.Tx, i *Invoice) (int64, error) {
	now := clockNow()
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		res, err := tx.ExecContext(ctx, `
                        INSERT INTO invoices(invoice_number, customer_id, package_id, period_start, period_end,
                                base_amount, unique_code, payable_amount, status, qr_string, due_at, created_at, updated_at)
                        VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'unpaid', ?, ?, ?, ?)`,
			i.InvoiceNumber, i.CustomerID, nullIntPtr(i.PackageID), i.PeriodStart, i.PeriodEnd,
			i.BaseAmount, i.UniqueCode, i.PayableAmount, nullStrPtr(i.QRString), nullStrPtr(i.DueAt), now, now)
		if err == nil {
			return res.LastInsertId()
		}
		lastErr = err
		// tabrakan unik: regenerate nomor dengan urutan berikutnya
		i.InvoiceNumber = nextInvoiceNumberRetry(i.InvoiceNumber, attempt+1)
	}
	return 0, fmt.Errorf("gagal insert invoice setelah retry: %w", lastErr)
}

func nextInvoiceNumberRetry(orig string, n int) string {
	return fmt.Sprintf("%s-R%d", orig, n)
}

func GetInvoice(ctx context.Context, d *DB, id int64) (*Invoice, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+invoiceCols+" FROM invoices WHERE id=?", id)
	i, err := scanInvoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return i, err
}

func ListInvoices(ctx context.Context, d *DB, customerID int64, status string, limit, offset int) ([]*Invoice, error) {
	q := "SELECT " + invoiceCols + " FROM invoices WHERE 1=1"
	args := []any{}
	if customerID > 0 {
		q += " AND customer_id = ?"
		args = append(args, customerID)
	}
	if status != "" {
		q += " AND status = ?"
		args = append(args, status)
	}
	q += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Invoice{}
	for rows.Next() {
		i, err := scanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func OldestUnpaidInvoiceTx(ctx context.Context, tx *sql.Tx, customerID int64) (*Invoice, error) {
	row := tx.QueryRowContext(ctx,
		"SELECT "+invoiceCols+" FROM invoices WHERE customer_id=? AND status='unpaid' ORDER BY period_start ASC, id ASC LIMIT 1",
		customerID)
	i, err := scanInvoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return i, err
}

func HasUnpaidInvoiceTx(ctx context.Context, tx *sql.Tx, customerID int64) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx,
		"SELECT 1 FROM invoices WHERE customer_id=? AND status='unpaid' LIMIT 1", customerID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ==== orders ====

type Order struct {
	ID            int64
	PublicToken   string
	Source        string // hotspot|captive_portal|pppoe
	PackageID     *int64
	CustomerID    *int64
	InvoiceID     *int64
	BaseAmount    int64
	UniqueCode    int64
	PayableAmount int64
	Status        string // pending|paid|expired|cancelled|failed
	ExpiresAt     *string
	PaidAt        *string
	CreatedAt     string
	UpdatedAt     string
}

const orderCols = `id, public_token, source, package_id, customer_id, invoice_id, base_amount,
        unique_code, payable_amount, status, expires_at, paid_at, created_at, updated_at`

// OrderCols / ScanOrder dipakai domain untuk query lintas transaksi.
const OrderCols = orderCols

func ScanOrder(sc interface{ Scan(...any) error }) (*Order, error) { return scanOrder(sc) }

func scanOrder(sc interface{ Scan(...any) error }) (*Order, error) {
	o := &Order{}
	var pkg, cust, inv sql.NullInt64
	var expires, paidAt sql.NullString
	err := sc.Scan(&o.ID, &o.PublicToken, &o.Source, &pkg, &cust, &inv, &o.BaseAmount,
		&o.UniqueCode, &o.PayableAmount, &o.Status, &expires, &paidAt, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if pkg.Valid {
		v := pkg.Int64
		o.PackageID = &v
	}
	if cust.Valid {
		v := cust.Int64
		o.CustomerID = &v
	}
	if inv.Valid {
		v := inv.Int64
		o.InvoiceID = &v
	}
	if expires.Valid && expires.String != "" {
		s := expires.String
		o.ExpiresAt = &s
	}
	if paidAt.Valid && paidAt.String != "" {
		s := paidAt.String
		o.PaidAt = &s
	}
	return o, nil
}

func InsertOrder(ctx context.Context, d *DB, o *Order) (int64, error) {
	now := clockNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO orders(public_token, source, package_id, customer_id, invoice_id, base_amount,
                        unique_code, payable_amount, status, expires_at, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?)`,
		o.PublicToken, o.Source, nullIntPtr(o.PackageID), nullIntPtr(o.CustomerID), nullIntPtr(o.InvoiceID),
		o.BaseAmount, o.UniqueCode, o.PayableAmount, nullStrPtr(o.ExpiresAt), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertOrderTx versi transaksi — wajib dipakai di dalam WithTx (tulis serial).
func InsertOrderTx(ctx context.Context, tx *sql.Tx, o *Order) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO orders(public_token, source, package_id, customer_id, invoice_id, base_amount,
                        unique_code, payable_amount, status, expires_at, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?)`,
		o.PublicToken, o.Source, nullIntPtr(o.PackageID), nullIntPtr(o.CustomerID), nullIntPtr(o.InvoiceID),
		o.BaseAmount, o.UniqueCode, o.PayableAmount, nullStrPtr(o.ExpiresAt), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func GetOrderByToken(ctx context.Context, d *DB, token string) (*Order, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+orderCols+" FROM orders WHERE public_token=?", token)
	o, err := scanOrder(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return o, err
}

func GetOrderByID(ctx context.Context, d *DB, id int64) (*Order, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+orderCols+" FROM orders WHERE id=?", id)
	o, err := scanOrder(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return o, err
}

func UpdateOrderStatusTx(ctx context.Context, tx *sql.Tx, id int64, status string) error {
	extra := ""
	if status == "paid" {
		extra = ", paid_at='" + clockNow() + "'"
	}
	_, err := tx.ExecContext(ctx,
		"UPDATE orders SET status=?, updated_at=?"+extra+" WHERE id=?", status, clockNow(), id)
	return err
}

// ExpireDueOrders menandai order pending yang lewat expire (cron order_expire).
func ExpireDueOrders(ctx context.Context, d *DB) (int64, error) {
	res, err := d.Write.ExecContext(ctx,
		"UPDATE orders SET status='expired', updated_at=? WHERE status='pending' AND expires_at IS NOT NULL AND expires_at <= ?",
		clockNow(), clockNow())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ==== vouchers ====

type Voucher struct {
	ID              int64
	OrderID         int64
	Username        string
	PasswordEnc     string
	ProfileName     string
	Source          string // hotspot|captive_portal|manual
	ExpiresAt       string
	RevokedAt       *string
	PasswordShownAt *string
	CreatedAt       string
	UpdatedAt       string
}

const voucherCols = `id, order_id, username, password_encrypted, profile_name, source, expires_at,
        revoked_at, password_shown_at, created_at, updated_at`

func scanVoucher(sc interface{ Scan(...any) error }) (*Voucher, error) {
	v := &Voucher{}
	var revoked, shown sql.NullString
	err := sc.Scan(&v.ID, &v.OrderID, &v.Username, &v.PasswordEnc, &v.ProfileName, &v.Source,
		&v.ExpiresAt, &revoked, &shown, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if revoked.Valid && revoked.String != "" {
		s := revoked.String
		v.RevokedAt = &s
	}
	if shown.Valid && shown.String != "" {
		s := shown.String
		v.PasswordShownAt = &s
	}
	return v, nil
}

// InsertVoucherTx idempotent per order: UNIQUE(order_id) — webhook dobel tidak
// membuat voucher kedua (§4.1/§12.5-4).
func InsertVoucherTx(ctx context.Context, tx *sql.Tx, v *Voucher) (int64, error) {
	now := clockNow()
	res, err := tx.ExecContext(ctx, `
                INSERT INTO vouchers(order_id, username, password_encrypted, profile_name, source, expires_at, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(order_id) DO NOTHING`,
		v.OrderID, v.Username, v.PasswordEnc, v.ProfileName, v.Source, v.ExpiresAt, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func GetVoucherByOrder(ctx context.Context, d *DB, orderID int64) (*Voucher, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+voucherCols+" FROM vouchers WHERE order_id=?", orderID)
	v, err := scanVoucher(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

func RevokeVoucher(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE vouchers SET revoked_at=?, updated_at=? WHERE id=? AND revoked_at IS NULL",
		clockNow(), clockNow(), id)
	return err
}

// RevokeVoucherTx versi transaksi.
func RevokeVoucherTx(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE vouchers SET revoked_at=?, updated_at=? WHERE id=? AND revoked_at IS NULL",
		clockNow(), clockNow(), id)
	return err
}

func MarkVoucherShown(ctx context.Context, d *DB, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE vouchers SET password_shown_at=?, updated_at=? WHERE id=? AND password_shown_at IS NULL",
		clockNow(), clockNow(), id)
	return err
}

func ListVouchers(ctx context.Context, d *DB, source string, limit, offset int) ([]*Voucher, error) {
	q := "SELECT " + voucherCols + " FROM vouchers"
	args := []any{}
	if source != "" {
		q += " WHERE source = ?"
		args = append(args, source)
	}
	q += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Voucher{}
	for rows.Next() {
		v, err := scanVoucher(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullIntPtr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullStrPtr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
