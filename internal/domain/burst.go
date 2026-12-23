// domain/burst.go — preset dan journal BurstCalc Modul 9 (§4.9, §12.9):
// preset maksimum 100 per admin, nama unik case-insensitive, journal FIFO 200,
// export/import JSON schemaVersion 1.
package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/burst"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// BurstLimitPreset dan BurstLimitJournal (§4.9).
const (
	BurstLimitPreset  = 100
	BurstLimitJournal = 200
)

// BurstService preset dan journal.
type BurstService struct {
	db *store.DB
}

func NewBurstService(db *store.DB) *BurstService { return &BurstService{db: db} }

// SavePreset menyimpan preset dengan validasi input di server (§4.9).
func (s *BurstService) SavePreset(ctx context.Context, adminID int64, name string,
	in burst.Input, packageID *int64, ip string) (*store.BurstPreset, error) {

	rl, _, _, err := burst.CalcFull(in)
	if err != nil {
		return nil, err
	}
	nameKey := strings.ToLower(strings.TrimSpace(name))
	if nameKey == "" {
		return nil, fmt.Errorf("nama preset wajib terisi")
	}
	inputJSON := string(jsonObj(in))
	var saved *store.BurstPreset
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		count, err := store.CountBurstPresetsTx(ctx, tx, adminID)
		if err != nil {
			return err
		}
		if count >= BurstLimitPreset {
			return ErrPresetLimit
		}
		if conflict, err := store.PresetNameExistsTx(ctx, tx, adminID, nameKey, 0); err != nil {
			return err
		} else if conflict {
			return ErrPresetNameConflict
		}
		// Hitung di server dari input: rate-limit tidak pernah dipercaya dari browser.
		p := &store.BurstPreset{
			AdminUserID: adminID, PackageID: packageID,
			Name: name, NameKey: nameKey, InputJSON: inputJSON, RateLimit: rl,
		}
		id, err := store.InsertBurstPresetTx(ctx, tx, p)
		if err != nil {
			return err
		}
		p.ID = id
		saved = p
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionBurstPresetCreate,
			Entity: "burst_preset", EntityID: nameKey, IPAddress: ip,
		})
	})
	return saved, err
}

// UpdatePreset mengubah preset milik admin sendiri.
func (s *BurstService) UpdatePreset(ctx context.Context, adminID, presetID int64,
	name string, in burst.Input, packageID *int64, ip string) error {

	rl, _, _, err := burst.CalcFull(in)
	if err != nil {
		return err
	}
	nameKey := strings.ToLower(strings.TrimSpace(name))
	inputJSON := string(jsonObj(in))
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if conflict, err := store.PresetNameExistsTx(ctx, tx, adminID, nameKey, presetID); err != nil {
			return err
		} else if conflict {
			return ErrPresetNameConflict
		}
		if err := store.UpdateBurstPresetTx(ctx, tx, &store.BurstPreset{
			ID: presetID, AdminUserID: adminID, PackageID: packageID,
			Name: name, NameKey: nameKey, InputJSON: inputJSON, RateLimit: rl,
		}); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionBurstPresetUpdate,
			Entity: "burst_preset", EntityID: nameKey, IPAddress: ip,
		})
	})
}

// DeletePreset hard delete boleh karena bukan data uang (§13).
func (s *BurstService) DeletePreset(ctx context.Context, adminID, presetID int64, ip string) error {
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := store.DeleteBurstPresetTx(ctx, tx, presetID, adminID); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionBurstPresetDelete,
			Entity: "burst_preset", EntityID: fmt.Sprintf("%d", presetID), IPAddress: ip,
		})
	})
	return err
}

// AddJournal menambah entri journal dengan batas FIFO 200 per admin (§4.9).
func (s *BurstService) AddJournal(ctx context.Context, e *store.BurstJournalEntry) error {
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		count, err := store.CountBurstJournalTx(ctx, tx, e.AdminUserID)
		if err != nil {
			return err
		}
		if count >= BurstLimitJournal {
			// FIFO: buang entri calc terlama, apply/restore tetap tersimpan.
			if err := store.TrimBurstJournalTx(ctx, tx, e.AdminUserID, BurstLimitJournal); err != nil {
				return err
			}
		}
		id, err := store.InsertBurstJournalTx(ctx, tx, e)
		if err != nil {
			return err
		}
		e.ID = id
		return nil
	})
	if err != nil {
		return err
	}
	// Trim lanjutan non-transaksi untuk memastikan FIFO.
	return store.TrimBurstJournal(ctx, s.db, e.AdminUserID, BurstLimitJournal)
}

// ExportFile menghasilkan 1 file JSON preset + journal (§4.9).
func (s *BurstService) ExportFile(ctx context.Context, adminID int64) ([]byte, error) {
	presets, err := store.ListBurstPresets(ctx, s.db, adminID)
	if err != nil {
		return nil, err
	}
	journal, err := store.ListBurstJournal(ctx, s.db, adminID, BurstLimitJournal)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"schemaVersion": 1,
		"presets":       presets,
		"journal":       journal,
	}
	return json.Marshal(out)
}

// ImportFile memvalidasi schema version, jumlah entri, dan rentang input sebelum
// menulis; menolak nama preset yang tabrakan dengan pesan eksplisit (§4.9).
func (s *BurstService) ImportFile(ctx context.Context, adminID int64, data []byte, ip string) (int, int, error) {
	var payload struct {
		SchemaVersion int `json:"schemaVersion"`
		Presets       []struct {
			Name      string `json:"name"`
			PackageID *int64 `json:"package_id"`
			InputJSON string `json:"input_json"`
			RateLimit string `json:"rate_limit"`
		} `json:"presets"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, 0, fmt.Errorf("JSON import invalid: %w", err)
	}
	if payload.SchemaVersion != 1 {
		return 0, 0, fmt.Errorf("schemaVersion tidak dikenal: %d", payload.SchemaVersion)
	}
	if len(payload.Presets) > BurstLimitPreset {
		return 0, 0, fmt.Errorf("jumlah preset %d melebihi batas %d", len(payload.Presets), BurstLimitPreset)
	}
	imported := 0
	for _, p := range payload.Presets {
		var in burst.Input
		if err := json.Unmarshal([]byte(p.InputJSON), &in); err != nil {
			return imported, 0, fmt.Errorf("input preset %q invalid: %w", p.Name, err)
		}
		if err := in.Validate(); err != nil {
			return imported, 0, fmt.Errorf("input preset %q di luar rentang: %v", p.Name, err)
		}
		if _, err := s.SavePreset(ctx, adminID, p.Name, in, p.PackageID, ip); err != nil {
			if err == ErrPresetNameConflict {
				return imported, 0, fmt.Errorf("nama preset %q tabrakan dengan preset yang sudah ada", p.Name)
			}
			return imported, 0, err
		}
		imported++
	}
	if err := store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: ActionBurstImport,
		Entity: "burst_preset", IPAddress: ip,
		DetailJSON: jsonObj(map[string]any{"imported": imported}),
	}); err != nil {
		return imported, 0, err
	}
	return imported, 0, nil
}

var _ = support.Now
