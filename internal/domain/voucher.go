// domain/voucher.go — voucher hotspot & captive: username/password unik tanpa
// karakter ambigu 0O1lI dari crypto/rand (§4.1, §4.5), persist idempotent per order.
package domain

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// alfabetVoucher tanpa 0O1lI (§4.1): digit 2-9, huruf kecil tanpa l, huruf besar tanpa O dan I.
const alfabetVoucher = "23456789abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"

// genChars menghasilkan n karakter acak dari alfabet via crypto/rand.
func genChars(n int) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alfabetVoucher)))
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alfabetVoucher[idx.Int64()]
	}
	return string(out), nil
}

// GenerateHotspotCredentials username voucher "V"+8 dan password 8 (§4.1).
func GenerateHotspotCredentials() (username, password string, err error) {
	suffix, err := genChars(8)
	if err != nil {
		return "", "", err
	}
	pass, err := genChars(8)
	if err != nil {
		return "", "", err
	}
	return "V" + suffix, pass, nil
}

// GenerateCaptiveCredentials username voucher captive "W"+8 dan password panjang sesuai env (§4.5).
func GenerateCaptiveCredentials(length int) (string, string, error) {
	if length < 8 || length > 16 {
		length = 8
	}
	suffix, err := genChars(8)
	if err != nil {
		return "", "", err
	}
	pass, err := genChars(length)
	if err != nil {
		return "", "", err
	}
	return "W" + suffix, pass, nil
}

// VoucherService persist voucher.
type VoucherService struct {
	db *store.DB
}

func NewVoucherService(db *store.DB) *VoucherService { return &VoucherService{db: db} }

// persistVoucherTx idempotent per order (§12.5-4): webhook dobel menghasilkan 1
// voucher dengan password yang sama — UNIQUE(order_id) + ON CONFLICT DO NOTHING.
func (s *VoucherService) persistVoucherTx(ctx context.Context, tx *sql.Tx, orderID int64,
	username, passwordEnc, profileName, source string, expiresAt time.Time) error {

	_, err := store.InsertVoucherTx(ctx, tx, &store.Voucher{
		OrderID:     orderID,
		Username:    username,
		PasswordEnc: passwordEnc,
		ProfileName: profileName,
		Source:      source,
		ExpiresAt:   support.FormatTS(expiresAt),
	})
	if err != nil {
		return err
	}
	return store.InsertAuditTx(ctx, tx, store.AuditEntry{
		ActorType: "system", Action: ActionVoucherCreate,
		Entity: "voucher", EntityID: username,
		DetailJSON: jsonObj(map[string]any{"order_id": orderID, "source": source}),
	})
}

// CreateForOrder membuat voucher untuk order lunas (idempotent). Password dienkripsi
// sebelum disimpan; teks password hanya kembali ke pemanggil untuk halaman voucher.
func (s *VoucherService) CreateForOrder(ctx context.Context, order *store.Order,
	profileName string, pkg *store.Package) (*store.Voucher, string, error) {

	// Idempotent: jika sudah ada, kembalikan yang lama.
	existing, err := store.GetVoucherByOrder(ctx, s.db, order.ID)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return existing, "", nil // password tidak ditampilkan ulang dari jalur ini
	}

	var username, password string
	switch order.Source {
	case "captive_portal":
		username, password, err = GenerateCaptiveCredentials(8)
	default:
		username, password, err = GenerateHotspotCredentials()
	}
	if err != nil {
		return nil, "", err
	}
	expiresAt := support.Now()
	if pkg != nil && pkg.DurationDays != nil {
		expiresAt = expiresAt.Add(time.Duration(*pkg.DurationDays) * 24 * time.Hour)
	} else {
		expiresAt = expiresAt.Add(24 * time.Hour)
	}
	enc, err := encryptPassword(order.ID, password)
	if err != nil {
		return nil, "", err
	}
	if encErr := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		return s.persistVoucherTx(ctx, tx, order.ID, username, enc, profileName, order.Source, expiresAt)
	}); encErr != nil {
		return nil, "", encErr
	}
	v, err := store.GetVoucherByOrder(ctx, s.db, order.ID)
	if err != nil || v == nil {
		return nil, "", fmt.Errorf("voucher tidak ditemukan setelah persist: %w", err)
	}
	return v, password, nil
}

// DecryptPassword untuk halaman voucher (sekali tampil dijaga password_shown_at).
func DecryptPassword(id int64, enc string, key []byte) (string, error) {
	plain, err := support.DecryptAESGCM(key, enc)
	if err != nil {
		return "", err
	}
	// format simpan: <id>:<password>
	var out string
	if _, err := fmt.Sscanf(plain, "%d:", new(int64)); err == nil {
		idx := 0
		for i := 0; i < len(plain); i++ {
			if plain[i] == ':' {
				idx = i + 1
				break
			}
		}
		out = plain[idx:]
	} else {
		out = plain
	}
	return out, nil
}

func encryptPassword(id int64, password string) (string, error) {
	key := encryptionKeyRef()
	if key == nil {
		return "", errors.New("ENCRYPTION_KEY belum diset")
	}
	return support.EncryptAESGCM(key, fmt.Sprintf("%d:%s", id, password))
}

// Revoke mematikan voucher manual dari admin (audit voucher.revoke).
func (s *VoucherService) Revoke(ctx context.Context, id, adminID int64, ip string) error {
	if err := store.RevokeVoucher(ctx, s.db, id); err != nil {
		return err
	}
	return store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: ActionVoucherRevoke,
		Entity: "voucher", EntityID: fmt.Sprintf("%d", id), IPAddress: ip,
	})
}

// MarkShown mencatat password_shown_at sekali (refresh tidak menampilkan lagi §4.5).
func (s *VoucherService) MarkShown(ctx context.Context, id int64, ip string) error {
	if err := store.MarkVoucherShown(ctx, s.db, id); err != nil {
		return err
	}
	return store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "system", Action: ActionVoucherShown,
		Entity: "voucher", EntityID: fmt.Sprintf("%d", id), IPAddress: ip,
	})
}

// RevokeDue cron vouchers: revoke voucher lewat tempo dan antrekan hotspot_disable (§4.1).
func (s *VoucherService) RevokeDue(ctx context.Context) (int, error) {
	rows, err := s.db.Read.QueryContext(ctx, `
                SELECT id, username FROM vouchers
                WHERE revoked_at IS NULL AND expires_at <= ?`, support.FormatTS(support.Now()))
	if err != nil {
		return 0, err
	}
	type due struct {
		id       int64
		username string
	}
	var dues []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.username); err != nil {
			rows.Close()
			return 0, err
		}
		dues = append(dues, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	count := 0
	for _, d := range dues {
		err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
			if err := store.RevokeVoucherTx(ctx, tx, d.id); err != nil {
				return err
			}
			// Antrekan disable hotspot user di semua router aktif (username unik).
			routers, err := store.ListRouters(ctx, s.db)
			if err != nil {
				return err
			}
			for _, r := range routers {
				if r.IsActive {
					if err := store.EnqueueRetryTx(ctx, tx, JobHotspotDisable, r.ID,
						jsonObj(map[string]any{"username": d.username}), 0); err != nil {
						return err
					}
				}
			}
			return store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: "system", Action: ActionVoucherRevoke,
				Entity: "voucher", EntityID: fmt.Sprintf("%d", d.id),
			})
		})
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// encryptionKeyRef diset main.go saat boot (injeksi kunci tanpa global leak).
var encryptionKeyRef = func() []byte { return nil }

// SetEncryptionKey menginjeksi kunci enkripsi runtime.
func SetEncryptionKey(key []byte) {
	encryptionKeyRef = func() []byte { return key }
}
