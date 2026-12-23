// domain/retry.go — worker goroutine: claim atomik, push MikroTik, backoff
// eksponensial, berhenti di RETRY_MAX_ATTEMPTS (§6 alur retry).
// Apply burst TIDAK masuk retry queue (§16).
package domain

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/rosapi"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// Worker executor retry queue.
type Worker struct {
	db          *store.DB
	interval    time.Duration
	maxAttempts int
	backoffBase int
	key         []byte
}

func NewWorker(db *store.DB, intervalSec, maxAttempts, backoffBase int, key []byte) *Worker {
	return &Worker{
		db:          db,
		interval:    time.Duration(intervalSec) * time.Second,
		maxAttempts: maxAttempts,
		backoffBase: backoffBase,
		key:         key,
	}
}

// Run loop worker: berhenti saat ctx cancel (SIGTERM).
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.processOne(ctx)
		}
	}
}

func (w *Worker) processOne(ctx context.Context) {
	job, err := store.ClaimNextRetry(ctx, w.db)
	if err != nil {
		slog.Error("claim retry gagal", "err", err)
		return
	}
	if job == nil {
		return
	}
	attempts := job.Attempts + 1
	ok, errMsg := w.execute(ctx, job)
	if err := store.FinishRetry(ctx, w.db, job.ID, attempts, ok, errMsg, w.maxAttempts, w.backoffBase); err != nil {
		slog.Error("finish retry gagal", "id", job.ID, "err", err)
	}
}

// execute menjalankan 1 job MikroTik. Idempotency per §8.3.
func (w *Worker) execute(ctx context.Context, job *store.RetryJob) (bool, string) {
	payload := parsePayload(job.Payload)
	routerID := int64(0)
	if job.RouterID != nil {
		routerID = *job.RouterID
	}
	router, err := store.GetRouter(ctx, w.db, routerID)
	if err != nil || router == nil {
		return false, "router tidak ditemukan untuk job " + job.JobType
	}
	pass, err := support.DecryptAESGCM(w.key, router.APIPasswordEnc)
	if err != nil {
		return false, "dekripsi password router gagal"
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: router.Host, Port: router.APIPort, Username: router.APIUsername,
		Password: pass, UseTLS: router.UseTLS, TLSInsecure: router.TLSInsecure,
		TLSPinSHA256: derefStr(router.TLSPinSHA256),
		DialTimeout:  5 * time.Second, OpTimeout: 10 * time.Second,
	})
	if err != nil {
		return false, err.Error()
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return false, "login router: " + err.Error()
	}

	switch job.JobType {
	case JobHotspotCreate:
		return w.hotspotCreate(ctx, client, payload)
	case JobHotspotDisable:
		return w.hotspotSetDisabled(ctx, client, payload, true)
	case JobHotspotRemove:
		return w.removeByPrint(ctx, client, "/ip/hotspot/user", payload["username"], payload["username"])
	case JobHotspotKick:
		return w.removeByPrint(ctx, client, "/ip/hotspot/active", payload["user"], payload["user"])
	case JobPPPoEEnable:
		return w.pppoeSetDisabled(ctx, client, payload, false)
	case JobPPPoEDisable:
		return w.pppoeSetDisabled(ctx, client, payload, true)
	case JobPPPoEKick:
		return w.removeByPrint(ctx, client, "/ppp/active", payload["name"], payload["name"])
	}
	return false, "job type tidak dikenal: " + job.JobType
}

func (w *Worker) hotspotCreate(ctx context.Context, c *rosapi.Client, payload map[string]string) (bool, string) {
	username, profile := payload["username"], payload["profile"]
	// Idempotency: username voucher unik; add yang sudah ada dianggap sukses
	// jika password dan profile sama (§8.3).
	existing, err := c.Command(rosapi.QueryWords("/ip/hotspot/user", map[string]string{"name": username})...)
	if err != nil {
		return false, err.Error()
	}
	if len(existing) > 0 {
		samePass := existing[0]["password"] == "" || existing[0]["password"] == payload["password"]
		sameProfile := profile == "" || existing[0]["profile"] == profile
		if samePass && sameProfile {
			return true, ""
		}
		return false, "hotspot user sudah ada dengan password/profile beda"
	}
	words := []string{"/ip/hotspot/user/add", "=name=" + username, "=password=" + payload["password"]}
	if profile != "" {
		words = append(words, "=profile="+profile)
	}
	if v, ok := payload["limit_uptime"]; ok && v != "" {
		words = append(words, "=limit-uptime="+v)
	}
	if v, ok := payload["comment"]; ok && v != "" {
		words = append(words, "=comment="+v)
	}
	if _, err := c.Command(words...); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (w *Worker) hotspotSetDisabled(ctx context.Context, c *rosapi.Client, payload map[string]string, disabled bool) (bool, string) {
	username := payload["username"]
	rows, err := c.Command(rosapi.QueryWords("/ip/hotspot/user", map[string]string{"name": username})...)
	if err != nil {
		return false, err.Error()
	}
	if len(rows) == 0 {
		// User tidak ada: disable dianggap sukses (sudah tidak aktif).
		return true, ""
	}
	val := "no"
	if disabled {
		val = "yes"
	}
	if _, err := c.Command("/ip/hotspot/user/set", "=.id="+rows[0][".id"], "=disabled="+val); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (w *Worker) pppoeSetDisabled(ctx context.Context, c *rosapi.Client, payload map[string]string, disabled bool) (bool, string) {
	name := payload["username"]
	rows, err := c.Command(rosapi.QueryWords("/ppp/secret", map[string]string{"name": name})...)
	if err != nil {
		return false, err.Error()
	}
	if len(rows) == 0 {
		return true, ""
	}
	val := "no"
	if disabled {
		val = "yes"
	}
	if _, err := c.Command("/ppp/secret/set", "=.id="+rows[0][".id"], "=disabled="+val); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// removeByPrint: kick sesi aktif berdasarkan print user; tidak ditemukan = sukses.
func (w *Worker) removeByPrint(ctx context.Context, c *rosapi.Client, path, queryField, queryValue string) (bool, string) {
	if queryValue == "" {
		return true, ""
	}
	rows, err := c.Command(rosapi.QueryWords(path, map[string]string{queryField: queryValue})...)
	if err != nil {
		return false, err.Error()
	}
	for _, r := range rows {
		if _, err := c.Command(path+"/remove", "=.id="+r[".id"]); err != nil {
			return false, err.Error()
		}
	}
	return true, ""
}

func parsePayload(raw string) map[string]string {
	out := map[string]string{}
	var m map[string]any
	if err := jsonUnmarshal(raw, &m); err == nil {
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

func jsonUnmarshal(data string, v any) error {
	return jsonDecode([]byte(data), v)
}

var _ = fmt.Sprintf
