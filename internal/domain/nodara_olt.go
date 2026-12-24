// nodara_olt.go — sinkronisasi status ONU dari sumber OLT (§12.10 OLT, §14.13.8):
// SNMP lewat profil vendor, atau import file. Hasil pencocokan menempel ke
// pelanggan (serial → MAC → ikatan manual); ONU tanpa pasangan tetap tersimpan
// sebagai temuan tanpa membuat pelanggan. Sinkron gagal tidak mengubah mapping
// dan titik pelanggan.
package domain

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/nodara"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// OLTProviders sumber provider per nama; file-import selalu tersedia,
// snmp lewat profil vendor di internal/nodara.
func oltProvider(provider string) (nodara.OLTProvider, error) {
	switch provider {
	case "snmp":
		return nodara.SNMPONUProvider{}, nil
	case "file-import", "file":
		return nodara.FileOLTProvider{}, nil
	}
	return nil, fmt.Errorf("provider OLT %q tidak dikenal", provider)
}

// SyncOLTSource menjalankan sinkron 1 sumber OLT aktif: fetch → match → simpan.
// Mengembalikan jumlah ONU ditemukan dan jumlah yang berubah.
func (s *NodaraService) SyncOLTSource(ctx context.Context, sourceID int64) (total, changed int, err error) {
	src, err := s.db.GetOLTSource(ctx, sourceID)
	if err != nil || src == nil {
		return 0, 0, fmt.Errorf("sumber OLT %d tidak ditemukan", sourceID)
	}
	if src.Provider == "none" {
		return 0, 0, fmt.Errorf("sumber OLT %d bertipe none", sourceID)
	}
	prov, err := oltProvider(src.Provider)
	if err != nil {
		_ = s.db.MarkOLTSourceSync(ctx, sourceID, false, err.Error())
		return 0, 0, err
	}
	secret := resolveSecretRef(src.SecretRef, s.cfg)
	cfg := nodara.SourceConfig{
		VendorProfile: src.VendorProfile, Host: src.Host, Port: src.Port,
		ConfigJSON: src.ConfigJSON,
	}
	onus, fetchErr := prov.Fetch(ctx, cfg, secret)
	now := s.nowFn()
	if fetchErr != nil {
		_ = s.db.MarkOLTSourceSync(ctx, sourceID, false, fetchErr.Error())
		_, _ = s.db.InsertNodaraSyncRun(ctx, "olt", src.Provider, "gagal", 0, 0, fetchErr.Error())
		return 0, 0, fmt.Errorf("fetch OLT gagal: %w", fetchErr)
	}

	// Referensi ikatan pelanggan: serial/MAC yang tersimpan di customers.
	customers, _ := s.db.ListNodaraCustomers(ctx, derefI64(src.RouterID), false, 0)
	refs := make([]nodara.CustomerONURef, 0, len(customers))
	for _, c := range customers {
		if c.OnuSerial == "" && c.OnuMAC == "" {
			continue
		}
		refs = append(refs, nodara.CustomerONURef{CustomerID: c.ID, Serial: c.OnuSerial, MAC: c.OnuMAC})
	}
	matches := nodara.MatchONUs(onus, refs)
	ts := support.FormatTS(now)
	for _, m := range matches {
		onu := m.ONU
		prev, _ := s.db.GetONUStatusByCustomer(ctx, derefI64(m.CustomerID))
		changedFlag := prev == nil || prev.Status != string(onu.Status) || prev.Serial != onu.Serial
		row := &store.NodaraONUStatus{
			SourceID: sourceID, NodeID: src.NodeID, CustomerID: m.CustomerID,
			OnuKey: onu.Key, PonLabel: onu.PonLabel, Serial: onu.Serial, Mac: onu.MAC,
			Status: string(onu.Status), RxDbm: onu.RxDbm, TxDbm: onu.TxDbm,
			LastChangeAt: onu.LastChangeAt, LastSeenAt: ts,
		}
		if err := s.db.UpsertONUStatus(ctx, row); err != nil {
			slog.Warn("nodara olt: simpan onu gagal", "key", onu.Key, "err", err)
			continue
		}
		if m.CustomerID != nil && onu.Serial != "" {
			_ = s.db.UpdateCustomerONU(ctx, *m.CustomerID, onu.Serial, onu.MAC)
		}
		total++
		if changedFlag {
			changed++
		}
	}
	_ = s.db.MarkOLTSourceSync(ctx, sourceID, true, "")
	_, _ = s.db.InsertNodaraSyncRun(ctx, "olt", src.Provider, "ok", total, changed, "")
	slog.Info("nodara olt: sinkron selesai", "source", src.Name, "total", total, "changed", changed)
	return total, changed, nil
}

// SyncOLTFile import file daftar ONU lewat CLI nodara-import-onu (§12.10 Import
// CSV Nodara sisi OLT): parse, lalu match dan simpan pada sumber bertipe file.
func (s *NodaraService) SyncOLTFile(ctx context.Context, sourceID int64, filename string, data []byte, maxBytes int64) (total, changed int, rejected []nodara.RowError, err error) {
	onus, rejected, err := nodara.ParseONUFileReport(data, maxBytes)
	if err != nil {
		return 0, 0, rejected, err
	}
	src, err := s.db.GetOLTSource(ctx, sourceID)
	if err != nil || src == nil {
		return 0, 0, rejected, fmt.Errorf("sumber OLT %d tidak ditemukan", sourceID)
	}
	customers, _ := s.db.ListNodaraCustomers(ctx, derefI64(src.RouterID), false, 0)
	refs := make([]nodara.CustomerONURef, 0, len(customers))
	for _, c := range customers {
		refs = append(refs, nodara.CustomerONURef{CustomerID: c.ID, Serial: c.OnuSerial, MAC: c.OnuMAC})
	}
	matches := nodara.MatchONUs(onus, refs)
	ts := support.FormatTS(s.nowFn())
	for _, m := range matches {
		onu := m.ONU
		prev, _ := s.db.GetONUStatusByCustomer(ctx, derefI64(m.CustomerID))
		changedFlag := prev == nil || prev.Status != string(onu.Status) || prev.Serial != onu.Serial
		row := &store.NodaraONUStatus{
			SourceID: sourceID, NodeID: src.NodeID, CustomerID: m.CustomerID,
			OnuKey: onu.Key, PonLabel: onu.PonLabel, Serial: onu.Serial, Mac: onu.MAC,
			Status: string(onu.Status), RxDbm: onu.RxDbm, TxDbm: onu.TxDbm,
			LastChangeAt: onu.LastChangeAt, LastSeenAt: ts,
		}
		if err := s.db.UpsertONUStatus(ctx, row); err != nil {
			continue
		}
		if m.CustomerID != nil && onu.Serial != "" {
			_ = s.db.UpdateCustomerONU(ctx, *m.CustomerID, onu.Serial, onu.MAC)
		}
		total++
		if changedFlag {
			changed++
		}
	}
	_ = s.db.MarkOLTSourceSync(ctx, sourceID, true, "")
	_, _ = s.db.InsertNodaraSyncRun(ctx, "olt", "file-import", "ok", total, changed, "")
	return total, changed, rejected, nil
}

// syncStateAge label kepastian tampilan UI (§12.10 OLT).
func certaintyFor(pppoeOnline bool, onuStatus string) string {
	var onu *nodara.ONU
	if onuStatus != "" {
		onu = &nodara.ONU{Status: nodara.ONUStatus(onuStatus)}
	}
	return nodara.CertaintyLabel(pppoeOnline, onu)
}

// guard waktu sinkron minimal supaya OLT tidak dipoll lebih cepat dari timeout.
const minOLTSyncInterval = 10 * time.Second
