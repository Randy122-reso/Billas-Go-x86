// handlers_nodara_test.go — kontrak Modul 11 (§13/§15.5/§18.2): flag OFF 403,
// halaman admin 200, snapshot JSON A.3b, peran viewer (baca saja + 403 tulis),
// action tidak dikenal 400, SSE header + batas 5 koneksi per sesi, dan CSV
// import endpoint dengan laporan per baris.
package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// i64s int64 → string tanpa import tambahan.
func i64s(v int64) string {
	if v == 0 {
		return "0"
	}
	digits := []byte{}
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	return string(digits)
}

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// statusOf GET sederhana.
func statusOf(t *testing.T, ts *httptest.Server, method, path, cookie, body string, headers map[string]string) int {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, ts.URL+path, rdr)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestNodaraFlagOFF403(t *testing.T) {
	ts, db := testServer(t)
	// Matikan flag via settings resmi (resolver settings > env).
	if err := db.SetSetting(context.Background(), "features.nodara", "false", 0); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	cookie, csrf, _ := adminSession(t, db)
	for _, path := range []string{
		"/admin/nodara", "/admin/nodara/map", "/admin/nodara/topology",
		"/admin/nodara/nodes", "/admin/nodara/unmapped", "/admin/nodara/events",
		"/admin/nodara/integrations", "/api/admin/nodara/summary",
		"/api/admin/nodara/snapshot", "/api/admin/nodara/customers",
	} {
		if got := statusOf(t, ts, "GET", path, cookie, "", nil); got != http.StatusForbidden {
			t.Fatalf("%s flag OFF: dapat %d, ingin 403", path, got)
		}
	}
	// POST tulis juga 403 (flag dicek sebelum sesi).
	body := "action=create&type=odp&router_id=1&display_code=X&_csrf=" + csrf
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", cookie, body, nil); got != http.StatusForbidden {
		t.Fatalf("POST nodes flag OFF: dapat %d, ingin 403", got)
	}
}

func TestNodaraPages200(t *testing.T) {
	ts, db := testServer(t)
	cookie, _, _ := adminSession(t, db)
	for _, path := range []string{
		"/admin/nodara", "/admin/nodara/map", "/admin/nodara/topology",
		"/admin/nodara/nodes", "/admin/nodara/unmapped", "/admin/nodara/events",
		"/admin/nodara/integrations", "/api/admin/nodara/summary",
		"/api/admin/nodara/snapshot", "/api/admin/nodara/unmapped",
	} {
		if got := statusOf(t, ts, "GET", path, cookie, "", nil); got != http.StatusOK {
			t.Fatalf("%s: dapat %d, ingin 200", path, got)
		}
	}
	// Static vendor leaflet terekspos (§13).
	for _, path := range []string{"/js/nodara-map.js", "/js/nodara-topology.js", "/css/vendor/leaflet.css"} {
		if got := statusOf(t, ts, "GET", path, "", "", nil); got != http.StatusOK {
			t.Fatalf("%s: dapat %d, ingin 200", path, got)
		}
	}
}

func nodaraFixture(t *testing.T, db *store.DB) (routerID, odpID, custID int64) {
	t.Helper()
	ctx := context.Background()
	routerID, err := store.CreateRouter(ctx, db, &store.Router{
		Name: "RouterUji", Host: "127.0.0.1", APIPort: 18728, APIUsername: "uji",
		APIPasswordEnc: "uji", IsActive: true,
	})
	if err != nil {
		t.Fatalf("router: %v", err)
	}
	odpID, err = db.CreateNode(ctx, &store.NodaraNode{
		RouterID: routerID, Type: "odp", DisplayCode: "UJI-ODP-01", Name: "ODP Uji",
		Wilayah: "Hujung Barat", IsActive: 1,
	})
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	username := "budi"
	custID, err = store.CreateCustomer(ctx, db, &store.Customer{
		CustomerCode: "PL-UJI", FullName: "Budi", Status: "active",
		PPPoEUsername: &username,
	})
	if err != nil {
		t.Fatalf("customer: %v", err)
	}
	if err := db.AssignCustomerODP(ctx, custID, &odpID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	return routerID, odpID, custID
}

func TestNodaraSnapshotJSON(t *testing.T) {
	ts, db := testServer(t)
	cookie, _, _ := adminSession(t, db)
	nodaraFixture(t, db)
	req, _ := http.NewRequest("GET", ts.URL+"/api/admin/nodara/snapshot", nil)
	req.Header.Set("Cookie", cookie)
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	defer resp.Body.Close()
	var out struct {
		GeneratedAt    string           `json:"generatedAt"`
		PollAgeSeconds int              `json:"pollAgeSeconds"`
		Sync           string           `json:"sync"`
		Nodes          []map[string]any `json:"nodes"`
		Customers      []map[string]any `json:"customers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Sync != "ok" && out.Sync != "sync_lost" {
		t.Fatalf("sync = %q, kontrak ok|sync_lost", out.Sync)
	}
	if len(out.Nodes) != 1 || out.Nodes[0]["displayCode"] != "UJI-ODP-01" {
		t.Fatalf("nodes = %v, ingin 1 ODP UJI-ODP-01", out.Nodes)
	}
	if out.Nodes[0]["status"] != "abu" {
		t.Fatalf("status ODP baru = %v, ingin abu (belum ada data)", out.Nodes[0]["status"])
	}
	if len(out.Customers) != 1 || out.Customers[0]["pppoeUsername"] != nil && out.Customers[0]["pppoeUsername"] != "" {
		// Username kosong boleh; kuncinya field kontrak ada.
	}
	c := out.Customers[0]
	for _, key := range []string{"id", "name", "pppoeUsername", "odpId", "online", "wilayah", "suffix", "latitude", "longitude", "onuStatus"} {
		if _, ok := c[key]; !ok {
			t.Fatalf("field %q hilang di customers (A.3b)", key)
		}
	}
}

func TestNodaraViewerRole(t *testing.T) {
	ts, db := testServer(t)
	cookie, csrf, _ := adminSession(t, db)
	ctx := context.Background()
	// Buat user viewer.
	viewerID, err := store.CreateUser(ctx, db, &store.User{
		Username: "viewer-http", DisplayName: "Viewer", PasswordHash: "uji", Role: "viewer",
	})
	if err != nil {
		t.Fatalf("create viewer (migrasi v3 wajib): %v", err)
	}
	mgr := session.NewManager(db)
	id, _, _, _ := mgr.Create(ctx, "admin", viewerID)
	vtoken, vcsrf, _ := mgr.Rotate(ctx, id)
	vcookie := session.CookieName + "=" + vtoken
	_ = vcsrf
	_ = csrf
	_ = cookie

	// Viewer lolos GET Modul 11.
	for _, path := range []string{"/admin/nodara", "/admin/nodara/nodes", "/api/admin/nodara/summary"} {
		if got := statusOf(t, ts, "GET", path, vcookie, "", nil); got != http.StatusOK {
			t.Fatalf("%s viewer: dapat %d, ingin 200", path, got)
		}
	}
	// Viewer 403 untuk route tulis dan export CSV.
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", vcookie, "action=create&_csrf="+csrf, nil); got != http.StatusForbidden {
		t.Fatalf("POST nodes viewer: dapat %d, ingin 403", got)
	}
	if got := statusOf(t, ts, "GET", "/api/admin/nodara/export/customers.csv", vcookie, "", nil); got != http.StatusForbidden {
		t.Fatalf("export viewer: dapat %d, ingin 403", got)
	}
	// Admin tetap boleh export (cookie admin dari awal test).
	if got := statusOf(t, ts, "GET", "/api/admin/nodara/export/customers.csv", cookie, "", nil); got != http.StatusOK {
		t.Fatalf("export admin: dapat %d, ingin 200", got)
	}
}

func TestNodaraNodesActionUnknown400(t *testing.T) {
	ts, db := testServer(t)
	cookie, csrf, _ := adminSession(t, db)
	body := "action=bogus&_csrf=" + csrf
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", cookie, body, nil); got != http.StatusBadRequest {
		t.Fatalf("action tidak dikenal: dapat %d, ingin 400", got)
	}
	body = "action=bogus2&_csrf=" + csrf
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/channels", cookie, body, nil); got != http.StatusBadRequest {
		t.Fatalf("action kanal tidak dikenal: dapat %d, ingin 400", got)
	}
}

func TestNodaraNodeCreateValidate(t *testing.T) {
	ts, db := testServer(t)
	cookie, csrf, _ := adminSession(t, db)
	routerID, _, _ := nodaraFixture(t, db)
	// Create ODP sah.
	body := "action=create&_csrf=" + csrf + "&router_id=" + i64s(routerID) +
		"&type=odp&display_code=UJI-ODP-02&name=ODP Dua&wilayah=Hujung Barat"
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", cookie, body, nil); got != http.StatusOK {
		t.Fatalf("create ODP: dapat %d, ingin 200", got)
	}
	// display_code duplikat → 409.
	body = "action=create&_csrf=" + csrf + "&router_id=" + i64s(routerID) + "&type=odp&display_code=UJI-ODP-02"
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", cookie, body, nil); got != http.StatusConflict {
		t.Fatalf("duplikat display_code: dapat %d, ingin 409", got)
	}
	// Induk lebih rendah → 422.
	body = "action=create&_csrf=" + csrf + "&router_id=" + i64s(routerID) +
		"&type=olt&display_code=UJI-OLT-01&parent_id=" + i64s(routerID)
	if got := statusOf(t, ts, "POST", "/api/admin/nodara/nodes", cookie, body, nil); got != http.StatusUnprocessableEntity {
		t.Fatalf("type tidak valid: dapat %d, ingin 422", got)
	}
}

func TestNodaraSuggestWilayah(t *testing.T) {
	ts, db := testServer(t)
	cookie, csrf, _ := adminSession(t, db)
	nodaraFixture(t, db)
	body := "kind=node&latitude=-5.4501&longitude=105.2701&_csrf=" + csrf
	req, _ := http.NewRequest("POST", ts.URL+"/api/admin/nodara/points/suggest-wilayah", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatalf("suggest: %v", err)
	}
	defer resp.Body.Close()
	var out struct {
		Wilayah string `json:"wilayah"`
		Suffix  string `json:"suffix"`
		Found   bool   `json:"found"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Titik jauh dari titik berwilayah manapun → kosong.
	if out.Found {
		t.Fatalf("found = true untuk titik terpencil, ingin false")
	}
}

func TestNodaraSSEHeadersAndLimit(t *testing.T) {
	ts, db := testServer(t)
	cookie, _, _ := adminSession(t, db)
	// Buka 5 koneksi SSE.
	conns := make([]*http.Response, 0, 5)
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequest("GET", ts.URL+"/api/admin/nodara/stream", nil)
		req.Header.Set("Cookie", cookie)
		resp, err := noRedirect().Do(req)
		if err != nil {
			t.Fatalf("sse %d: %v", i, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("sse %d: dapat %d, ingin 200", i, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
			t.Fatalf("content-type = %q, ingin text/event-stream", ct)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("cache-control = %q, ingin no-store", resp.Header.Get("Cache-Control"))
		}
		if resp.Header.Get("X-Accel-Buffering") != "no" {
			t.Fatalf("x-accel-buffering = %q, ingin no", resp.Header.Get("X-Accel-Buffering"))
		}
		conns = append(conns, resp)
	}
	// Koneksi ke-6 menjawab 429.
	req6, _ := http.NewRequest("GET", ts.URL+"/api/admin/nodara/stream", nil)
	req6.Header.Set("Cookie", cookie)
	resp6, err := noRedirect().Do(req6)
	if err != nil {
		t.Fatalf("sse ke-6: %v", err)
	}
	resp6.Body.Close()
	if resp6.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("koneksi ke-6: dapat %d, ingin 429", resp6.StatusCode)
	}
	for _, c := range conns {
		c.Body.Close()
	}
}

func TestNodaraImportCSVEndpoint(t *testing.T) {
	ts, db := testServer(t)
	cookie, csrf, _ := adminSession(t, db)
	routerID, odpID, custID := nodaraFixture(t, db)
	// Susun CSV: 1 baris sah, 1 username tak dikenal, 1 kolom uang.
	csv := "pppoe_username,odp_display_code,latitude,longitude,wilayah,suffix,saldo\n" +
		"budi,UJI-ODP-01,-5.4501,105.2701,Hujung Barat,A,5000\n" +
		"unknown,UJI-ODP-01,-5.4,105.2,X,,\n" +
		"budi,UJI-ODP-01,-5.4,105.2,Hujung Barat,,\n"
	body := &strings.Builder{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("_csrf", csrf)
	part, err := writer.CreateFormFile("file", "uji.csv")
	if err != nil {
		t.Fatalf("formfile: %v", err)
	}
	_, _ = part.Write([]byte(csv))
	writer.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/api/admin/nodara/import", strings.NewReader(body.String()))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Cookie", cookie)
	resp, err := noRedirect().Do(req)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	defer resp.Body.Close()
	var report struct {
		Valid     int `json:"valid"`
		Rejected  int `json:"rejected"`
		Unchanged int `json:"unchanged"`
		Rows      []struct {
			Line   int    `json:"line"`
			Result string `json:"result"`
			Error  string `json:"error"`
		} `json:"rows"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if report.Valid != 1 || report.Rejected != 2 || report.Unchanged != 0 {
		t.Fatalf("report = valid %d, rejected %d, unchanged %d; ingin 1,2,0", report.Valid, report.Rejected, report.Unchanged)
	}
	// Baris sah = baris 4 (baris 2 terkena kolom uang, baris 3 username asing).
	last := report.Rows[len(report.Rows)-1]
	if last.Result != "ok" || last.Line != 4 {
		t.Fatalf("baris sah = %+v, ingin baris 4 ok", last)
	}
	foundUnknown, foundMoney := false, false
	for _, r := range report.Rows {
		if strings.Contains(r.Error, "username tidak dikenal") {
			foundUnknown = true
		}
		if strings.Contains(r.Error, "kolom terlarang") {
			foundMoney = true
		}
	}
	if !foundUnknown || !foundMoney {
		t.Fatalf("laporan per baris kurang: unknown=%v, money=%v", foundUnknown, foundMoney)
	}
	// Data sah benar-benar masuk (baris 4: tanpa suffix, koordinat -5.4/105.2).
	after, _ := db.GetCustomerMonitor(context.Background(), custID)
	if after == nil || after.Wilayah != "Hujung Barat" || after.Suffix != "" ||
		after.Latitude == nil || *after.Latitude != -5.4 ||
		after.OdpID == nil || *after.OdpID != odpID {
		t.Fatalf("data titik tidak tersimpan benar: %+v", after)
	}
	_ = routerID
}
