// cmd/billas — binary tunggal dengan subcommand §2 (11 subcommand v1.2):
// serve|migrate|healthcheck|version|admin-create|nodara-import-onu|nodara-rebuild-status|
// qris-inspect|qris-assign-fixed-codes|backup|cron-run
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata" // embed tzdata: Asia/Jakarta dikenal tanpa file zona di image scratch (§7)

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/httpapi"
	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = cmdServe()
	case "migrate":
		err = cmdMigrate()
	case "healthcheck":
		err = cmdHealthcheck()
	case "version":
		cmdVersion()
		return
	case "admin-create":
		err = cmdAdminCreate()
	case "qris-inspect":
		err = cmdQrisInspect()
	case "qris-assign-fixed-codes":
		err = cmdQrisAssignFixedCodes()
	case "backup":
		err = cmdBackup()
	case "nodara-import-onu":
		err = cmdNodaraImportONU()
	case "nodara-rebuild-status":
		err = cmdNodaraRebuildStatus()
	case "cron-run":
		err = cmdCronRun()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `billas — Billas Go X86 Edition Terpadu v1.2
Subcommand:
  serve                     jalankan HTTP server + worker + cron ticker
  migrate                   jalankan migrasi skema idempotent
  healthcheck               cek /health lokal, exit non-nol jika gagal
  version                   cetak versi, commit, dan arch
  admin-create              buat admin pertama (password dari env BILLAS_ADMIN_PASSWORD)
  qris-inspect              inspeksi QRIS_STATIC_PAYLOAD tanpa mencetak payload
  qris-assign-fixed-codes   assign kode tetap per pelanggan [--dry-run]
  backup                    backup database ke /data/backups/
  nodara-import-onu         import file daftar ONU ke sumber OLT [--source-id N] <file>
  nodara-rebuild-status     hitung ulang seluruh status node dari state pelanggan
  cron-run                  jalankan semua task cron yang due sekali`)
}

func openStore(cfg *config.Config) (*store.DB, error) {
	return store.Open(cfg.DBPath)
}

func migrateIfNeeded(cfg *config.Config, db *store.DB) error {
	var uv int
	if err := db.Write.QueryRow("PRAGMA user_version").Scan(&uv); err != nil {
		return err
	}
	if uv < store.SchemaVersion {
		if err := db.Migrate(context.Background()); err != nil {
			return err
		}
	} else if uv > store.SchemaVersion {
		return fmt.Errorf("database versi %d lebih baru dari binary (dikenal %d)", uv, store.SchemaVersion)
	}
	return nil
}

// buildServices menyusun seluruh wiring manual (§8.1 dependency injection).
// Service Nodara dikembalikan terpisah untuk poller serve dan CLI rebuild.
func buildServices(cfg *config.Config) (*httpapi.Server, *store.DB, *domain.NodaraService, error) {
	ctx := context.Background()
	db, err := openStore(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	if cfg.AutoMigrate {
		if err := migrateIfNeeded(cfg, db); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := db.Migrate(ctx); err != nil && cfg.AutoMigrate {
		return nil, nil, nil, err
	}

	encKey, _ := decodeKey(cfg.EncryptionKey)
	domain.SetEncryptionKey(encKey)

	settingsFn := db.SettingsGetter(ctx)
	resolver := config.NewResolver(cfg, settingsFn)

	gwDeps := gateway.Deps{
		TripayAPIKey: cfg.TripayAPIKey, TripayPrivateKey: cfg.TripayPrivateKey,
		TripayMerchantCode: cfg.TripayMerchantCode, TripayMode: cfg.TripayMode,
		MidtransServerKey: cfg.MidtransServerKey, MidtransClientKey: cfg.MidtransClientKey,
		MidtransSignatureSecret: cfg.MidtransSignatureSecret, MidtransMode: cfg.MidtransMode,
		XenditSecretKey: cfg.XenditSecretKey, XenditWebhookToken: cfg.XenditWebhookToken,
		XenditMode:         cfg.XenditMode,
		DuitkuMerchantCode: cfg.DuitkuMerchantCode, DuitkuAPIKey: cfg.DuitkuAPIKey,
		DuitkuMode: cfg.DuitkuMode,
	}
	providers, err := gateway.Build(gwDeps)
	if err != nil {
		return nil, nil, nil, err
	}
	if cfg.QrisStaticEnabled {
		providers["qris_static"] = &gateway.QRISStatic{Payload: cfg.QrisStaticPayload}
	}

	render, err := web.New()
	if err != nil {
		return nil, nil, nil, err
	}
	sessions := session.NewManager(db)

	invoices := domain.NewInvoiceService(db, cfg.PPPoEServiceGuaranteeDays)
	vouchers := domain.NewVoucherService(db)
	orders := domain.NewOrderService(db)
	payments := domain.NewPaymentService(db, providers, cfg.PaymentDefaultGateway, cfg.PaymentFallbackChain, cfg.AppURL)
	accounts := domain.NewPaymentAccountService(db)
	captive := domain.NewCaptiveService(db, cfg.SessionSecret, cfg.WifiAllowedSSIDs, cfg.WifiSessionTokenTTL)
	webhookSv := domain.NewWebhookService(db, providers, invoices, vouchers, orders, cfg.PPPoEServiceGuaranteeDays)
	burstSv := domain.NewBurstService(db)
	burstApply := domain.NewBurstApplyService(db, burstSv, cfg.BurstApplyTrustedCIDRs)
	recon := domain.NewReconciliationService(db, invoices, orders)
	analytics := domain.NewAnalyticsService(db)
	backup := domain.NewBackupService(db, backupDirOf(cfg))
	qrisFixed := domain.NewQrisFixedService(db, cfg.QrisFixedCodeMin, cfg.QrisFixedCodeMax, cfg.QrisFixedCodeQuarantineDays)
	simulator := domain.NewSimulatorService(db, webhookSv, cfg.WebhookSimulatorMode, gwDeps)
	apitester := domain.NewAPITesterService(db, gwDeps, cfg.APITesterMode, cfg.APITesterAllowedMethods, cfg.APITesterTimeoutSec, cfg.APITesterMaxBodyBytes)
	nodaraSv := domain.NewNodaraService(db, cfg.Nodara, cfg.AppURL)

	server := httpapi.NewServer(httpapi.Deps{
		Cfg: cfg, Resolver: resolver, DB: db, Sessions: sessions, Render: render,
		EncKey:   encKey,
		Invoices: invoices, Vouchers: vouchers, Orders: orders, Payments: payments,
		Accounts: accounts, Captive: captive, Webhook: webhookSv,
		Burst: burstSv, BurstApply: burstApply, Recon: recon, Analytics: analytics,
		Backup: backup, QrisFixed: qrisFixed, Simulator: simulator, APITester: apitester,
		Nodara: nodaraSv,
	})
	return server, db, nodaraSv, nil
}

func backupDirOf(cfg *config.Config) string {
	// §11.5: /data/backups — tetangga folder database.
	return filepath.Join(filepath.Dir(cfg.DBPath), "backups")
}

func decodeKey(b64 string) ([]byte, error) {
	return supportDecodeKey(b64)
}

// cmdServe jalankan HTTP server + worker + cron ticker; SIGTERM shutdown bersih <10 dtk (§6).
func cmdServe() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	server, db, nodaraSv, err := buildServices(cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	// Worker retry queue.
	if cfg.WorkerEnabled {
		encKey, _ := decodeKey(cfg.EncryptionKey)
		worker := domain.NewWorker(db, cfg.RetryInterval, cfg.RetryMaxAttempts, cfg.RetryBackoffBase, encKey)
		go worker.Run(ctx)
	}

	// Modul 11 Nodara: poller per router aktif dan dispatcher outbox notifikasi
	// (§14.13.1). Dispatcher jalan tiap 30 detik bila notify aktif.
	if nodaraSv != nil && cfg.Nodara.FeatureEnabled {
		go nodaraSv.RunPoller(ctx)
		if cfg.Nodara.FeatureNotify {
			go func() {
				ticker := time.NewTicker(30 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						if _, err := nodaraSv.DispatchOutbox(ctx); err != nil {
							fmt.Println("nodara dispatch:", err)
						}
					}
				}
			}()
		}
	}

	// Cron ticker internal opsional default OFF (§6 alur cron).
	if cfg.CronEnabled && cfg.CronTickerEnabled {
		go func() {
			ticker := time.NewTicker(1 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					server.RunTaskOnce(ctx)
				}
			}
		}()
	}

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.ListenPort),
		Handler:      server.Handler(),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()
	fmt.Printf("billas %s (%s) listen :%d\n", config.Version, "linux/amd64", cfg.ListenPort)

	select {
	case <-ctx.Done():
		// Shutdown bersih: berhenti menerima request baru, beri waktu request berjalan.
		shCtx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
		fmt.Println("shutdown bersih selesai")
		return nil
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	}
	return nil
}

func cmdMigrate() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	db, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Migrate(context.Background())
}

func cmdHealthcheck() error {
	cfg := config.Load()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", cfg.ListenPort))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health non-200: %d", resp.StatusCode)
	}
	fmt.Println("health ok")
	return nil
}

func cmdVersion() {
	fmt.Printf("billas %s (%s) %s\n", config.Version, config.Commit, "linux/amd64")
}

func cmdAdminCreate() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	password := os.Getenv("BILLAS_ADMIN_PASSWORD")
	if password == "" {
		return fmt.Errorf("BILLAS_ADMIN_PASSWORD kosong — password tidak pernah diterima sebagai argumen command line")
	}
	if len(password) < 12 {
		return fmt.Errorf("password admin minimal 12 karakter")
	}
	username := "admin"
	display := "Admin"
	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--username":
			if i+1 < len(args) {
				username = args[i+1]
			}
		case "--display-name":
			if i+1 < len(args) {
				display = args[i+1]
			}
		}
	}
	db, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrateIfNeeded(cfg, db); err != nil {
		return err
	}
	existing, err := store.UserByUsername(context.Background(), db, username)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("username %s sudah ada", username)
	}
	hash, err := support.HashPassword(password)
	if err != nil {
		return err
	}
	id, err := store.CreateUser(context.Background(), db, &store.User{
		Username: username, DisplayName: display, PasswordHash: hash,
	})
	if err != nil {
		return err
	}
	fmt.Printf("admin %s dibuat (id %d)\n", username, id)
	return nil
}

func cmdQrisInspect() error {
	cfg := config.Load()
	payload := cfg.QrisStaticPayload
	if payload == "" {
		return fmt.Errorf("QRIS_STATIC_PAYLOAD kosong")
	}
	info, err := qris.Inspect(payload)
	if err != nil {
		return err
	}
	// Payload penuh tidak pernah dicetak (§14.9).
	fmt.Printf("tag 01      : %s\n", info.Tag01)
	fmt.Printf("tag 53      : %s\n", info.Tag53)
	fmt.Printf("merchant    : %s\n", info.Merchant)
	fmt.Printf("NMID masked : %s\n", info.NMIDMasked)
	fmt.Printf("CRC valid   : %v\n", info.CRCValid)
	return nil
}

func cmdQrisAssignFixedCodes() error {
	dryRun := false
	for _, a := range os.Args[2:] {
		if a == "--dry-run" {
			dryRun = true
		}
	}
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	db, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrateIfNeeded(cfg, db); err != nil {
		return err
	}
	svc := domain.NewQrisFixedService(db, cfg.QrisFixedCodeMin, cfg.QrisFixedCodeMax, cfg.QrisFixedCodeQuarantineDays)
	if dryRun {
		// Tampilkan rencana dan tabrakan tanpa menulis database (§12.6-5).
		pkgs, err := listPPPoEBases(db)
		if err != nil {
			return err
		}
		for _, base := range pkgs {
			plans, err := svc.DryRun(context.Background(), base)
			if err != nil {
				return err
			}
			for _, p := range plans {
				fmt.Printf("%s kode=%d base=%d payable=%d conflict=%s\n",
					p.CustomerCode, p.Code, p.Base, p.Payable, p.Conflict)
			}
		}
		return nil
	}
	pkgs, err := listPPPoEBases(db)
	if err != nil {
		return err
	}
	failed := 0
	for _, base := range pkgs {
		customers, err := store.ListCustomers(context.Background(), db, "active", 1000, 0)
		if err != nil {
			return err
		}
		for _, c := range customers {
			if c.PPPoEUsername == nil || c.PackageID == nil {
				continue
			}
			pkg, _ := store.GetPackage(context.Background(), db, *c.PackageID)
			if pkg == nil || pkg.PriceIDR != base {
				continue
			}
			code, err := svc.Assign(context.Background(), c.ID, base, 0, false, "cli")
			if err != nil {
				fmt.Printf("GAGAL %s: %v\n", c.CustomerCode, err)
				failed++
				continue
			}
			fmt.Printf("%s kode=%d payable=%d\n", c.CustomerCode, code, base+code)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d pelanggan gagal di-assign", failed)
	}
	return nil
}

func listPPPoEBases(db *store.DB) ([]int64, error) {
	pkgs, err := store.ListPackages(context.Background(), db, false)
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for _, p := range pkgs {
		if p.ServiceType == "pppoe" && p.IsActive {
			out = append(out, p.PriceIDR)
		}
	}
	return out, nil
}

func cmdBackup() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	db, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	backup := domain.NewBackupService(db, backupDirOf(cfg))
	path, err := backup.CreateBackup(context.Background())
	if err != nil {
		return err
	}
	fmt.Println("backup tersimpan:", path)
	return nil
}

// cmdNodaraImportONU — CLI import file daftar ONU ke sumber OLT bertipe file
// (§12.10): parse CSV/JSON, cocokkan serial/MAC, simpan tanpa membuat pelanggan.
func cmdNodaraImportONU() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	sourceID := int64(0)
	var path string
	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--source-id":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &sourceID)
				i++
			}
		default:
			path = args[i]
		}
	}
	if path == "" {
		return fmt.Errorf("file ONU (CSV/JSON) wajib; pakai --source-id N <file>")
	}
	if _, _, nodaraSv, err := buildServices(cfg); err != nil {
		return err
	} else if nodaraSv == nil {
		return fmt.Errorf("service Nodara tidak tersedia")
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ctx := context.Background()
		total, changed, rejected, err := nodaraSv.SyncOLTFile(ctx, sourceID, filepath.Base(path), data, 5<<20)
		if err != nil {
			return err
		}
		fmt.Printf("ONU ditemukan %d, berubah %d, baris ditolak %d\n", total, changed, len(rejected))
		for _, r := range rejected {
			fmt.Printf("  baris %d: %s\n", r.Line, r.Message)
		}
	}
	return nil
}

// cmdNodaraRebuildStatus — CLI hitung ulang seluruh status node dari state
// pelanggan saat ini tanpa polling (pemulihan konsistensi cache status).
func cmdNodaraRebuildStatus() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	_, _, nodaraSv, err := buildServices(cfg)
	if err != nil {
		return err
	}
	if nodaraSv == nil {
		return fmt.Errorf("service Nodara tidak tersedia")
	}
	n, err := nodaraSv.RebuildAllStatus(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("status node dihitung ulang: %d node berubah\n", n)
	return nil
}

func cmdCronRun() error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return err
	}
	server, db, _, err := buildServices(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	tasks := server.RunTaskOnce(context.Background())
	for _, t := range tasks {
		fmt.Printf("%-18s %-8s count=%d\n", t["name"], t["status"], t["count"])
	}
	return nil
}
