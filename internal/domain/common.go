// domain/common.go — kontrak lintas domain: nama aksi audit resmi (Lampiran A.5),
// jenis job retry (§6), helper JSON, dan error kontrak §12.5.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// Nama aksi audit resmi Lampiran A.5 — kontrak, tidak diganti diam-diam.
const (
	ActionAuthLogin         = "auth.login"
	ActionAuthLoginFailed   = "auth.login_failed"
	ActionAuthLogout        = "auth.logout"
	ActionCustomerCreate    = "customer.create"
	ActionCustomerUpdate    = "customer.update"
	ActionCustomerStop      = "customer.stop"
	ActionPackageCreate     = "package.create"
	ActionPackageUpdate     = "package.update"
	ActionPackageDeactivate = "package.deactivate"
	ActionRouterCreate      = "router.create"
	ActionRouterUpdate      = "router.update"
	ActionRouterDeactivate  = "router.deactivate"
	ActionRouterTest        = "router.test"
	ActionInvoiceCreate     = "invoice.create"
	ActionInvoiceCancel     = "invoice.cancel"
	ActionInvoiceMarkPaid   = "invoice.mark_paid"
	ActionOrderCreate       = "order.create"
	ActionOrderPaid         = "order.paid"
	ActionOrderExpired      = "order.expired"
	ActionVoucherCreate     = "voucher.create"
	ActionVoucherRevoke     = "voucher.revoke"
	ActionVoucherShown      = "voucher.password_shown"
	ActionPayAccountCreate  = "payment_account.create"
	ActionQrisUniqueCreate  = "qris_unique.create"
	ActionQrisUniqueDeact   = "qris_unique.deactivate"
	ActionQrisFixedAssign   = "qris_fixed_code.assign"
	ActionQrisFixedRegen    = "qris_fixed_code.regenerate"
	ActionQrisClaimCreate   = "qris_claim.create"
	ActionQrisClaimConfirm  = "qris_claim.confirm"
	ActionQrisClaimReject   = "qris_claim.reject"
	ActionReconConfirm      = "reconciliation.confirm"
	ActionReconBatch        = "reconciliation.batch"
	ActionBalanceCredit     = "balance.credit"
	ActionBalanceDebit      = "balance.debit"
	ActionIsolirApply       = "isolir.apply"
	ActionIsolirRelease     = "isolir.release"
	ActionBurstPresetCreate = "burst.preset_create"
	ActionBurstPresetUpdate = "burst.preset_update"
	ActionBurstPresetDelete = "burst.preset_delete"
	ActionBurstImport       = "burst.import"
	ActionBurstApply        = "burst.apply"
	ActionBurstRestore      = "burst.restore"
	ActionSimulatorDispatch = "simulator.dispatch"
	ActionAPITesterSend     = "api_tester.send"
	ActionSettingsUpdate    = "settings.update"
	ActionCronRun           = "cron.run"
	ActionBackupCreate      = "backup.create"
)

// Jenis job retry queue (§6 alur retry).
const (
	JobHotspotCreate  = "hotspot_create"
	JobHotspotDisable = "hotspot_disable"
	JobHotspotRemove  = "hotspot_remove"
	JobHotspotKick    = "hotspot_kick"
	JobPPPoEEnable    = "pppoe_enable"
	JobPPPoEDisable   = "pppoe_disable"
	JobPPPoEKick      = "pppoe_kick"
)

// merchantRefPrefix format merchant_ref gateway: BLS-<YYYYMMDD>-<8 hex acak> (§13).
const merchantRefPrefix = "BLS-"

// GenerateMerchantRef referensi transaksi unik.
func GenerateMerchantRef() string {
	h, _ := support.RandomBytes(4)
	return fmt.Sprintf("%s-%s-%s", merchantRefPrefix, support.Now().Format("20060102"), fmt.Sprintf("%x", h))
}

// jsonObj helper detail_json audit (internal). JsonObj versi export untuk handler.
func jsonObj(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// JsonObj dipakai httpapi untuk menyimpan input burst ke journal.
func JsonObj(v any) string { return jsonObj(v) }

// Error kontrak domain §12.5.
var (
	ErrInvoiceNotUnpaid   = errors.New("invoice sudah tidak unpaid (konfirmasi kedua tidak memajukan tempo)")
	ErrClaimNotPending    = errors.New("claim sudah diproses (konfirmasi/tolak) atau tidak dalam status claim")
	ErrAmountMismatch     = errors.New("nominal tidak cocok")
	ErrUnknownReference   = errors.New("referensi tidak dikenal")
	ErrNotSupported       = errors.New("kemampuan tidak didukung provider ini")
	ErrPayableCollision   = errors.New("payable tabrakan dengan payable aktif lain")
	ErrQuarantined        = errors.New("payable masih dalam masa karantina")
	ErrDuplicateEvent     = errors.New("event webhook dobel")
	ErrPresetLimit        = errors.New("batas preset tercapai")
	ErrJournalLimit       = errors.New("batas journal tercapai")
	ErrPresetNameConflict = errors.New("nama preset tabrakan")
	ErrBalanceNegative    = errors.New("saldo tidak boleh negatif")
	ErrOrderExpired       = errors.New("order sudah expired")
	ErrSessionExpired     = errors.New("session token kedaluwarsa")
	ErrSSIDNotAllowed     = errors.New("SSID tidak diizinkan")
	ErrTooManyPending     = errors.New("terlalu banyak order pending dari MAC ini")
)

// PaymentTarget jenis objek yang dibayar webhook.
type PaymentTarget int

const (
	TargetNone PaymentTarget = iota
	TargetOrder
	TargetInvoice
	TargetAccount
)
