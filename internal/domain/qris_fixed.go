// domain/qris_fixed.go — kode tetap per pelanggan Modul 8 (§12.6): kandidat terkecil
// yang payable-nya bebas, anti-tabrakan lintas base, karantina 90 hari dihormati,
// regenerate dalam 1 transaksi, dry-run CLI tanpa menulis database.
package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// QrisFixedService kode tetap.
type QrisFixedService struct {
	db             *store.DB
	min, max       int
	quarantineDays int
}

func NewQrisFixedService(db *store.DB, minCode, maxCode, quarantineDays int) *QrisFixedService {
	if minCode < 1 {
		minCode = 1
	}
	if maxCode > 999 || maxCode < minCode {
		maxCode = 999
	}
	if quarantineDays < 0 {
		quarantineDays = 90
	}
	return &QrisFixedService{db: db, min: minCode, max: maxCode, quarantineDays: quarantineDays}
}

// AssignSmallestTx dipakai cron invoice: pilih kode terkecil yang payable-nya —
// base paket + kode — tidak sama dengan payable aktif pelanggan lain, payable
// karantina yang belum lewat, dan payable order pending aktif (§12.6-2).
// Sudah punya kode aktif: return kode lama (idempotent).
func (s *QrisFixedService) AssignSmallestTx(ctx context.Context, tx *sql.Tx, customerID int64, base int64) (int64, error) {
	// Idempotent: sudah ada kode aktif dengan base sama.
	existing, err := store.GetQrisCodeByCustomerTx(ctx, tx, customerID)
	if err != nil {
		return 0, err
	}
	if existing != nil && existing.BaseAmount == base {
		return existing.FixedCode, nil
	}
	if existing != nil && existing.BaseAmount != base {
		// Harga paket berubah: karantina lama, buat baru dengan kode yang sama jika bebas.
		until := support.FormatDate(support.Now().AddDate(0, 0, s.quarantineDays))
		if err := store.QuarantineQrisCodeTx(ctx, tx, customerID, until); err != nil {
			return 0, err
		}
		return s.assignTx(ctx, tx, customerID, base, 0, until)
	}
	return s.assignTx(ctx, tx, customerID, base, 0, "")
}

func (s *QrisFixedService) assignTx(ctx context.Context, tx *sql.Tx, customerID, base int64,
	requestedCode int64, quarantineUntil string) (int64, error) {

	// Kumpulkan payable terlarang.
	actives, err := store.ActivePayablesTx(ctx, tx)
	if err != nil {
		return 0, err
	}
	quarantined, err := store.QuarantinedPayablesTx(ctx, tx, support.Today())
	if err != nil {
		return 0, err
	}
	pending, err := store.PendingOrderPayablesTx(ctx, tx)
	if err != nil {
		return 0, err
	}
	var code int64
	if requestedCode > 0 {
		code = requestedCode
		if _, taken := actives[base+code]; taken {
			return 0, fmt.Errorf("%w: payable %d sudah dipakai pelanggan lain", ErrPayableCollision, base+code)
		}
		if quarantined[base+code] {
			return 0, fmt.Errorf("%w: payable %d masih karantina", ErrQuarantined, base+code)
		}
	} else {
		found := false
		for c := int64(s.min); c <= int64(s.max); c++ {
			if _, taken := actives[base+c]; taken {
				continue
			}
			if quarantined[base+c] {
				continue
			}
			if pending[base+c] {
				continue
			}
			code = c
			found = true
			break
		}
		if !found {
			return 0, errors.New("tidak ada kode bebas pada rentang yang dikonfigurasi")
		}
	}
	id, err := store.InsertQrisCodeTx(ctx, tx, &store.QrisCode{
		CustomerID: customerID, FixedCode: code, BaseAmount: base,
		PayableAmount: base + code,
	})
	if err != nil {
		return 0, err
	}
	_ = id
	return code, store.InsertAuditTx(ctx, tx, store.AuditEntry{
		ActorType: "admin", Action: ActionQrisFixedAssign,
		Entity: "customer", EntityID: fmt.Sprintf("%d", customerID),
		DetailJSON: jsonObj(map[string]any{"code": code, "payable": base + code}),
	})
}

// Assign admin assign (permintaan kode tertentu boleh; tabrakan ditolak dengan
// pesan payable yang tabrakan, bukan digeser diam-diam §12.6-3).
func (s *QrisFixedService) Assign(ctx context.Context, customerID int64, base int64,
	requestedCode int64, regenerate bool, ip string) (int64, error) {

	var code int64
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		until := support.FormatDate(support.Now().AddDate(0, 0, s.quarantineDays))
		if regenerate {
			// Regenerate: baris lama masuk karantina, baris baru aktif, 1 transaksi (§12.6-4).
			if err := store.QuarantineQrisCodeTx(ctx, tx, customerID, until); err != nil {
				return err
			}
		}
		var err error
		code, err = s.assignTx(ctx, tx, customerID, base, requestedCode, until)
		if err != nil {
			return err
		}
		action := ActionQrisFixedAssign
		if regenerate {
			action = ActionQrisFixedRegen
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", Action: action,
			Entity: "customer", EntityID: fmt.Sprintf("%d", customerID),
			DetailJSON: jsonObj(map[string]any{"code": code, "payable": base + code}),
			IPAddress:  ip,
		})
	})
	return code, err
}

// DryRunPlan rencana assign tanpa menulis database (§12.6-5, §14.9).
type DryRunPlan struct {
	CustomerCode string `json:"customer"`
	Code         int64  `json:"code"`
	Base         int64  `json:"base"`
	Payable      int64  `json:"payable"`
	Conflict     string `json:"conflict,omitempty"`
}

// DryRun melihat rencana dan tabrakan tanpa menulis database.
func (s *QrisFixedService) DryRun(ctx context.Context, base int64) ([]DryRunPlan, error) {
	customers, err := store.ListCustomers(ctx, s.db, "active", 1000, 0)
	if err != nil {
		return nil, err
	}
	actives, err := store.ActivePayables(ctx, s.db)
	if err != nil {
		return nil, err
	}
	used := map[int64]bool{}
	for amt := range actives {
		used[amt] = true
	}
	plans := []DryRunPlan{}
	for _, c := range customers {
		if c.PPPoEUsername == nil || c.PackageID == nil {
			continue
		}
		pkg, err := store.GetPackage(ctx, s.db, *c.PackageID)
		if err != nil || pkg == nil || pkg.PriceIDR != base {
			continue
		}
		plan := DryRunPlan{CustomerCode: c.CustomerCode, Base: base}
		code := int64(0)
		for i := int64(s.min); i <= int64(s.max); i++ {
			if !used[base+i] {
				code = i
				break
			}
		}
		plan.Code = code
		plan.Payable = base + code
		if plan.Payable == base {
			plan.Conflict = "tidak ada kode bebas"
		}
		used[base+code] = true
		plans = append(plans, plan)
	}
	return plans, nil
}
