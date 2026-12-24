// Package httpapi — wiring route, middleware chain, dan seluruh handler.
// 73 method-route sesuai §13; setiap route didaftarkan 1 kali.
package httpapi

import (
	"net/http"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// Server HTTP.
type Server struct {
	cfg      *config.Config
	resolver *config.Resolver
	db       *store.DB
	sessions *session.Manager
	render   *web.Render

	invoices   *domain.InvoiceService
	vouchers   *domain.VoucherService
	orders     *domain.OrderService
	payments   *domain.PaymentService
	accounts   *domain.PaymentAccountService
	captive    *domain.CaptiveService
	webhook    *domain.WebhookService
	burst      *domain.BurstService
	burstApply *domain.BurstApplyService
	recon      *domain.ReconciliationService
	analytics  *domain.AnalyticsService
	backup     *domain.BackupService
	qrisFixed  *domain.QrisFixedService
	simulator  *domain.SimulatorService
	apitester  *domain.APITesterService
	nodara     *domain.NodaraService
	encKeyRef  []byte
	tunnel     support.TunnelSumber
}

// Deps kumpulan service untuk server.
type Deps struct {
	Cfg        *config.Config
	Resolver   *config.Resolver
	DB         *store.DB
	Sessions   *session.Manager
	Render     *web.Render
	EncKey     []byte
	Invoices   *domain.InvoiceService
	Vouchers   *domain.VoucherService
	Orders     *domain.OrderService
	Payments   *domain.PaymentService
	Accounts   *domain.PaymentAccountService
	Captive    *domain.CaptiveService
	Webhook    *domain.WebhookService
	Burst      *domain.BurstService
	BurstApply *domain.BurstApplyService
	Recon      *domain.ReconciliationService
	Analytics  *domain.AnalyticsService
	Backup     *domain.BackupService
	QrisFixed  *domain.QrisFixedService
	Simulator  *domain.SimulatorService
	APITester  *domain.APITesterService
	Nodara     *domain.NodaraService
}

// NewServer membangun server dengan semua dependensi.
func NewServer(d Deps) *Server {
	s := &Server{
		cfg: d.Cfg, resolver: d.Resolver, db: d.DB, sessions: d.Sessions, render: d.Render,
		encKeyRef: d.EncKey,
		invoices:  d.Invoices, vouchers: d.Vouchers, orders: d.Orders, payments: d.Payments,
		accounts: d.Accounts, captive: d.Captive, webhook: d.Webhook,
		burst: d.Burst, burstApply: d.BurstApply, recon: d.Recon, analytics: d.Analytics,
		backup: d.Backup, qrisFixed: d.QrisFixed, simulator: d.Simulator, apitester: d.APITester,
		nodara: d.Nodara,
		tunnel: support.TunnelSumber{CloudflaredCIDRs: []string{"172.29.18.3/32"}, TailscaleCIDRs: []string{"172.29.18.4/32", "100.64.0.0/10"}},
	}
	// Menu admin menyembunyikan Simulator/API Tester/BurstCalc saat flag OFF
	// (§15.1) — flag dibaca resolver settings/env per request supaya toggle
	// dari Admin Pengaturan langsung tercermin tanpa restart.
	if s.render != nil && d.Resolver != nil {
		s.render.SetMenuFlags(func() web.MenuFlags {
			return web.MenuFlags{
				Simulator: d.Resolver.SimulatorEnabled(),
				APITester: d.Resolver.APITesterEnabled(),
				BurstCalc: d.Resolver.BurstCalcEnabled(),
				Nodara:    d.Resolver.NodaraEnabled(),
			}
		})
	}
	return s
}

// Handler mengembalikan http.Handler lengkap dengan middleware chain (§13).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// ---- Publik portal hotspot ----
	mux.HandleFunc("GET /{$}", s.guard(s.handleHome))
	mux.HandleFunc("GET /voucher/{orderId}", s.guard(s.handleVoucher))
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /ready", s.handleReady)

	// ---- Pembayaran ----
	mux.HandleFunc("POST /api/pay/create", s.guard(s.handlePayCreate))
	mux.HandleFunc("GET /api/pay/status/{orderId}", s.guard(s.handlePayStatus))
	mux.HandleFunc("POST /api/webhook/{provider}", s.guard(s.handleWebhook))
	mux.HandleFunc("POST /internal/cron/run", s.guard(s.handleCronRun))

	// ---- Captive portal RTRWNET (Modul 5) ----
	mux.HandleFunc("GET /wifi", s.guard(s.handleWifiPortal))
	mux.HandleFunc("POST /api/wifi/pay/create", s.guard(s.handleWifiPayCreate))
	mux.HandleFunc("GET /api/wifi/status/{orderId}", s.guard(s.handleWifiPayStatus))
	mux.HandleFunc("GET /wifi/voucher/{orderId}", s.guard(s.handleWifiVoucher))

	// ---- Admin ----
	mux.HandleFunc("GET /admin/login", s.guard(s.handleAdminLoginForm))
	mux.HandleFunc("POST /admin/login", s.guard(s.handleAdminLogin))
	mux.HandleFunc("POST /admin/logout", s.guard(s.handleAdminLogout))
	mux.HandleFunc("GET /admin/dashboard", s.guard(s.adminOnly(s.handleDashboard)))
	mux.HandleFunc("GET /admin/customers", s.guard(s.adminOnly(s.handleCustomersList)))
	mux.HandleFunc("POST /admin/customers", s.guard(s.adminOnly(s.csrf(s.handleCustomersAction))))
	mux.HandleFunc("POST /admin/customers/{id}/qris-unique", s.guard(s.adminOnly(s.csrf(s.handleCustomerQrisUnique))))
	mux.HandleFunc("POST /admin/customers/{id}/qris-unique/deactivate", s.guard(s.adminOnly(s.csrf(s.handleCustomerQrisUniqueDeactivate))))
	mux.HandleFunc("POST /admin/customers/{id}/payment-account", s.guard(s.adminOnly(s.csrf(s.handleCustomerPaymentAccount))))
	mux.HandleFunc("POST /admin/customers/{id}/qris-fixed-code", s.guard(s.adminOnly(s.csrf(s.handleCustomerQrisFixedCode))))
	mux.HandleFunc("GET /admin/packages", s.guard(s.adminOnly(s.handlePackagesList)))
	mux.HandleFunc("POST /admin/packages", s.guard(s.adminOnly(s.csrf(s.handlePackagesAction))))
	mux.HandleFunc("GET /admin/routers", s.guard(s.adminOnly(s.handleRoutersList)))
	mux.HandleFunc("POST /admin/routers", s.guard(s.adminOnly(s.csrf(s.handleRoutersAction))))
	mux.HandleFunc("GET /admin/invoices", s.guard(s.adminOnly(s.handleInvoicesList)))
	mux.HandleFunc("POST /admin/invoices", s.guard(s.adminOnly(s.csrf(s.handleInvoicesAction))))
	mux.HandleFunc("GET /admin/vouchers", s.guard(s.adminOnly(s.handleVouchersList)))
	mux.HandleFunc("POST /admin/vouchers", s.guard(s.adminOnly(s.csrf(s.handleVouchersAction))))
	mux.HandleFunc("POST /admin/vouchers/{id}/revoke", s.guard(s.adminOnly(s.csrf(s.handleVoucherRevoke))))
	mux.HandleFunc("GET /admin/wifi/sessions", s.guard(s.adminOnly(s.handleWifiSessions)))
	mux.HandleFunc("GET /admin/analytics", s.guard(s.adminOnly(s.handleAnalytics)))
	mux.HandleFunc("GET /admin/analytics/export.csv", s.guard(s.adminOnly(s.handleAnalyticsCSV)))
	mux.HandleFunc("GET /admin/reconciliation", s.guard(s.adminOnly(s.handleReconciliation)))
	mux.HandleFunc("POST /admin/reconciliation/confirm", s.guard(s.adminOnly(s.csrf(s.handleReconciliationConfirm))))
	mux.HandleFunc("POST /admin/reconciliation/batch", s.guard(s.adminOnly(s.csrf(s.handleReconciliationBatch))))
	mux.HandleFunc("GET /admin/qris-reconciliation", s.guard(s.adminOnly(s.handleQrisReconciliation)))
	mux.HandleFunc("POST /admin/qris-reconciliation/{id}/confirm", s.guard(s.adminOnly(s.csrf(s.handleQrisClaimConfirm))))
	mux.HandleFunc("POST /admin/qris-reconciliation/{id}/reject", s.guard(s.adminOnly(s.csrf(s.handleQrisClaimReject))))
	mux.HandleFunc("POST /admin/qris-reconciliation/unmatched", s.guard(s.adminOnly(s.csrf(s.handleQrisUnmatched))))
	mux.HandleFunc("GET /admin/settings", s.guard(s.adminOnly(s.handleSettings)))
	mux.HandleFunc("POST /admin/settings", s.guard(s.adminOnly(s.csrf(s.handleSettingsSave))))
	mux.HandleFunc("POST /admin/test-gateway", s.guard(s.adminOnly(s.csrf(s.handleTestGateway))))

	// ---- Modul 9 BurstCalc (flag-gated) ----
	mux.HandleFunc("GET /admin/burst", s.guard(s.flagBurst(s.adminOnly(s.handleBurstPage))))
	mux.HandleFunc("GET /api/admin/burst/meta", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstMeta)))))
	mux.HandleFunc("POST /api/admin/burst/calc", s.guard(s.flagBurst(s.adminOnly(s.csrf(api(s.handleBurstCalc))))))
	mux.HandleFunc("GET /api/admin/burst/presets", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstPresetsList)))))
	mux.HandleFunc("POST /api/admin/burst/presets", s.guard(s.flagBurst(s.adminOnly(s.csrf(api(s.handleBurstPresetsAction))))))
	mux.HandleFunc("POST /api/admin/burst/presets/import", s.guard(s.flagBurst(s.adminOnly(s.csrf(api(s.handleBurstImport))))))
	mux.HandleFunc("GET /api/admin/burst/journal", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstJournal)))))
	mux.HandleFunc("GET /api/admin/burst/export", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstExport)))))
	mux.HandleFunc("GET /api/admin/burst/router/status", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstRouterStatus)))))
	mux.HandleFunc("GET /api/admin/burst/router/targets", s.guard(s.flagBurst(s.adminOnly(api(s.handleBurstRouterTargets)))))
	mux.HandleFunc("POST /api/admin/burst/apply", s.guard(s.flagBurst(s.flagBurstApply(s.adminOnly(s.trustedCIDR(s.csrf(api(s.handleBurstApply))))))))
	mux.HandleFunc("POST /api/admin/burst/restore", s.guard(s.flagBurst(s.flagBurstApply(s.adminOnly(s.trustedCIDR(s.csrf(api(s.handleBurstRestore))))))))

	// ---- Modul 6 Simulator (flag-gated, default OFF) ----
	mux.HandleFunc("GET /admin/simulator", s.guard(s.flagSimulator(s.adminOnly(s.handleSimulatorPage))))
	mux.HandleFunc("POST /admin/simulator/webhook", s.guard(s.flagSimulator(s.adminOnly(s.csrf(s.handleSimulatorDispatch)))))
	mux.HandleFunc("GET /admin/simulator/runs", s.guard(s.flagSimulator(s.adminOnly(s.handleSimulatorRuns))))

	// ---- Modul 7 API Tester (flag-gated, default OFF) ----
	mux.HandleFunc("GET /admin/api-tester", s.guard(s.flagAPITester(s.adminOnly(s.handleAPITesterPage))))
	mux.HandleFunc("POST /admin/api-tester/send", s.guard(s.flagAPITester(s.adminOnly(s.csrf(s.handleAPITesterSend)))))
	mux.HandleFunc("GET /admin/api-tester/runs", s.guard(s.flagAPITester(s.adminOnly(s.handleAPITesterRuns))))

	// ---- Modul 11 Nodara (flag-gated, viewer baca / admin tulis) ----
	mux.HandleFunc("GET /admin/nodara", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraDashboard))))
	mux.HandleFunc("GET /admin/nodara/map", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraMap))))
	mux.HandleFunc("GET /admin/nodara/topology", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraTopology))))
	mux.HandleFunc("GET /admin/nodara/nodes", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraNodes))))
	mux.HandleFunc("GET /admin/nodara/unmapped", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraUnmapped))))
	mux.HandleFunc("GET /admin/nodara/events", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraEvents))))
	mux.HandleFunc("GET /admin/nodara/integrations", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraIntegrations))))
	mux.HandleFunc("GET /api/admin/nodara/summary", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraSummary)))))
	mux.HandleFunc("GET /api/admin/nodara/snapshot", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraSnapshot)))))
	mux.HandleFunc("GET /api/admin/nodara/stream", s.guard(s.flagNodara(s.nodaraView(s.handleNodaraStream))))
	mux.HandleFunc("GET /api/admin/nodara/customers", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraCustomers)))))
	mux.HandleFunc("POST /api/admin/nodara/customers/{id}/point", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraCustomerPoint))))))
	mux.HandleFunc("POST /api/admin/nodara/customers/{id}/assign", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraCustomerAssign))))))
	mux.HandleFunc("POST /api/admin/nodara/nodes", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraNodesAction))))))
	mux.HandleFunc("POST /api/admin/nodara/nodes/{id}/point", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraNodePoint))))))
	mux.HandleFunc("POST /api/admin/nodara/assign", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraBulkAssign))))))
	mux.HandleFunc("POST /api/admin/nodara/points/suggest-wilayah", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraSuggest))))))
	mux.HandleFunc("GET /api/admin/nodara/events", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraEventsJSON)))))
	mux.HandleFunc("GET /api/admin/nodara/unmapped", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraUnmappedJSON)))))
	mux.HandleFunc("POST /api/admin/nodara/discovered/{id}", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraDiscovered))))))
	mux.HandleFunc("POST /api/admin/nodara/import", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(s.handleNodaraImport)))))
	mux.HandleFunc("GET /api/admin/nodara/export/customers.csv", s.guard(s.flagNodara(s.nodaraWrite(s.handleNodaraExportCustomers))))
	mux.HandleFunc("GET /api/admin/nodara/export/nodes.csv", s.guard(s.flagNodara(s.nodaraWrite(s.handleNodaraExportNodes))))
	mux.HandleFunc("GET /api/admin/nodara/channels", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraChannels)))))
	mux.HandleFunc("POST /api/admin/nodara/channels", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraChannelsAction))))))
	mux.HandleFunc("POST /api/admin/nodara/channels/{id}/test", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraChannelTest))))))
	mux.HandleFunc("GET /api/admin/nodara/maintenance", s.guard(s.flagNodara(s.nodaraView(api(s.handleNodaraMaintenanceList)))))
	mux.HandleFunc("POST /api/admin/nodara/maintenance", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(api(s.handleNodaraMaintenanceAction))))))
	mux.HandleFunc("POST /api/admin/nodara/olt/sync", s.guard(s.flagNodara(s.nodaraWrite(s.csrf(s.handleNodaraOLTSync)))))

	// ---- Portal pelanggan ----
	mux.HandleFunc("GET /portal/login", s.guard(s.handlePortalLoginForm))
	mux.HandleFunc("POST /portal/login", s.guard(s.handlePortalLogin))
	mux.HandleFunc("POST /portal/logout", s.guard(s.customerOnly(s.csrf(s.handlePortalLogout))))
	mux.HandleFunc("GET /portal/check", s.guard(s.customerOnly(s.handlePortalCheck)))
	mux.HandleFunc("GET /portal/invoice/{id}", s.guard(s.customerOnly(s.handlePortalInvoice)))
	mux.HandleFunc("POST /portal/pay/{id}", s.guard(s.customerOnly(s.csrf(s.handlePortalPay))))
	mux.HandleFunc("GET /portal/payment-status/{id}", s.guard(s.customerOnly(s.handlePortalPaymentStatus)))
	mux.HandleFunc("GET /portal/account", s.guard(s.customerOnly(s.handlePortalAccount)))
	mux.HandleFunc("GET /portal/qris-unique", s.guard(s.customerOnly(s.handlePortalQrisUnique)))
	mux.HandleFunc("POST /portal/invoice/{id}/claim-paid", s.guard(s.customerOnly(s.csrf(s.handlePortalClaimPaid))))

	// ---- Notification listener QRIS (flag OFF default, HMAC §21.2) ----
	mux.HandleFunc("POST /api/internal/qris-notification", s.guard(s.handleQrisNotification))

	// ---- Static embed (satu-satunya folder yang terekspos §13) ----
	mux.HandleFunc("GET /css/style.css", s.static(web.StaticFS, "static/css/style.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /js/app.js", s.static(web.StaticFS, "static/js/app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/wifi.js", s.static(web.StaticFS, "static/js/wifi.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/burst.js", s.static(web.StaticFS, "static/js/burst.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/api-tester.js", s.static(web.StaticFS, "static/js/api-tester.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/nodara-map.js", s.static(web.StaticFS, "static/js/nodara-map.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/nodara-topology.js", s.static(web.StaticFS, "static/js/nodara-topology.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/vendor/leaflet.js", s.static(web.StaticFS, "static/js/vendor/leaflet.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /js/vendor/leaflet.markercluster.js", s.static(web.StaticFS, "static/js/vendor/leaflet.markercluster.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /css/vendor/leaflet.css", s.static(web.StaticFS, "static/css/vendor/leaflet.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /css/vendor/MarkerCluster.css", s.static(web.StaticFS, "static/css/vendor/MarkerCluster.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /css/vendor/MarkerCluster.Default.css", s.static(web.StaticFS, "static/css/vendor/MarkerCluster.Default.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /css/vendor/images/marker-icon.png", s.static(web.StaticFS, "static/css/vendor/images/marker-icon.png", "image/png"))
	mux.HandleFunc("GET /css/vendor/images/marker-icon-2x.png", s.static(web.StaticFS, "static/css/vendor/images/marker-icon-2x.png", "image/png"))
	mux.HandleFunc("GET /css/vendor/images/marker-shadow.png", s.static(web.StaticFS, "static/css/vendor/images/marker-shadow.png", "image/png"))
	mux.HandleFunc("GET /css/vendor/images/layers.png", s.static(web.StaticFS, "static/css/vendor/images/layers.png", "image/png"))
	mux.HandleFunc("GET /css/vendor/images/layers-2x.png", s.static(web.StaticFS, "static/css/vendor/images/layers-2x.png", "image/png"))
	mux.HandleFunc("GET /assets/rnet.png", s.static(web.StaticFS, "static/assets/rnet.png", "image/png"))
	mux.HandleFunc("GET /img/logo.png", s.static(web.StaticFS, "static/img/logo.png", "image/png"))

	return s.withRecover(s.securityHeaders(mux))
}
