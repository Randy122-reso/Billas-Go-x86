// domain/payment_account.go — akun pembayaran persisten & QRIS unik pelanggan (Modul 2 & 4).
// getOrCreate wajib idempotent: dipanggil 2 kali menghasilkan 1 baris (§4.2, §12.5-3).
package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// PaymentAccountService akun persisten.
type PaymentAccountService struct {
	db *store.DB
}

func NewPaymentAccountService(db *store.DB) *PaymentAccountService {
	return &PaymentAccountService{db: db}
}

// GetOrCreate idempotent via UNIQUE(customer_id, provider) + transaksi (§4.2).
func (s *PaymentAccountService) GetOrCreate(ctx context.Context, customerID int64,
	provider, accountRef string) (*store.PaymentAccount, bool, error) {

	var created bool
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		_, wasCreated, err := store.GetOrCreateAccountTx(ctx, tx, customerID, provider, accountRef)
		created = wasCreated
		return err
	})
	if err != nil {
		return nil, false, err
	}
	acc, err := store.GetPaymentAccount(ctx, s.db, customerID, provider)
	if err != nil {
		return nil, false, err
	}
	return acc, created, nil
}

// CreateQrisUnique memanggil provider QRIS unik dan menyimpan ref-nya. Provider yang
// tidak mendukung mengembalikan ErrNotSupported dengan pesan jelas, bukan fallback
// diam-diam (§4.2).
func (s *PaymentAccountService) CreateQrisUnique(ctx context.Context, customerID int64,
	provider string, req CreateQrisRequest, providers map[string]Provider) (string, error) {

	p, ok := providers[provider]
	if !ok {
		return "", fmt.Errorf("provider %q tidak dikenal", provider)
	}
	res, err := p.CreateQrisUnique(ctx, req)
	if errors.Is(err, ErrNotSupported) {
		return "", fmt.Errorf("provider %s tidak mendukung QRIS unik: %w", provider, ErrNotSupported)
	}
	if err != nil {
		return "", err
	}
	acc, err := store.GetPaymentAccount(ctx, s.db, customerID, provider)
	if err != nil {
		return "", err
	}
	if acc == nil {
		if _, _, err := s.GetOrCreate(ctx, customerID, provider, ""); err != nil {
			return "", err
		}
		acc, err = store.GetPaymentAccount(ctx, s.db, customerID, provider)
		if err != nil || acc == nil {
			return "", errors.New("akun pembayaran gagal dibuat")
		}
	}
	if err := store.SetAccountQrisRef(ctx, s.db, acc.ID, res.QrisRef); err != nil {
		return "", err
	}
	return res.QrisRef, store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", Action: ActionQrisUniqueCreate,
		Entity: "customer", EntityID: fmt.Sprintf("%d", customerID),
		DetailJSON: jsonObj(map[string]any{"provider": provider}),
	})
}

// Deactivate menonaktifkan QRIS unik (audit qris_unique.deactivate).
func (s *PaymentAccountService) Deactivate(ctx context.Context, customerID int64, provider string, ip string) error {
	acc, err := store.GetPaymentAccount(ctx, s.db, customerID, provider)
	if err != nil || acc == nil {
		return errors.New("akun tidak ditemukan")
	}
	if err := store.DeactivateAccount(ctx, s.db, acc.ID); err != nil {
		return err
	}
	return store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", Action: ActionQrisUniqueDeact,
		Entity: "customer", EntityID: fmt.Sprintf("%d", customerID),
		DetailJSON: jsonObj(map[string]any{"provider": provider}), IPAddress: ip,
	})
}
