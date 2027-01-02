// Package admin — routes.go: RegisterAdmin wires the M5a products subset
// of the admin API onto a caller-supplied *gin.RouterGroup. The caller
// owns the API version prefix (typically "/api/v1") so this file stays
// oblivious to versioning decisions.
package admin

import (
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/billing/appaddon"
	"github.com/mark8ly/marketplace-api/internal/billing/migration"
	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/internal/maintenance"
	"github.com/mark8ly/marketplace-api/internal/plangate"
	"github.com/mark8ly/marketplace-api/internal/ratelimit"
	"github.com/mark8ly/marketplace-api/internal/subscription/cancel"
)

// Deps groups every dependency the admin route registrar needs.
// Constructed in cmd/marketplace-api/main.go.
type Deps struct {
	ProductHandler          *ProductHandler
	CategoryHandler         *CategoryHandler
	VariantHandler          *VariantHandler
	MediaHandler            *MediaHandler
	PersonalisationHandler  *PersonalisationHandler
	OrdersHandler           *OrdersHandler
	InStoreHandler          *InStoreHandler // #1103 — in-store sale screen
	ReturnsHandler          *ReturnsHandler
	AbandonedCartsHandler   *AbandonedCartsHandler
	StoresHandler           *StoresHandler
	BulkHandler             *BulkHandler
	CSVImportsHandler       *CSVImportsHandler
	AssistedOnboarding      *AssistedOnboardingHandler
	PaymentSettingsHandler  *PaymentSettingsHandler
	ShippingSettingsHandler *ShippingSettingsHandler
	DeliverySettingsHandler *DeliverySettingsHandler
	WarehousesHandler       *WarehousesHandler
	TaxSettingsHandler      *TaxSettingsHandler
	SettingsMetaHandler     *SettingsMetaHandler
	CouponHandler           *CouponHandler
	GiftCardHandler         *GiftCardHandler
	LoyaltyHandler          *LoyaltyHandler
	CampaignHandler         *CampaignHandler
	SegmentHandler          *SegmentHandler
	CustomersHandler        *CustomersHandler
	ReviewsHandler          *ReviewsHandler
	AccountHandler          *AccountHandler
	DomainsHandler          *DomainsHandler
	SubscriptionHandler     *SubscriptionHandler
	ChangePlanHandler       *ChangePlanHandler
	CompleteActionHandler   *CompleteActionHandler
	TrialBillingHandler     *TrialBillingHandler
	KeepStoreHandler        *KeepStoreHandler // nil without Stripe billing
	// P10 — promo-code engine (§7) + 14-day cooling-off refund (§8).
	PromoHandler  *PromoHandler
	RefundHandler *RefundHandler
	// BillingWritesEnabled gates the routes that can create live money.
	// False (the default) makes them 503 — see RequireBillingWrites for why.
	BillingWritesEnabled bool
	// P11 — merchant-initiated cancellation + save-offer (§15).
	CancelHandler            *cancel.Handler
	MigrationFastPathHandler *migration.Handler
	// P7 — tax-ID submit + US/CA attestation (§19.3, §19.3.1).
	TaxHandler *TaxHandler
	// P14 — enterprise API keys (§18.4).
	APIKeysHandler *APIKeysHandler
	APIKeysLogger  *slog.Logger
	// P15 — white-label mobile-app add-on (§13.2, §14.2, §18.9). Both
	// are nil-safe: absence leaves the routes unmounted, matching the
	// pattern used for TaxHandler / APIKeysHandler above.
	AppCredentialsHandler *AppCredentialsHandler
	AppAddOnHandler       *appaddon.Handler
	// P13 — per-tenant SSO configuration (§12, Pro-gated). Mounted outside
	// the store-scoped group because SSO config is tenant-wide, not per-store.
	SSOConfigHandler *SSOConfigHandler
	// P13 — break-glass emergency admin login (§12.4). Mounted OUTSIDE
	// the store-scoped + RequireActive group: this is the recovery
	// path, it must survive read-only / store_closed states.
	BreakGlassLoginHandler *BreakGlassLoginHandler
	AuditLogsHandler       *AuditLogsHandler
	NotificationsHandler   *NotificationsHandler
	DashboardHandler       *DashboardHandler
	SetupProgressHandler   *SetupProgressHandler
	TicketsHandler         *TicketsHandler
	ShipmentsHandler       *ShipmentsHandler
	// Merchant access to buyer artwork on an order (#968). Nil until a
	// private bucket is configured (#960), which is also the only
	// condition under which artwork can exist.
	OrderPersonalisationHandler *OrderPersonalisationHandler
	BrandingHandler             *BrandingHandler
	PagesHandler                *PagesHandler
	// Outbound webhooks (#562 task 7) — merchant-managed subscriptions,
	// test sends and delivery replay. Available on every plan, so
	// deliberately not gated behind PlanResolver like SSO above.
	WebhooksHandler          *WebhooksHandler
	PlanResolver             *plangate.PlanResolver
	StoresMiddleware         gin.HandlerFunc // from stores.StoreMiddleware
	SubscriptionStatusLoader gin.HandlerFunc // optional; runs after StoresMiddleware
	SubscriptionReadOnlyGate gin.HandlerFunc // optional; runs after StatusLoader — returns 402 on read-only states
	// TenantGate refuses ALL admin traffic for a suspended tenant (#287),
	// via tenantgate.Gate.RequireActiveTenant. Runs immediately after
	// authMW in every admin group EXCEPT the break-glass recovery route,
	// which must survive a suspension. Nil (no PLATFORM_API_URL) degrades
	// to a no-op, matching how other client-backed features degrade.
	TenantGate      gin.HandlerFunc
	AuthzMiddleware *authz.Middleware
	InternalSecret  string
	// AuditIngestSecret gates /internal/* routes on the admin engine
	// (audit-events, shipments/tracking/sync, storefront-status). In
	// prod all three endpoints pull the SAME value from the
	// mark8ly-marketplace-api-internal-auth Secret. Empty disables
	// the check — fine for local dev.
	AuditIngestSecret string
	// Maintenance refuses writes while Tesserix has the admin surface in
	// maintenance (#1576). Nil reads as never in maintenance.
	Maintenance *maintenance.Reader
}

// RegisterAdmin mounts the admin route group on the given router. The
// group is rooted at /admin/stores/:storeId and the middleware chain is:
//
//	HeaderTrustAuth → StoreMiddleware → RequireTenantRelation
//
// The auth middleware sets user_id + tenant_id on the gin context from
// internal-trust headers; the store middleware validates store ownership
// against the projection and populates "store" on the context;
// RequireTenantRelation runs the FGA Check per spec §13.1.1.
func RegisterAdmin(router *gin.RouterGroup, deps Deps) {
	authMW := auth.HeaderTrustAuth(deps.InternalSecret)

	// tenantMW runs authMW and, once the tenant is known, TenantGate
	// (#287) — refusing every request for a suspended tenant across all
	// tenant-scoped and store-scoped groups. Excluded on purpose from the
	// break-glass route below, which must survive a suspension.
	tenantMW := []gin.HandlerFunc{authMW}
	if deps.TenantGate != nil {
		tenantMW = append(tenantMW, deps.TenantGate)
	}
	// Maintenance (#1576): every tenant-scoped write is refused while the
	// admin surface is closed; reads keep working. Sign-in, sign-out and
	// break-glass are not behind tenantMW, so they keep working too; ending
	// one of your own sessions is a sign-out, so it is exempt.
	// The in-store quote and receipt resend create nothing; recording a sale does.
	base := strings.TrimSuffix(router.BasePath(), "/")
	tenantMW = append(tenantMW, deps.Maintenance.GuardWrites(maintenance.Admin,
		"DELETE "+base+"/admin/account/sessions/:id",
		"POST "+base+"/admin/stores/:storeId/in-store/quote",
		"POST "+base+"/admin/stores/:storeId/in-store/sales/:id/receipt"))

	// Internal-only routes — cluster-internal callers (CronJobs,
	// other services). Gated ONLY by the shared X-Internal-Auth
	// secret; no user identity, no tenant/store scoping, no FGA
	// check. Mounted outside the /admin/stores/:storeId tree because
	// the CronJob iterates across every tenant in a single call.
	//
	// Reuses the AuditIngestSecret knob so we don't introduce yet
	// another shared secret for the same trust boundary. In prod
	// both cron-callers (audit-ingest from auth-bff, tracking-sync
	// from the tracking-sync-cronjob) pull the SAME value from
	// mark8ly-marketplace-api-internal-auth. See
	// tesserix-k8s/charts/apps/mark8ly-marketplace-api-admin/values.yaml.
	if deps.ShipmentsHandler != nil {
		internalGroup := router.Group("/internal/shipments")
		internalGroup.Use(internalsvc.RequireInternalAuth(deps.AuditIngestSecret))
		internalGroup.POST("/tracking/sync", deps.ShipmentsHandler.SyncAllOpenShipments)
	}

	// P13 §12.4 — break-glass emergency login. Mounted at /admin root
	// with NO authMW, NO store middleware, NO RequireActive: this is
	// the recovery path, it MUST work when the subscription is
	// expired / store_closed / pending_hard_delete. Rate-limit + dual-
	// factor verification live inside the handler itself.
	//
	// Gated on FeatureSSO (Pro+ only) — break-glass exists to recover
	// admin access when a tenant's SSO config is broken, so a tenant that
	// never had SSO gets the same 403 the SSO config endpoints give.
	// RequireBreakGlassFeature (not plangate.RequireFeatureByTenant) runs
	// here because there is deliberately no auth middleware upstream to
	// have set tenant_id on the context — see that function's doc.
	if deps.BreakGlassLoginHandler != nil {
		router.POST("/admin/break-glass/login",
			RequireBreakGlassFeature(deps.PlanResolver, plangate.FeatureSSO, deps.APIKeysLogger),
			deps.BreakGlassLoginHandler.Login)
	}

	// P13 §12 — SSO config. Tenant-wide, Pro-gated, outside /stores/:storeId.
	// RequireFeatureByTenant resolves the plan from the tenant's highest active
	// store subscription rather than a specific store.
	if deps.SSOConfigHandler != nil {
		// Authz runs before the plan gate so a non-member learns nothing
		// about the tenant's subscription. Writes are owner-only: the IdP
		// config decides who can authenticate into the whole tenant.
		ssoTenant := router.Group("/admin/tenants/:tenantId", tenantMW...)
		ssoRead := ssoTenant.Group("",
			deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
			plangate.RequireFeatureByTenant(deps.PlanResolver, plangate.FeatureSSO, deps.APIKeysLogger),
		)
		ssoWrite := ssoTenant.Group("",
			deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner),
			plangate.RequireFeatureByTenant(deps.PlanResolver, plangate.FeatureSSO, deps.APIKeysLogger),
		)
		ssoRead.GET("/sso/config", deps.SSOConfigHandler.Get)
		ssoWrite.POST("/sso/config", deps.SSOConfigHandler.Upsert)
		ssoWrite.DELETE("/sso/config", deps.SSOConfigHandler.Delete)
		ssoWrite.POST("/sso/test", deps.SSOConfigHandler.Test)
	}

	// Tenant-wide admin routes — outside of /stores/:storeId because they
	// enumerate across stores, not within a single one.
	if deps.StoresHandler != nil {
		adminRoot := router.Group("/admin", tenantMW...)
		adminRoot.GET("/stores",
			deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff),
			deps.StoresHandler.List)
	}

	// Account — S1. Lives outside /stores/:storeId because it's user-scoped.
	if deps.AccountHandler != nil {
		account := router.Group("/admin/account", tenantMW...)
		{
			account.GET("",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountViewRole),
				deps.AccountHandler.GetProfile)
			account.PATCH("",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.UpdateProfile)
			account.DELETE("",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountDeleteRole),
				deps.AccountHandler.DeleteAccount)
			account.POST("/avatar/upload-url",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.AvatarUploadURL)
			account.POST("/mfa/enable",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.EnableMFA)
			account.POST("/mfa/verify",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.VerifyMFA)
			account.POST("/mfa/disable",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.DisableMFA)
			account.GET("/sessions",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountViewRole),
				deps.AccountHandler.ListSessions)
			account.DELETE("/sessions/:id",
				deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole),
				deps.AccountHandler.RevokeSession)
		}
	}

	storeMW := append(append([]gin.HandlerFunc{}, tenantMW...), deps.StoresMiddleware)
	if deps.SubscriptionStatusLoader != nil {
		storeMW = append(storeMW, deps.SubscriptionStatusLoader)
	}
	if deps.SubscriptionReadOnlyGate != nil {
		storeMW = append(storeMW, deps.SubscriptionReadOnlyGate)
	}
	storeRoute := router.Group("/admin/stores/:storeId", storeMW...)
	{
		products := storeRoute.Group("/products")
		{
			products.GET("", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer), deps.ProductHandler.List)
			products.POST("", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Create)
			products.GET("/:id", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer), deps.ProductHandler.Get)
			products.PATCH("/:id", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Patch)
			products.DELETE("/:id", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.ProductHandler.Delete)
			products.POST("/:id/copy", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Copy)
			products.POST("/:id/duplicate", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Duplicate)

			// Bulk actions — role check is per-id inside the handler.
			if deps.BulkHandler != nil {
				products.POST("/bulk", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.BulkHandler.Bulk)
			}

			// CSV export — streaming download of all products as CSV.
			if deps.CSVImportsHandler != nil {
				products.GET("/export.csv",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVExportRole),
					deps.CSVImportsHandler.Export)
			}
		}

		// CSV imports — submit, list, status, cancel, download errors.
		if deps.CSVImportsHandler != nil {
			csvImports := storeRoute.Group("/csv-imports")
			{
				csvImports.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportRole),
					deps.CSVImportsHandler.Submit)
				csvImports.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole),
					deps.CSVImportsHandler.List)
				csvImports.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole),
					deps.CSVImportsHandler.Status)
				csvImports.POST("/:id/cancel",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportRole),
					deps.CSVImportsHandler.Cancel)
				csvImports.GET("/:id/errors",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole),
					deps.CSVImportsHandler.DownloadErrors)
			}
		}
		if deps.AssistedOnboarding != nil {
			assisted := storeRoute.Group("/assisted-onboarding", deps.AuthzMiddleware.RequireTenantRelation(authz.AssistedOnboardingRole))
			{
				assisted.GET("", deps.AssistedOnboarding.Get)
				assisted.GET("/status", deps.AssistedOnboarding.MobileStatus)
				assisted.POST("/email-link", ratelimit.AssistedSubmitPerTenant(), deps.AssistedOnboarding.EmailLink)
				assisted.POST("/uploads", ratelimit.AssistedUploadPerTenant(), deps.AssistedOnboarding.PrepareUpload)
				assisted.POST("/uploads/:fileId/complete", ratelimit.AssistedUploadPerTenant(), deps.AssistedOnboarding.CompleteUpload)
				assisted.DELETE("/files/:fileId", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.RemoveFile)
				assisted.POST("/submit", ratelimit.AssistedSubmitPerTenant(), deps.AssistedOnboarding.Submit)
				assisted.POST("/approve", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.Approve)
				assisted.POST("/request-changes", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.RequestChanges)
				assisted.POST("/ai/start", ratelimit.AssistedSubmitPerTenant(), deps.AssistedOnboarding.StartAI)
				assisted.PUT("/ai/plan", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.SavePlan)
				assisted.PUT("/ai/pages", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.SavePages)
				assisted.POST("/ai/create", ratelimit.AssistedCreatePerTenant(), deps.AssistedOnboarding.CreateAI)
				assisted.POST("/ai/ask-person", ratelimit.AssistedSubmitPerTenant(), deps.AssistedOnboarding.AskPerson)
				assisted.POST("/ai/start-over", ratelimit.AssistedMutatePerTenant(), deps.AssistedOnboarding.StartOver)
			}
		}
		categories := storeRoute.Group("/categories")
		{
			categories.GET("", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer), deps.CategoryHandler.List)
			categories.POST("", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Create)
			categories.PATCH("/:id", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Patch)
			categories.DELETE("/:id", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Delete)
		}

		storeRoute.PATCH("/products/:id/variants/:variantId",
			deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
			deps.VariantHandler.Patch)

		mediaGroup := storeRoute.Group("/products/:id/media")
		{
			mediaGroup.POST("/upload-url",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.MediaHandler.UploadURL)
			mediaGroup.POST("",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.MediaHandler.Create)
			mediaGroup.PATCH("/:mediaId",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.MediaHandler.Patch)
			mediaGroup.DELETE("/:mediaId",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.MediaHandler.Delete)
			mediaGroup.POST("/:mediaId/recrop",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.MediaHandler.Recrop)
		}

		// Personalisation — what a buyer may supply on this product (#962).
		// Reads are RoleViewer (anyone who can see the catalog), writes are
		// RoleAdmin: a field carries money, via a checkbox or a select's
		// option deltas.
		if deps.PersonalisationHandler != nil {
			fieldsGroup := storeRoute.Group("/products/:id/personalisation-fields")
			{
				fieldsGroup.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer),
					deps.PersonalisationHandler.List)
				fieldsGroup.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.Create)
				fieldsGroup.PATCH("/:fieldId",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.Patch)
				fieldsGroup.DELETE("/:fieldId",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.Delete)
				fieldsGroup.POST("/:fieldId/options",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.AddOption)
				fieldsGroup.PATCH("/:fieldId/options/:optionId",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.PatchOption)
				fieldsGroup.DELETE("/:fieldId/options/:optionId",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PersonalisationHandler.DeleteOption)
			}
		}

		// Orders — role policy from internal/authz/orders_roles.go.
		if deps.OrdersHandler != nil {
			orders := storeRoute.Group("/orders")
			{
				orders.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
					deps.OrdersHandler.List)
				orders.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole),
					deps.OrdersHandler.Create)
				orders.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
					deps.OrdersHandler.Get)
				orders.POST("/:id/confirm",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
					deps.OrdersHandler.Confirm)
				orders.POST("/:id/fulfill",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
					deps.OrdersHandler.MarkFulfilled)
				orders.POST("/:id/cancel",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole),
					deps.OrdersHandler.Cancel)
				orders.POST("/:id/refund",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersRefundRole),
					deps.OrdersHandler.Refund)

				// Customer-facing document emails. Auto-fire on Confirm
				// (invoice) and on shipment delivery (receipt); these
				// endpoints let the merchant resend on demand.
				orders.POST("/:id/invoice/email",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
					deps.OrdersHandler.EmailInvoice)
				orders.POST("/:id/receipt/email",
					deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
					deps.OrdersHandler.EmailReceipt)

				// Shipments — shipping label creation + retrieval.
				if deps.ShipmentsHandler != nil {
					orders.GET("/:id/easyship",
						deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
						deps.ShipmentsHandler.LookupEasyshipOrder)
					orders.POST("/:id/easyship",
						deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
						deps.ShipmentsHandler.ExportEasyshipOrder)
					orders.POST("/:id/shipstation",
						deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
						deps.ShipmentsHandler.ExportStationOrder)
					orders.POST("/:id/shipments",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.Create)
					// Own delivery: mark shipped with a saved courier, and
					// fix the courier/number afterwards (no second email).
					orders.POST("/:id/shipments/manual",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.CreateManual)
					orders.PATCH("/:id/shipments/:shipmentId/tracking",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.UpdateTracking)
					orders.GET("/:id/shipments",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
						deps.ShipmentsHandler.GetByOrder)
					// Advance the shipment status through its tracking
					// lifecycle (in_transit → out_for_delivery → delivered).
					// Customer-facing timeline reads the resulting
					// order_events rows.
					orders.PATCH("/:id/shipments/:shipmentId/status",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.UpdateStatus)
					// Label PDF — GET streams the file (browser download);
					// POST /label/email dispatches it as an attachment.
					orders.GET("/:id/shipments/:shipmentId/label",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
						deps.ShipmentsHandler.DownloadLabel)
					orders.POST("/:id/shipments/:shipmentId/label/email",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.EmailLabel)
					// On-demand tracking refresh — pulls the carrier's
					// latest status and syncs it back to the shipment row
					// + order_events timeline.
					orders.POST("/:id/shipments/:shipmentId/tracking/refresh",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.RefreshTracking)
					// Drop the shipment row so the merchant can retry
					// "Create shipping label" — needed for TEST-DLV-*
					// stubs from the pre-fix era that will never
					// produce a real label.
					orders.DELETE("/:id/shipments/:shipmentId",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.Delete)
					// Manual pickup (re)schedule — complements the
					// auto-schedule that fires on Create. Merchants
					// hit this from the "Reschedule pickup" button
					// when auto-schedule missed (wallet low) or they
					// want to move the pickup to a different day.
					orders.POST("/:id/shipments/:shipmentId/pickup/schedule",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.SchedulePickup)
					// Manual "Cancel / return shipment" — resolves the
					// shipment's lifecycle state and takes the matching
					// carrier action (Phase 1: pre-pickup forward cancel).
					orders.POST("/:id/shipments/:shipmentId/cancel",
						deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
						deps.ShipmentsHandler.CancelShipment)
				}
			}
		}

		// Returns — Request lives under /orders/:id/returns (same :id
		// parameter name as the orders subtree to satisfy gin's per-level
		// param-name uniqueness rule). State-change actions live under
		// /returns/:id/<verb>.
		if deps.ReturnsHandler != nil {
			storeRoute.POST("/orders/:id/returns",
				deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
				deps.ReturnsHandler.Request)
			returns := storeRoute.Group("/returns")
			{
				returns.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsViewRole),
					deps.ReturnsHandler.List)
				returns.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsViewRole),
					deps.ReturnsHandler.Get)
				returns.POST("/:id/approve",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
					deps.ReturnsHandler.Approve)
				// Pickup details can be edited after approval without
				// changing status — typical when the courier only comes
				// back with a time slot later.
				returns.PATCH("/:id/pickup",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
					deps.ReturnsHandler.SetPickupDetails)
				returns.POST("/:id/reject",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
					deps.ReturnsHandler.Reject)
				returns.POST("/:id/received",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
					deps.ReturnsHandler.MarkReceived)
				returns.POST("/:id/refunded",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole),
					deps.ReturnsHandler.MarkRefunded)
			}
		}

		// Buyer artwork on an order (#968). Mounted on storeRoute with the
		// same :id param name the orders subtree uses, per gin's per-level
		// uniqueness rule — the same reason Returns above does it this way.
		//
		// OrdersViewRole, not an edit role: this is reading the order, and
		// anyone who can see the order needs to see what to make. Every
		// read is audited regardless.
		if deps.OrderPersonalisationHandler != nil {
			storeRoute.GET("/orders/:id/personalisations/download",
				deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
				deps.OrderPersonalisationHandler.DownloadAll)
			storeRoute.GET("/orders/:id/personalisations/:personalisationId/download",
				deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole),
				deps.OrderPersonalisationHandler.Download)
		}

		if deps.ShipmentsHandler != nil {
			storeRoute.GET("/shipping-connections", deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.ShipmentsHandler.ShippingConnections)
		}

		// Settings — payment, shipping, tax configuration.
		// Metadata endpoint: returns providers allowed for the store's country,
		// so the admin UI can render one card per supported provider instead of
		// showing an empty-state dead end.
		if deps.SettingsMetaHandler != nil {
			storeRoute.GET("/settings/supported-providers",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
				deps.SettingsMetaHandler.GetSupportedProviders)
		}
		if deps.PaymentSettingsHandler != nil {
			ps := storeRoute.Group("/settings/payments")
			{
				ps.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.List)
				ps.PUT("/:provider",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.Upsert)
				ps.DELETE("/:provider",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.Delete)
				ps.POST("/:provider/test",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.TestConnection)
			}
			// Stripe Connect: the seller signs in to their own Stripe account.
			sc := storeRoute.Group("/settings/stripe-connect")
			{
				sc.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.StartStripeConnect)
				sc.POST("/complete",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.CompleteStripeConnect)
				sc.DELETE("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.DisconnectStripe)
			}
			// Connect with Square: the seller signs in to their own Square account.
			sq := storeRoute.Group("/settings/square-connect")
			{
				sq.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.StartSquareConnect)
				sq.POST("/complete",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.CompleteSquareConnect)
				sq.DELETE("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.PaymentSettingsHandler.DisconnectSquare)
			}
		}
		if deps.ShippingSettingsHandler != nil {
			ss := storeRoute.Group("/settings/shipping")
			{
				ss.POST("/shipstation/check", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ShippingSettingsHandler.CheckShipStation)
				ss.POST("/shippit/connect", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ShippingSettingsHandler.ConnectShippit)
				ss.POST("/shiprocket/connect", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ShippingSettingsHandler.ConnectShiprocket)
				ss.POST("/shippit/webhook", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ShippingSettingsHandler.EnableShippitWebhook)
				ss.POST("/shippit/verify",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.ShippingSettingsHandler.VerifyShippitSandbox)
				ss.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.ShippingSettingsHandler.List)
				ss.PUT("/:provider",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.ShippingSettingsHandler.Upsert)
				ss.DELETE("/:provider",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.ShippingSettingsHandler.Delete)
			}
		}
		if deps.DeliverySettingsHandler != nil {
			// Staff read it to record a shipment on an order; changes stay admin.
			storeRoute.GET("/settings/delivery",
				deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersFulfilRole),
				deps.DeliverySettingsHandler.Get)
			ds := storeRoute.Group("/settings/delivery", deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin))
			{
				ds.PUT("/mode", deps.DeliverySettingsHandler.SetMode)
				ds.PUT("/options", deps.DeliverySettingsHandler.PutOptions)
				ds.POST("/couriers", deps.DeliverySettingsHandler.CreateCourier)
				ds.PATCH("/couriers/:courierId", deps.DeliverySettingsHandler.UpdateCourier)
				ds.DELETE("/couriers/:courierId", deps.DeliverySettingsHandler.DeleteCourier)
			}
		}
		// Warehouses — #177 PR 5b. Mounted OUTSIDE /settings/shipping on
		// purpose: a warehouse is a property of the store, not of a carrier
		// account, and burying it under a carrier's settings is what let it
		// become a side effect of the carrier form in the first place.
		if deps.WarehousesHandler != nil {
			wh := storeRoute.Group("/warehouses")
			{
				wh.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.List)
				wh.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.Create)
				// Static sibling of "/:id" — gin resolves the literal first,
				// so a warehouse can never be shadowed by this path.
				wh.PUT("/reorder",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.Reorder)
				wh.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.Update)
				wh.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.Delete)
				wh.PUT("/:id/default",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WarehousesHandler.SetDefault)
			}
		}
		if deps.TaxSettingsHandler != nil {
			ts := storeRoute.Group("/settings/tax")
			{
				ts.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.TaxSettingsHandler.Get)
				ts.PUT("/taxjar",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner),
					deps.TaxSettingsHandler.UpsertTaxJar)
			}
		}

		// Coupons — Marketing M1.
		if deps.CouponHandler != nil {
			coupons := storeRoute.Group("/coupons")
			{
				coupons.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer),
					deps.CouponHandler.List)
				coupons.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.CouponHandler.Create)
				coupons.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer),
					deps.CouponHandler.Get)
				coupons.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.CouponHandler.Patch)
				coupons.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.CouponHandler.Delete)
			}
		}

		// Gift cards — Marketing M2.
		if deps.GiftCardHandler != nil {
			gc := storeRoute.Group("/gift-cards")
			{
				gc.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole),
					deps.GiftCardHandler.List)
				gc.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole),
					deps.GiftCardHandler.Issue)
				gc.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole),
					deps.GiftCardHandler.Get)
				gc.POST("/:id/disable",
					deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole),
					deps.GiftCardHandler.Disable)
				gc.POST("/:id/enable",
					deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole),
					deps.GiftCardHandler.Enable)
			}
		}

		// Loyalty program — Marketing M3.
		if deps.LoyaltyHandler != nil {
			loyaltyGroup := storeRoute.Group("/loyalty")
			{
				loyaltyGroup.GET("/program",
					deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole),
					deps.LoyaltyHandler.GetProgram)
				loyaltyGroup.PUT("/program",
					deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole),
					deps.LoyaltyHandler.UpdateProgram)
				members := loyaltyGroup.Group("/members")
				{
					members.GET("",
						deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole),
						deps.LoyaltyHandler.ListMembers)
					members.GET("/:id",
						deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole),
						deps.LoyaltyHandler.GetMember)
					members.POST("/:id/adjust",
						deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole),
						deps.LoyaltyHandler.AdjustPoints)
				}
				loyaltyGroup.GET("/referrals",
					deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole),
					deps.LoyaltyHandler.ListReferrals)
			}
		}

		// Abandoned carts.
		if deps.AbandonedCartsHandler != nil {
			carts := storeRoute.Group("/abandoned-carts")
			{
				carts.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsViewRole),
					deps.AbandonedCartsHandler.List)
				carts.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsViewRole),
					deps.AbandonedCartsHandler.Get)
				carts.POST("/:id/recovery-email",
					deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsEditRole),
					deps.AbandonedCartsHandler.TriggerRecoveryEmail)
			}
		}

		// Campaigns — Marketing M4.
		if deps.CampaignHandler != nil {
			campaigns := storeRoute.Group("/campaigns")
			{
				campaigns.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole),
					deps.CampaignHandler.List)
				campaigns.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Create)
				campaigns.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole),
					deps.CampaignHandler.Get)
				campaigns.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Patch)
				campaigns.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Delete)
				campaigns.POST("/:id/send",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Send)
				campaigns.POST("/:id/schedule",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Schedule)
				campaigns.POST("/:id/pause",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Pause)
				campaigns.POST("/:id/resume",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.CampaignHandler.Resume)
			}
		}

		// Customers — C2.
		if deps.CustomersHandler != nil {
			customers := storeRoute.Group("/customers")
			{
				customers.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole),
					deps.CustomersHandler.List)
				customers.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole),
					deps.CustomersHandler.Get)
				customers.PATCH("/:id/tags",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole),
					deps.CustomersHandler.UpdateTags)
				customers.PATCH("/:id/notes",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole),
					deps.CustomersHandler.UpdateNotes)
				customers.POST("/:id/block",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole),
					deps.CustomersHandler.Block)
				customers.POST("/:id/unblock",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole),
					deps.CustomersHandler.Unblock)
			}
		}

		// Reviews — C3.
		if deps.ReviewsHandler != nil {
			reviews := storeRoute.Group("/reviews")
			{
				reviews.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole),
					deps.ReviewsHandler.List)
				reviews.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole),
					deps.ReviewsHandler.Get)
				reviews.POST("/:id/approve",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole),
					deps.ReviewsHandler.Approve)
				reviews.POST("/:id/reject",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole),
					deps.ReviewsHandler.Reject)
				reviews.POST("/:id/featured",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole),
					deps.ReviewsHandler.ToggleFeatured)
				reviews.POST("/:id/reply",
					deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole),
					deps.ReviewsHandler.Reply)
			}
		}

		// Segments — Marketing M4.
		if deps.SegmentHandler != nil {
			segments := storeRoute.Group("/segments")
			{
				segments.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole),
					deps.SegmentHandler.List)
				segments.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.SegmentHandler.Create)
				segments.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole),
					deps.SegmentHandler.Get)
				segments.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.SegmentHandler.Update)
				segments.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole),
					deps.SegmentHandler.Delete)
			}
		}

		// Custom domains — Settings S2.
		if deps.DomainsHandler != nil {
			domains := storeRoute.Group("/domains")
			{
				domains.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole),
					deps.DomainsHandler.List)
				// Pre-flight existence check used by the Add form. Mounted
				// before POST "" so the merchant can probe a domain
				// without write permission. Gated by the View role since
				// the response leaks no tenant data — only "is this
				// FQDN syntactically valid + does the apex have NS
				// records?" — but we still want a tenant member check.
				domains.POST("/validate",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole),
					deps.DomainsHandler.Validate)
				domains.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsEditRole),
					deps.DomainsHandler.Add)
				domains.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsEditRole),
					deps.DomainsHandler.Remove)
				domains.POST("/:id/verify",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole),
					deps.DomainsHandler.Verify)
				domains.POST("/:id/refresh-status",
					deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole),
					deps.DomainsHandler.RefreshStatus)
			}
		}

		// Subscription — Settings S3.
		if deps.SubscriptionHandler != nil {
			sub := storeRoute.Group("/subscription")
			{
				sub.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole),
					deps.SubscriptionHandler.GetSubscription)
				sub.GET("/invoices",
					deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole),
					deps.SubscriptionHandler.ListInvoices)
				sub.POST("/bootstrap",
					deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
					deps.SubscriptionHandler.Bootstrap)
				sub.POST("/checkout",
					deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
					deps.SubscriptionHandler.CreateCheckout)
				if deps.KeepStoreHandler != nil {
					sub.POST("/keep-store",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						RequireBillingWrites(deps.BillingWritesEnabled),
						deps.KeepStoreHandler.Start)
				}
				sub.POST("/portal",
					deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
					deps.SubscriptionHandler.CreatePortal)

				if deps.ChangePlanHandler != nil {
					sub.POST("/change-plan",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						deps.ChangePlanHandler.ChangePlan)
					sub.GET("/change-plan/preflight",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole),
						deps.ChangePlanHandler.ChangePlanPreflight)
				}

				if deps.CompleteActionHandler != nil {
					sub.GET("/complete-action",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole),
						deps.CompleteActionHandler.Redirect)
				}

				// P10 — promo-code engine (§7).
				if deps.PromoHandler != nil {
					// §7.3 abuse prevention. These were written with the engine
					// and wired to nothing until mark8ly#773 gave merchants a
					// field to type codes into — which is also the first thing
					// that makes guessing codes worth doing.
					//
					// IP first, so an unauthenticated flood is shed before the
					// authz round-trip. Tenant second, because it keys on
					// `tenant_id`, which tenantMW sets upstream in storeMW.
					// Both are per-pod and in-memory; see the package docs for
					// why that is accepted here.
					sub.POST("/apply-promo",
						ratelimit.PromoPerIP(),
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						ratelimit.PromoPerTenant(),
						deps.PromoHandler.ApplyPromo)
					sub.DELETE("/promo",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						deps.PromoHandler.CancelPromo)
				}

				// P10 — 14-day cooling-off refund (§8).
				if deps.RefundHandler != nil {
					sub.POST("/refund",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						deps.RefundHandler.IssueRefund)
				}

				// P11 — merchant-initiated cancellation + save-offer (§15).
				// Cancel is allowed even in read-only states (allowlist covers
				// POST /subscription/* — see readonly/allowlist.go).
				if deps.CancelHandler != nil {
					sub.POST("/cancel",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
						RequireBillingWrites(deps.BillingWritesEnabled),
						deps.CancelHandler.Cancel)
					sub.GET("/save-offer",
						deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole),
						deps.CancelHandler.SaveOffer)
				}
			}
		}

		// P7 — tax-ID submit + US/CA attestation (§19.3, §19.3.1). The tax
		// routes are also on the read-only allowlist so merchants in
		// expired/store_closed states can still remediate a missing tax ID.
		if deps.TaxHandler != nil {
			RegisterTax(storeRoute, deps.TaxHandler, deps.AuthzMiddleware)
		}

		// P14 — enterprise API keys (§18.4). List is gated FeatureReadAPI
		// (Studio+); create/rotate/revoke are gated FeatureFullAPI (Pro+).
		// The service layer also rejects write-scoped key creation when
		// the resolved plan does not permit FeatureFullAPI.
		if deps.APIKeysHandler != nil {
			RegisterAPIKeys(storeRoute, deps.APIKeysHandler, deps.AuthzMiddleware, deps.APIKeysLogger)
		}

		// P15 — white-label mobile-app add-on (§13.2, §14.2, §18.9). Pro
		// plan + has_white_label_app_add_on=true gate is enforced inside
		// the handler; the role gates are in the mount functions.
		// In-store sales (#1103). can_sell_in_store: cashiers, and staff
		// and above. The only routes a cashier can reach.
		if deps.InStoreHandler != nil {
			inStore := storeRoute.Group("/in-store", deps.AuthzMiddleware.RequireTenantRelation(authz.InStoreSellRole))
			// Selling stops while the store has in-store sales turned off;
			// receipts and refunds for past sales do not.
			on := deps.InStoreHandler.RequireEnabled
			inStore.GET("/catalog", on, deps.InStoreHandler.Catalog)
			inStore.POST("/quote", on, deps.InStoreHandler.Quote)
			inStore.POST("/sales", on, deps.InStoreHandler.RecordSale)
			inStore.GET("/sales", on, deps.InStoreHandler.MySales)
			inStore.GET("/permissions", deps.InStoreHandler.Permissions)
			inStore.POST("/sales/:id/receipt", deps.InStoreHandler.Receipt)
			// Refunds made outside mark8ly (#1110) are for owners and
			// admins, not the cashiers the group above admits.
			storeRoute.POST("/in-store/sales/:id/refund",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.InStoreHandler.OutsideRefund)
			// Configuring in-store sales is for owners and admins, not the
			// cashiers the group above admits.
			storeRoute.GET("/in-store/settings",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.InStoreHandler.Settings)
			storeRoute.PUT("/in-store/settings",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.InStoreHandler.UpdateSettings)
		}

		MountAppCredentialsRoutes(storeRoute, deps.AppCredentialsHandler, deps.AuthzMiddleware)
		MountAppAddOnRoutes(storeRoute, deps.AppAddOnHandler, deps.AuthzMiddleware)

		// Trial billing — P5 deferred-charge card-add (§5.3).
		if deps.TrialBillingHandler != nil {
			storeRoute.POST("/billing/subscription",
				deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
				RequireBillingWrites(deps.BillingWritesEnabled),
				deps.TrialBillingHandler.Subscribe)
		}

		// Migration fast-path — P5 merchant-initiated platform migration submit.
		// The CSM review counterpart (POST /internal/csm/migration-fast-path/
		// :id/review) is mounted on the /internal group via
		// migration.Handler.RegisterInternalRoutes — see main.go.
		if deps.MigrationFastPathHandler != nil {
			storeRoute.POST("/migration-fast-path/submit",
				deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole),
				deps.MigrationFastPathHandler.Submit)
		}

		// Audit logs — Settings S4.
		if deps.AuditLogsHandler != nil {
			auditLogs := storeRoute.Group("/audit-logs")
			{
				auditLogs.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.AuditLogsViewRole),
					deps.AuditLogsHandler.List)
				auditLogs.GET("/export",
					deps.AuthzMiddleware.RequireTenantRelation(authz.AuditLogsViewRole),
					deps.AuditLogsHandler.ExportCSV)
			}
		}

		// Dashboard — D1 overview + range-scoped analytics tabs.
		if deps.DashboardHandler != nil {
			storeRoute.GET("/dashboard",
				deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer),
				deps.DashboardHandler.Get)
			metrics := storeRoute.Group("/dashboard/metrics")
			metrics.Use(deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer))
			metrics.GET("/sales", deps.DashboardHandler.GetSalesMetrics)
			metrics.GET("/orders", deps.DashboardHandler.GetOrdersMetrics)
			metrics.GET("/customers", deps.DashboardHandler.GetCustomersMetrics)
			metrics.GET("/reviews", deps.DashboardHandler.GetReviewsMetrics)
		}

		// Setup progress — snapshot + realtime (SSE / WebSocket) for the
		// dashboard onboarding checklist.
		if deps.SetupProgressHandler != nil {
			setup := storeRoute.Group("/dashboard/setup-progress")
			setup.Use(deps.AuthzMiddleware.RequireTenantRelation(authz.RoleViewer))
			setup.GET("", deps.SetupProgressHandler.Get)
			setup.GET("/stream", deps.SetupProgressHandler.Stream)
			setup.GET("/ws", deps.SetupProgressHandler.WS)
		}

		// Tickets — D2.
		if deps.TicketsHandler != nil {
			tickets := storeRoute.Group("/tickets")
			{
				tickets.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole),
					deps.TicketsHandler.List)
				tickets.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole),
					deps.TicketsHandler.Create)
				tickets.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole),
					deps.TicketsHandler.Get)
				tickets.POST("/:id/reply",
					deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole),
					deps.TicketsHandler.Reply)
				tickets.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole),
					deps.TicketsHandler.UpdateStatus)
			}
		}

		// Notifications — Settings S5.
		if deps.NotificationsHandler != nil {
			notifs := storeRoute.Group("/notifications")
			{
				notifs.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole),
					deps.NotificationsHandler.List)
				notifs.GET("/unread-count",
					deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole),
					deps.NotificationsHandler.GetUnreadCount)
				notifs.PATCH("/:id/read",
					deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole),
					deps.NotificationsHandler.MarkRead)
				notifs.PATCH("/read-all",
					deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole),
					deps.NotificationsHandler.MarkAllRead)
			}
			// Notification preferences — same store scope, different path.
			storeRoute.GET("/notification-preferences",
				deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole),
				deps.NotificationsHandler.GetPreferences)
			storeRoute.PATCH("/notification-preferences",
				deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole),
				deps.NotificationsHandler.UpdatePreferences)
		}

		// Branding — B1.
		if deps.BrandingHandler != nil {
			brandingGroup := storeRoute.Group("/branding")
			{
				brandingGroup.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingViewRole),
					deps.BrandingHandler.Get)
				brandingGroup.PUT("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingEditRole),
					deps.BrandingHandler.Update)
				brandingGroup.POST("/upload-url",
					deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingEditRole),
					deps.BrandingHandler.UploadURL)
			}
		}

		// Pages — FGA is gated on the tenant relation (PageViewRole/PageEditRole).
		// Per-store ownership is enforced by the handlers themselves via an
		// explicit `page.StoreID == storeID` check after fetch (see commit 3f34647).
		// This two-layer approach (FGA for tenant membership + handler scope check
		// for store) mirrors branding and other store-scoped resources in this
		// service.
		if deps.PagesHandler != nil {
			pagesGroup := storeRoute.Group("/pages")
			{
				pagesGroup.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.PageViewRole),
					deps.PagesHandler.List)
				pagesGroup.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole),
					deps.PagesHandler.Create)
				pagesGroup.GET("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.PageViewRole),
					deps.PagesHandler.Get)
				pagesGroup.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole),
					deps.PagesHandler.Update)
				pagesGroup.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole),
					deps.PagesHandler.Delete)
			}
		}

		// Outbound webhooks — #562 task 7.
		if deps.WebhooksHandler != nil {
			webhooks := storeRoute.Group("/webhooks")
			{
				webhooks.GET("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff),
					deps.WebhooksHandler.List)
				webhooks.POST("",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WebhooksHandler.Create)
				webhooks.PATCH("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WebhooksHandler.Patch)
				webhooks.DELETE("/:id",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WebhooksHandler.Delete)
				webhooks.POST("/:id/test",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WebhooksHandler.TestSend)
				webhooks.GET("/:id/deliveries",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff),
					deps.WebhooksHandler.ListDeliveries)
				webhooks.POST("/:id/deliveries/:deliveryID/replay",
					deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin),
					deps.WebhooksHandler.ReplayDelivery)
			}
		}
	}
}
