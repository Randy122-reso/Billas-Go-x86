// repo_nodara.go — akses data Modul 11 Nodara (§11.2, §12.10 dokumen rencana).
// Fungsi di sini hanya menyentuh kolom kepemilikan Nodara (§4.11): online/offline,
// temuan secret, topologi, peta, notifikasi. Kolom billing (nama, paket, tempo,
// saldo, status langganan) tidak pernah ditulis dari jalur ini.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// ==== nodara_nodes ====

// NodaraNode satu titik topologi: olt, pon, odc, atau odp.
type NodaraNode struct {
	ID             int64
	RouterID       int64
	ParentID       *int64
	Type           string // olt|pon|odc|odp
	Kode           string
	DisplayCode    string
	Name           string
	Wilayah        string
	WilayahManual  int
	Suffix         string
	AlamatAuto     string
	Latitude       *float64
	Longitude      *float64
	PointUpdatedAt *string
	PointUpdatedBy *int64
	KapasitasPort  *int
	Status         string // hijau|kuning|kuning_tua|merah|abu
	StatusSince    *string
	EligibleCount  int
	OnlineCount    int
	OfflineCount   int
	IsActive       int
	Notes          string
	CreatedAt      string
	UpdatedAt      string
}

const nodeCols = `id, router_id, parent_id, type, kode, display_code, name, wilayah, wilayah_manual,
        suffix, alamat_auto, latitude, longitude, point_updated_at, point_updated_by, kapasitas_port,
        status, status_since, eligible_count, online_count, offline_count, is_active, notes, created_at, updated_at`

// Urutan topologi normatif: OLT lalu PON, ODC, ODP, lalu nama.
const nodeOrder = `ORDER BY CASE type WHEN 'olt' THEN 0 WHEN 'pon' THEN 1 WHEN 'odc' THEN 2 WHEN 'odp' THEN 3 ELSE 4 END, name, id`

func scanNode(sc interface{ Scan(...any) error }) (*NodaraNode, error) {
	n := &NodaraNode{}
	var parent, pointBy, kap sql.NullInt64
	var lat, lng sql.NullFloat64
	var pointAt, statusSince sql.NullString
	err := sc.Scan(&n.ID, &n.RouterID, &parent, &n.Type, &n.Kode, &n.DisplayCode, &n.Name,
		&n.Wilayah, &n.WilayahManual, &n.Suffix, &n.AlamatAuto, &lat, &lng, &pointAt, &pointBy,
		&kap, &n.Status, &statusSince, &n.EligibleCount, &n.OnlineCount, &n.OfflineCount,
		&n.IsActive, &n.Notes, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if parent.Valid {
		v := parent.Int64
		n.ParentID = &v
	}
	if lat.Valid {
		v := lat.Float64
		n.Latitude = &v
	}
	if lng.Valid {
		v := lng.Float64
		n.Longitude = &v
	}
	if pointAt.Valid && pointAt.String != "" {
		s := pointAt.String
		n.PointUpdatedAt = &s
	}
	if pointBy.Valid {
		v := pointBy.Int64
		n.PointUpdatedBy = &v
	}
	if kap.Valid {
		v := int(kap.Int64)
		n.KapasitasPort = &v
	}
	if statusSince.Valid && statusSince.String != "" {
		s := statusSince.String
		n.StatusSince = &s
	}
	return n, nil
}

// CreateNode menyimpan node baru; hierarki (induk OLT→PON→ODC→ODP) dijaga
// service. IsActive 0 dianggap belum diisi dan dibuat aktif (default skema 1);
// penonaktifan node kosong lewat DeactivateNode.
func (d *DB) CreateNode(ctx context.Context, n *NodaraNode) (int64, error) {
	now := tsNow()
	created := n.CreatedAt
	if created == "" {
		created = now
	}
	updated := n.UpdatedAt
	if updated == "" {
		updated = now
	}
	status := n.Status
	if status == "" {
		status = "abu" // default skema §11.2
	}
	isActive := n.IsActive
	if isActive == 0 {
		isActive = 1
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_nodes(router_id, parent_id, type, kode, display_code, name, wilayah,
                        wilayah_manual, suffix, alamat_auto, latitude, longitude, point_updated_at, point_updated_by,
                        kapasitas_port, status, status_since, eligible_count, online_count, offline_count,
                        is_active, notes, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.RouterID, nullIntPtr(n.ParentID), n.Type, n.Kode, n.DisplayCode, n.Name, n.Wilayah,
		n.WilayahManual, n.Suffix, n.AlamatAuto, nullFloatPtr(n.Latitude), nullFloatPtr(n.Longitude),
		nullStrPtr(n.PointUpdatedAt), nullIntPtr(n.PointUpdatedBy), nullIntVal(n.KapasitasPort),
		status, nullStrPtr(n.StatusSince), n.EligibleCount, n.OnlineCount, n.OfflineCount,
		isActive, n.Notes, created, updated)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateNode menulis ulang seluruh kolom node kecuali id dan created_at.
// Cache status sebaiknya lewat UpdateNodeStatus (poller), bukan sini.
func (d *DB) UpdateNode(ctx context.Context, n *NodaraNode) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_nodes SET router_id=?, parent_id=?, type=?, kode=?, display_code=?, name=?,
                        wilayah=?, wilayah_manual=?, suffix=?, alamat_auto=?, latitude=?, longitude=?,
                        point_updated_at=?, point_updated_by=?, kapasitas_port=?, status=?, status_since=?,
                        eligible_count=?, online_count=?, offline_count=?, is_active=?, notes=?, updated_at=?
                WHERE id=?`,
		n.RouterID, nullIntPtr(n.ParentID), n.Type, n.Kode, n.DisplayCode, n.Name, n.Wilayah,
		n.WilayahManual, n.Suffix, n.AlamatAuto, nullFloatPtr(n.Latitude), nullFloatPtr(n.Longitude),
		nullStrPtr(n.PointUpdatedAt), nullIntPtr(n.PointUpdatedBy), nullIntVal(n.KapasitasPort),
		n.Status, nullStrPtr(n.StatusSince), n.EligibleCount, n.OnlineCount, n.OfflineCount,
		n.IsActive, n.Notes, tsNow(), n.ID)
	return err
}

// DeactivateNode menonaktifkan node kosong; node tidak pernah di-hard-delete
// selama masih punya anak atau pelanggan (§4.11).
func (d *DB) DeactivateNode(ctx context.Context, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE nodara_nodes SET is_active=0, updated_at=? WHERE id=?", tsNow(), id)
	return err
}

func (d *DB) GetNode(ctx context.Context, id int64) (*NodaraNode, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+nodeCols+" FROM nodara_nodes WHERE id=?", id)
	n, err := scanNode(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return n, err
}

// ListNodes mengembalikan node satu router; routerID <= 0 berarti semua router.
func (d *DB) ListNodes(ctx context.Context, routerID int64) ([]*NodaraNode, error) {
	q := "SELECT " + nodeCols + " FROM nodara_nodes"
	args := []any{}
	if routerID > 0 {
		q += " WHERE router_id = ?"
		args = append(args, routerID)
	}
	q += " " + nodeOrder
	return queryNodes(ctx, d, q, args...)
}

func (d *DB) ListActiveNodes(ctx context.Context) ([]*NodaraNode, error) {
	q := "SELECT " + nodeCols + " FROM nodara_nodes WHERE is_active = 1 " + nodeOrder
	return queryNodes(ctx, d, q)
}

func queryNodes(ctx context.Context, d *DB, q string, args ...any) ([]*NodaraNode, error) {
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraNode{}
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CountNodeChildren menghitung anak aktif (penjaga non-hard-delete).
func (d *DB) CountNodeChildren(ctx context.Context, id int64) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM nodara_nodes WHERE parent_id=? AND is_active=1", id).Scan(&n)
	return n, err
}

// CountNodeCustomers menghitung pelanggan menempel ODP ini (semua status).
func (d *DB) CountNodeCustomers(ctx context.Context, id int64) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM customers WHERE odp_id=?", id).Scan(&n)
	return n, err
}

// UpdateNodeStatus menyimpan cache status + hitungan eligible/online/offline.
// Dipanggil poller/service status, bukan handler admin.
func (d *DB) UpdateNodeStatus(ctx context.Context, id int64, status string, statusSince *string, eligible, online, offline int) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_nodes SET status=?, status_since=?, eligible_count=?, online_count=?,
                        offline_count=?, updated_at=? WHERE id=?`,
		status, nullStrPtr(statusSince), eligible, online, offline, tsNow(), id)
	return err
}

// DisplayCodeExists memeriksa keunikan kode tampil per router per tipe
// (partial index idx_nodara_nodes_display_code; kode kosong tidak ikut unik).
func (d *DB) DisplayCodeExists(ctx context.Context, routerID int64, typ, displayCode string, excludeID int64) (bool, error) {
	if displayCode == "" {
		return false, nil
	}
	var n int
	err := d.Read.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM nodara_nodes
                WHERE router_id=? AND type=? AND display_code=? AND id<>?`,
		routerID, typ, displayCode, excludeID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ==== nodara_events ====

// NodaraEvent jejak kejadian monitoring; nullable kolom event bisa tanpa router/node.
type NodaraEvent struct {
	ID         int64
	RouterID   *int64
	NodeID     *int64
	CustomerID *int64
	Type       string
	Severity   string // info|warning|critical
	Title      string
	Detail     string
	DetailJSON string
	CreatedAt  string
}

const eventCols = `id, router_id, node_id, customer_id, type, severity, title, detail, detail_json, created_at`

func scanNodaraEvent(sc interface{ Scan(...any) error }) (*NodaraEvent, error) {
	e := &NodaraEvent{}
	var router, node, customer sql.NullInt64
	err := sc.Scan(&e.ID, &router, &node, &customer, &e.Type, &e.Severity, &e.Title,
		&e.Detail, &e.DetailJSON, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	if router.Valid {
		v := router.Int64
		e.RouterID = &v
	}
	if node.Valid {
		v := node.Int64
		e.NodeID = &v
	}
	if customer.Valid {
		v := customer.Int64
		e.CustomerID = &v
	}
	return e, nil
}

func (d *DB) InsertNodaraEvent(ctx context.Context, e *NodaraEvent) (int64, error) {
	created := e.CreatedAt
	if created == "" {
		created = tsNow()
	}
	sev := e.Severity
	if sev == "" {
		sev = "info"
	}
	dj := e.DetailJSON
	if dj == "" {
		dj = "{}"
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_events(router_id, node_id, customer_id, type, severity, title, detail, detail_json, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullIntPtr(e.RouterID), nullIntPtr(e.NodeID), nullIntPtr(e.CustomerID),
		e.Type, sev, e.Title, e.Detail, dj, created)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListNodaraEvents filter opsional: routerID/nodeID 0 dan severity "" berarti tanpa filter.
func (d *DB) ListNodaraEvents(ctx context.Context, routerID, nodeID int64, severity string, limit int) ([]*NodaraEvent, error) {
	q := "SELECT " + eventCols + " FROM nodara_events WHERE 1=1"
	args := []any{}
	if routerID > 0 {
		q += " AND router_id = ?"
		args = append(args, routerID)
	}
	if nodeID > 0 {
		q += " AND node_id = ?"
		args = append(args, nodeID)
	}
	if severity != "" {
		q += " AND severity = ?"
		args = append(args, severity)
	}
	q += " ORDER BY created_at DESC, id DESC"
	if limit > 0 {
		q += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraEvent{}
	for rows.Next() {
		e, err := scanNodaraEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountRecentNodaraEvents menghitung event sejak waktu tertentu (uji beban event).
func (d *DB) CountRecentNodaraEvents(ctx context.Context, since string) (int, error) {
	var n int
	err := d.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM nodara_events WHERE created_at >= ?", since).Scan(&n)
	return n, err
}

// ==== nodara_discovered_secrets ====

// NodaraDiscoveredSecret secret di router yang belum terpetakan ke pelanggan (§4.11).
type NodaraDiscoveredSecret struct {
	ID             int64
	RouterID       int64
	PppoeUsername  string
	SecretProfile  string
	SecretDisabled int
	SecretComment  string
	Online         int
	LastIP         string
	LastCallerID   string
	Status         string // baru|terhubung|diabaikan
	CustomerID     *int64
	FirstSeenAt    string
	LastSeenAt     string
	ResolvedAt     *string
	ResolvedBy     *int64
}

const discoveredCols = `id, router_id, pppoe_username, secret_profile, secret_disabled, secret_comment,
        online, last_ip, last_caller_id, status, customer_id, first_seen_at, last_seen_at, resolved_at, resolved_by`

func scanDiscovered(sc interface{ Scan(...any) error }) (*NodaraDiscoveredSecret, error) {
	s := &NodaraDiscoveredSecret{}
	var customer sql.NullInt64
	var resolvedAt sql.NullString
	var resolvedBy sql.NullInt64
	err := sc.Scan(&s.ID, &s.RouterID, &s.PppoeUsername, &s.SecretProfile, &s.SecretDisabled,
		&s.SecretComment, &s.Online, &s.LastIP, &s.LastCallerID, &s.Status, &customer,
		&s.FirstSeenAt, &s.LastSeenAt, &resolvedAt, &resolvedBy)
	if err != nil {
		return nil, err
	}
	if customer.Valid {
		v := customer.Int64
		s.CustomerID = &v
	}
	if resolvedAt.Valid && resolvedAt.String != "" {
		v := resolvedAt.String
		s.ResolvedAt = &v
	}
	if resolvedBy.Valid {
		v := resolvedBy.Int64
		s.ResolvedBy = &v
	}
	return s, nil
}

// UpsertDiscoveredSecret unik (router_id, pppoe_username). Saat sudah ada, hanya
// keadaan polling yang diperbarui; status, first_seen, dan keputusan admin
// (customer_id/resolved) tidak ditimpa.
func (d *DB) UpsertDiscoveredSecret(ctx context.Context, s *NodaraDiscoveredSecret) error {
	now := tsNow()
	first := s.FirstSeenAt
	if first == "" {
		first = now
	}
	last := s.LastSeenAt
	if last == "" {
		last = now
	}
	status := s.Status
	if status == "" {
		status = "baru"
	}
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_discovered_secrets(router_id, pppoe_username, secret_profile, secret_disabled,
                        secret_comment, online, last_ip, last_caller_id, status, customer_id, first_seen_at, last_seen_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(router_id, pppoe_username) DO UPDATE SET
                        secret_profile = excluded.secret_profile,
                        secret_disabled = excluded.secret_disabled,
                        secret_comment = excluded.secret_comment,
                        online = excluded.online,
                        last_ip = excluded.last_ip,
                        last_caller_id = excluded.last_caller_id,
                        last_seen_at = excluded.last_seen_at`,
		s.RouterID, s.PppoeUsername, s.SecretProfile, s.SecretDisabled, s.SecretComment,
		s.Online, s.LastIP, s.LastCallerID, status, nullIntPtr(s.CustomerID), first, last)
	return err
}

// ListDiscoveredSecrets; status "" berarti semua.
func (d *DB) ListDiscoveredSecrets(ctx context.Context, status string) ([]*NodaraDiscoveredSecret, error) {
	q := "SELECT " + discoveredCols + " FROM nodara_discovered_secrets"
	args := []any{}
	if status != "" {
		q += " WHERE status = ?"
		args = append(args, status)
	}
	q += " ORDER BY id DESC"
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraDiscoveredSecret{}
	for rows.Next() {
		s, err := scanDiscovered(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ResolveDiscoveredSecret menyimpan keputusan admin: terhubung ke pelanggan atau diabaikan.
func (d *DB) ResolveDiscoveredSecret(ctx context.Context, id int64, status string, customerID *int64, userID int64) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_discovered_secrets SET status=?, customer_id=?, resolved_at=?, resolved_by=?
                WHERE id=?`,
		status, nullIntPtr(customerID), tsNow(), nullID(userID), id)
	return err
}

// ==== nodara_olt_sources ====

// NodaraOLTSource satu sumber data OLT: none, snmp, atau file-import (§4.11).
type NodaraOLTSource struct {
	ID            int64
	RouterID      *int64
	NodeID        *int64
	Name          string
	Provider      string // none|snmp|file-import
	VendorProfile string
	Host          string
	Port          int
	SecretRef     string
	ConfigJSON    string
	IsActive      int
	LastSyncAt    *string
	LastSyncOKAt  *string
	LastError     string
	CreatedAt     string
	UpdatedAt     string
}

const oltSourceCols = `id, router_id, node_id, name, provider, vendor_profile, host, port, secret_ref,
        config_json, is_active, last_sync_at, last_sync_ok_at, last_error, created_at, updated_at`

func scanOLTSource(sc interface{ Scan(...any) error }) (*NodaraOLTSource, error) {
	s := &NodaraOLTSource{}
	var router, node sql.NullInt64
	var lastSync, lastSyncOK sql.NullString
	err := sc.Scan(&s.ID, &router, &node, &s.Name, &s.Provider, &s.VendorProfile, &s.Host,
		&s.Port, &s.SecretRef, &s.ConfigJSON, &s.IsActive, &lastSync, &lastSyncOK,
		&s.LastError, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if router.Valid {
		v := router.Int64
		s.RouterID = &v
	}
	if node.Valid {
		v := node.Int64
		s.NodeID = &v
	}
	if lastSync.Valid && lastSync.String != "" {
		v := lastSync.String
		s.LastSyncAt = &v
	}
	if lastSyncOK.Valid && lastSyncOK.String != "" {
		v := lastSyncOK.String
		s.LastSyncOKAt = &v
	}
	return s, nil
}

func (d *DB) CreateOLTSource(ctx context.Context, s *NodaraOLTSource) (int64, error) {
	now := tsNow()
	created := s.CreatedAt
	if created == "" {
		created = now
	}
	updated := s.UpdatedAt
	if updated == "" {
		updated = now
	}
	provider := s.Provider
	if provider == "" {
		provider = "none"
	}
	port := s.Port
	if port == 0 {
		port = 161 // default skema §11.2
	}
	cfg := s.ConfigJSON
	if cfg == "" {
		cfg = "{}"
	}
	isActive := s.IsActive
	if isActive == 0 {
		isActive = 1 // default skema §11.2; penonaktifan lewat DeactivateOLTSource
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_olt_sources(router_id, node_id, name, provider, vendor_profile, host, port,
                        secret_ref, config_json, is_active, last_error, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullIntPtr(s.RouterID), nullIntPtr(s.NodeID), s.Name, provider, s.VendorProfile, s.Host,
		port, s.SecretRef, cfg, isActive, s.LastError, created, updated)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateOLTSource memperbarui konfigurasi sumber; waktu sync dikelola MarkOLTSourceSync.
func (d *DB) UpdateOLTSource(ctx context.Context, s *NodaraOLTSource) error {
	provider := s.Provider
	if provider == "" {
		provider = "none"
	}
	port := s.Port
	if port == 0 {
		port = 161
	}
	cfg := s.ConfigJSON
	if cfg == "" {
		cfg = "{}"
	}
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_olt_sources SET router_id=?, node_id=?, name=?, provider=?, vendor_profile=?,
                        host=?, port=?, secret_ref=?, config_json=?, is_active=?, last_error=?, updated_at=?
                WHERE id=?`,
		nullIntPtr(s.RouterID), nullIntPtr(s.NodeID), s.Name, provider, s.VendorProfile, s.Host,
		port, s.SecretRef, cfg, s.IsActive, s.LastError, tsNow(), s.ID)
	return err
}

func (d *DB) DeactivateOLTSource(ctx context.Context, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE nodara_olt_sources SET is_active=0, updated_at=? WHERE id=?", tsNow(), id)
	return err
}

func (d *DB) ListOLTSources(ctx context.Context, activeOnly bool) ([]*NodaraOLTSource, error) {
	q := "SELECT " + oltSourceCols + " FROM nodara_olt_sources"
	if activeOnly {
		q += " WHERE is_active = 1"
	}
	q += " ORDER BY id"
	rows, err := d.Read.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraOLTSource{}
	for rows.Next() {
		s, err := scanOLTSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) GetOLTSource(ctx context.Context, id int64) (*NodaraOLTSource, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+oltSourceCols+" FROM nodara_olt_sources WHERE id=?", id)
	s, err := scanOLTSource(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// MarkOLTSourceSync mencatat hasil sync: last_sync_at selalu, last_sync_ok_at
// hanya saat sukses, last_error dari pesan pemanggil.
func (d *DB) MarkOLTSourceSync(ctx context.Context, id int64, ok bool, errMsg string) error {
	now := tsNow()
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_olt_sources SET last_sync_at=?, last_sync_ok_at=CASE WHEN ? THEN ? ELSE last_sync_ok_at END,
                        last_error=?, updated_at=? WHERE id=?`,
		now, boolInt(ok), now, errMsg, now, id)
	return err
}

// ==== nodara_onu_status ====

// NodaraONUStatus keadaan 1 ONU hasil provider OLT (serial/MAC/Rx/Tx).
type NodaraONUStatus struct {
	ID           int64
	SourceID     int64
	NodeID       *int64
	CustomerID   *int64
	OnuKey       string
	PonLabel     string
	Serial       string
	Mac          string
	Status       string // online|offline|los|dying_gasp|unknown
	RxDbm        *float64
	TxDbm        *float64
	LastChangeAt *string
	LastSeenAt   string
}

const onuCols = `id, source_id, node_id, customer_id, onu_key, pon_label, serial, mac, status,
        rx_dbm, tx_dbm, last_change_at, last_seen_at`

func scanONU(sc interface{ Scan(...any) error }) (*NodaraONUStatus, error) {
	s := &NodaraONUStatus{}
	var node, customer sql.NullInt64
	var rx, tx sql.NullFloat64
	var lastChange sql.NullString
	err := sc.Scan(&s.ID, &s.SourceID, &node, &customer, &s.OnuKey, &s.PonLabel, &s.Serial,
		&s.Mac, &s.Status, &rx, &tx, &lastChange, &s.LastSeenAt)
	if err != nil {
		return nil, err
	}
	if node.Valid {
		v := node.Int64
		s.NodeID = &v
	}
	if customer.Valid {
		v := customer.Int64
		s.CustomerID = &v
	}
	if rx.Valid {
		v := rx.Float64
		s.RxDbm = &v
	}
	if tx.Valid {
		v := tx.Float64
		s.TxDbm = &v
	}
	if lastChange.Valid && lastChange.String != "" {
		v := lastChange.String
		s.LastChangeAt = &v
	}
	return s, nil
}

// UpsertONUStatus unik (source_id, onu_key); keadaan terakhir selalu ditimpa.
func (d *DB) UpsertONUStatus(ctx context.Context, s *NodaraONUStatus) error {
	lastSeen := s.LastSeenAt
	if lastSeen == "" {
		lastSeen = tsNow()
	}
	status := s.Status
	if status == "" {
		status = "unknown"
	}
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_onu_status(source_id, node_id, customer_id, onu_key, pon_label, serial, mac,
                        status, rx_dbm, tx_dbm, last_change_at, last_seen_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(source_id, onu_key) DO UPDATE SET
                        node_id = excluded.node_id,
                        customer_id = excluded.customer_id,
                        pon_label = excluded.pon_label,
                        serial = excluded.serial,
                        mac = excluded.mac,
                        status = excluded.status,
                        rx_dbm = excluded.rx_dbm,
                        tx_dbm = excluded.tx_dbm,
                        last_change_at = excluded.last_change_at,
                        last_seen_at = excluded.last_seen_at`,
		s.SourceID, nullIntPtr(s.NodeID), nullIntPtr(s.CustomerID), s.OnuKey, s.PonLabel,
		s.Serial, s.Mac, status, nullFloatPtr(s.RxDbm), nullFloatPtr(s.TxDbm),
		nullStrPtr(s.LastChangeAt), lastSeen)
	return err
}

func (d *DB) ListONUStatus(ctx context.Context, sourceID int64) ([]*NodaraONUStatus, error) {
	rows, err := d.Read.QueryContext(ctx,
		"SELECT "+onuCols+" FROM nodara_onu_status WHERE source_id=? ORDER BY onu_key", sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraONUStatus{}
	for rows.Next() {
		s, err := scanONU(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *DB) GetONUStatusByCustomer(ctx context.Context, customerID int64) (*NodaraONUStatus, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+onuCols+" FROM nodara_onu_status WHERE customer_id=? ORDER BY id DESC LIMIT 1", customerID)
	s, err := scanONU(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// ==== nodara_sync_runs ====

// InsertNodaraSyncRun mencatat riwayat sync poller/OLT untuk audit umur data.
func (d *DB) InsertNodaraSyncRun(ctx context.Context, source, kind, status string, total, changed int, message string) (int64, error) {
	now := tsNow()
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_sync_runs(source, kind, status, total, changed, message, started_at, finished_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		source, kind, status, total, changed, message, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ==== nodara_notification_channels ====

// NodaraChannel kanal notifikasi: telegram, webhook, email, whatsapp, ntfy.
type NodaraChannel struct {
	ID          int64
	Name        string
	Type        string
	ConfigJSON  string
	SecretRef   string
	MinSeverity string
	IsActive    int
	LastTestAt  *string
	LastTestOK  *int
	CreatedAt   string
	UpdatedAt   string
}

const channelCols = `id, name, type, config_json, secret_ref, min_severity, is_active,
        last_test_at, last_test_ok, created_at, updated_at`

func scanChannel(sc interface{ Scan(...any) error }) (*NodaraChannel, error) {
	c := &NodaraChannel{}
	var lastTestAt sql.NullString
	var lastTestOK sql.NullInt64
	err := sc.Scan(&c.ID, &c.Name, &c.Type, &c.ConfigJSON, &c.SecretRef, &c.MinSeverity,
		&c.IsActive, &lastTestAt, &lastTestOK, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if lastTestAt.Valid && lastTestAt.String != "" {
		v := lastTestAt.String
		c.LastTestAt = &v
	}
	if lastTestOK.Valid {
		v := int(lastTestOK.Int64)
		c.LastTestOK = &v
	}
	return c, nil
}

func (d *DB) CreateChannel(ctx context.Context, c *NodaraChannel) (int64, error) {
	now := tsNow()
	created := c.CreatedAt
	if created == "" {
		created = now
	}
	updated := c.UpdatedAt
	if updated == "" {
		updated = now
	}
	cfg := c.ConfigJSON
	if cfg == "" {
		cfg = "{}"
	}
	sev := c.MinSeverity
	if sev == "" {
		sev = "critical" // default skema §11.2
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_notification_channels(name, type, config_json, secret_ref, min_severity,
                        is_active, created_at, updated_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Type, cfg, c.SecretRef, sev, c.IsActive, created, updated)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) UpdateChannel(ctx context.Context, c *NodaraChannel) error {
	cfg := c.ConfigJSON
	if cfg == "" {
		cfg = "{}"
	}
	sev := c.MinSeverity
	if sev == "" {
		sev = "critical"
	}
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_notification_channels SET name=?, type=?, config_json=?, secret_ref=?,
                        min_severity=?, is_active=?, updated_at=? WHERE id=?`,
		c.Name, c.Type, cfg, c.SecretRef, sev, c.IsActive, tsNow(), c.ID)
	return err
}

func (d *DB) DeactivateChannel(ctx context.Context, id int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE nodara_notification_channels SET is_active=0, updated_at=? WHERE id=?", tsNow(), id)
	return err
}

func (d *DB) ListChannels(ctx context.Context, activeOnly bool) ([]*NodaraChannel, error) {
	q := "SELECT " + channelCols + " FROM nodara_notification_channels"
	if activeOnly {
		q += " WHERE is_active = 1"
	}
	q += " ORDER BY id"
	rows, err := d.Read.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*NodaraChannel{}
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (d *DB) GetChannel(ctx context.Context, id int64) (*NodaraChannel, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+channelCols+" FROM nodara_notification_channels WHERE id=?", id)
	c, err := scanChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

// MarkChannelTest menyimpan hasil uji kirim kanal (tombol "uji" di admin).
func (d *DB) MarkChannelTest(ctx context.Context, id int64, ok bool) error {
	now := tsNow()
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_notification_channels SET last_test_at=?, last_test_ok=?, updated_at=? WHERE id=?`,
		now, boolInt(ok), now, id)
	return err
}

// ==== nodara_notification_outbox ====

// NodaraOutboxItem antrean kirim per kanal; kanal adalah pelanggan outbox (§12.10).
type NodaraOutboxItem struct {
	ID            int64
	ChannelID     int64
	EventID       *int64
	NodeID        *int64
	RouterID      *int64
	DedupKey      string
	Title         string
	Body          string
	Status        string // pending|sending|sent|failed|expired
	Attempts      int
	NextAttemptAt string
	LastError     string
	SentAt        *string
	CreatedAt     string
}

const outboxCols = `id, channel_id, event_id, node_id, router_id, dedup_key, title, body, status,
        attempts, next_attempt_at, last_error, sent_at, created_at`

func scanOutbox(sc interface{ Scan(...any) error }) (*NodaraOutboxItem, error) {
	o := &NodaraOutboxItem{}
	var eventID, nodeID, routerID sql.NullInt64
	var sentAt sql.NullString
	err := sc.Scan(&o.ID, &o.ChannelID, &eventID, &nodeID, &routerID, &o.DedupKey, &o.Title,
		&o.Body, &o.Status, &o.Attempts, &o.NextAttemptAt, &o.LastError, &sentAt, &o.CreatedAt)
	if err != nil {
		return nil, err
	}
	if eventID.Valid {
		v := eventID.Int64
		o.EventID = &v
	}
	if nodeID.Valid {
		v := nodeID.Int64
		o.NodeID = &v
	}
	if routerID.Valid {
		v := routerID.Int64
		o.RouterID = &v
	}
	if sentAt.Valid && sentAt.String != "" {
		v := sentAt.String
		o.SentAt = &v
	}
	return o, nil
}

// InsertOutbox menambah item antrean; duplikat (channel_id, dedup_key) diabaikan
// tanpa error sesuai kontrak dedup §12.10.
func (d *DB) InsertOutbox(ctx context.Context, item *NodaraOutboxItem) error {
	now := tsNow()
	status := item.Status
	if status == "" {
		status = "pending"
	}
	next := item.NextAttemptAt
	if next == "" {
		next = now
	}
	created := item.CreatedAt
	if created == "" {
		created = now
	}
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_notification_outbox(channel_id, event_id, node_id, router_id, dedup_key,
                        title, body, status, attempts, next_attempt_at, last_error, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(channel_id, dedup_key) DO NOTHING`,
		item.ChannelID, nullIntPtr(item.EventID), nullIntPtr(item.NodeID), nullIntPtr(item.RouterID),
		item.DedupKey, item.Title, item.Body, status, item.Attempts, next, item.LastError, created)
	// Error konflik tidak mungkin muncul karena DO NOTHING; error lain tetap dikembalikan.
	return err
}

// ClaimDueOutbox mengklaim item jatuh tempo secara atomik: pilih ID pending,
// tandai sending + naikkan attempts dalam 1 transaksi tulis serial, lalu kembalikan barisnya.
func (d *DB) ClaimDueOutbox(ctx context.Context, now string, limit int) ([]*NodaraOutboxItem, error) {
	out := []*NodaraOutboxItem{}
	if limit <= 0 {
		return out, nil
	}
	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		ids := []int64{}
		rows, err := tx.QueryContext(ctx, `
                        SELECT id FROM nodara_notification_outbox
                        WHERE status='pending' AND next_attempt_at <= ?
                        ORDER BY id LIMIT ?`, now, limit)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(ids) == 0 {
			return nil
		}
		ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args := make([]any, 0, len(ids))
		for _, id := range ids {
			args = append(args, id)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE nodara_notification_outbox SET status='sending', attempts=attempts+1 WHERE id IN ("+ph+") AND status='pending'",
			args...); err != nil {
			return err
		}
		rows2, err := tx.QueryContext(ctx,
			"SELECT "+outboxCols+" FROM nodara_notification_outbox WHERE id IN ("+ph+") ORDER BY id", args...)
		if err != nil {
			return err
		}
		defer rows2.Close()
		for rows2.Next() {
			o, err := scanOutbox(rows2)
			if err != nil {
				return err
			}
			out = append(out, o)
		}
		return rows2.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// MarkOutboxSent menandai terkirim (attempts sudah naik saat klaim).
func (d *DB) MarkOutboxSent(ctx context.Context, id int64) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_notification_outbox SET status='sent', sent_at=? WHERE id=?`, tsNow(), id)
	return err
}

// MarkOutboxFailed menjadwalkan ulang: status kembali pending dengan
// next_attempt_at mundur sesuai jadwal retry §12.10 (30,120,600,1800,3600 detik).
func (d *DB) MarkOutboxFailed(ctx context.Context, id int64, nextAttemptAt string, lastErr string) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_notification_outbox SET status='pending', next_attempt_at=?, last_error=? WHERE id=?`,
		nextAttemptAt, lastErr, id)
	return err
}

// MarkOutboxExpired menyerah pada item (maksimal percobaan tercapai).
func (d *DB) MarkOutboxExpired(ctx context.Context, id int64, lastErr string) error {
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_notification_outbox SET status='expired', last_error=? WHERE id=?`, lastErr, id)
	return err
}

// LastSentOutboxForNode mengambil outbox terakhir terkirim untuk cooldown
// per kanal per node (§12.10), tanpa menebak dari isi pesan.
func (d *DB) LastSentOutboxForNode(ctx context.Context, channelID, nodeID int64, titlePrefix string) (*NodaraOutboxItem, error) {
	q := "SELECT " + outboxCols + " FROM nodara_notification_outbox WHERE channel_id=? AND node_id=? AND status='sent'"
	args := []any{channelID, nodeID}
	if titlePrefix != "" {
		q += " AND title LIKE ?"
		args = append(args, titlePrefix+"%")
	}
	q += " ORDER BY sent_at DESC, id DESC LIMIT 1"
	row := d.Read.QueryRowContext(ctx, q, args...)
	o, err := scanOutbox(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return o, err
}

// ==== nodara_geocode_cache ====

// GetGeocodeCache membaca cache reverse geocode; ok=false berarti belum ada.
func (d *DB) GetGeocodeCache(ctx context.Context, provider, latKey, lngKey string) (string, string, bool, error) {
	var wilayah, alamat string
	err := d.Read.QueryRowContext(ctx, `
                SELECT wilayah, alamat FROM nodara_geocode_cache
                WHERE provider=? AND lat_key=? AND lng_key=?`, provider, latKey, lngKey).
		Scan(&wilayah, &alamat)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return wilayah, alamat, true, nil
}

// PutGeocodeCache menyimpan/menimpa hasil geocoder untuk kunci 5 desimal.
func (d *DB) PutGeocodeCache(ctx context.Context, provider, latKey, lngKey, wilayah, alamat, rawJSON string) error {
	if rawJSON == "" {
		rawJSON = "{}"
	}
	_, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_geocode_cache(lat_key, lng_key, provider, wilayah, alamat, raw_json, created_at)
                VALUES(?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(provider, lat_key, lng_key) DO UPDATE SET
                        wilayah = excluded.wilayah,
                        alamat = excluded.alamat,
                        raw_json = excluded.raw_json`,
		latKey, lngKey, provider, wilayah, alamat, rawJSON, tsNow())
	return err
}

// ==== nodara_maintenance_windows ====

// NodaraMaintenanceWindow mode perawatan per node: menekan notifikasi node itu dan anaknya.
type NodaraMaintenanceWindow struct {
	ID        int64
	NodeID    int64
	StartsAt  string
	EndsAt    string
	Reason    string
	CreatedBy *int64
	CreatedAt string
}

func scanMaintenance(sc interface{ Scan(...any) error }) (*NodaraMaintenanceWindow, error) {
	w := &NodaraMaintenanceWindow{}
	var createdBy sql.NullInt64
	err := sc.Scan(&w.ID, &w.NodeID, &w.StartsAt, &w.EndsAt, &w.Reason, &createdBy, &w.CreatedAt)
	if err != nil {
		return nil, err
	}
	if createdBy.Valid {
		v := createdBy.Int64
		w.CreatedBy = &v
	}
	return w, nil
}

func (d *DB) CreateMaintenanceWindow(ctx context.Context, w *NodaraMaintenanceWindow) (int64, error) {
	created := w.CreatedAt
	if created == "" {
		created = tsNow()
	}
	res, err := d.Write.ExecContext(ctx, `
                INSERT INTO nodara_maintenance_windows(node_id, starts_at, ends_at, reason, created_by, created_at)
                VALUES(?, ?, ?, ?, ?, ?)`,
		w.NodeID, w.StartsAt, w.EndsAt, w.Reason, nullIntPtr(w.CreatedBy), created)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EndMaintenanceWindow menutup jendela yang masih berjalan (ends_at > sekarang);
// jendela yang sudah lewat tidak diubah.
func (d *DB) EndMaintenanceWindow(ctx context.Context, id int64) error {
	now := tsNow()
	_, err := d.Write.ExecContext(ctx, `
                UPDATE nodara_maintenance_windows SET ends_at=? WHERE id=? AND ends_at > ?`, now, id, now)
	return err
}

// ActiveMaintenanceForNode mencari jendela perawatan aktif level node saja;
// rantai induk diperiksa pemanggil (§4.11).
func (d *DB) ActiveMaintenanceForNode(ctx context.Context, nodeID int64, now string) (*NodaraMaintenanceWindow, error) {
	row := d.Read.QueryRowContext(ctx, `
                SELECT id, node_id, starts_at, ends_at, reason, created_by, created_at
                FROM nodara_maintenance_windows
                WHERE node_id=? AND starts_at <= ? AND ends_at > ?
                ORDER BY starts_at DESC, id DESC LIMIT 1`, nodeID, now, now)
	w, err := scanMaintenance(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return w, err
}

// ==== monitoring pelanggan (kolom v2 customers) ====

// CustomerMonitor proyeksi pelanggan untuk Modul 11 tanpa data uang.
type CustomerMonitor struct {
	ID             int64
	RouterID       *int64
	CustomerCode   string
	FullName       string
	PppoeUsername  *string
	OdpID          *int64
	Wilayah        string
	WilayahManual  int
	Suffix         string
	Latitude       *float64
	Longitude      *float64
	MonitorEnabled int
	IkutHitung     int
	SecretPresent  int
	SecretDisabled int
	Online         int
	SecretProfile  string
	LastIP         string
	LastCallerID   string
	LastSeenAt     *string
	LastOnlineAt   *string
	LastOfflineAt  *string
	OnuSerial      string
	OnuMAC         string
	Status         string
	PaidUntil      *string
	PackageName    string
}

const customerMonitorCols = `c.id, c.router_id, c.customer_code, c.full_name, c.pppoe_username, c.odp_id,
        c.wilayah, c.wilayah_manual, c.suffix, c.latitude, c.longitude, c.monitor_enabled, c.ikut_hitung,
        c.secret_present, c.secret_disabled, c.online, c.secret_profile, c.last_ip, c.last_caller_id,
        c.last_seen_at, c.last_online_at, c.last_offline_at, c.onu_serial, c.onu_mac, c.status, c.paid_until,
        COALESCE(p.name, '') AS package_name`

func scanCustomerMonitor(sc interface{ Scan(...any) error }) (*CustomerMonitor, error) {
	m := &CustomerMonitor{}
	var router, odp sql.NullInt64
	var pppoe sql.NullString
	var lat, lng sql.NullFloat64
	var lastSeen, lastOnline, lastOffline, paidUntil sql.NullString
	err := sc.Scan(&m.ID, &router, &m.CustomerCode, &m.FullName, &pppoe, &odp, &m.Wilayah,
		&m.WilayahManual, &m.Suffix, &lat, &lng, &m.MonitorEnabled, &m.IkutHitung,
		&m.SecretPresent, &m.SecretDisabled, &m.Online, &m.SecretProfile, &m.LastIP,
		&m.LastCallerID, &lastSeen, &lastOnline, &lastOffline, &m.OnuSerial, &m.OnuMAC,
		&m.Status, &paidUntil, &m.PackageName)
	if err != nil {
		return nil, err
	}
	if router.Valid {
		v := router.Int64
		m.RouterID = &v
	}
	if pppoe.Valid && pppoe.String != "" {
		s := pppoe.String
		m.PppoeUsername = &s
	}
	if odp.Valid {
		v := odp.Int64
		m.OdpID = &v
	}
	if lat.Valid {
		v := lat.Float64
		m.Latitude = &v
	}
	if lng.Valid {
		v := lng.Float64
		m.Longitude = &v
	}
	if lastSeen.Valid && lastSeen.String != "" {
		s := lastSeen.String
		m.LastSeenAt = &s
	}
	if lastOnline.Valid && lastOnline.String != "" {
		s := lastOnline.String
		m.LastOnlineAt = &s
	}
	if lastOffline.Valid && lastOffline.String != "" {
		s := lastOffline.String
		m.LastOfflineAt = &s
	}
	if paidUntil.Valid && paidUntil.String != "" {
		s := paidUntil.String
		m.PaidUntil = &s
	}
	return m, nil
}

// ListNodaraCustomers daftar pelanggan untuk dashboard/peta; routerID <= 0 semua router,
// onlyOffline hanya yang online=0, limit <= 0 tanpa batas.
func (d *DB) ListNodaraCustomers(ctx context.Context, routerID int64, onlyOffline bool, limit int) ([]*CustomerMonitor, error) {
	q := "SELECT " + customerMonitorCols + `
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id WHERE 1=1`
	args := []any{}
	if routerID > 0 {
		q += " AND c.router_id = ?"
		args = append(args, routerID)
	}
	if onlyOffline {
		q += " AND c.online = 0"
	}
	q += " ORDER BY c.id"
	if limit > 0 {
		q += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := d.Read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*CustomerMonitor{}
	for rows.Next() {
		m, err := scanCustomerMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (d *DB) GetCustomerMonitor(ctx context.Context, customerID int64) (*CustomerMonitor, error) {
	row := d.Read.QueryRowContext(ctx, "SELECT "+customerMonitorCols+`
                FROM customers c LEFT JOIN packages p ON p.id = c.package_id WHERE c.id=?`, customerID)
	m, err := scanCustomerMonitor(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

// UpdateCustomerMonitorStatus tulisan poller (satu-satunya jalur yang boleh
// mengubah online, IP sesi, dan keadaan secret, §4.11). last_online_at /
// last_offline_at hanya diisi saat transisi, secret_last_seen_at hanya jika
// pemanggil mengirim nilai (COALESCE).
func (d *DB) UpdateCustomerMonitorStatus(ctx context.Context, customerID int64, online int, lastIP, lastCallerID string, secretPresent, secretDisabled int, secretProfile, secretComment string, lastSeenAt *string) error {
	now := tsNow()
	_, err := d.Write.ExecContext(ctx, `
                UPDATE customers SET
                        online = ?,
                        last_ip = ?,
                        last_caller_id = ?,
                        secret_present = ?,
                        secret_disabled = ?,
                        secret_profile = ?,
                        secret_comment = ?,
                        last_online_at = CASE WHEN ? = 1 AND online <> 1 THEN ? ELSE last_online_at END,
                        last_offline_at = CASE WHEN ? = 0 AND online <> 0 THEN ? ELSE last_offline_at END,
                        secret_last_seen_at = COALESCE(?, secret_last_seen_at),
                        updated_at = ?
                WHERE id = ?`,
		online, lastIP, lastCallerID, secretPresent, secretDisabled, secretProfile, secretComment,
		online, now, online, now, nullStrPtr(lastSeenAt), now, customerID)
	return err
}

// UpdateCustomerPoint menyimpan titik GPS + wilayah/suffix hasil mentitik;
// hanya dipanggil dari jalur admin/teknisi Nodara.
func (d *DB) UpdateCustomerPoint(ctx context.Context, customerID int64, lat, lng *float64, wilayah string, wilayahManual int, suffix, alamatAuto string, userID int64) error {
	now := tsNow()
	_, err := d.Write.ExecContext(ctx, `
                UPDATE customers SET latitude=?, longitude=?, wilayah=?, wilayah_manual=?, suffix=?,
                        alamat_auto=?, point_updated_at=?, point_updated_by=?, updated_at=? WHERE id=?`,
		nullFloatPtr(lat), nullFloatPtr(lng), wilayah, wilayahManual, suffix, alamatAuto,
		now, nullID(userID), now, customerID)
	return err
}

// AssignCustomerODP menempel/lepas pelanggan dari ODP; odpID nil berarti lepas.
func (d *DB) AssignCustomerODP(ctx context.Context, customerID int64, odpID *int64) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customers SET odp_id=?, updated_at=? WHERE id=?",
		nullIntPtr(odpID), tsNow(), customerID)
	return err
}

// BulkAssignODP memetakan banyak pelanggan ke 1 ODP dalam 1 transaksi;
// mengembalikan jumlah baris yang benar-benar berubah.
func (d *DB) BulkAssignODP(ctx context.Context, odpID int64, customerIDs []int64) (int64, error) {
	var total int64
	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		for _, cid := range customerIDs {
			res, err := tx.ExecContext(ctx,
				"UPDATE customers SET odp_id=?, updated_at=? WHERE id=?", odpID, tsNow(), cid)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	})
	return total, err
}

// UpdateCustomerONU menyimpan ikatan serial/MAC ONU ke pelanggan (pencocokan OLT).
func (d *DB) UpdateCustomerONU(ctx context.Context, customerID int64, onuSerial, onuMAC string) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customers SET onu_serial=?, onu_mac=?, updated_at=? WHERE id=?",
		onuSerial, onuMAC, tsNow(), customerID)
	return err
}

// UpdateCustomerIkutHitung menyalakan/mematikan partisipasi pelanggan di denominator.
func (d *DB) UpdateCustomerIkutHitung(ctx context.Context, customerID int64, ikutHitung int) error {
	_, err := d.Write.ExecContext(ctx,
		"UPDATE customers SET ikut_hitung=?, updated_at=? WHERE id=?",
		ikutHitung, tsNow(), customerID)
	return err
}

// ==== helper nullable ====

func nullFloatPtr(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullIntVal(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}
