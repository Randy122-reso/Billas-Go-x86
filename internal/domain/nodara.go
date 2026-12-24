// nodara.go — Modul 11 Nodara: orchestrasi polling PPPoE, mesin status node,
// event, notifikasi outbox, dispatcher kanal, snapshot, dan hub SSE
// (§12.10, §14.13, Lampiran A.3b). Fungsi murni ada di internal/nodara; file ini
// menyambungkan store, rosapi, dan konfigurasi env.
package domain

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/nodara"
	"github.com/Randy122-reso/Billas-Go-x86/internal/rosapi"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// baselineGap batas sync putus sebelum polling berikutnya dianggap baseline baru
// (§12.10: lebih dari 10 menit).
const baselineGap = 10 * time.Minute

// pollRetryBackoff jeda retry polling gagal normatif §12.10.
var pollRetryBackoff = []time.Duration{5 * time.Second, 10 * time.Second, 30 * time.Second}

// NodaraService orchestrasi Modul 11.
type NodaraService struct {
	db     *store.DB
	cfg    config.NodaraConfig
	appURL string
	hub    *NodaraHub
	nowFn  func() time.Time

	mu      sync.Mutex
	polling map[int64]bool // router yang sedang dipoll, anti tumpang tindih §12.10
}

// NewNodaraService membangun service Modul 11.
func NewNodaraService(db *store.DB, cfg config.NodaraConfig, appURL string) *NodaraService {
	return &NodaraService{
		db: db, cfg: cfg, appURL: appURL,
		hub:     NewNodaraHub(),
		nowFn:   support.Now,
		polling: map[int64]bool{},
	}
}

// Hub SSE hub untuk broadcast delta (Lampiran A.3b).
func (s *NodaraService) Hub() *NodaraHub { return s.hub }

func (s *NodaraService) statusCfg() nodara.StatusConfig {
	return nodara.StatusConfig{
		RedMinCustomers:   s.cfg.RedMinCustomers,
		RedOfflinePercent: s.cfg.RedOfflinePercent,
		RedBurstSeconds:   s.cfg.RedBurstSeconds,
		RedHoldSeconds:    s.cfg.RedHoldSeconds,
	}
}

// RunPoller memulai poller per router terpantau sampai ctx selesai (§14.13.1).
// Interval di bawah 3 detik ditolak boot (validasi config), jadi di sini aman.
func (s *NodaraService) RunPoller(ctx context.Context) {
	if !s.cfg.FeatureEnabled {
		return
	}
	// Loop penemuan router: router baru ikut dipoll tanpa restart.
	known := map[int64]bool{}
	for {
		routers, err := store.ListMonitoredRouters(ctx, s.db)
		if err != nil {
			slog.Warn("nodara: baca router gagal", "err", err)
		}
		for _, r := range routers {
			if known[r.ID] {
				continue
			}
			known[r.ID] = true
			go s.pollLoop(ctx, r.ID)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

// pollLoop satu router: polling aktif tiap PollActiveSeconds, secret tiap
// PollSecretSeconds, retry backoff 5/10/30 detik saat gagal (§12.10).
func (s *NodaraService) pollLoop(ctx context.Context, routerID int64) {
	activeEvery := time.Duration(s.cfg.PollActiveSeconds) * time.Second
	if activeEvery < 5*time.Second {
		activeEvery = 5 * time.Second
	}
	secretEvery := time.Duration(s.cfg.PollSecretSeconds) * time.Second
	if secretEvery < 30*time.Second {
		secretEvery = 30 * time.Second
	}
	activeTick := time.NewTicker(activeEvery)
	defer activeTick.Stop()
	secretTick := time.NewTicker(secretEvery)
	defer secretTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-activeTick.C:
			if _, err := s.PollOnce(ctx, routerID, true); err != nil {
				s.retryBackoff(ctx)
			}
		case <-secretTick.C:
			if _, err := s.PollOnce(ctx, routerID, true); err != nil {
				s.retryBackoff(ctx)
			}
		}
	}
}

func (s *NodaraService) retryBackoff(ctx context.Context) {
	for _, d := range pollRetryBackoff {
		select {
		case <-ctx.Done():
			return
		case <-time.After(d):
		}
	}
}

// PollResult ringkasan 1 siklus polling.
type PollResult struct {
	RouterID     int64
	Baseline     bool
	OnlineSet    int
	OfflineSet   int
	Discovered   int
	NodeDeltas   int
	Events       int
	MassOutage   bool
	SecretsTotal int
	ActiveTotal  int
}

// PollOnce 1 siklus polling 1 router: dial, baca active+secret, diff, event,
// recompute node, mass outage, notifikasi, dan broadcast SSE (§12.10 §14.13).
// withSecret ikut memperbarui secret/discovered saat tick secret.
func (s *NodaraService) PollOnce(ctx context.Context, routerID int64, withSecret bool) (*PollResult, error) {
	// Anti tumpang tindih per router (§12.10).
	s.mu.Lock()
	if s.polling[routerID] {
		s.mu.Unlock()
		return nil, nil
	}
	s.polling[routerID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.polling, routerID)
		s.mu.Unlock()
	}()

	router, err := store.GetMonitoredRouter(ctx, s.db, routerID)
	if err != nil || router == nil {
		return nil, fmt.Errorf("router %d tidak terpantau: %w", routerID, err)
	}
	now := s.nowFn()

	active, secrets, err := s.fetchRouter(ctx, router)
	if err != nil {
		// Polling gagal tidak mengubah online siapa pun (§12.10) — banner sync
		// putus muncul dari last_poll_error dan umur last_poll_ok_at.
		_ = store.MarkRouterPoll(ctx, s.db, routerID, false, err.Error(), now)
		s.broadcastRouter(routerID, "sync_lost")
		return nil, err
	}

	res, err := s.processPoll(ctx, router, active, secrets, withSecret, now)
	if err != nil {
		return nil, err
	}
	s.broadcastSummary(ctx)
	return res, nil
}

// fetchRouter dial + baca /ppp/active/print dan /ppp/secret/print lewat kredensial
// monitor bila diisi, fallback kredensial API billing (§12.10 Polling).
func (s *NodaraService) fetchRouter(ctx context.Context, r *store.MonitoredRouter) (active, secrets []map[string]string, err error) {
	username, password := r.APIUsername, ""
	enc := r.APIPasswordEnc
	if r.MonitorUsername != "" {
		username = r.MonitorUsername
		enc = r.MonitorPasswordEnc
	}
	if enc != "" {
		key := encryptionKeyRef()
		password, err = support.DecryptAESGCM(key, enc)
		if err != nil {
			return nil, nil, fmt.Errorf("dekripsi password monitor router %d: %w", r.ID, err)
		}
	}
	timeout := time.Duration(s.cfg.PollTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: r.Host, Port: r.APIPort, Username: username, Password: password,
		UseTLS: r.UseTLS, TLSInsecure: r.TLSInsecure, TLSPinSHA256: derefStr(r.TLSPinSHA256),
		DialTimeout: timeout, OpTimeout: timeout,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("dial router gagal: %w", err)
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return nil, nil, fmt.Errorf("login router gagal: %w", err)
	}
	active, err = client.Command("/ppp/active/print")
	if err != nil {
		return nil, nil, fmt.Errorf("baca ppp active gagal: %w", err)
	}
	secrets, err = client.Command("/ppp/secret/print")
	if err != nil {
		return nil, nil, fmt.Errorf("baca ppp secret gagal: %w", err)
	}
	return active, secrets, nil
}

// processPoll inti diff polling (§12.10 Baseline dan sync putus, §14.13.2-5).
func (s *NodaraService) processPoll(ctx context.Context, r *store.MonitoredRouter, active, secrets []map[string]string, withSecret bool, now time.Time) (*PollResult, error) {
	res := &PollResult{RouterID: r.ID, ActiveTotal: len(active), SecretsTotal: len(secrets)}
	ts := support.FormatTS(now)

	// Baseline: polling sukses pertama sesudah boot atau sync putus > 10 menit.
	baseline := r.LastPollOkAt == nil
	if !baseline {
		if t, err := support.ParseTS(*r.LastPollOkAt); err == nil && now.Sub(t) > baselineGap {
			baseline = true
		}
	}
	res.Baseline = baseline

	// Indeks secret dari router.
	type secRow struct {
		disabled int
		profile  string
		comment  string
	}
	secMap := map[string]secRow{}
	for _, row := range secrets {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		dis := 0
		if row["disabled"] == "true" || row["disabled"] == "yes" {
			dis = 1
		}
		secMap[name] = secRow{disabled: dis, profile: row["profile"], comment: row["comment"]}
	}

	// Indeks pelanggan monitoring router ini.
	customers, err := s.db.ListNodaraCustomers(ctx, r.ID, false, 0)
	if err != nil {
		return nil, err
	}
	byUsername := map[string]*store.CustomerMonitor{}
	for _, c := range customers {
		if c.PppoeUsername != nil && *c.PppoeUsername != "" {
			byUsername[*c.PppoeUsername] = c
		}
	}

	// Diff aktif: siapa online sekarang.
	activeNames := map[string]bool{}
	for _, row := range active {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		activeNames[name] = true
		c, ok := byUsername[name]
		if !ok {
			continue // secret tanpa pelanggan → temuan di tahap secret
		}
		if c.Online == 1 {
			// Tetap online; refresh IP/caller bila berubah.
			online := 1
			_ = online
		}
		dis := 0
		if withSecret {
			dis = secMap[name].disabled
		} else {
			dis = c.SecretDisabled
		}
		_ = s.db.UpdateCustomerMonitorStatus(ctx, c.ID, 1, row["address"], row["caller-id"],
			1, dis, coalesceStr(secMap[name].profile, c.SecretProfile), coalesceStr(secMap[name].comment, ""), strPtr(ts))
		if c.Online == 0 {
			res.OnlineSet++
			if !baseline {
				_, _ = s.insertEvent(ctx, r.ID, c.OdpID, &c.ID, "customer_online", "info",
					fmt.Sprintf("Pelanggan %s online", c.FullName),
					fmt.Sprintf("secret=%s ip=%s", name, row["address"]))
				s.broadcastCustomer(c.ID, name, true, r.ID)
			}
		}
	}

	// Diff offline + secret: pelanggan yang tidak ada di active.
	for _, c := range customers {
		name := ""
		if c.PppoeUsername != nil {
			name = *c.PppoeUsername
		}
		if name == "" {
			continue
		}
		if _, isActive := activeNames[name]; isActive {
			continue // sudah ditangani di diff aktif
		}
		sec, hasSec := secMap[name]
		wasOnline := c.Online
		// Secret baru diketahui hanya pada tick secret; tanpa itu kolom secret
		// dipertahankan agar diff aktif 5 detik tidak menghapus kehadiran.
		if withSecret && hasSec {
			if sec.disabled == 1 && c.SecretDisabled == 0 {
				// Secret di-disable (isolir cron atau manual): keluar denominator,
				// event beralasan isolir (§14.13.5).
				_ = s.db.UpdateCustomerMonitorStatus(ctx, c.ID, 0, c.LastIP, c.LastCallerID,
					1, 1, sec.profile, sec.comment, c.LastSeenAt)
				if wasOnline == 1 && !baseline {
					_, _ = s.insertEvent(ctx, r.ID, c.OdpID, &c.ID, "customer_offline", "info",
						fmt.Sprintf("Pelanggan %s offline", c.FullName), "secret disabled (isolir/manual)")
				}
				if wasOnline == 1 {
					_ = s.db.MarkCustomerOffline(ctx, c.ID, ts)
				}
				s.broadcastCustomer(c.ID, name, false, r.ID)
				continue
			}
			_ = s.db.UpdateCustomerMonitorStatus(ctx, c.ID, 0, c.LastIP, c.LastCallerID,
				1, sec.disabled, sec.profile, sec.comment, c.LastSeenAt)
		} else if withSecret && !hasSec && c.SecretPresent == 1 {
			// Secret hilang dari router (§12.10): kehadiran tidak lagi dikenal.
			_ = s.db.UpdateCustomerMonitorStatus(ctx, c.ID, 0, c.LastIP, c.LastCallerID,
				0, c.SecretDisabled, c.SecretProfile, "", c.LastSeenAt)
		}
		if wasOnline == 1 {
			res.OfflineSet++
			lastOff := ts
			if !withSecret && c.LastOfflineAt != nil {
				lastOff = *c.LastOfflineAt
			}
			if !baseline {
				_, _ = s.insertEvent(ctx, r.ID, c.OdpID, &c.ID, "customer_offline", "warning",
					fmt.Sprintf("Pelanggan %s offline", c.FullName), "tidak ada di ppp active")
			}
			_ = s.db.MarkCustomerOffline(ctx, c.ID, lastOff)
			s.broadcastCustomer(c.ID, name, false, r.ID)
		}
	}

	// Temuan secret baru: secret di router yang tidak cocok pelanggan mana pun
	// (§14.13.6, tersimpan tanpa membuat pelanggan).
	if withSecret {
		for name, sec := range secMap {
			if _, ok := byUsername[name]; ok {
				continue
			}
			err := s.db.UpsertDiscoveredSecret(ctx, &store.NodaraDiscoveredSecret{
				RouterID: r.ID, PppoeUsername: name, SecretProfile: sec.profile,
				SecretComment: sec.comment, SecretDisabled: sec.disabled, Status: "baru",
				Online: 0,
			})
			if err == nil {
				res.Discovered++
			}
		}
	}

	// Recompute node + mass outage + notifikasi.
	deltas, err := s.recomputeNodes(ctx, r.ID, now, baseline)
	if err != nil {
		return res, err
	}
	res.NodeDeltas = deltas
	if err := store.MarkRouterPoll(ctx, s.db, r.ID, true, "", now); err != nil {
		return res, err
	}
	return res, nil
}

// insertEvent menyimpan event dan mengembalikan ID-nya.
func (s *NodaraService) insertEvent(ctx context.Context, routerID int64, nodeID, customerID *int64,
	typ, severity, title, detail string) (int64, error) {
	e := &store.NodaraEvent{RouterID: &routerID, NodeID: nodeID, CustomerID: customerID,
		Type: typ, Severity: severity, Title: title, Detail: detail}
	return s.db.InsertNodaraEvent(ctx, e)
}

// nodeCounts hasil hitungan per ODP untuk recompute.
type nodeCounts struct {
	node   *store.NodaraNode
	counts nodara.Counts
	burst  int
	held   int
}

// recomputeNodes menghitung ulang status seluruh node router dari state
// pelanggan terkini (§12.10 Mesin status dan Agregasi). Mengembalikan jumlah
// node yang statusnya berubah. baseline=true menahan event dan notifikasi.
func (s *NodaraService) recomputeNodes(ctx context.Context, routerID int64, now time.Time, baseline bool) (int, error) {
	nodes, err := s.db.ListNodes(ctx, routerID)
	if err != nil {
		return 0, err
	}
	customers, err := s.db.ListNodaraCustomers(ctx, routerID, false, 0)
	if err != nil {
		return 0, err
	}
	// Hitungan ODP langsung dari pelanggan eligible.
	byODP := map[int64]*nodeCounts{}
	order := []*nodeCounts{}
	for _, n := range nodes {
		if n.IsActive != 1 || n.Type != "odp" {
			continue
		}
		nc := &nodeCounts{node: n}
		byODP[n.ID] = nc
		order = append(order, nc)
	}
	burstWindow := time.Duration(s.cfg.RedBurstSeconds) * time.Second
	massOutage := false
	var eligibleAll, offlineAll int
	for _, c := range customers {
		if c.Status != "active" || c.SecretPresent != 1 || c.SecretDisabled != 0 ||
			c.MonitorEnabled != 1 || c.IkutHitung != 1 || c.OdpID == nil {
			continue
		}
		nc, ok := byODP[*c.OdpID]
		if !ok {
			continue // ODP nonaktif atau tipe lain
		}
		nc.counts.Eligible++
		if c.Online == 1 {
			nc.counts.Online++
		} else {
			nc.counts.Offline++
			// Burst: putus dalam jendela burst terakhir (§12.10).
			if c.LastOfflineAt != nil {
				if t, err := support.ParseTS(*c.LastOfflineAt); err == nil && now.Sub(t) <= burstWindow {
					nc.burst++
				}
			}
		}
	}
	eligibleAll = sumEligible(order)
	offlineAll = sumOffline(order)

	cfg := s.statusCfg()
	changed := 0
	// Pemetaan parent → input anak untuk agregasi ParentStatus.
	parentInputs := map[int64][]nodara.NodeInput{}
	for _, nc := range order {
		held := 0
		if nc.node.StatusSince != nil {
			if t, err := support.ParseTS(*nc.node.StatusSince); err == nil {
				held = int(now.Sub(t).Seconds())
				if held < 0 {
					held = 0
				}
			}
		}
		status := nodara.NodeStatus(nodara.NodeInput{
			Counts: nc.counts, BurstOffline: nc.burst, HeldSeconds: held,
			HasData: true,
		}, cfg)
		in := nodara.NodeInput{Counts: nc.counts, BurstOffline: nc.burst, HeldSeconds: held, HasData: true}
		if p := nc.node.ParentID; p != nil {
			parentInputs[*p] = append(parentInputs[*p], in)
		}
		prev := nc.node.Status
		if err := s.applyNodeStatus(ctx, nc.node, status, nc.counts, now, baseline); err != nil {
			return changed, err
		}
		if status != prev {
			changed++
			s.broadcastNode(nc.node.ID, status, nc.counts, routerID)
		}
	}
	// Agregasi induk berulang dari bawah ke atas (ODP → ODC → PON → OLT).
	changed += s.applyParents(ctx, nodes, parentInputs, cfg, now, baseline)

	// Gangguan massal (§12.10): offline ≥ NODARA_MASS_OUTAGE_PERCENT eligible 1
	// router dalam jendela burst → 1 event critical, notifikasi node ditekan.
	if !baseline && eligibleAll > 0 {
		pct := s.cfg.MassOutagePercent
		if nodara.IsMassOutage(eligibleAll, offlineAll, pct) {
			massOutage = true
			if s.lastMassEvent(ctx, routerID) != "router_mass_outage" {
				_, _ = s.insertEvent(ctx, routerID, nil, nil, "router_mass_outage", "critical",
					fmt.Sprintf("Gangguan massal router %d", routerID),
					fmt.Sprintf("offline %d dari %d eligible (>= %d%%)", offlineAll, eligibleAll, pct))
				s.enqueueRouterNotify(ctx, routerID, "router_mass_outage", eligibleAll, eligibleAll-offlineAll, offlineAll, now)
			}
		} else if offlineAll == 0 && s.lastMassEvent(ctx, routerID) == "router_mass_outage" {
			_, _ = s.insertEvent(ctx, routerID, nil, nil, "router_mass_recovery", "info",
				fmt.Sprintf("Pemulihan massal router %d", routerID), "pelanggan online kembali")
		}
	}
	_ = massOutage
	return changed, nil
}

// applyNodeStatus memperbarui cache status node; transisi ke merah → event node_down
// + outbox per kanal; keluar dari merah → event node_up + notifikasi pulih (§14.13.3-4).
func (s *NodaraService) applyNodeStatus(ctx context.Context, n *store.NodaraNode, status string,
	c nodara.Counts, now time.Time, baseline bool) error {
	since := n.StatusSince
	if status != n.Status {
		ts := support.FormatTS(now)
		since = &ts
	}
	err := s.db.UpdateNodeStatus(ctx, n.ID, status, since, c.Eligible, c.Online, c.Offline)
	if err != nil || status == n.Status || baseline {
		return err
	}
	prev, next := n.Status, status
	switch {
	case next == "merah":
		_, _ = s.insertEvent(ctx, n.RouterID, &n.ID, nil, "node_down", "critical",
			fmt.Sprintf("ODP %s diduga down", displayOf(n)),
			fmt.Sprintf("eligible=%d online=%d offline=%d", c.Eligible, c.Online, c.Offline))
		s.enqueueNodeNotify(ctx, n, "node_down", c, *since)
	case prev == "merah" && next != "merah":
		_, _ = s.insertEvent(ctx, n.RouterID, &n.ID, nil, "node_up", "info",
			fmt.Sprintf("ODP %s pulih", displayOf(n)),
			fmt.Sprintf("eligible=%d online=%d offline=%d", c.Eligible, c.Online, c.Offline))
		s.enqueueNodeNotify(ctx, n, "node_up", c, *since)
	}
	return nil
}

// applyParents menghitung status PON/ODC/OLT dari seluruh pelanggan eligible di
// bawahnya berulang sampai puncak (§12.10 Agregasi dan titik tertinggi).
func (s *NodaraService) applyParents(ctx context.Context, nodes []*store.NodaraNode,
	leafInputs map[int64][]nodara.NodeInput, cfg nodara.StatusConfig, now time.Time, baseline bool) int {
	byID := map[int64]*store.NodaraNode{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	changed := 0
	for _, n := range nodes {
		if n.IsActive != 1 || n.Type == "odp" {
			continue
		}
		inputs := collectInputs(n, byID, leafInputs, 0)
		if len(inputs) == 0 {
			continue
		}
		status, counts := nodara.ParentStatus(inputs, cfg)
		prev := n.Status
		held := 0
		if n.StatusSince != nil {
			if t, err := support.ParseTS(*n.StatusSince); err == nil {
				held = int(now.Sub(t).Seconds())
			}
		}
		_ = held
		since := n.StatusSince
		if status != prev {
			ts := support.FormatTS(now)
			since = &ts
		}
		if err := s.db.UpdateNodeStatus(ctx, n.ID, status, since, counts.Eligible, counts.Online, counts.Offline); err == nil && status != prev {
			changed++
			s.broadcastNode(n.ID, status, counts, n.RouterID)
		}
	}
	return changed
}

// collectInputs kumpulkan input seluruh keturunan node (dibatasi depth 4).
func collectInputs(n *store.NodaraNode, byID map[int64]*store.NodaraNode, leaf map[int64][]nodara.NodeInput, depth int) []nodara.NodeInput {
	if depth > 4 {
		return nil
	}
	var out []nodara.NodeInput
	for _, m := range byID {
		if m.ParentID != nil && *m.ParentID == n.ID && m.IsActive == 1 {
			if ins, ok := leaf[m.ID]; ok && m.Type == "odp" {
				out = append(out, ins...)
			} else {
				out = append(out, collectInputs(m, byID, leaf, depth+1)...)
			}
		}
	}
	return out
}

// lastMassEvent memeriksa event gangguan massal router terakhir yang masih berlaku.
func (s *NodaraService) lastMassEvent(ctx context.Context, routerID int64) string {
	events, err := s.db.ListNodaraEvents(ctx, routerID, 0, "", 10)
	if err != nil {
		return ""
	}
	for _, e := range events {
		if e.Type == "router_mass_outage" {
			return "router_mass_outage"
		}
		if e.Type == "router_mass_recovery" {
			return "router_mass_recovery"
		}
	}
	return ""
}

// enqueueNodeNotify antre pesan node ke setiap kanal aktif sesuai min_severity,
// cooldown per kanal+node, dan jendela perawatan (§12.10 Notifikasi).
func (s *NodaraService) enqueueNodeNotify(ctx context.Context, n *store.NodaraNode,
	kind string, c nodara.Counts, since string) {
	if !s.cfg.FeatureNotify {
		return
	}
	if w, _ := s.db.ActiveMaintenanceForNode(ctx, n.ID, support.FormatTS(s.nowFn())); w != nil {
		return // jendela perawatan menahan notifikasi
	}
	channels, _ := s.db.ListChannels(ctx, true)
	for _, ch := range channels {
		if !severityAllowed(kind, ch.MinSeverity) {
			continue
		}
		// Cooldown per kanal dan node dari outbox terakhir terkirim (§12.10).
		titlePrefix := "ODP " + displayOf(n)
		if kind == "node_up" {
			titlePrefix = "Pemulihan ODP " + displayOf(n)
		}
		if last, _ := s.db.LastSentOutboxForNode(ctx, ch.ID, n.ID, titlePrefix); last != nil {
			sentAt := ""
			if last.SentAt != nil {
				sentAt = *last.SentAt
			}
			if !nodara.CooldownElapsed(sentAt, s.cfg.NotifyCooldownSeconds, support.FormatTS(s.nowFn())) {
				continue
			}
		}
		msg := nodara.BuildCanonicalMessage(kind, displayOf(n), n.Wilayah,
			c.Eligible, c.Online, c.Offline, since, causeOf(kind), s.appURL, n.ID)
		dedup := nodara.DedupKeyNodeDown(n.ID, since)
		if kind == "node_up" {
			dedup = nodara.DedupKeyNodeUp(n.ID, since)
		}
		_ = s.db.InsertOutbox(ctx, &store.NodaraOutboxItem{
			ChannelID: ch.ID, NodeID: &n.ID, RouterID: &n.RouterID,
			DedupKey: dedup, Title: msg.Title, Body: msg.Body,
			Status: "pending", NextAttemptAt: support.FormatTS(s.nowFn()),
		})
	}
}

// enqueueRouterNotify antre pesan gangguan massal router (dedup router-down §12.10).
func (s *NodaraService) enqueueRouterNotify(ctx context.Context, routerID int64,
	kind string, eligible, online, offline int, now time.Time) {
	if !s.cfg.FeatureNotify {
		return
	}
	since := support.FormatTS(now)
	channels, _ := s.db.ListChannels(ctx, true)
	for _, ch := range channels {
		if !severityAllowed("node_down", ch.MinSeverity) {
			continue
		}
		msg := nodara.BuildCanonicalMessage(kind, fmt.Sprintf("Router %d", routerID), "",
			eligible, online, offline, since, "dugaan uplink, reboot router, atau listrik wilayah", s.appURL, 0)
		_ = s.db.InsertOutbox(ctx, &store.NodaraOutboxItem{
			ChannelID: ch.ID, RouterID: &routerID,
			DedupKey: nodara.DedupKeyRouterDown(routerID, since), Title: msg.Title, Body: msg.Body,
			Status: "pending", NextAttemptAt: since,
		})
	}
}

// DispatchOutbox mengklaim antrean secara atomik dan mengirim ke kanal masing-
// masing; timeout kirim 10 detik, kegagalan 1 kanal tidak menahan kanal lain,
// retry backoff lalu expired (§12.10 Dispatcher).
func (s *NodaraService) DispatchOutbox(ctx context.Context) (int, error) {
	if !s.cfg.FeatureNotify {
		return 0, nil
	}
	items, err := s.db.ClaimDueOutbox(ctx, support.FormatTS(s.nowFn()), 50)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, item := range items {
		ch, err := s.db.GetChannel(ctx, item.ChannelID)
		if err != nil || ch == nil || ch.IsActive != 1 {
			_ = s.db.MarkOutboxExpired(ctx, item.ID, "kanal tidak ditemukan atau nonaktif")
			continue
		}
		secret := resolveSecretRef(ch.SecretRef, s.cfg)
		sender, err := buildSender(ch, secret)
		if err != nil {
			_ = s.db.MarkOutboxExpired(ctx, item.ID, err.Error())
			continue
		}
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = sender.Send(sendCtx, nodara.CanonicalMessage{Title: item.Title, Body: item.Body}, secret)
		cancel()
		switch {
		case err == nil:
			_ = s.db.MarkOutboxSent(ctx, item.ID)
			sent++
		case item.Attempts >= 5:
			_ = s.db.MarkOutboxExpired(ctx, item.ID, err.Error())
		default:
			backoff := time.Duration(item.Attempts*item.Attempts) * time.Minute
			_ = s.db.MarkOutboxFailed(ctx, item.ID,
				support.FormatTS(s.nowFn().Add(backoff)), err.Error())
		}
	}
	return sent, nil
}

// RebuildAllStatus menghitung ulang seluruh node tanpa polling (CLI
// nodara-rebuild-status): state pelanggan saat ini jadi sumber.
func (s *NodaraService) RebuildAllStatus(ctx context.Context) (int, error) {
	routers, err := store.ListMonitoredRouters(ctx, s.db)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, r := range routers {
		n, err := s.recomputeNodes(ctx, r.ID, s.nowFn(), false)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// PurgeOldEvents menghapus event lebih tua dari NODARA_EVENT_RETENTION_DAYS (cron).
func (s *NodaraService) PurgeOldEvents(ctx context.Context) (int64, error) {
	cutoff := support.FormatTS(s.nowFn().AddDate(0, 0, -max(1, s.cfg.EventRetentionDays)))
	return s.db.DeleteNodaraEventsBefore(ctx, cutoff)
}

// Summary angka dashboard Nodara (Lampiran A.3b dan §15.5.1).
func (s *NodaraService) Summary(ctx context.Context) (map[string]any, error) {
	nodes, err := s.db.ListActiveNodes(ctx)
	if err != nil {
		return nil, err
	}
	customers, err := s.db.ListNodaraCustomers(ctx, 0, false, 0)
	if err != nil {
		return nil, err
	}
	var eligible, online, offline int
	for _, c := range customers {
		if c.Status != "active" || c.SecretPresent != 1 || c.SecretDisabled != 0 ||
			c.MonitorEnabled != 1 || c.IkutHitung != 1 {
			continue
		}
		eligible++
		if c.Online == 1 {
			online++
		} else if c.OdpID != nil {
			offline++
		}
	}
	colors := map[string]int{"hijau": 0, "kuning": 0, "kuning_tua": 0, "merah": 0, "abu": 0}
	for _, n := range nodes {
		colors[n.Status]++
	}
	// Daftar perhatian: node merah yang induknya tidak merah, urut eligible terbanyak.
	attention := []*store.NodaraNode{}
	byID := map[int64]*store.NodaraNode{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, n := range nodes {
		if n.Status != "merah" {
			continue
		}
		if p := n.ParentID; p != nil {
			if parent, ok := byID[*p]; ok && parent.Status == "merah" {
				continue
			}
		}
		attention = append(attention, n)
	}
	sort.Slice(attention, func(i, j int) bool { return attention[i].EligibleCount > attention[j].EligibleCount })
	if len(attention) > 20 {
		attention = attention[:20]
	}
	syncState, pollAge := s.syncState(ctx)
	discovered, _ := s.db.ListDiscoveredSecrets(ctx, "pending")
	unmappedODP, _ := s.db.CountUnmappedEligible(ctx)
	unmappedPoint, _ := s.db.CountUnpointed(ctx)
	events, _ := s.db.ListNodaraEvents(ctx, 0, 0, "", 20)
	return map[string]any{
		"generatedAt":         support.FormatTS(s.nowFn()),
		"eligible":            eligible,
		"online":              online,
		"offline":             offline,
		"nodeColors":          colors,
		"attention":           attention,
		"sync":                syncState,
		"pollAgeSeconds":      pollAge,
		"discoveredPending":   len(discovered),
		"unmappedODP":         unmappedODP,
		"unmappedPoint":       unmappedPoint,
		"events":              events,
		"notifyEnabled":       s.cfg.FeatureNotify,
		"oltEnabled":          s.cfg.FeatureOLT,
		"monitorWithoutCreds": s.monitorsWithoutCreds(ctx),
	}, nil
}

// syncState banner umur data §12.10: ok | sync_lost.
func (s *NodaraService) syncState(ctx context.Context) (string, int) {
	routers, err := store.ListMonitoredRouters(ctx, s.db)
	if err != nil || len(routers) == 0 {
		return "ok", 0
	}
	worst := 0
	state := "ok"
	now := s.nowFn()
	for _, r := range routers {
		if r.LastPollOkAt == nil {
			state = "sync_lost"
			continue
		}
		t, err := support.ParseTS(*r.LastPollOkAt)
		if err != nil {
			state = "sync_lost"
			continue
		}
		age := int(now.Sub(t).Seconds())
		if age < 0 {
			age = 0
		}
		if age > worst {
			worst = age
		}
		if now.Sub(t) > 3*time.Duration(max(5, s.cfg.PollActiveSeconds))*time.Second+30*time.Second {
			state = "sync_lost"
		}
	}
	return state, worst
}

func (s *NodaraService) monitorsWithoutCreds(ctx context.Context) int {
	routers, _ := store.ListMonitoredRouters(ctx, s.db)
	n := 0
	for _, r := range routers {
		if r.MonitorUsername == "" {
			n++
		}
	}
	return n
}

// broadcast* pembungkus SSE hub (aman saat hub nil atau tidak ada subscriber).
func (s *NodaraService) broadcastNode(nodeID int64, status string, c nodara.Counts, routerID int64) {
	s.hub.Broadcast("node", map[string]any{
		"id": nodeID, "status": status, "eligible": c.Eligible,
		"online": c.Online, "offline": c.Offline, "routerId": routerID,
	})
}

func (s *NodaraService) broadcastCustomer(customerID int64, username string, online bool, routerID int64) {
	s.hub.Broadcast("customer", map[string]any{
		"id": customerID, "pppoeUsername": username, "online": online, "routerId": routerID,
	})
}

func (s *NodaraService) broadcastRouter(routerID int64, state string) {
	s.hub.Broadcast("router", map[string]any{"id": routerID, "sync": state})
}

func (s *NodaraService) broadcastSummary(ctx context.Context) {
	sum, err := s.Summary(ctx)
	if err == nil {
		s.hub.Broadcast("summary", sum)
	}
}

// ResolveNodaraSecret versi eksport untuk handler: env yang dirujuk secret_ref.
func ResolveNodaraSecret(ref string, cfg config.NodaraConfig) string {
	return resolveSecretRef(ref, cfg)
}

// BuildNodaraSender versi eksport untuk handler test kanal.
func BuildNodaraSender(ch *store.NodaraChannel, secret string) (nodara.ChannelSender, error) {
	return buildSender(ch, secret)
}

// Suggest usulan wilayah dan suffix sebelum simpan (route suggest-wilayah §13).
func (s *NodaraService) Suggest(ctx context.Context, kind string, lat, lng float64) (string, string, bool, error) {
	return s.suggestWilayah(ctx, kind, lat, lng)
}

// InsertDiscoveredCustomer membuat pelanggan billing baru dari temuan secret
// (action create_customer §14.13.6): paket default, router dari temuan, status
// aktif, tanpa password PPPoE (polling berikutnya mengisi kehadiran).
func (s *NodaraService) InsertDiscoveredCustomer(ctx context.Context, d *store.NodaraDiscoveredSecret,
	packageID, routerID, userID int64) (int64, error) {
	if d == nil {
		return 0, fmt.Errorf("temuan kosong")
	}
	code := strings.ToUpper(strings.TrimSpace(d.PppoeUsername))
	if code == "" {
		return 0, fmt.Errorf("username temuan kosong")
	}
	pkgID := packageID
	var pkgIDPtr *int64
	if pkgID > 0 {
		pkgIDPtr = &pkgID
	}
	var routerPtr *int64
	if routerID > 0 {
		routerPtr = &routerID
	}
	username := d.PppoeUsername
	cust := &store.Customer{
		CustomerCode: code, FullName: code, PPPoEUsername: &username,
		PackageID: pkgIDPtr, RouterID: routerPtr, Status: "active",
		Notes: "dibuat dari temuan Nodara",
	}
	id, err := store.CreateCustomer(ctx, s.db, cust)
	if err != nil {
		return 0, err
	}
	// Ikatan ONU tidak diketahui saat ini; kehadiran mengikuti polling berikutnya.
	_, _ = s.insertEvent(ctx, routerID, nil, &id, "customer_created", "info",
		fmt.Sprintf("Pelanggan %s dibuat dari temuan", code), "username="+d.PppoeUsername)
	return id, nil
}

// ==== helper kecil ====

func displayOf(n *store.NodaraNode) string {
	if n.DisplayCode != "" {
		return n.DisplayCode
	}
	return n.Name
}

func causeOf(kind string) string {
	switch kind {
	case "node_down":
		return "dugaan fiber putus, port ODP, atau listrik"
	case "node_up":
		return "koneksi kembali"
	}
	return ""
}

func severityAllowed(kind, minSeverity string) bool {
	rank := map[string]int{"info": 0, "warning": 1, "critical": 2}
	need := rank["info"]
	switch kind {
	case "node_down", "router_mass_outage":
		need = rank["critical"]
	case "customer_offline":
		need = rank["warning"]
	}
	return rank[strOr(minSeverity, "info")] <= need
}

func strOr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func coalesceStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func sumEligible(list []*nodeCounts) int {
	n := 0
	for _, c := range list {
		n += c.counts.Eligible
	}
	return n
}

func sumOffline(list []*nodeCounts) int {
	n := 0
	for _, c := range list {
		n += c.counts.Offline
	}
	return n
}
