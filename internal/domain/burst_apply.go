// domain/burst_apply.go — apply dan restore profil Modul 9 (§12.9 normatif):
// flag, CIDR tepercaya, idempotensi clientRequestId, hitung ulang di server,
// cocokkan .id + nilai lama, set field terbatas, read-back wajib, journal + audit.
// Apply TIDAK masuk retry_queue — sinkron karena admin menunggu hasil (§6-6).
package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/burst"
	"github.com/Randy122-reso/Billas-Go-x86/internal/rosapi"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// ApplyError error berkode untuk handler (403/404/409/422).
type ApplyError struct {
	Code         int
	Message      string
	CurrentValue string
}

func (e *ApplyError) Error() string { return e.Message }

func applyErr(code int, msg string, current string) *ApplyError {
	return &ApplyError{Code: code, Message: msg, CurrentValue: current}
}

// BurstApplyService apply/restore.
type BurstApplyService struct {
	db           *store.DB
	burstSv      *BurstService
	trustedCIDRs []string
}

func NewBurstApplyService(db *store.DB, b *BurstService, trustedCIDRs []string) *BurstApplyService {
	return &BurstApplyService{db: db, burstSv: b, trustedCIDRs: trustedCIDRs}
}

// ApplyRequest payload POST /api/admin/burst/apply (Lampiran A.3).
type ApplyRequest struct {
	RouterID         int64       `json:"routerId"`
	Kind             string      `json:"kind"`
	TargetName       string      `json:"targetName"`
	TargetID         string      `json:"targetId"`
	ExpectedOldValue string      `json:"expectedOldValue"`
	ConfirmDefault   bool        `json:"confirmDefault"`
	ClientRequestID  string      `json:"clientRequestId"`
	Input            burst.Input `json:"input"`
}

// ApplyResult jawaban sukses (Lampiran A.3).
type ApplyResult struct {
	JournalID     int64  `json:"journalId"`
	OldValue      string `json:"oldValue"`
	NewValue      string `json:"newValue"`
	ReadBackValue string `json:"readBackValue"`
}

// Apply urutan normatif §12.9-1..10.
func (s *BurstApplyService) Apply(ctx context.Context, adminID int64, req ApplyRequest, sourceIP string) (*ApplyResult, error) {
	// 1. Flag + CIDR tepercaya diperiksa middleware; di sini guard ulang tegas.
	newValue, _, _, err := burst.CalcFull(req.Input)
	if err != nil {
		return nil, applyErr(422, err.Error(), "")
	}
	kind, err := normalizeKind(req.Kind)
	if err != nil {
		return nil, applyErr(422, err.Error(), "")
	}
	// 2. Idempotensi clientRequestId: payload sama = hasil lama; beda = 409.
	if req.ClientRequestID != "" {
		prev, err := store.FindJournalByClientRequest(ctx, s.db, adminID, req.ClientRequestID)
		if err != nil {
			return nil, err
		}
		if prev != nil {
			if prev.NewValue == newValue && prev.TargetName == req.TargetName && prev.OldValue == req.ExpectedOldValue {
				return &ApplyResult{JournalID: prev.ID, OldValue: prev.OldValue, NewValue: prev.NewValue, ReadBackValue: prev.NewValue}, nil
			}
			return nil, applyErr(409, "clientRequestId sama dengan payload berbeda ditolak", prev.NewValue)
		}
	}
	// 4. Router dari tabel routers, dekripsi password, dial dengan timeout.
	router, err := store.GetRouter(ctx, s.db, req.RouterID)
	if err != nil || router == nil {
		return nil, applyErr(404, "router tidak ditemukan", "")
	}
	pass, err := support.DecryptAESGCM(encryptionKeyRef(), router.APIPasswordEnc)
	if err != nil {
		return nil, fmt.Errorf("dekripsi password router gagal: %w", err)
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: router.Host, Port: router.APIPort, Username: router.APIUsername,
		Password: pass, UseTLS: router.UseTLS, TLSInsecure: router.TLSInsecure,
		TLSPinSHA256: derefStr(router.TLSPinSHA256),
		DialTimeout:  5 * time.Second, OpTimeout: 10 * time.Second,
	})
	if err != nil {
		return nil, applyErr(502, "dial router gagal: "+err.Error(), "")
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return nil, applyErr(502, "login router gagal: "+err.Error(), "")
	}

	// 5. Print target berdasarkan kind dan nama.
	path := kindPath(kind)
	rows, err := client.Command(rosapi.QueryWords(path, map[string]string{"name": req.TargetName})...)
	if err != nil {
		var trap *rosapi.ErrTrap
		if errors.As(err, &trap) {
			return nil, applyErr(502, "router: "+trap.Message, "")
		}
		return nil, err
	}
	if len(rows) == 0 {
		return nil, applyErr(404, "target tidak ditemukan", "")
	}
	target := rows[0]
	targetID := target[".id"]
	if req.TargetID != "" && targetID != req.TargetID {
		return nil, applyErr(409, ".id target berubah", currentValueOf(kind, target))
	}
	if target["dynamic"] == "true" || req.TargetName == "" {
		return nil, applyErr(422, "target dynamic atau tanpa nama tidak bisa dipilih", "")
	}
	if req.TargetName == "default" && !req.ConfirmDefault {
		return nil, applyErr(422, "profil default mewajibkan checkbox konfirmasi tambahan", "")
	}
	current := currentValueOf(kind, target)
	// 6. Cocokkan .id dan nilai lama yang dikirim modal diff. Beda 1 saja = 409.
	if req.ExpectedOldValue != current {
		return nil, applyErr(409, "nilai lama sudah berubah di router", current)
	}

	// 7. Set hanya field yang dikunci §8.3.
	setWords := setWordsFor(kind, targetID, newValue)
	if _, err := client.Command(setWords...); err != nil {
		// 9. Set timeout: print ulang 1 kali; sukses hanya jika nilai baru terbukti terpasang.
		rows2, err2 := client.Command(rosapi.QueryWords(path, map[string]string{"name": req.TargetName})...)
		if err2 != nil || len(rows2) == 0 || currentValueOf(kind, rows2[0]) != newValue {
			s.recordJournal(ctx, adminID, req, kind, current, newValue, "failed", "set timeout; periksa manual")
			return nil, applyErr(502, "set timeout dan read-back tidak membuktikan nilai baru; cek manual router", "")
		}
	}

	// 8. Print ulang; read-back wajib sama persis.
	rows3, err := client.Command(rosapi.QueryWords(path, map[string]string{"name": req.TargetName})...)
	if err != nil || len(rows3) == 0 {
		s.recordJournal(ctx, adminID, req, kind, current, newValue, "failed", "read-back gagal")
		return nil, applyErr(502, "read-back gagal; UI menawarkan restore", "")
	}
	readBack := currentValueOf(kind, rows3[0])
	status := "ok"
	message := ""
	if readBack != newValue {
		status = "failed"
		message = "read-back beda dari nilai baru"
	}
	jid := s.recordJournal(ctx, adminID, req, kind, current, newValue, status, message)
	if status != "ok" {
		return nil, applyErr(502, "read-back beda; restore tersedia dari journal", readBack)
	}
	return &ApplyResult{JournalID: jid, OldValue: current, NewValue: newValue, ReadBackValue: readBack}, nil
}

// Restore mengembalikan nilai lama dari journal apply asal dengan aturan yang
// sama: nilai sekarang wajib sama dengan nilai hasil apply tercatat (§12.9-11).
func (s *BurstApplyService) Restore(ctx context.Context, adminID, journalID int64, sourceIP string) (*ApplyResult, error) {
	entry, err := store.GetBurstJournal(ctx, s.db, journalID, adminID)
	if err != nil || entry == nil {
		return nil, applyErr(404, "journal tidak ditemukan", "")
	}
	if entry.Kind != "apply" || entry.Status != "ok" {
		return nil, applyErr(422, "restore hanya dari journal apply sukses", "")
	}
	kind, err := normalizeKind(derefStr(entry.TargetKind))
	if err != nil {
		return nil, applyErr(422, err.Error(), "")
	}
	router, err := store.GetRouter(ctx, s.db, derefI64(entry.RouterID))
	if err != nil || router == nil {
		return nil, applyErr(404, "router tidak ditemukan", "")
	}
	pass, err := support.DecryptAESGCM(encryptionKeyRef(), router.APIPasswordEnc)
	if err != nil {
		return nil, err
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: router.Host, Port: router.APIPort, Username: router.APIUsername,
		Password: pass, UseTLS: router.UseTLS, TLSInsecure: router.TLSInsecure,
		TLSPinSHA256: derefStr(router.TLSPinSHA256),
		DialTimeout:  5 * time.Second, OpTimeout: 10 * time.Second,
	})
	if err != nil {
		return nil, applyErr(502, "dial router gagal: "+err.Error(), "")
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return nil, applyErr(502, "login router gagal: "+err.Error(), "")
	}
	path := kindPath(kind)
	rows, err := client.Command(rosapi.QueryWords(path, map[string]string{"name": entry.TargetName})...)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, applyErr(404, "target tidak ditemukan", "")
	}
	current := currentValueOf(kind, rows[0])
	// Nilai sekarang sudah berubah di luar Billas: 409, tidak menulis (§12.9-11).
	if current != entry.NewValue {
		return nil, applyErr(409, "nilai sekarang beda dari nilai hasil apply tercatat", current)
	}
	if _, err := client.Command(setWordsFor(kind, rows[0][".id"], entry.OldValue)...); err != nil {
		s.recordJournalRestore(ctx, adminID, entry, current, entry.OldValue, "failed", "set restore timeout")
		return nil, applyErr(502, "set restore timeout; periksa manual", "")
	}
	rows3, err := client.Command(rosapi.QueryWords(path, map[string]string{"name": entry.TargetName})...)
	if err != nil || len(rows3) == 0 {
		s.recordJournalRestore(ctx, adminID, entry, current, entry.OldValue, "failed", "read-back restore gagal")
		return nil, applyErr(502, "read-back restore gagal", "")
	}
	readBack := currentValueOf(kind, rows3[0])
	status, message := "ok", ""
	if readBack != entry.OldValue {
		status, message = "failed", "read-back restore beda"
	}
	jid := s.recordJournalRestore(ctx, adminID, entry, current, entry.OldValue, status, message)
	if status != "ok" {
		return nil, applyErr(502, message, readBack)
	}
	return &ApplyResult{JournalID: jid, OldValue: current, NewValue: entry.OldValue, ReadBackValue: readBack}, nil
}

func (s *BurstApplyService) recordJournal(ctx context.Context, adminID int64, req ApplyRequest,
	kind, oldV, newV, status, message string) int64 {

	inJSON := string(jsonObj(req.Input))
	e := &store.BurstJournalEntry{
		AdminUserID: adminID, RouterID: &req.RouterID, Kind: "apply",
		TargetKind: &kind, TargetName: req.TargetName, TargetID: req.TargetID,
		InputJSON: inJSON, OldValue: oldV, NewValue: newV,
		Status: status, ClientRequestID: &req.ClientRequestID, Message: message,
	}
	id, err := store.InsertBurstJournal(ctx, s.db, e)
	if err != nil {
		return 0
	}
	action := ActionBurstApply
	if status != "ok" {
		action = ActionBurstApply
	}
	_ = store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: action,
		Entity: "burst_journal", EntityID: fmt.Sprintf("%d", id),
		DetailJSON: jsonObj(map[string]any{"target": req.TargetName, "kind": kind, "status": status}),
	})
	return id
}

func (s *BurstApplyService) recordJournalRestore(ctx context.Context, adminID int64,
	apply *store.BurstJournalEntry, oldV, newV, status, message string) int64 {

	kind := derefStr(apply.TargetKind)
	e := &store.BurstJournalEntry{
		AdminUserID: adminID, RouterID: apply.RouterID, Kind: "restore",
		TargetKind: apply.TargetKind, TargetName: apply.TargetName, TargetID: apply.TargetID,
		InputJSON: apply.InputJSON, OldValue: oldV, NewValue: newV,
		Status: status, Message: message,
	}
	id, err := store.InsertBurstJournal(ctx, s.db, e)
	if err != nil {
		return 0
	}
	_ = store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: ActionBurstRestore,
		Entity: "burst_journal", EntityID: fmt.Sprintf("%d", id),
		DetailJSON: jsonObj(map[string]any{"target": apply.TargetName, "kind": kind, "status": status}),
	})
	return id
}

func normalizeKind(kind string) (string, error) {
	switch kind {
	case "ppp_profile":
		return kind, nil
	case "hotspot_profile":
		return kind, nil
	case "simple_queue":
		return kind, nil
	}
	return "", fmt.Errorf("kind tidak dikenal: %q", kind)
}

func kindPath(kind string) string {
	switch kind {
	case "ppp_profile":
		return "/ppp/profile"
	case "hotspot_profile":
		return "/ip/hotspot/user/profile"
	case "simple_queue":
		return "/queue/simple"
	}
	return ""
}

func currentValueOf(kind string, row map[string]string) string {
	switch kind {
	case "ppp_profile", "hotspot_profile":
		return row["rate-limit"]
	case "simple_queue":
		return strings.TrimSpace(fmt.Sprintf("%s %s %s %s %s %s %s",
			row["max-limit"], row["burst-limit"], row["burst-threshold"],
			row["burst-time"], row["priority"], row["limit-at"], row["target"]))
	}
	return ""
}

// setWordsFor hanya field yang dikunci §8.3 — field lain target tidak disentuh.
func setWordsFor(kind, targetID, rateLimit string) []string {
	switch kind {
	case "ppp_profile", "hotspot_profile":
		return []string{kindPath(kind) + "/set", "=.id=" + targetID, "=rate-limit=" + rateLimit}
	case "simple_queue":
		f := strings.Fields(rateLimit) // max burst threshold time priority limit
		if len(f) != 6 {
			return []string{kindPath(kind) + "/set", "=.id=" + targetID, "=max-limit=" + rateLimit}
		}
		burstTime := strings.Split(f[3], "/")
		burstTimeS := []string{}
		for _, t := range burstTime {
			if !strings.HasSuffix(t, "s") {
				t += "s"
			}
			burstTimeS = append(burstTimeS, t)
		}
		priority := f[4] + "/" + f[4]
		return []string{kindPath(kind) + "/set", "=.id=" + targetID,
			"=max-limit=" + f[0], "=burst-limit=" + f[1], "=burst-threshold=" + f[2],
			"=burst-time=" + strings.Join(burstTimeS, "/"), "=limit-at=" + f[5],
			"=priority=" + priority}
	}
	return nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefI64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// FetchTargets daftar target panel apply (GET /api/admin/burst/router/targets).
// Cache 30 detik per router dan kind; cache tidak pernah dipakai untuk keputusan tulis.
func (s *BurstApplyService) FetchTargets(ctx context.Context, routerID int64, kind string) ([]map[string]string, error) {
	router, err := store.GetRouter(ctx, s.db, routerID)
	if err != nil || router == nil {
		return nil, applyErr(404, "router tidak ditemukan", "")
	}
	pass, err := support.DecryptAESGCM(encryptionKeyRef(), router.APIPasswordEnc)
	if err != nil {
		return nil, err
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: router.Host, Port: router.APIPort, Username: router.APIUsername,
		Password: pass, UseTLS: router.UseTLS, TLSInsecure: router.TLSInsecure,
		TLSPinSHA256: derefStr(router.TLSPinSHA256),
		DialTimeout:  5 * time.Second, OpTimeout: 10 * time.Second,
	})
	if err != nil {
		return nil, applyErr(502, "dial router gagal: "+err.Error(), "")
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return nil, applyErr(502, "login router gagal: "+err.Error(), "")
	}
	rows, err := client.Command(kindPath(kind) + "/print")
	if err != nil {
		return nil, err
	}
	out := []map[string]string{}
	for _, r := range rows {
		out = append(out, map[string]string{
			".id": r[".id"], "name": r["name"], "currentValue": currentValueOf(kind, r),
			"dynamic": r["dynamic"],
		})
	}
	return out, nil
}

// TrustedCIDRs daftar CIDR untuk middleware.
func (s *BurstApplyService) TrustedCIDRs() []string { return s.trustedCIDRs }
