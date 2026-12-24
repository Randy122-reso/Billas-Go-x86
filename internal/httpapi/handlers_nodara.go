// handlers_nodara.go — Modul 11: halaman admin, snapshot, SSE, titik, assign,
// kanal notifikasi, perawatan, OLT, dan import/export CSV (§13 route list).
// Viewer hanya GET Modul 11 dan logout; route tulis dan export CSV menjawab 403.
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/nodara"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// ==== guard Modul 11 ====

// flagNodara: FEATURE_NODARA=false membuat semua route Modul 11 menjawab 403
// dan menu disembunyikan (§13). Route tetap terdaftar mengikuti pola Modul 6/7/9.
func (s *Server) flagNodara(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.resolver == nil || !s.resolver.NodaraEnabled() {
			if isAPIPath(r.URL.Path) {
				httpErrorJSON(w, http.StatusForbidden, "fitur Nodara tidak aktif")
				return
			}
			web.RenderError(s.render, w, http.StatusForbidden, "fitur Nodara tidak aktif")
			return
		}
		next(w, r)
	}
}

// adminRole sesi admin; mengembalikan role ("admin"|"viewer").
func (s *Server) adminRole(r *http.Request) string {
	sess := sessFrom(r)
	if sess == nil || sess.UserType != "admin" {
		return ""
	}
	u, err := store.UserByID(r.Context(), s.db, sess.UserID)
	if err != nil || u == nil || !u.IsActive {
		return ""
	}
	return u.Role
}

// nodaraView: admin ATAU viewer lolos GET Modul 11 (§13).
func (s *Server) nodaraView(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role := s.adminRole(r)
		if role == "" {
			if isAPIPath(r.URL.Path) {
				httpErrorJSON(w, http.StatusUnauthorized, "login admin diperlukan")
				return
			}
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

// nodaraWrite: hanya role admin; viewer menjawab 403 (§13).
func (s *Server) nodaraWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.adminRole(r) != "admin" {
			httpErrorJSON(w, http.StatusForbidden, "aksi ini hanya untuk role admin")
			return
		}
		next(w, r)
	}
}

// isViewer role sesi saat ini viewer?
func (s *Server) isViewer(r *http.Request) bool { return s.adminRole(r) == "viewer" }

// ==== halaman admin ====

// GET /admin/nodara — dashboard §15.5.1.
func (s *Server) handleNodaraDashboard(w http.ResponseWriter, r *http.Request) {
	sum, err := s.nodara.Summary(r.Context())
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "ringkasan Nodara gagal")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/nodara.html", map[string]any{
		"Title": "Nodara", "Summary": sum, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r),
	})
}

// GET /admin/nodara/map — peta GPS §15.5.2-3.
func (s *Server) handleNodaraMap(w http.ResponseWriter, r *http.Request) {
	s.render.Page(w, r, http.StatusOK, "admin/nodara_map.html", map[string]any{
		"Title": "Nodara Peta", "Tile": s.nodaraTiles(), "Flash": flashFrom(r),
		"Viewer": s.isViewer(r), "HTTPS": r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

// GET /admin/nodara/topology — pohon OLT-PON-ODC-ODP §15.5.4.
func (s *Server) handleNodaraTopology(w http.ResponseWriter, r *http.Request) {
	nodes, _ := s.db.ListActiveNodes(r.Context())
	s.render.Page(w, r, http.StatusOK, "admin/nodara_topology.html", map[string]any{
		"Title": "Nodara Topologi", "Nodes": nodes, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r),
	})
}

// GET /admin/nodara/nodes — daftar dan form node (viewer baca, admin tulis).
func (s *Server) handleNodaraNodes(w http.ResponseWriter, r *http.Request) {
	nodes, _ := s.db.ListActiveNodes(r.Context())
	s.render.Page(w, r, http.StatusOK, "admin/nodara_nodes.html", map[string]any{
		"Title": "Nodara Node", "Nodes": nodes, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r), "CSRF": csrfFrom(r),
	})
}

// GET /admin/nodara/unmapped — 3 antrean §15.5.5.
func (s *Server) handleNodaraUnmapped(w http.ResponseWriter, r *http.Request) {
	data := s.unmappedQueues(r.Context())
	s.render.Page(w, r, http.StatusOK, "admin/nodara_unmapped.html", map[string]any{
		"Title": "Nodara Belum Terpetakan", "Queues": data, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r), "CSRF": csrfFrom(r),
	})
}

// GET /admin/nodara/events — riwayat event.
func (s *Server) handleNodaraEvents(w http.ResponseWriter, r *http.Request) {
	sev := r.URL.Query().Get("severity")
	events, _ := s.db.ListNodaraEvents(r.Context(), 0, 0, sev, 100)
	s.render.Page(w, r, http.StatusOK, "admin/nodara_events.html", map[string]any{
		"Title": "Nodara Event", "Events": events, "Severity": sev, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r),
	})
}

// GET /admin/nodara/integrations — kanal, sumber OLT, perawatan, CSV §15.5.
func (s *Server) handleNodaraIntegrations(w http.ResponseWriter, r *http.Request) {
	channels, _ := s.db.ListChannels(r.Context(), false)
	sources, _ := s.db.ListOLTSources(r.Context(), false)
	maintenance, _ := s.db.ListActiveMaintenance(r.Context(), support.FormatTS(support.Now()))
	s.render.Page(w, r, http.StatusOK, "admin/nodara_integrations.html", map[string]any{
		"Title": "Nodara Integrasi", "Channels": channels, "OLT": sources,
		"Maintenance": maintenance, "NotifyEnabled": s.cfg.Nodara.FeatureNotify,
		"OLTEnabled": s.cfg.Nodara.FeatureOLT, "Flash": flashFrom(r),
		"Viewer": s.isViewer(r), "CSRF": csrfFrom(r),
	})
}

// ==== JSON API ====

// GET /api/admin/nodara/summary — angka dashboard (A.3b).
func (s *Server) handleNodaraSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.nodara.Summary(r.Context())
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "ringkasan gagal")
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// GET /api/admin/nodara/snapshot — node dan pelanggan untuk peta/topologi;
// viewer tanpa field kontak/alamat/IP (A.3b).
func (s *Server) handleNodaraSnapshot(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.db.ListActiveNodes(r.Context())
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "snapshot gagal")
		return
	}
	viewer := s.isViewer(r)
	nodeList := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		nodeList = append(nodeList, map[string]any{
			"id": n.ID, "type": n.Type, "displayCode": n.DisplayCode, "name": n.Name,
			"wilayah": n.Wilayah, "suffix": n.Suffix, "parentId": n.ParentID,
			"latitude": n.Latitude, "longitude": n.Longitude, "status": n.Status,
			"eligible": n.EligibleCount, "online": n.OnlineCount, "offline": n.OfflineCount,
			"statusSince": n.StatusSince,
		})
	}
	customers, _ := s.db.ListNodaraCustomers(r.Context(), 0, false, 500)
	custList := make([]map[string]any, 0, len(customers))
	for _, c := range customers {
		if c.MonitorEnabled != 1 || c.IkutHitung != 1 {
			continue
		}
		username := ""
		if c.PppoeUsername != nil {
			username = *c.PppoeUsername
		}
		item := map[string]any{
			"id": c.ID, "name": c.FullName, "pppoeUsername": username,
			"odpId": c.OdpID, "online": c.Online == 1,
			"wilayah": c.Wilayah, "suffix": c.Suffix,
			"latitude": c.Latitude, "longitude": c.Longitude,
			"secretDisabled": c.SecretDisabled == 1, "onuStatus": s.onuStatusOf(r, c.ID),
		}
		if viewer {
			// Viewer tidak menerima kontak/alamat/IP sesi/paket/tempo/saldo (§13):
			// snapshot Nodara memang tidak memuatnya; nama diganti kode pelanggan.
			item["name"] = c.CustomerCode
		}
		custList = append(custList, item)
	}
	sync, age := s.syncStatePublic(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"generatedAt": support.FormatTS(support.Now()), "pollAgeSeconds": age,
		"sync": sync, "nodes": nodeList, "customers": custList,
	})
}

// GET /api/admin/nodara/stream — SSE delta, heartbeat 25 detik, maksimal
// 5 koneksi per sesi (koneksi ke-6 menjawab 429) §13.
func (s *Server) handleNodaraStream(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	key := fmt.Sprintf("admin:%d", sess.UserID)
	if s.nodara.Hub().Subscribers(key) >= 5 {
		httpErrorJSON(w, http.StatusTooManyRequests, "maksimal 5 koneksi SSE per sesi")
		return
	}
	ch, ok := s.nodara.Hub().Subscribe(key)
	if !ok {
		httpErrorJSON(w, http.StatusTooManyRequests, "maksimal 5 koneksi SSE per sesi")
		return
	}
	defer s.nodara.Hub().Unsubscribe(key, ch)

	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		httpErrorJSON(w, http.StatusInternalServerError, "streaming tidak didukung")
		return
	}
	// Write deadline dimatikan per koneksi supaya HTTP_WRITE_TIMEOUT tidak
	// memutus stream (§13).
	if rc, ok := w.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = rc.SetWriteDeadline(time.Time{})
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case ev, alive := <-ch:
			if !alive {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Event, ev.Data)
			flusher.Flush()
		}
	}
}

// GET /api/admin/nodara/customers — daftar pelanggan monitoring + filter.
func (s *Server) handleNodaraCustomers(w http.ResponseWriter, r *http.Request) {
	routerID := atoi64(r.URL.Query().Get("router_id"))
	onlyOffline := r.URL.Query().Get("offline") == "1"
	list, err := s.db.ListNodaraCustomers(r.Context(), routerID, onlyOffline, 500)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "baca pelanggan gagal")
		return
	}
	viewer := s.isViewer(r)
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		item := map[string]any{
			"id": c.ID, "customerCode": c.CustomerCode, "name": c.FullName,
			"pppoeUsername": derefNS(c.PppoeUsername), "odpId": c.OdpID,
			"online": c.Online == 1, "wilayah": c.Wilayah, "suffix": c.Suffix,
			"latitude": c.Latitude, "longitude": c.Longitude,
			"monitorEnabled": c.MonitorEnabled == 1, "ikutHitung": c.IkutHitung == 1,
			"secretPresent": c.SecretPresent == 1, "secretDisabled": c.SecretDisabled == 1,
			"lastSeenAt": c.LastSeenAt, "onuStatus": s.onuStatusOf(r, c.ID),
		}
		if viewer {
			// Viewer tanpa nomor HP, alamat, paket, tempo, saldo, IP sesi (§13).
			item["name"] = c.CustomerCode
			delete(item, "lastSeenAt")
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"customers": out})
}

// POST /api/admin/nodara/customers/{id}/point — simpan titik, wilayah, suffix.
func (s *Server) handleNodaraCustomerPoint(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	lat, lng, errLat := parsePointForm(r, "latitude", "longitude")
	if errLat != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, errLat)
		return
	}
	wilayah := nodara.NeutralizeFormula(strings.TrimSpace(r.PostFormValue("wilayah")))
	suffix := strings.ToUpper(nodara.NeutralizeFormula(strings.TrimSpace(r.PostFormValue("suffix"))))
	manual := 0
	if r.PostFormValue("wilayah_manual") == "1" {
		manual = 1
	}
	cust, _ := s.db.GetCustomerMonitor(r.Context(), id)
	if cust == nil {
		httpErrorJSON(w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	alamat := wilayah
	if err := s.db.UpdateCustomerPoint(r.Context(), id, lat, lng, wilayah, manual, suffix, alamat, sessFrom(r).UserID); err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "simpan titik gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/admin/nodara/customers/{id}/assign — assign atau lepas ODP.
func (s *Server) handleNodaraCustomerAssign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	var odp *int64
	if v := r.PostFormValue("odp_id"); v != "" {
		n := atoi64(v)
		node, _ := s.db.GetNode(r.Context(), n)
		if node == nil || node.IsActive != 1 || node.Type != "odp" {
			httpErrorJSON(w, http.StatusUnprocessableEntity, "ODP tidak dikenal")
			return
		}
		odp = &n
	}
	if err := s.db.AssignCustomerODP(r.Context(), id, odp); err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "assign gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/admin/nodara/nodes — action create|update|deactivate (§13).
func (s *Server) handleNodaraNodesAction(w http.ResponseWriter, r *http.Request) {
	action := r.PostFormValue("action")
	switch action {
	case "create":
		s.handleNodeCreate(w, r)
	case "update":
		s.handleNodeUpdate(w, r)
	case "deactivate":
		s.handleNodeDeactivate(w, r)
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

type nodeForm struct {
	routerID    int64
	parentID    *int64
	typ         string
	kode        string
	displayCode string
	name        string
	wilayah     string
	suffix      string
}

func (s *Server) nodeFormFrom(r *http.Request) (nodeForm, string) {
	f := nodeForm{}
	f.routerID = atoi64(r.PostFormValue("router_id"))
	f.typ = strings.ToLower(r.PostFormValue("type"))
	switch f.typ {
	case "olt", "pon", "odc", "odp":
	default:
		return f, "type harus olt|pon|odc|odp"
	}
	if f.routerID <= 0 {
		return f, "router_id wajib"
	}
	f.kode = nodara.NeutralizeFormula(r.PostFormValue("kode"))
	f.displayCode = strings.ToUpper(nodara.NeutralizeFormula(r.PostFormValue("display_code")))
	f.name = nodara.NeutralizeFormula(r.PostFormValue("name"))
	f.wilayah = nodara.NeutralizeFormula(r.PostFormValue("wilayah"))
	f.suffix = strings.ToUpper(nodara.NeutralizeFormula(r.PostFormValue("suffix")))
	if v := r.PostFormValue("parent_id"); v != "" {
		p := atoi64(v)
		f.parentID = &p
	}
	return f, ""
}

func (s *Server) handleNodeCreate(w http.ResponseWriter, r *http.Request) {
	f, errStr := s.nodeFormFrom(r)
	if errStr != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, errStr)
		return
	}
	n := &store.NodaraNode{
		RouterID: f.routerID, ParentID: f.parentID, Type: f.typ, Kode: f.kode,
		DisplayCode: f.displayCode, Name: orDefault(f.name, f.displayCode),
		Wilayah: f.wilayah, Suffix: f.suffix, IsActive: 1,
	}
	// Urutan berinduk normatif: anak tidak boleh lebih tinggi dari induk.
	if err := validateParentChain(r.Context(), s.db, n); err != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err)
		return
	}
	if n.DisplayCode != "" {
		exists, _ := s.db.DisplayCodeExists(r.Context(), n.RouterID, n.Type, n.DisplayCode, 0)
		if exists {
			httpErrorJSON(w, http.StatusConflict, "display_code sudah dipakai")
			return
		}
	}
	id, err := s.db.CreateNode(r.Context(), n)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "buat node gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleNodeUpdate(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PostFormValue("id"))
	n, _ := s.db.GetNode(r.Context(), id)
	if n == nil || n.IsActive != 1 {
		httpErrorJSON(w, http.StatusNotFound, "node tidak ditemukan")
		return
	}
	f, errStr := s.nodeFormFrom(r)
	if errStr != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, errStr)
		return
	}
	n.ParentID = f.parentID
	n.Type = f.typ
	n.Kode = orDefault(f.kode, n.Kode)
	if f.displayCode != "" {
		n.DisplayCode = f.displayCode // admin boleh mengubah selama unik §12.10
	}
	n.Name = orDefault(f.name, n.Name)
	n.Wilayah = f.wilayah
	n.Suffix = f.suffix
	if err := validateParentChain(r.Context(), s.db, n); err != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err)
		return
	}
	if err := s.db.UpdateNode(r.Context(), n); err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "ubah node gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeDeactivate(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PostFormValue("id"))
	n, _ := s.db.GetNode(r.Context(), id)
	if n == nil {
		httpErrorJSON(w, http.StatusNotFound, "node tidak ditemukan")
		return
	}
	// Tidak ada hard delete jika masih punya anak atau pelanggan (§12.10).
	children, _ := s.db.CountNodeChildren(r.Context(), id)
	customers, _ := s.db.CountNodeCustomers(r.Context(), id)
	if children > 0 || customers > 0 {
		httpErrorJSON(w, http.StatusConflict, fmt.Sprintf("node masih dipakai: %d anak, %d pelanggan", children, customers))
		return
	}
	if err := s.db.DeactivateNode(r.Context(), id); err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "nonaktifkan gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/admin/nodara/nodes/{id}/point — simpan titik node.
func (s *Server) handleNodaraNodePoint(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	n, _ := s.db.GetNode(r.Context(), id)
	if n == nil || n.IsActive != 1 {
		httpErrorJSON(w, http.StatusNotFound, "node tidak ditemukan")
		return
	}
	lat, lng, errLat := parsePointForm(r, "latitude", "longitude")
	if errLat != "" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, errLat)
		return
	}
	wilayah := nodara.NeutralizeFormula(strings.TrimSpace(r.PostFormValue("wilayah")))
	suffix := strings.ToUpper(nodara.NeutralizeFormula(strings.TrimSpace(r.PostFormValue("suffix"))))
	manual := 0
	if r.PostFormValue("wilayah_manual") == "1" {
		manual = 1
	}
	n.Latitude, n.Longitude = lat, lng
	n.Wilayah, n.WilayahManual, n.Suffix = wilayah, manual, suffix
	n.AlamatAuto = wilayah
	ts := support.FormatTS(support.Now())
	n.PointUpdatedAt = &ts
	uid := sessFrom(r).UserID
	n.PointUpdatedBy = &uid
	if err := s.db.UpdateNode(r.Context(), n); err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "simpan titik node gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/admin/nodara/assign — assign massal pelanggan ke 1 ODP.
func (s *Server) handleNodaraBulkAssign(w http.ResponseWriter, r *http.Request) {
	odp := atoi64(r.PostFormValue("odp_id"))
	node, _ := s.db.GetNode(r.Context(), odp)
	if node == nil || node.IsActive != 1 || node.Type != "odp" {
		httpErrorJSON(w, http.StatusUnprocessableEntity, "ODP tidak dikenal")
		return
	}
	ids := parseIDList(r.PostFormValue("customer_ids"))
	if len(ids) == 0 {
		httpErrorJSON(w, http.StatusUnprocessableEntity, "customer_ids kosong")
		return
	}
	n, err := s.db.BulkAssignODP(r.Context(), odp, ids)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "assign massal gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "assigned": n})
}

// POST /api/admin/nodara/points/suggest-wilayah — usulan wilayah dan suffix.
func (s *Server) handleNodaraSuggest(w http.ResponseWriter, r *http.Request) {
	kind := r.PostFormValue("kind")
	if kind != "customer" && kind != "node" {
		kind = "node"
	}
	lat, lng, errLat := parsePointForm(r, "latitude", "longitude")
	if errLat != "" || lat == nil || lng == nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, "koordinat tidak valid")
		return
	}
	wilayah, suffix, found, err := s.nodara.Suggest(r.Context(), kind, *lat, *lng)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "usulan wilayah gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"wilayah": wilayah, "suffix": suffix, "found": found,
	})
}

// GET /api/admin/nodara/events — event JSON (halaman + polling cadangan).
func (s *Server) handleNodaraEventsJSON(w http.ResponseWriter, r *http.Request) {
	routerID := atoi64(r.URL.Query().Get("router_id"))
	nodeID := atoi64(r.URL.Query().Get("node_id"))
	sev := r.URL.Query().Get("severity")
	limit := atoi64(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	events, err := s.db.ListNodaraEvents(r.Context(), routerID, nodeID, sev, int(limit))
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "baca event gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// GET /api/admin/nodara/unmapped — antrean belum terpetakan JSON.
func (s *Server) handleNodaraUnmappedJSON(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.unmappedQueues(r.Context()))
}

// POST /api/admin/nodara/discovered/{id} — action link|create_customer|ignore.
func (s *Server) handleNodaraDiscovered(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	list, _ := s.db.ListDiscoveredSecrets(r.Context(), "")
	var target *store.NodaraDiscoveredSecret
	for _, d := range list {
		if d.ID == id {
			target = d
			break
		}
	}
	if target == nil {
		httpErrorJSON(w, http.StatusNotFound, "temuan tidak ditemukan")
		return
	}
	action := r.PostFormValue("action")
	uid := sessFrom(r).UserID
	switch action {
	case "link":
		cid := atoi64(r.PostFormValue("customer_id"))
		cust, _ := s.db.GetCustomerMonitor(r.Context(), cid)
		if cust == nil {
			httpErrorJSON(w, http.StatusUnprocessableEntity, "customer_id tidak dikenal")
			return
		}
		if err := s.db.ResolveDiscoveredSecret(r.Context(), id, "terhubung", &cid, uid); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "hubungkan gagal")
			return
		}
		_ = s.db.UpdateCustomerIkutHitung(r.Context(), cid, cust.IkutHitung)
	case "create_customer":
		cid, err := s.nodaraCreateCustomerFromDiscovered(r, target)
		if err != nil {
			httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		_ = s.db.ResolveDiscoveredSecret(r.Context(), id, "terhubung", &cid, uid)
	case "ignore":
		if err := s.db.ResolveDiscoveredSecret(r.Context(), id, "diabaikan", nil, uid); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "abaikan gagal")
			return
		}
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/admin/nodara/import — import CSV titik dan mapping §12.10.
func (s *Server) handleNodaraImport(w http.ResponseWriter, r *http.Request) {
	if !s.rateLimit(w, r, "nodara-import", 10, time.Minute) {
		return
	}
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "form tidak valid")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, "file CSV wajib")
		return
	}
	defer file.Close()
	var buf strings.Builder
	tmp := make([]byte, 32*1024)
	for {
		n, err := file.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if err != nil {
			break
		}
	}
	report, err := s.nodara.ImportPointsCSV(r.Context(), sessFrom(r).UserID, []byte(buf.String()))
	if err != nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// GET /api/admin/nodara/export/customers.csv — viewer 403 (§13).
func (s *Server) handleNodaraExportCustomers(w http.ResponseWriter, r *http.Request) {
	data, err := s.nodara.ExportCustomersCSV(r.Context())
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "export gagal")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="nodara-customers.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GET /api/admin/nodara/export/nodes.csv.
func (s *Server) handleNodaraExportNodes(w http.ResponseWriter, r *http.Request) {
	data, err := s.nodara.ExportNodesCSV(r.Context())
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "export gagal")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="nodara-nodes.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GET /api/admin/nodara/channels — daftar kanal tanpa secret.
func (s *Server) handleNodaraChannels(w http.ResponseWriter, r *http.Request) {
	channels, err := s.db.ListChannels(r.Context(), false)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "baca kanal gagal")
		return
	}
	out := make([]map[string]any, 0, len(channels))
	for _, c := range channels {
		out = append(out, map[string]any{
			"id": c.ID, "name": c.Name, "type": c.Type, "config": c.ConfigJSON,
			"secretRef": c.SecretRef, "minSeverity": c.MinSeverity,
			"isActive": c.IsActive == 1, "lastTestAt": c.LastTestAt, "lastTestOK": c.LastTestOK,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": out})
}

// POST /api/admin/nodara/channels — action create|update|deactivate.
func (s *Server) handleNodaraChannelsAction(w http.ResponseWriter, r *http.Request) {
	action := r.PostFormValue("action")
	name := nodara.NeutralizeFormula(r.PostFormValue("name"))
	typ := strings.ToLower(r.PostFormValue("type"))
	secretRef := strings.ToUpper(strings.TrimSpace(r.PostFormValue("secret_ref")))
	minSeverity := strings.ToLower(r.PostFormValue("min_severity"))
	configJSON := strings.TrimSpace(r.PostFormValue("config_json"))
	switch minSeverity {
	case "info", "warning", "critical":
	default:
		minSeverity = "info"
	}
	switch action {
	case "create":
		if name == "" || secretRef == "" {
			httpErrorJSON(w, http.StatusUnprocessableEntity, "name dan secret_ref wajib")
			return
		}
		switch typ {
		case "telegram", "webhook", "email", "whatsapp", "ntfy":
		default:
			httpErrorJSON(w, http.StatusUnprocessableEntity, "type tidak dikenal")
			return
		}
		id, err := s.db.CreateChannel(r.Context(), &store.NodaraChannel{
			Name: name, Type: typ, ConfigJSON: configJSON, SecretRef: secretRef,
			MinSeverity: minSeverity, IsActive: 1,
		})
		if err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "buat kanal gagal")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	case "update":
		c, _ := s.db.GetChannel(r.Context(), atoi64(r.PostFormValue("id")))
		if c == nil {
			httpErrorJSON(w, http.StatusNotFound, "kanal tidak ditemukan")
			return
		}
		c.Name, c.ConfigJSON, c.MinSeverity = orDefaultStr(name, c.Name), configJSON, minSeverity
		if secretRef != "" {
			c.SecretRef = secretRef
		}
		if err := s.db.UpdateChannel(r.Context(), c); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "ubah kanal gagal")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "deactivate":
		if err := s.db.DeactivateChannel(r.Context(), atoi64(r.PostFormValue("id"))); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "nonaktifkan gagal")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

// POST /api/admin/nodara/channels/{id}/test — kirim pesan uji 1 kanal.
func (s *Server) handleNodaraChannelTest(w http.ResponseWriter, r *http.Request) {
	if !s.rateLimit(w, r, "nodara-channel-test", 5, time.Minute) {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	ch, _ := s.db.GetChannel(r.Context(), id)
	if ch == nil || ch.IsActive != 1 {
		httpErrorJSON(w, http.StatusNotFound, "kanal tidak ditemukan")
		return
	}
	secret := domain.ResolveNodaraSecret(ch.SecretRef, s.cfg.Nodara)
	sender, err := domain.BuildNodaraSender(ch, secret)
	if err != nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	msg := nodara.BuildCanonicalMessage("node_up", "Uji kanal "+ch.Name, "", 0, 0, 0,
		support.FormatTS(support.Now()), "pesan uji", s.cfg.AppURL, 0)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := sender.Send(ctx, msg, secret); err != nil {
		_ = s.db.MarkChannelTest(r.Context(), id, false)
		httpErrorJSON(w, http.StatusBadGateway, "kirim uji gagal: "+err.Error())
		return
	}
	_ = s.db.MarkChannelTest(r.Context(), id, true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /api/admin/nodara/maintenance — jendela aktif dan berikut.
func (s *Server) handleNodaraMaintenanceList(w http.ResponseWriter, r *http.Request) {
	windows, err := s.db.ListActiveMaintenance(r.Context(), support.FormatTS(support.Now()))
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "baca perawatan gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"maintenance": windows})
}

// POST /api/admin/nodara/maintenance — buat atau akhiri jendela node.
func (s *Server) handleNodaraMaintenanceAction(w http.ResponseWriter, r *http.Request) {
	action := r.PostFormValue("action")
	switch action {
	case "start":
		nodeID := atoi64(r.PostFormValue("node_id"))
		if nodeID <= 0 {
			httpErrorJSON(w, http.StatusUnprocessableEntity, "node_id wajib")
			return
		}
		end := strings.TrimSpace(r.PostFormValue("ends_at"))
		if end == "" {
			end = support.FormatTS(support.Now().Add(2 * time.Hour))
		}
		uid := sessFrom(r).UserID
		id, err := s.db.CreateMaintenanceWindow(r.Context(), &store.NodaraMaintenanceWindow{
			NodeID: nodeID, StartsAt: support.FormatTS(support.Now()), EndsAt: end,
			Reason: nodara.NeutralizeFormula(r.PostFormValue("reason")), CreatedBy: &uid,
			CreatedAt: support.FormatTS(support.Now()),
		})
		if err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "buat perawatan gagal")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	case "end":
		if err := s.db.EndMaintenanceWindow(r.Context(), atoi64(r.PostFormValue("id"))); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, "akhiri perawatan gagal")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

// POST /api/admin/nodara/olt/sync — sinkron manual sumber OLT atau upload file.
func (s *Server) handleNodaraOLTSync(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Nodara.FeatureOLT {
		httpErrorJSON(w, http.StatusForbidden, "fitur OLT tidak aktif")
		return
	}
	if !s.rateLimit(w, r, "nodara-olt-sync", 10, time.Minute) {
		return
	}
	sourceID := atoi64(r.PostFormValue("source_id"))
	if r.MultipartForm != nil && r.MultipartForm.File["file"] != nil {
		file, header, err := r.FormFile("file")
		if err != nil {
			httpErrorJSON(w, http.StatusBadRequest, "file tidak valid")
			return
		}
		defer file.Close()
		var buf strings.Builder
		tmp := make([]byte, 32*1024)
		for {
			n, err := file.Read(tmp)
			if n > 0 {
				buf.Write(tmp[:n])
			}
			if err != nil {
				break
			}
		}
		total, changed, _, err := s.nodara.SyncOLTFile(r.Context(), sourceID, header.Filename,
			[]byte(buf.String()), 5<<20)
		if err != nil {
			httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "total": total, "changed": changed})
		return
	}
	total, changed, err := s.nodara.SyncOLTSource(r.Context(), sourceID)
	if err != nil {
		httpErrorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "total": total, "changed": changed})
}

// ==== helper Modul 11 ====

// unmappedQueues 3 antrean §15.5.5.
func (s *Server) unmappedQueues(ctx context.Context) map[string]any {
	customers, _ := s.db.ListNodaraCustomers(ctx, 0, false, 0)
	nodes, _ := s.db.ListActiveNodes(ctx)
	withoutODP := []map[string]any{}
	withoutPoint := []map[string]any{}
	for _, c := range customers {
		if c.MonitorEnabled != 1 || c.IkutHitung != 1 {
			continue
		}
		username := ""
		if c.PppoeUsername != nil {
			username = *c.PppoeUsername
		}
		item := map[string]any{"id": c.ID, "code": c.CustomerCode, "name": c.FullName,
			"pppoeUsername": username, "online": c.Online == 1}
		if c.OdpID == nil && c.Status == "active" && c.SecretPresent == 1 && c.SecretDisabled != 1 {
			withoutODP = append(withoutODP, item)
		}
		if c.OdpID != nil && c.Latitude == nil {
			withoutPoint = append(withoutPoint, item)
		}
	}
	nodesWithoutPoint := []map[string]any{}
	for _, n := range nodes {
		if n.Latitude == nil {
			nodesWithoutPoint = append(nodesWithoutPoint, map[string]any{
				"id": n.ID, "type": n.Type, "displayCode": n.DisplayCode, "name": n.Name})
		}
	}
	discovered, _ := s.db.ListDiscoveredSecrets(ctx, "baru")
	discoveredList := []map[string]any{}
	for _, d := range discovered {
		discoveredList = append(discoveredList, map[string]any{
			"id": d.ID, "routerId": d.RouterID, "pppoeUsername": d.PppoeUsername,
			"profile": d.SecretProfile, "disabled": d.SecretDisabled == 1,
			"comment": d.SecretComment, "firstSeenAt": d.FirstSeenAt,
		})
	}
	unmappedODPCount, _ := s.db.CountUnmappedEligible(ctx)
	unmappedPointCount, _ := s.db.CountUnpointed(ctx)
	return map[string]any{
		"withoutODP":         withoutODP,
		"withoutPoint":       withoutPoint,
		"nodesWithoutPoint":  nodesWithoutPoint,
		"discovered":         discoveredList,
		"unmappedODPCount":   unmappedODPCount,
		"unmappedPointCount": unmappedPointCount,
	}
}

// onuStatusOf status ONU pelanggan (untuk snapshot/customers list).
func (s *Server) onuStatusOf(r *http.Request, customerID int64) string {
	onu, err := s.db.GetONUStatusByCustomer(r.Context(), customerID)
	if err != nil || onu == nil {
		return ""
	}
	return onu.Status
}

// syncStatePublic umur data untuk snapshot.
func (s *Server) syncStatePublic(ctx context.Context) (string, int) {
	routers, err := store.ListMonitoredRouters(ctx, s.db)
	if err != nil || len(routers) == 0 {
		return "ok", 0
	}
	state, worst := "ok", 0
	now := time.Now()
	for _, ro := range routers {
		if ro.LastPollOkAt == nil {
			state = "sync_lost"
			continue
		}
		if t, err := support.ParseTS(*ro.LastPollOkAt); err == nil {
			age := int(now.Sub(t).Seconds())
			if age > worst {
				worst = age
			}
			if now.Sub(t) > 60*time.Second {
				state = "sync_lost"
			}
		} else {
			state = "sync_lost"
		}
	}
	return state, worst
}

// nodaraTiles konfigurasi peta untuk template (dari env, bukan database).
func (s *Server) nodaraTiles() map[string]any {
	n := s.cfg.Nodara
	return map[string]any{
		"CenterLat": n.CenterLat, "CenterLng": n.CenterLng, "CenterZoom": n.CenterZoom,
		"TileURL": n.TileURL, "TileAttribution": n.TileAttribution,
		"TileSatelliteURL": n.TileSatelliteURL, "TileSatelliteAttribution": n.TileSatelliteAttribution,
	}
}

// nodaraCreateCustomerFromDiscovered — buat pelanggan billing baru dari temuan
// (action create_customer): nama sementara kode temuan, router dari temuan.
func (s *Server) nodaraCreateCustomerFromDiscovered(r *http.Request, d *store.NodaraDiscoveredSecret) (int64, error) {
	if d == nil {
		return 0, fmt.Errorf("temuan kosong")
	}
	// Pelanggan baru butuh paket default bila ada; tanpa paket ditolak supaya
	// tidak menciptakan data uang yang tidak lengkap (prinsip Billas).
	pkg, err := s.defaultPackage(r.Context())
	if err != nil || pkg == nil {
		return 0, fmt.Errorf("tidak ada paket aktif; buat paket dulu sebelum membuat pelanggan")
	}
	routerID := int64(0)
	if d.RouterID > 0 {
		routerID = d.RouterID
	}
	return s.nodara.InsertDiscoveredCustomer(r.Context(), d, pkg.ID, routerID, sessFrom(r).UserID)
}

// defaultPackage paket aktif pertama untuk pelanggan baru dari temuan.
func (s *Server) defaultPackage(ctx context.Context) (*store.Package, error) {
	pkgs, err := store.ListPackages(ctx, s.db, true)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, nil
	}
	return pkgs[0], nil
}

// validateParentChain urutan berinduk normatif: OLT→PON→ODC→ODP.
func validateParentChain(ctx context.Context, d *store.DB, n *store.NodaraNode) string {
	if n.ParentID == nil {
		return ""
	}
	parent, err := d.GetNode(ctx, *n.ParentID)
	if err != nil || parent == nil || parent.IsActive != 1 {
		return "induk tidak ditemukan atau nonaktif"
	}
	rank := map[string]int{"olt": 0, "pon": 1, "odc": 2, "odp": 3}
	if rank[n.Type] <= rank[parent.Type] {
		return "induk harus lebih tinggi (olt>pon>odc>odp)"
	}
	if parent.ParentID != nil && *parent.ParentID == n.ID {
		return "induk tidak boleh berputar"
	}
	return ""
}

// ==== helper kecil ====

func pathID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}

func parseIDList(raw string) []int64 {
	out := []int64{}
	for _, v := range strings.Split(raw, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// parsePointForm koordinat form opsional; rentang normatif §12.10.
func parsePointForm(r *http.Request, latKey, lngKey string) (*float64, *float64, string) {
	var lat, lng *float64
	if v := strings.TrimSpace(r.PostFormValue(latKey)); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < -90 || f > 90 {
			return nil, nil, "latitude di luar rentang -90..90"
		}
		lat = &f
	}
	if v := strings.TrimSpace(r.PostFormValue(lngKey)); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < -180 || f > 180 {
			return nil, nil, "longitude di luar rentang -180..180"
		}
		lng = &f
	}
	return lat, lng, ""
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func orDefaultStr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func derefNS(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func csrfFrom(r *http.Request) string {
	if sess := sessFrom(r); sess != nil {
		return sess.CSRFHash
	}
	return ""
}
