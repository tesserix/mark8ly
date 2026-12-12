# API declaration inventory

Generated with `go run ./scripts/admin-api-inventory/main.go` from repository root.

This is a static declaration index, not proof of deployed availability, authentication, or payload compatibility. Conditional/nil-gated routes are included. `<mount>` and `<receiver>` denote caller-owned prefixes; inspect the linked registrar and its main wiring before use. Middleware inherited from groups and handler-internal checks are not expanded. Marketplace `router` assumes `/api/v1`; platform `public` and `internal` assume `/api/v1` and `/internal`. Auth-BFF `/auth` versus `/api/v1` mounts are caller-owned. Otto mounts are caller-owned. Source line references are snapshots. Test-only and non-literal/dynamically registered paths are excluded.


## services/auth-bff/internal/adminhandoff/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/mint-from-admin-handoff` | `h.mint` | [L49](../../services/auth-bff/internal/adminhandoff/handler.go#L49) |

## services/auth-bff/internal/autologin/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/auto-login` | `h.autoLogin` | [L54](../../services/auth-bff/internal/autologin/handler.go#L54) |

## services/auth-bff/internal/loginotp/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/otp/verify` | `h.verify` | [L61](../../services/auth-bff/internal/loginotp/handler.go#L61) |
| POST | `<g>/otp/resend` | `h.resend` | [L62](../../services/auth-bff/internal/loginotp/handler.go#L62) |

## services/auth-bff/internal/session/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/session` | `h.getSession` | [L98](../../services/auth-bff/internal/session/handler.go#L98) |
| POST | `<mount>/logout` | `h.logout` | [L99](../../services/auth-bff/internal/session/handler.go#L99) |
| POST | `<mount>/switch-tenant` | `h.switchTenant` | [L100](../../services/auth-bff/internal/session/handler.go#L100) |
| POST | `<mount>/switch-store` | `h.switchStore` | [L101](../../services/auth-bff/internal/session/handler.go#L101) |
| POST | `<mount>/mfa-challenge` | `h.mfaChallenge` | [L102](../../services/auth-bff/internal/session/handler.go#L102) |
| GET | `<mount>/me/providers` | `h.getMyProviders` | [L103](../../services/auth-bff/internal/session/handler.go#L103) |
| GET | `<mount>/sessions` | `h.listSessions` | [L109](../../services/auth-bff/internal/session/handler.go#L109) |
| DELETE | `<mount>/sessions/:id` | `h.revokeSession` | [L110](../../services/auth-bff/internal/session/handler.go#L110) |

## services/auth-bff/internal/session/internal_users.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| DELETE | `<mount>/users/:id` | `h.deleteUser` | [L58](../../services/auth-bff/internal/session/internal_users.go#L58) |

## services/auth-bff/internal/usermfa/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/mfa/status` | `h.status` | [L32](../../services/auth-bff/internal/usermfa/handler.go#L32) |
| POST | `<mount>/mfa/enable` | `h.enable` | [L33](../../services/auth-bff/internal/usermfa/handler.go#L33) |
| POST | `<mount>/mfa/verify` | `h.verify` | [L34](../../services/auth-bff/internal/usermfa/handler.go#L34) |
| POST | `<mount>/mfa/disable` | `h.disable` | [L35](../../services/auth-bff/internal/usermfa/handler.go#L35) |

## services/auth-bff/pkg/httpserver/server.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/health` | `func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }` | [L27](../../services/auth-bff/pkg/httpserver/server.go#L27) |

## services/marketplace-api/cmd/marketplace-api/main.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/pubsub/merchant-push` | `pubsubPushHandler` | [L1905](../../services/marketplace-api/cmd/marketplace-api/main.go#L1905) |
| POST | `<mount>/webhooks/stripe-billing` | `stripeBillingWebhookHandler` | [L1950](../../services/marketplace-api/cmd/marketplace-api/main.go#L1950) |
| GET | `<engine>/api/v1/public/supported-countries` | `countryPublicHandler.ListSupported` | [L1978](../../services/marketplace-api/cmd/marketplace-api/main.go#L1978) |
| POST | `<engine>/pubsub/merchant-push` | `pubsubPushHandler` | [L1982](../../services/marketplace-api/cmd/marketplace-api/main.go#L1982) |
| GET | `<engine>/api/v1/storefront/resolve-domain` | `domainsHandler.ResolveDomain` | [L2039](../../services/marketplace-api/cmd/marketplace-api/main.go#L2039) |
| POST | `<engine>/webhooks/stripe-billing` | `stripeBillingWebhookHandler` | [L2041](../../services/marketplace-api/cmd/marketplace-api/main.go#L2041) |

## services/marketplace-api/internal/emailtemplates/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/internal/templates/refresh` | `h.refresh` | [L61](../../services/marketplace-api/internal/emailtemplates/handler.go#L61) |
| POST | `/internal/templates/:key/test` | `h.testSend` | [L62](../../services/marketplace-api/internal/emailtemplates/handler.go#L62) |

## services/marketplace-api/internal/handlers/admin/apikeys_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/admin/stores/:storeId/api-keys` | `plangate.RequireFeature(h.resolver, plangate.FeatureReadAPI, logger), fgaMw.RequireTenantRelation(authz.SubscriptionViewRole), h.List` | [L262](../../services/marketplace-api/internal/handlers/admin/apikeys_handler.go#L262) |
| POST | `/api/v1/admin/stores/:storeId/api-keys` | `plangate.RequireFeature(h.resolver, plangate.FeatureFullAPI, logger), fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.Create` | [L266](../../services/marketplace-api/internal/handlers/admin/apikeys_handler.go#L266) |
| POST | `/api/v1/admin/stores/:storeId/api-keys/:keyId/rotate` | `plangate.RequireFeature(h.resolver, plangate.FeatureFullAPI, logger), fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.Rotate` | [L270](../../services/marketplace-api/internal/handlers/admin/apikeys_handler.go#L270) |
| DELETE | `/api/v1/admin/stores/:storeId/api-keys/:keyId` | `plangate.RequireFeature(h.resolver, plangate.FeatureFullAPI, logger), fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.Revoke` | [L274](../../services/marketplace-api/internal/handlers/admin/apikeys_handler.go#L274) |

## services/marketplace-api/internal/handlers/admin/app_routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/api/v1/admin/stores/:storeId/app-credentials/apple` | `h.PostApple` | [L20](../../services/marketplace-api/internal/handlers/admin/app_routes.go#L20) |
| POST | `/api/v1/admin/stores/:storeId/app-credentials/google` | `h.PostGoogle` | [L21](../../services/marketplace-api/internal/handlers/admin/app_routes.go#L21) |
| POST | `/api/v1/admin/stores/:storeId/subscription/add-on/white-label-app` | `h.Purchase` | [L30](../../services/marketplace-api/internal/handlers/admin/app_routes.go#L30) |

## services/marketplace-api/internal/handlers/admin/arbitrage_appeal.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/api/v1/admin/stores/:storeId/arbitrage-appeal` | `fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.Submit` | [L124](../../services/marketplace-api/internal/handlers/admin/arbitrage_appeal.go#L124) |

## services/marketplace-api/internal/handlers/admin/cli_routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/cli/context` | `func(c *gin.Context) { c.Header("Cache-Control", "no-store") c.JSON(http.StatusOK, gin.H{"data": gin.H{ "user_id": c.GetString("user_id"), "tenant_id": c.GetString("tenant_id"), "auth_method": "gip_bearer", }}) }` | [L18](../../services/marketplace-api/internal/handlers/admin/cli_routes.go#L18) |

## services/marketplace-api/internal/handlers/admin/domains_internal.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/domains/:id/verify` | `h.Verify` | [L43](../../services/marketplace-api/internal/handlers/admin/domains_internal.go#L43) |
| POST | `<g>/domains/:id/refresh-status` | `h.RefreshStatus` | [L44](../../services/marketplace-api/internal/handlers/admin/domains_internal.go#L44) |

## services/marketplace-api/internal/handlers/admin/mobile_routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| DELETE | `/api/v1/mobile/admin/account` | `deps.MobileAccountHandler.Delete` | [L60](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L60) |
| GET | `/api/v1/mobile/admin/stores` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.StoresHandler.List` | [L66](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L66) |
| GET | `/api/v1/mobile/admin/stores/:storeId/dashboard` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.DashboardHandler.Get` | [L75](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L75) |
| GET | `/api/v1/mobile/admin/stores/:storeId/products` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.ProductHandler.List` | [L83](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L83) |
| POST | `/api/v1/mobile/admin/stores/:storeId/products` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Create` | [L84](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L84) |
| GET | `/api/v1/mobile/admin/stores/:storeId/products/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.ProductHandler.Get` | [L85](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L85) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/products/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Patch` | [L86](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L86) |
| POST | `/api/v1/mobile/admin/stores/:storeId/products/:id/media/upload-url` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.UploadURL` | [L93](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L93) |
| POST | `/api/v1/mobile/admin/stores/:storeId/products/:id/media` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Create` | [L96](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L96) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/products/:id/media/:mediaId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Patch` | [L99](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L99) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/products/:id/media/:mediaId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Delete` | [L102](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L102) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/products/:id/variants/:variantId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.VariantHandler.Patch` | [L110](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L110) |
| GET | `/api/v1/mobile/admin/stores/:storeId/categories` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CategoryHandler.List` | [L119](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L119) |
| POST | `/api/v1/mobile/admin/stores/:storeId/categories` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Create` | [L123](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L123) |
| GET | `/api/v1/mobile/admin/stores/:storeId/orders` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.OrdersHandler.List` | [L131](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L131) |
| GET | `/api/v1/mobile/admin/stores/:storeId/orders/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.OrdersHandler.Get` | [L134](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L134) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/confirm` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.Confirm` | [L137](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L137) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/fulfill` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.MarkFulfilled` | [L140](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L140) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.Cancel` | [L143](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L143) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/refund` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersRefundRole), deps.OrdersHandler.Refund` | [L146](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L146) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/invoice/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.EmailInvoice` | [L153](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L153) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/receipt/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.EmailReceipt` | [L156](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L156) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.Create` | [L164](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L164) |
| GET | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.ShipmentsHandler.GetByOrder` | [L167](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L167) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/status` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.UpdateStatus` | [L170](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L170) |
| GET | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/label` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.ShipmentsHandler.DownloadLabel` | [L173](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L173) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/label/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.EmailLabel` | [L176](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L176) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/tracking/refresh` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.RefreshTracking` | [L179](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L179) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.Delete` | [L182](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L182) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/pickup/schedule` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.SchedulePickup` | [L185](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L185) |
| POST | `/api/v1/mobile/admin/stores/:storeId/orders/:id/shipments/:shipmentId/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.CancelShipment` | [L194](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L194) |
| GET | `/api/v1/mobile/admin/stores/:storeId/customers` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole), deps.CustomersHandler.List` | [L205](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L205) |
| GET | `/api/v1/mobile/admin/stores/:storeId/customers/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole), deps.CustomersHandler.Get` | [L208](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L208) |
| POST | `/api/v1/mobile/admin/stores/:storeId/customers/:id/block` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.Block` | [L211](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L211) |
| POST | `/api/v1/mobile/admin/stores/:storeId/customers/:id/unblock` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.Unblock` | [L214](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L214) |
| GET | `/api/v1/mobile/admin/stores/:storeId/reviews` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole), deps.ReviewsHandler.List` | [L226](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L226) |
| GET | `/api/v1/mobile/admin/stores/:storeId/reviews/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole), deps.ReviewsHandler.Get` | [L229](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L229) |
| POST | `/api/v1/mobile/admin/stores/:storeId/reviews/:id/approve` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Approve` | [L232](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L232) |
| POST | `/api/v1/mobile/admin/stores/:storeId/reviews/:id/reject` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Reject` | [L235](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L235) |
| POST | `/api/v1/mobile/admin/stores/:storeId/reviews/:id/featured` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.ToggleFeatured` | [L238](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L238) |
| POST | `/api/v1/mobile/admin/stores/:storeId/reviews/:id/reply` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Reply` | [L241](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L241) |
| GET | `/api/v1/mobile/admin/stores/:storeId/coupons` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CouponHandler.List` | [L256](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L256) |
| POST | `/api/v1/mobile/admin/stores/:storeId/coupons` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Create` | [L259](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L259) |
| GET | `/api/v1/mobile/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CouponHandler.Get` | [L262](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L262) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Patch` | [L265](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L265) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Delete` | [L268](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L268) |
| GET | `/api/v1/mobile/admin/stores/:storeId/gift-cards` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole), deps.GiftCardHandler.List` | [L278](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L278) |
| POST | `/api/v1/mobile/admin/stores/:storeId/gift-cards` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Issue` | [L281](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L281) |
| GET | `/api/v1/mobile/admin/stores/:storeId/gift-cards/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole), deps.GiftCardHandler.Get` | [L284](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L284) |
| POST | `/api/v1/mobile/admin/stores/:storeId/gift-cards/:id/disable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Disable` | [L293](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L293) |
| POST | `/api/v1/mobile/admin/stores/:storeId/gift-cards/:id/enable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Enable` | [L296](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L296) |
| GET | `/api/v1/mobile/admin/stores/:storeId/loyalty/program` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.GetProgram` | [L306](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L306) |
| PUT | `/api/v1/mobile/admin/stores/:storeId/loyalty/program` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole), deps.LoyaltyHandler.UpdateProgram` | [L309](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L309) |
| GET | `/api/v1/mobile/admin/stores/:storeId/loyalty/members` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.ListMembers` | [L314](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L314) |
| GET | `/api/v1/mobile/admin/stores/:storeId/loyalty/members/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.GetMember` | [L317](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L317) |
| POST | `/api/v1/mobile/admin/stores/:storeId/loyalty/members/:id/adjust` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole), deps.LoyaltyHandler.AdjustPoints` | [L320](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L320) |
| GET | `/api/v1/mobile/admin/stores/:storeId/loyalty/referrals` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.ListReferrals` | [L324](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L324) |
| GET | `/api/v1/mobile/admin/stores/:storeId/campaigns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.CampaignHandler.List` | [L334](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L334) |
| POST | `/api/v1/mobile/admin/stores/:storeId/campaigns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Create` | [L337](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L337) |
| GET | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.CampaignHandler.Get` | [L340](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L340) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Patch` | [L343](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L343) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Delete` | [L346](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L346) |
| POST | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id/send` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Send` | [L349](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L349) |
| POST | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id/schedule` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Schedule` | [L352](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L352) |
| POST | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id/pause` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Pause` | [L355](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L355) |
| POST | `/api/v1/mobile/admin/stores/:storeId/campaigns/:id/resume` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Resume` | [L358](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L358) |
| GET | `/api/v1/mobile/admin/stores/:storeId/segments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.SegmentHandler.List` | [L368](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L368) |
| POST | `/api/v1/mobile/admin/stores/:storeId/segments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Create` | [L371](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L371) |
| GET | `/api/v1/mobile/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.SegmentHandler.Get` | [L374](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L374) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Update` | [L377](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L377) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Delete` | [L380](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L380) |
| GET | `/api/v1/mobile/admin/stores/:storeId/branding` | `deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingViewRole), deps.BrandingHandler.Get` | [L395](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L395) |
| PUT | `/api/v1/mobile/admin/stores/:storeId/branding` | `deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingEditRole), deps.BrandingHandler.Update` | [L398](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L398) |
| GET | `/api/v1/mobile/admin/stores/:storeId/audit-logs` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AuditLogsViewRole), deps.AuditLogsHandler.List` | [L408](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L408) |
| GET | `/api/v1/mobile/admin/stores/:storeId/tickets` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole), deps.TicketsHandler.List` | [L418](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L418) |
| POST | `/api/v1/mobile/admin/stores/:storeId/tickets` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.Create` | [L421](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L421) |
| GET | `/api/v1/mobile/admin/stores/:storeId/tickets/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole), deps.TicketsHandler.Get` | [L424](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L424) |
| POST | `/api/v1/mobile/admin/stores/:storeId/tickets/:id/reply` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.Reply` | [L427](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L427) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/tickets/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.UpdateStatus` | [L430](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L430) |
| GET | `/api/v1/mobile/admin/stores/:storeId/team/members` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.TeamHandler.ListMembers` | [L445](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L445) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/team/members/role` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.TeamHandler.UpdateRole` | [L448](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L448) |
| GET | `/api/v1/mobile/admin/stores/:storeId/team/invitations` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.TeamHandler.ListInvitations` | [L451](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L451) |
| POST | `/api/v1/mobile/admin/stores/:storeId/team/invitations` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.TeamHandler.Invite` | [L454](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L454) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/team/invitations/:invId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.TeamHandler.Revoke` | [L457](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L457) |
| POST | `/api/v1/mobile/admin/stores/:storeId/push-tokens` | `deps.PushTokenHandler.Register` | [L467](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L467) |
| DELETE | `/api/v1/mobile/admin/stores/:storeId/push-tokens/:tokenId` | `deps.PushTokenHandler.Delete` | [L468](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L468) |
| GET | `/api/v1/mobile/admin/stores/:storeId/notifications` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole), deps.NotificationsHandler.List` | [L476](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L476) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/notifications/read-all` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole), deps.NotificationsHandler.MarkAllRead` | [L479](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L479) |
| GET | `/api/v1/mobile/admin/stores/:storeId/notification-preferences` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole), deps.NotificationsHandler.GetPreferences` | [L486](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L486) |
| PATCH | `/api/v1/mobile/admin/stores/:storeId/notification-preferences` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole), deps.NotificationsHandler.UpdatePreferences` | [L489](../../services/marketplace-api/internal/handlers/admin/mobile_routes.go#L489) |

## services/marketplace-api/internal/handlers/admin/routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/api/v1/internal/shipments/tracking/sync` | `deps.ShipmentsHandler.SyncAllOpenShipments` | [L125](../../services/marketplace-api/internal/handlers/admin/routes.go#L125) |
| POST | `/api/v1/admin/break-glass/login` | `deps.BreakGlassLoginHandler.Login` | [L134](../../services/marketplace-api/internal/handlers/admin/routes.go#L134) |
| POST | `/api/v1/admin/tenants/:tenantId/sso/config` | `deps.SSOConfigHandler.Upsert` | [L145](../../services/marketplace-api/internal/handlers/admin/routes.go#L145) |
| GET | `/api/v1/admin/tenants/:tenantId/sso/config` | `deps.SSOConfigHandler.Get` | [L146](../../services/marketplace-api/internal/handlers/admin/routes.go#L146) |
| DELETE | `/api/v1/admin/tenants/:tenantId/sso/config` | `deps.SSOConfigHandler.Delete` | [L147](../../services/marketplace-api/internal/handlers/admin/routes.go#L147) |
| POST | `/api/v1/admin/tenants/:tenantId/sso/test` | `deps.SSOConfigHandler.Test` | [L148](../../services/marketplace-api/internal/handlers/admin/routes.go#L148) |
| GET | `/api/v1/admin/stores` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.StoresHandler.List` | [L155](../../services/marketplace-api/internal/handlers/admin/routes.go#L155) |
| GET | `/api/v1/admin/account` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountViewRole), deps.AccountHandler.GetProfile` | [L164](../../services/marketplace-api/internal/handlers/admin/routes.go#L164) |
| PATCH | `/api/v1/admin/account` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.UpdateProfile` | [L167](../../services/marketplace-api/internal/handlers/admin/routes.go#L167) |
| DELETE | `/api/v1/admin/account` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountDeleteRole), deps.AccountHandler.DeleteAccount` | [L170](../../services/marketplace-api/internal/handlers/admin/routes.go#L170) |
| POST | `/api/v1/admin/account/avatar/upload-url` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.AvatarUploadURL` | [L173](../../services/marketplace-api/internal/handlers/admin/routes.go#L173) |
| POST | `/api/v1/admin/account/mfa/enable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.EnableMFA` | [L176](../../services/marketplace-api/internal/handlers/admin/routes.go#L176) |
| POST | `/api/v1/admin/account/mfa/verify` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.VerifyMFA` | [L179](../../services/marketplace-api/internal/handlers/admin/routes.go#L179) |
| POST | `/api/v1/admin/account/mfa/disable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.DisableMFA` | [L182](../../services/marketplace-api/internal/handlers/admin/routes.go#L182) |
| GET | `/api/v1/admin/account/sessions` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountViewRole), deps.AccountHandler.ListSessions` | [L185](../../services/marketplace-api/internal/handlers/admin/routes.go#L185) |
| DELETE | `/api/v1/admin/account/sessions/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AccountEditRole), deps.AccountHandler.RevokeSession` | [L188](../../services/marketplace-api/internal/handlers/admin/routes.go#L188) |
| GET | `/api/v1/admin/stores/:storeId/products` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.ProductHandler.List` | [L205](../../services/marketplace-api/internal/handlers/admin/routes.go#L205) |
| POST | `/api/v1/admin/stores/:storeId/products` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Create` | [L206](../../services/marketplace-api/internal/handlers/admin/routes.go#L206) |
| GET | `/api/v1/admin/stores/:storeId/products/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.ProductHandler.Get` | [L207](../../services/marketplace-api/internal/handlers/admin/routes.go#L207) |
| PATCH | `/api/v1/admin/stores/:storeId/products/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Patch` | [L208](../../services/marketplace-api/internal/handlers/admin/routes.go#L208) |
| DELETE | `/api/v1/admin/stores/:storeId/products/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.ProductHandler.Delete` | [L209](../../services/marketplace-api/internal/handlers/admin/routes.go#L209) |
| POST | `/api/v1/admin/stores/:storeId/products/:id/copy` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ProductHandler.Copy` | [L210](../../services/marketplace-api/internal/handlers/admin/routes.go#L210) |
| POST | `/api/v1/admin/stores/:storeId/products/bulk` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.BulkHandler.Bulk` | [L214](../../services/marketplace-api/internal/handlers/admin/routes.go#L214) |
| GET | `/api/v1/admin/stores/:storeId/products/export.csv` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVExportRole), deps.CSVImportsHandler.Export` | [L219](../../services/marketplace-api/internal/handlers/admin/routes.go#L219) |
| POST | `/api/v1/admin/stores/:storeId/csv-imports` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportRole), deps.CSVImportsHandler.Submit` | [L229](../../services/marketplace-api/internal/handlers/admin/routes.go#L229) |
| GET | `/api/v1/admin/stores/:storeId/csv-imports` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole), deps.CSVImportsHandler.List` | [L232](../../services/marketplace-api/internal/handlers/admin/routes.go#L232) |
| GET | `/api/v1/admin/stores/:storeId/csv-imports/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole), deps.CSVImportsHandler.Status` | [L235](../../services/marketplace-api/internal/handlers/admin/routes.go#L235) |
| POST | `/api/v1/admin/stores/:storeId/csv-imports/:id/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportRole), deps.CSVImportsHandler.Cancel` | [L238](../../services/marketplace-api/internal/handlers/admin/routes.go#L238) |
| GET | `/api/v1/admin/stores/:storeId/csv-imports/:id/errors` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CSVImportViewRole), deps.CSVImportsHandler.DownloadErrors` | [L241](../../services/marketplace-api/internal/handlers/admin/routes.go#L241) |
| GET | `/api/v1/admin/stores/:storeId/categories` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CategoryHandler.List` | [L248](../../services/marketplace-api/internal/handlers/admin/routes.go#L248) |
| POST | `/api/v1/admin/stores/:storeId/categories` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Create` | [L249](../../services/marketplace-api/internal/handlers/admin/routes.go#L249) |
| PATCH | `/api/v1/admin/stores/:storeId/categories/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Patch` | [L250](../../services/marketplace-api/internal/handlers/admin/routes.go#L250) |
| DELETE | `/api/v1/admin/stores/:storeId/categories/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CategoryHandler.Delete` | [L251](../../services/marketplace-api/internal/handlers/admin/routes.go#L251) |
| PATCH | `/api/v1/admin/stores/:storeId/products/:id/variants/:variantId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.VariantHandler.Patch` | [L254](../../services/marketplace-api/internal/handlers/admin/routes.go#L254) |
| POST | `/api/v1/admin/stores/:storeId/products/:id/media/upload-url` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.UploadURL` | [L260](../../services/marketplace-api/internal/handlers/admin/routes.go#L260) |
| POST | `/api/v1/admin/stores/:storeId/products/:id/media` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Create` | [L263](../../services/marketplace-api/internal/handlers/admin/routes.go#L263) |
| PATCH | `/api/v1/admin/stores/:storeId/products/:id/media/:mediaId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Patch` | [L266](../../services/marketplace-api/internal/handlers/admin/routes.go#L266) |
| DELETE | `/api/v1/admin/stores/:storeId/products/:id/media/:mediaId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Delete` | [L269](../../services/marketplace-api/internal/handlers/admin/routes.go#L269) |
| POST | `/api/v1/admin/stores/:storeId/products/:id/media/:mediaId/recrop` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.MediaHandler.Recrop` | [L272](../../services/marketplace-api/internal/handlers/admin/routes.go#L272) |
| GET | `/api/v1/admin/stores/:storeId/orders` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.OrdersHandler.List` | [L281](../../services/marketplace-api/internal/handlers/admin/routes.go#L281) |
| POST | `/api/v1/admin/stores/:storeId/orders` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.Create` | [L284](../../services/marketplace-api/internal/handlers/admin/routes.go#L284) |
| GET | `/api/v1/admin/stores/:storeId/orders/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.OrdersHandler.Get` | [L287](../../services/marketplace-api/internal/handlers/admin/routes.go#L287) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/confirm` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.Confirm` | [L290](../../services/marketplace-api/internal/handlers/admin/routes.go#L290) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/fulfill` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.MarkFulfilled` | [L293](../../services/marketplace-api/internal/handlers/admin/routes.go#L293) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.Cancel` | [L296](../../services/marketplace-api/internal/handlers/admin/routes.go#L296) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/refund` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersRefundRole), deps.OrdersHandler.Refund` | [L299](../../services/marketplace-api/internal/handlers/admin/routes.go#L299) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/invoice/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.EmailInvoice` | [L306](../../services/marketplace-api/internal/handlers/admin/routes.go#L306) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/receipt/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.OrdersHandler.EmailReceipt` | [L309](../../services/marketplace-api/internal/handlers/admin/routes.go#L309) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/shipments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.Create` | [L315](../../services/marketplace-api/internal/handlers/admin/routes.go#L315) |
| GET | `/api/v1/admin/stores/:storeId/orders/:id/shipments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.ShipmentsHandler.GetByOrder` | [L318](../../services/marketplace-api/internal/handlers/admin/routes.go#L318) |
| PATCH | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/status` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.UpdateStatus` | [L325](../../services/marketplace-api/internal/handlers/admin/routes.go#L325) |
| GET | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/label` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersViewRole), deps.ShipmentsHandler.DownloadLabel` | [L330](../../services/marketplace-api/internal/handlers/admin/routes.go#L330) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/label/email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.EmailLabel` | [L333](../../services/marketplace-api/internal/handlers/admin/routes.go#L333) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/tracking/refresh` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.RefreshTracking` | [L339](../../services/marketplace-api/internal/handlers/admin/routes.go#L339) |
| DELETE | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.Delete` | [L346](../../services/marketplace-api/internal/handlers/admin/routes.go#L346) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/pickup/schedule` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.SchedulePickup` | [L354](../../services/marketplace-api/internal/handlers/admin/routes.go#L354) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/shipments/:shipmentId/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.OrdersEditRole), deps.ShipmentsHandler.CancelShipment` | [L360](../../services/marketplace-api/internal/handlers/admin/routes.go#L360) |
| POST | `/api/v1/admin/stores/:storeId/orders/:id/returns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.Request` | [L372](../../services/marketplace-api/internal/handlers/admin/routes.go#L372) |
| GET | `/api/v1/admin/stores/:storeId/returns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsViewRole), deps.ReturnsHandler.List` | [L377](../../services/marketplace-api/internal/handlers/admin/routes.go#L377) |
| GET | `/api/v1/admin/stores/:storeId/returns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsViewRole), deps.ReturnsHandler.Get` | [L380](../../services/marketplace-api/internal/handlers/admin/routes.go#L380) |
| POST | `/api/v1/admin/stores/:storeId/returns/:id/approve` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.Approve` | [L383](../../services/marketplace-api/internal/handlers/admin/routes.go#L383) |
| PATCH | `/api/v1/admin/stores/:storeId/returns/:id/pickup` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.SetPickupDetails` | [L389](../../services/marketplace-api/internal/handlers/admin/routes.go#L389) |
| POST | `/api/v1/admin/stores/:storeId/returns/:id/reject` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.Reject` | [L392](../../services/marketplace-api/internal/handlers/admin/routes.go#L392) |
| POST | `/api/v1/admin/stores/:storeId/returns/:id/received` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.MarkReceived` | [L395](../../services/marketplace-api/internal/handlers/admin/routes.go#L395) |
| POST | `/api/v1/admin/stores/:storeId/returns/:id/refunded` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReturnsEditRole), deps.ReturnsHandler.MarkRefunded` | [L398](../../services/marketplace-api/internal/handlers/admin/routes.go#L398) |
| GET | `/api/v1/admin/stores/:storeId/settings/supported-providers` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.SettingsMetaHandler.GetSupportedProviders` | [L409](../../services/marketplace-api/internal/handlers/admin/routes.go#L409) |
| GET | `/api/v1/admin/stores/:storeId/settings/payments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.PaymentSettingsHandler.List` | [L416](../../services/marketplace-api/internal/handlers/admin/routes.go#L416) |
| PUT | `/api/v1/admin/stores/:storeId/settings/payments/:provider` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.PaymentSettingsHandler.Upsert` | [L419](../../services/marketplace-api/internal/handlers/admin/routes.go#L419) |
| DELETE | `/api/v1/admin/stores/:storeId/settings/payments/:provider` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.PaymentSettingsHandler.Delete` | [L422](../../services/marketplace-api/internal/handlers/admin/routes.go#L422) |
| POST | `/api/v1/admin/stores/:storeId/settings/payments/:provider/test` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.PaymentSettingsHandler.TestConnection` | [L425](../../services/marketplace-api/internal/handlers/admin/routes.go#L425) |
| GET | `/api/v1/admin/stores/:storeId/settings/shipping` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.ShippingSettingsHandler.List` | [L433](../../services/marketplace-api/internal/handlers/admin/routes.go#L433) |
| PUT | `/api/v1/admin/stores/:storeId/settings/shipping/:provider` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.ShippingSettingsHandler.Upsert` | [L436](../../services/marketplace-api/internal/handlers/admin/routes.go#L436) |
| DELETE | `/api/v1/admin/stores/:storeId/settings/shipping/:provider` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.ShippingSettingsHandler.Delete` | [L439](../../services/marketplace-api/internal/handlers/admin/routes.go#L439) |
| GET | `/api/v1/admin/stores/:storeId/settings/tax` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.TaxSettingsHandler.Get` | [L447](../../services/marketplace-api/internal/handlers/admin/routes.go#L447) |
| PUT | `/api/v1/admin/stores/:storeId/settings/tax/taxjar` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleOwner), deps.TaxSettingsHandler.UpsertTaxJar` | [L450](../../services/marketplace-api/internal/handlers/admin/routes.go#L450) |
| GET | `/api/v1/admin/stores/:storeId/coupons` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CouponHandler.List` | [L460](../../services/marketplace-api/internal/handlers/admin/routes.go#L460) |
| POST | `/api/v1/admin/stores/:storeId/coupons` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Create` | [L463](../../services/marketplace-api/internal/handlers/admin/routes.go#L463) |
| GET | `/api/v1/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.CouponHandler.Get` | [L466](../../services/marketplace-api/internal/handlers/admin/routes.go#L466) |
| PATCH | `/api/v1/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Patch` | [L469](../../services/marketplace-api/internal/handlers/admin/routes.go#L469) |
| DELETE | `/api/v1/admin/stores/:storeId/coupons/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleAdmin), deps.CouponHandler.Delete` | [L472](../../services/marketplace-api/internal/handlers/admin/routes.go#L472) |
| GET | `/api/v1/admin/stores/:storeId/gift-cards` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole), deps.GiftCardHandler.List` | [L482](../../services/marketplace-api/internal/handlers/admin/routes.go#L482) |
| POST | `/api/v1/admin/stores/:storeId/gift-cards` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Issue` | [L485](../../services/marketplace-api/internal/handlers/admin/routes.go#L485) |
| GET | `/api/v1/admin/stores/:storeId/gift-cards/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsViewRole), deps.GiftCardHandler.Get` | [L488](../../services/marketplace-api/internal/handlers/admin/routes.go#L488) |
| POST | `/api/v1/admin/stores/:storeId/gift-cards/:id/disable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Disable` | [L491](../../services/marketplace-api/internal/handlers/admin/routes.go#L491) |
| POST | `/api/v1/admin/stores/:storeId/gift-cards/:id/enable` | `deps.AuthzMiddleware.RequireTenantRelation(authz.GiftCardsEditRole), deps.GiftCardHandler.Enable` | [L494](../../services/marketplace-api/internal/handlers/admin/routes.go#L494) |
| GET | `/api/v1/admin/stores/:storeId/loyalty/program` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.GetProgram` | [L504](../../services/marketplace-api/internal/handlers/admin/routes.go#L504) |
| PUT | `/api/v1/admin/stores/:storeId/loyalty/program` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole), deps.LoyaltyHandler.UpdateProgram` | [L507](../../services/marketplace-api/internal/handlers/admin/routes.go#L507) |
| GET | `/api/v1/admin/stores/:storeId/loyalty/members` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.ListMembers` | [L512](../../services/marketplace-api/internal/handlers/admin/routes.go#L512) |
| GET | `/api/v1/admin/stores/:storeId/loyalty/members/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.GetMember` | [L515](../../services/marketplace-api/internal/handlers/admin/routes.go#L515) |
| POST | `/api/v1/admin/stores/:storeId/loyalty/members/:id/adjust` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyEditRole), deps.LoyaltyHandler.AdjustPoints` | [L518](../../services/marketplace-api/internal/handlers/admin/routes.go#L518) |
| GET | `/api/v1/admin/stores/:storeId/loyalty/referrals` | `deps.AuthzMiddleware.RequireTenantRelation(authz.LoyaltyViewRole), deps.LoyaltyHandler.ListReferrals` | [L522](../../services/marketplace-api/internal/handlers/admin/routes.go#L522) |
| GET | `/api/v1/admin/stores/:storeId/abandoned-carts` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsViewRole), deps.AbandonedCartsHandler.List` | [L532](../../services/marketplace-api/internal/handlers/admin/routes.go#L532) |
| GET | `/api/v1/admin/stores/:storeId/abandoned-carts/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsViewRole), deps.AbandonedCartsHandler.Get` | [L535](../../services/marketplace-api/internal/handlers/admin/routes.go#L535) |
| POST | `/api/v1/admin/stores/:storeId/abandoned-carts/:id/recovery-email` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AbandonedCartsEditRole), deps.AbandonedCartsHandler.TriggerRecoveryEmail` | [L538](../../services/marketplace-api/internal/handlers/admin/routes.go#L538) |
| GET | `/api/v1/admin/stores/:storeId/campaigns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.CampaignHandler.List` | [L548](../../services/marketplace-api/internal/handlers/admin/routes.go#L548) |
| POST | `/api/v1/admin/stores/:storeId/campaigns` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Create` | [L551](../../services/marketplace-api/internal/handlers/admin/routes.go#L551) |
| GET | `/api/v1/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.CampaignHandler.Get` | [L554](../../services/marketplace-api/internal/handlers/admin/routes.go#L554) |
| PATCH | `/api/v1/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Patch` | [L557](../../services/marketplace-api/internal/handlers/admin/routes.go#L557) |
| DELETE | `/api/v1/admin/stores/:storeId/campaigns/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Delete` | [L560](../../services/marketplace-api/internal/handlers/admin/routes.go#L560) |
| POST | `/api/v1/admin/stores/:storeId/campaigns/:id/send` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Send` | [L563](../../services/marketplace-api/internal/handlers/admin/routes.go#L563) |
| POST | `/api/v1/admin/stores/:storeId/campaigns/:id/schedule` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Schedule` | [L566](../../services/marketplace-api/internal/handlers/admin/routes.go#L566) |
| POST | `/api/v1/admin/stores/:storeId/campaigns/:id/pause` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Pause` | [L569](../../services/marketplace-api/internal/handlers/admin/routes.go#L569) |
| POST | `/api/v1/admin/stores/:storeId/campaigns/:id/resume` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.CampaignHandler.Resume` | [L572](../../services/marketplace-api/internal/handlers/admin/routes.go#L572) |
| GET | `/api/v1/admin/stores/:storeId/customers` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole), deps.CustomersHandler.List` | [L582](../../services/marketplace-api/internal/handlers/admin/routes.go#L582) |
| GET | `/api/v1/admin/stores/:storeId/customers/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersViewRole), deps.CustomersHandler.Get` | [L585](../../services/marketplace-api/internal/handlers/admin/routes.go#L585) |
| PATCH | `/api/v1/admin/stores/:storeId/customers/:id/tags` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.UpdateTags` | [L588](../../services/marketplace-api/internal/handlers/admin/routes.go#L588) |
| PATCH | `/api/v1/admin/stores/:storeId/customers/:id/notes` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.UpdateNotes` | [L591](../../services/marketplace-api/internal/handlers/admin/routes.go#L591) |
| POST | `/api/v1/admin/stores/:storeId/customers/:id/block` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.Block` | [L594](../../services/marketplace-api/internal/handlers/admin/routes.go#L594) |
| POST | `/api/v1/admin/stores/:storeId/customers/:id/unblock` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CustomersEditRole), deps.CustomersHandler.Unblock` | [L597](../../services/marketplace-api/internal/handlers/admin/routes.go#L597) |
| GET | `/api/v1/admin/stores/:storeId/reviews` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole), deps.ReviewsHandler.List` | [L607](../../services/marketplace-api/internal/handlers/admin/routes.go#L607) |
| GET | `/api/v1/admin/stores/:storeId/reviews/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsViewRole), deps.ReviewsHandler.Get` | [L610](../../services/marketplace-api/internal/handlers/admin/routes.go#L610) |
| POST | `/api/v1/admin/stores/:storeId/reviews/:id/approve` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Approve` | [L613](../../services/marketplace-api/internal/handlers/admin/routes.go#L613) |
| POST | `/api/v1/admin/stores/:storeId/reviews/:id/reject` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Reject` | [L616](../../services/marketplace-api/internal/handlers/admin/routes.go#L616) |
| POST | `/api/v1/admin/stores/:storeId/reviews/:id/featured` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.ToggleFeatured` | [L619](../../services/marketplace-api/internal/handlers/admin/routes.go#L619) |
| POST | `/api/v1/admin/stores/:storeId/reviews/:id/reply` | `deps.AuthzMiddleware.RequireTenantRelation(authz.ReviewsEditRole), deps.ReviewsHandler.Reply` | [L622](../../services/marketplace-api/internal/handlers/admin/routes.go#L622) |
| GET | `/api/v1/admin/stores/:storeId/segments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.SegmentHandler.List` | [L632](../../services/marketplace-api/internal/handlers/admin/routes.go#L632) |
| POST | `/api/v1/admin/stores/:storeId/segments` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Create` | [L635](../../services/marketplace-api/internal/handlers/admin/routes.go#L635) |
| GET | `/api/v1/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsViewRole), deps.SegmentHandler.Get` | [L638](../../services/marketplace-api/internal/handlers/admin/routes.go#L638) |
| PATCH | `/api/v1/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Update` | [L641](../../services/marketplace-api/internal/handlers/admin/routes.go#L641) |
| DELETE | `/api/v1/admin/stores/:storeId/segments/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.CampaignsEditRole), deps.SegmentHandler.Delete` | [L644](../../services/marketplace-api/internal/handlers/admin/routes.go#L644) |
| GET | `/api/v1/admin/stores/:storeId/domains` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole), deps.DomainsHandler.List` | [L654](../../services/marketplace-api/internal/handlers/admin/routes.go#L654) |
| POST | `/api/v1/admin/stores/:storeId/domains/validate` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole), deps.DomainsHandler.Validate` | [L663](../../services/marketplace-api/internal/handlers/admin/routes.go#L663) |
| POST | `/api/v1/admin/stores/:storeId/domains` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsEditRole), deps.DomainsHandler.Add` | [L666](../../services/marketplace-api/internal/handlers/admin/routes.go#L666) |
| DELETE | `/api/v1/admin/stores/:storeId/domains/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsEditRole), deps.DomainsHandler.Remove` | [L669](../../services/marketplace-api/internal/handlers/admin/routes.go#L669) |
| POST | `/api/v1/admin/stores/:storeId/domains/:id/verify` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole), deps.DomainsHandler.Verify` | [L672](../../services/marketplace-api/internal/handlers/admin/routes.go#L672) |
| POST | `/api/v1/admin/stores/:storeId/domains/:id/refresh-status` | `deps.AuthzMiddleware.RequireTenantRelation(authz.DomainsViewRole), deps.DomainsHandler.RefreshStatus` | [L675](../../services/marketplace-api/internal/handlers/admin/routes.go#L675) |
| GET | `/api/v1/admin/stores/:storeId/subscription` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole), deps.SubscriptionHandler.GetSubscription` | [L685](../../services/marketplace-api/internal/handlers/admin/routes.go#L685) |
| GET | `/api/v1/admin/stores/:storeId/subscription/invoices` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole), deps.SubscriptionHandler.ListInvoices` | [L688](../../services/marketplace-api/internal/handlers/admin/routes.go#L688) |
| POST | `/api/v1/admin/stores/:storeId/subscription/bootstrap` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.SubscriptionHandler.Bootstrap` | [L691](../../services/marketplace-api/internal/handlers/admin/routes.go#L691) |
| POST | `/api/v1/admin/stores/:storeId/subscription/checkout` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.SubscriptionHandler.CreateCheckout` | [L694](../../services/marketplace-api/internal/handlers/admin/routes.go#L694) |
| POST | `/api/v1/admin/stores/:storeId/subscription/portal` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.SubscriptionHandler.CreatePortal` | [L697](../../services/marketplace-api/internal/handlers/admin/routes.go#L697) |
| POST | `/api/v1/admin/stores/:storeId/subscription/change-plan` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.ChangePlanHandler.ChangePlan` | [L702](../../services/marketplace-api/internal/handlers/admin/routes.go#L702) |
| GET | `/api/v1/admin/stores/:storeId/subscription/change-plan/preflight` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole), deps.ChangePlanHandler.ChangePlanPreflight` | [L705](../../services/marketplace-api/internal/handlers/admin/routes.go#L705) |
| GET | `/api/v1/admin/stores/:storeId/subscription/complete-action` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionViewRole), deps.CompleteActionHandler.Redirect` | [L711](../../services/marketplace-api/internal/handlers/admin/routes.go#L711) |
| POST | `/api/v1/admin/stores/:storeId/subscription/apply-promo` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.PromoHandler.ApplyPromo` | [L718](../../services/marketplace-api/internal/handlers/admin/routes.go#L718) |
| DELETE | `/api/v1/admin/stores/:storeId/subscription/promo` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.PromoHandler.CancelPromo` | [L721](../../services/marketplace-api/internal/handlers/admin/routes.go#L721) |
| POST | `/api/v1/admin/stores/:storeId/subscription/refund` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.RefundHandler.IssueRefund` | [L728](../../services/marketplace-api/internal/handlers/admin/routes.go#L728) |
| POST | `/api/v1/admin/stores/:storeId/subscription/cancel` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.CancelHandler.Cancel` | [L737](../../services/marketplace-api/internal/handlers/admin/routes.go#L737) |
| POST | `/api/v1/admin/stores/:storeId/billing/subscription` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.TrialBillingHandler.Subscribe` | [L773](../../services/marketplace-api/internal/handlers/admin/routes.go#L773) |
| POST | `/api/v1/admin/stores/:storeId/migration-fast-path/submit` | `deps.AuthzMiddleware.RequireTenantRelation(authz.SubscriptionEditRole), deps.MigrationFastPathHandler.Submit` | [L782](../../services/marketplace-api/internal/handlers/admin/routes.go#L782) |
| GET | `/api/v1/admin/stores/:storeId/audit-logs` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AuditLogsViewRole), deps.AuditLogsHandler.List` | [L791](../../services/marketplace-api/internal/handlers/admin/routes.go#L791) |
| GET | `/api/v1/admin/stores/:storeId/audit-logs/export` | `deps.AuthzMiddleware.RequireTenantRelation(authz.AuditLogsViewRole), deps.AuditLogsHandler.ExportCSV` | [L794](../../services/marketplace-api/internal/handlers/admin/routes.go#L794) |
| GET | `/api/v1/admin/stores/:storeId/dashboard` | `deps.AuthzMiddleware.RequireTenantRelation(authz.RoleStaff), deps.DashboardHandler.Get` | [L802](../../services/marketplace-api/internal/handlers/admin/routes.go#L802) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/metrics/sales` | `deps.DashboardHandler.GetSalesMetrics` | [L807](../../services/marketplace-api/internal/handlers/admin/routes.go#L807) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/metrics/orders` | `deps.DashboardHandler.GetOrdersMetrics` | [L808](../../services/marketplace-api/internal/handlers/admin/routes.go#L808) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/metrics/customers` | `deps.DashboardHandler.GetCustomersMetrics` | [L809](../../services/marketplace-api/internal/handlers/admin/routes.go#L809) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/metrics/reviews` | `deps.DashboardHandler.GetReviewsMetrics` | [L810](../../services/marketplace-api/internal/handlers/admin/routes.go#L810) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/setup-progress` | `deps.SetupProgressHandler.Get` | [L818](../../services/marketplace-api/internal/handlers/admin/routes.go#L818) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/setup-progress/stream` | `deps.SetupProgressHandler.Stream` | [L819](../../services/marketplace-api/internal/handlers/admin/routes.go#L819) |
| GET | `/api/v1/admin/stores/:storeId/dashboard/setup-progress/ws` | `deps.SetupProgressHandler.WS` | [L820](../../services/marketplace-api/internal/handlers/admin/routes.go#L820) |
| GET | `/api/v1/admin/stores/:storeId/tickets` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole), deps.TicketsHandler.List` | [L827](../../services/marketplace-api/internal/handlers/admin/routes.go#L827) |
| POST | `/api/v1/admin/stores/:storeId/tickets` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.Create` | [L830](../../services/marketplace-api/internal/handlers/admin/routes.go#L830) |
| GET | `/api/v1/admin/stores/:storeId/tickets/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsViewRole), deps.TicketsHandler.Get` | [L833](../../services/marketplace-api/internal/handlers/admin/routes.go#L833) |
| POST | `/api/v1/admin/stores/:storeId/tickets/:id/reply` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.Reply` | [L836](../../services/marketplace-api/internal/handlers/admin/routes.go#L836) |
| PATCH | `/api/v1/admin/stores/:storeId/tickets/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.TicketsEditRole), deps.TicketsHandler.UpdateStatus` | [L839](../../services/marketplace-api/internal/handlers/admin/routes.go#L839) |
| GET | `/api/v1/admin/stores/:storeId/notifications` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole), deps.NotificationsHandler.List` | [L849](../../services/marketplace-api/internal/handlers/admin/routes.go#L849) |
| GET | `/api/v1/admin/stores/:storeId/notifications/unread-count` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole), deps.NotificationsHandler.GetUnreadCount` | [L852](../../services/marketplace-api/internal/handlers/admin/routes.go#L852) |
| PATCH | `/api/v1/admin/stores/:storeId/notifications/:id/read` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole), deps.NotificationsHandler.MarkRead` | [L855](../../services/marketplace-api/internal/handlers/admin/routes.go#L855) |
| PATCH | `/api/v1/admin/stores/:storeId/notifications/read-all` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole), deps.NotificationsHandler.MarkAllRead` | [L858](../../services/marketplace-api/internal/handlers/admin/routes.go#L858) |
| GET | `/api/v1/admin/stores/:storeId/notification-preferences` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsViewRole), deps.NotificationsHandler.GetPreferences` | [L863](../../services/marketplace-api/internal/handlers/admin/routes.go#L863) |
| PATCH | `/api/v1/admin/stores/:storeId/notification-preferences` | `deps.AuthzMiddleware.RequireTenantRelation(authz.NotificationsEditRole), deps.NotificationsHandler.UpdatePreferences` | [L866](../../services/marketplace-api/internal/handlers/admin/routes.go#L866) |
| GET | `/api/v1/admin/stores/:storeId/branding` | `deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingViewRole), deps.BrandingHandler.Get` | [L875](../../services/marketplace-api/internal/handlers/admin/routes.go#L875) |
| PUT | `/api/v1/admin/stores/:storeId/branding` | `deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingEditRole), deps.BrandingHandler.Update` | [L878](../../services/marketplace-api/internal/handlers/admin/routes.go#L878) |
| POST | `/api/v1/admin/stores/:storeId/branding/upload-url` | `deps.AuthzMiddleware.RequireTenantRelation(authz.BrandingEditRole), deps.BrandingHandler.UploadURL` | [L881](../../services/marketplace-api/internal/handlers/admin/routes.go#L881) |
| GET | `/api/v1/admin/stores/:storeId/pages` | `deps.AuthzMiddleware.RequireTenantRelation(authz.PageViewRole), deps.PagesHandler.List` | [L896](../../services/marketplace-api/internal/handlers/admin/routes.go#L896) |
| POST | `/api/v1/admin/stores/:storeId/pages` | `deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole), deps.PagesHandler.Create` | [L899](../../services/marketplace-api/internal/handlers/admin/routes.go#L899) |
| GET | `/api/v1/admin/stores/:storeId/pages/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.PageViewRole), deps.PagesHandler.Get` | [L902](../../services/marketplace-api/internal/handlers/admin/routes.go#L902) |
| PATCH | `/api/v1/admin/stores/:storeId/pages/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole), deps.PagesHandler.Update` | [L905](../../services/marketplace-api/internal/handlers/admin/routes.go#L905) |
| DELETE | `/api/v1/admin/stores/:storeId/pages/:id` | `deps.AuthzMiddleware.RequireTenantRelation(authz.PageEditRole), deps.PagesHandler.Delete` | [L908](../../services/marketplace-api/internal/handlers/admin/routes.go#L908) |

## services/marketplace-api/internal/handlers/admin/tax.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/api/v1/admin/stores/:storeId/tax/submit` | `fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.Submit` | [L205](../../services/marketplace-api/internal/handlers/admin/tax.go#L205) |
| POST | `/api/v1/admin/stores/:storeId/tax/attestation` | `fgaMw.RequireTenantRelation(authz.SubscriptionEditRole), h.SignAttestation` | [L208](../../services/marketplace-api/internal/handlers/admin/tax.go#L208) |

## services/marketplace-api/internal/handlers/internalsvc/audit_ingest.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<group>/audit-events` | `RequireInternalAuth(internalSecret), h.Ingest` | [L176](../../services/marketplace-api/internal/handlers/internalsvc/audit_ingest.go#L176) |

## services/marketplace-api/internal/handlers/internalsvc/store_active_domain.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<group>/store-active-domain/:slug` | `h.Get` | [L105](../../services/marketplace-api/internal/handlers/internalsvc/store_active_domain.go#L105) |

## services/marketplace-api/internal/handlers/internalsvc/storefront_status.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<group>/storefront-status/:host` | `RequireInternalAuth(internalSecret), h.Get` | [L157](../../services/marketplace-api/internal/handlers/internalsvc/storefront_status.go#L157) |

## services/marketplace-api/internal/handlers/internalsvc/tenant_purge.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<group>/tenants/:tenantID/purge` | `RequireInternalAuth(internalSecret), h.Purge` | [L71](../../services/marketplace-api/internal/handlers/internalsvc/tenant_purge.go#L71) |

## services/marketplace-api/internal/handlers/public/routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/sso/:tenantSlug/login` | `deps.SSOLoginHandler.Login` | [L30](../../services/marketplace-api/internal/handlers/public/routes.go#L30) |
| POST | `/api/v1/sso/:tenantSlug/callback` | `deps.SSOLoginHandler.Callback` | [L31](../../services/marketplace-api/internal/handlers/public/routes.go#L31) |
| POST | `/api/v1/sso/:tenantSlug/logout` | `deps.SSOLoginHandler.Logout` | [L32](../../services/marketplace-api/internal/handlers/public/routes.go#L32) |
| POST | `/api/v1/carrier-webhooks/delhivery` | `deps.DelhiveryWebhookHandler.Handle` | [L42](../../services/marketplace-api/internal/handlers/public/routes.go#L42) |

## services/marketplace-api/internal/handlers/storefront/mobile_routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/products` | `deps.Handler.List` | [L60](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L60) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/products/:handle` | `deps.Handler.GetByHandle` | [L61](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L61) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/categories` | `deps.Handler.ListCategories` | [L62](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L62) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/categories/:slug/products` | `deps.Handler.ListByCategorySlug` | [L63](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L63) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/payment-methods` | `deps.PaymentMethodsHandler.ListPaymentMethods` | [L67](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L67) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/products/:handle/reviews` | `deps.ReviewsHandler.ListProductReviews` | [L72](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L72) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/branding` | `deps.BrandingHandler.Get` | [L77](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L77) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/loyalty/program` | `deps.LoyaltyHandler.GetProgram` | [L82](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L82) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/checkout/shipping-rates` | `optionalAuth, guestCustomerMW, deps.ShippingRatesHandler.GetRates` | [L92](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L92) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/checkout/submit` | `optionalAuth, guestCustomerMW, deps.CheckoutExtHandler.Checkout` | [L98](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L98) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/checkout/submit` | `optionalAuth, guestCustomerMW, deps.CheckoutHandler.Checkout` | [L102](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L102) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/checkout` | `deps.CheckoutExtHandler.Checkout` | [L118](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L118) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/checkout` | `deps.CheckoutHandler.Checkout` | [L121](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L121) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/orders` | `deps.OrderDetailHandler.ListOrders` | [L127](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L127) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/orders/:id` | `deps.OrderDetailHandler.GetOrder` | [L128](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L128) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/account/register` | `deps.CustomerAccountHandler.Register` | [L133](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L133) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/account/check-email` | `deps.CustomerAccountHandler.CheckEmail` | [L136](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L136) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/account` | `deps.CustomerAccountHandler.GetProfile` | [L137](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L137) |
| PATCH | `/api/v1/mobile/storefront/stores/:storeSlug/account` | `deps.CustomerAccountHandler.UpdateProfile` | [L138](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L138) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/account/addresses` | `deps.CustomerAccountHandler.ListAddresses` | [L139](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L139) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/account/addresses` | `deps.CustomerAccountHandler.CreateAddress` | [L140](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L140) |
| PATCH | `/api/v1/mobile/storefront/stores/:storeSlug/account/addresses/:id` | `deps.CustomerAccountHandler.UpdateAddress` | [L141](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L141) |
| DELETE | `/api/v1/mobile/storefront/stores/:storeSlug/account/addresses/:id` | `deps.CustomerAccountHandler.DeleteAddress` | [L142](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L142) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/wishlist` | `deps.WishlistHandler.List` | [L147](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L147) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/wishlist` | `deps.WishlistHandler.Add` | [L148](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L148) |
| DELETE | `/api/v1/mobile/storefront/stores/:storeSlug/wishlist/:productId` | `deps.WishlistHandler.Remove` | [L149](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L149) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/wishlist/check/:productId` | `deps.WishlistHandler.Check` | [L150](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L150) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/products/:handle/reviews` | `ratelimit.PerIP(0.167, 10), deps.ReviewsHandler.SubmitReview` | [L155](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L155) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/my-reviews` | `deps.ReviewsHandler.ListMyReviews` | [L158](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L158) |
| GET | `/api/v1/mobile/storefront/stores/:storeSlug/loyalty/me` | `deps.LoyaltyHandler.GetMe` | [L163](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L163) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/loyalty/enroll` | `ratelimit.PerIP(0.167, 10), deps.LoyaltyHandler.Enroll` | [L164](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L164) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/loyalty/redeem` | `ratelimit.PerIP(0.167, 10), deps.LoyaltyHandler.Redeem` | [L167](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L167) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/coupons/validate` | `ratelimit.PerIP(0.167, 10), deps.CouponValidateHandler.Validate` | [L174](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L174) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/gift-cards/check-balance` | `ratelimit.PerIP(0.167, 10), deps.GiftCardHandler.CheckBalance` | [L181](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L181) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/push-tokens` | `deps.PushTokenHandler.Register` | [L188](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L188) |
| DELETE | `/api/v1/mobile/storefront/stores/:storeSlug/push-tokens/:tokenId` | `deps.PushTokenHandler.Delete` | [L189](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L189) |
| POST | `/api/v1/mobile/storefront/stores/:storeSlug/products/:handle/notify-me` | `deps.NotifyMeHandler.Subscribe` | [L194](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L194) |
| DELETE | `/api/v1/mobile/storefront/stores/:storeSlug/products/:handle/notify-me/:notifyType` | `deps.NotifyMeHandler.Unsubscribe` | [L195](../../services/marketplace-api/internal/handlers/storefront/mobile_routes.go#L195) |

## services/marketplace-api/internal/handlers/storefront/openapi.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/storefront/openapi.json` | `func(c *gin.Context) { c.JSON(http.StatusOK, openAPISpec()) }` | [L35](../../services/marketplace-api/internal/handlers/storefront/openapi.go#L35) |

## services/marketplace-api/internal/handlers/storefront/routes.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/storefront/resolve-domain` | `deps.DomainResolveHandler` | [L69](../../services/marketplace-api/internal/handlers/storefront/routes.go#L69) |
| GET | `/api/v1/storefront/stores/:storeSlug/products` | `deps.Handler.List` | [L95](../../services/marketplace-api/internal/handlers/storefront/routes.go#L95) |
| GET | `/api/v1/storefront/stores/:storeSlug/products/:handle` | `deps.Handler.GetByHandle` | [L96](../../services/marketplace-api/internal/handlers/storefront/routes.go#L96) |
| GET | `/api/v1/storefront/stores/:storeSlug/categories` | `deps.Handler.ListCategories` | [L97](../../services/marketplace-api/internal/handlers/storefront/routes.go#L97) |
| GET | `/api/v1/storefront/stores/:storeSlug/categories/:slug/products` | `deps.Handler.ListByCategorySlug` | [L98](../../services/marketplace-api/internal/handlers/storefront/routes.go#L98) |
| POST | `/api/v1/storefront/stores/:storeSlug/checkout` | `deps.CheckoutExtHandler.Checkout` | [L103](../../services/marketplace-api/internal/handlers/storefront/routes.go#L103) |
| POST | `/api/v1/storefront/stores/:storeSlug/checkout` | `deps.CheckoutHandler.Checkout` | [L105](../../services/marketplace-api/internal/handlers/storefront/routes.go#L105) |
| GET | `/api/v1/storefront/stores/:storeSlug/payment-methods` | `deps.PaymentMethodsHandler.ListPaymentMethods` | [L110](../../services/marketplace-api/internal/handlers/storefront/routes.go#L110) |
| POST | `/api/v1/storefront/stores/:storeSlug/shipping-rates` | `deps.ShippingRatesHandler.GetRates` | [L113](../../services/marketplace-api/internal/handlers/storefront/routes.go#L113) |
| POST | `/api/v1/storefront/stores/:storeSlug/tax-preview` | `deps.CheckoutExtHandler.TaxPreview` | [L119](../../services/marketplace-api/internal/handlers/storefront/routes.go#L119) |
| GET | `/api/v1/storefront/stores/:storeSlug/shipping-options` | `deps.ShippingOptionsHandler.GetOptions` | [L125](../../services/marketplace-api/internal/handlers/storefront/routes.go#L125) |
| GET | `/api/v1/storefront/stores/:storeSlug/orders/:id` | `deps.OrderDetailHandler.GetOrder` | [L128](../../services/marketplace-api/internal/handlers/storefront/routes.go#L128) |
| POST | `/api/v1/storefront/stores/:storeSlug/orders/:id/cancel` | `deps.OrderDetailHandler.Cancel` | [L131](../../services/marketplace-api/internal/handlers/storefront/routes.go#L131) |
| GET | `/api/v1/storefront/stores/:storeSlug/orders/:id/returns` | `deps.OrderDetailHandler.ListReturnsForOrder` | [L135](../../services/marketplace-api/internal/handlers/storefront/routes.go#L135) |
| POST | `/api/v1/storefront/stores/:storeSlug/orders/:id/returns` | `deps.OrderDetailHandler.RequestReturn` | [L136](../../services/marketplace-api/internal/handlers/storefront/routes.go#L136) |
| POST | `/api/v1/storefront/stores/:storeSlug/orders/:id/verify-payment` | `deps.WebhookHandler.HandleVerifyPayment` | [L144](../../services/marketplace-api/internal/handlers/storefront/routes.go#L144) |
| POST | `/api/v1/storefront/stores/:storeSlug/orders/:id/confirm-payment` | `deps.WebhookHandler.HandleConfirmPayment` | [L150](../../services/marketplace-api/internal/handlers/storefront/routes.go#L150) |
| POST | `/api/v1/storefront/stores/:storeSlug/coupons/validate` | `ratelimit.PerIP(0.167, 10), deps.CouponValidateHandler.Validate` | [L157](../../services/marketplace-api/internal/handlers/storefront/routes.go#L157) |
| POST | `/api/v1/storefront/stores/:storeSlug/gift-cards/check-balance` | `ratelimit.PerIP(0.167, 10), deps.GiftCardHandler.CheckBalance` | [L167](../../services/marketplace-api/internal/handlers/storefront/routes.go#L167) |
| POST | `/api/v1/storefront/stores/:storeSlug/gift-cards/purchase` | `ratelimit.PerIP(0.083, 5), deps.GiftCardHandler.Purchase` | [L170](../../services/marketplace-api/internal/handlers/storefront/routes.go#L170) |
| GET | `/api/v1/storefront/stores/:storeSlug/products/:handle/reviews` | `deps.ReviewsHandler.ListProductReviews` | [L177](../../services/marketplace-api/internal/handlers/storefront/routes.go#L177) |
| POST | `/api/v1/storefront/stores/:storeSlug/products/:handle/reviews-guest` | `ratelimit.PerIP(0.083, 5), deps.ReviewsHandler.SubmitGuestReview` | [L182](../../services/marketplace-api/internal/handlers/storefront/routes.go#L182) |
| GET | `/api/v1/storefront/stores/:storeSlug/branding` | `deps.BrandingHandler.Get` | [L189](../../services/marketplace-api/internal/handlers/storefront/routes.go#L189) |
| GET | `/api/v1/storefront/stores/:storeSlug/pages` | `deps.PagesHandler.List` | [L194](../../services/marketplace-api/internal/handlers/storefront/routes.go#L194) |
| GET | `/api/v1/storefront/stores/:storeSlug/pages/:pageSlug` | `deps.PagesHandler.Get` | [L195](../../services/marketplace-api/internal/handlers/storefront/routes.go#L195) |
| POST | `/api/v1/storefront/stores/:storeSlug/support/tickets` | `ratelimit.PerIP(0.05, 3), deps.TicketsHandler.Create` | [L202](../../services/marketplace-api/internal/handlers/storefront/routes.go#L202) |
| GET | `/api/v1/storefront/stores/:storeSlug/my-orders/:email/:order_token` | `ratelimit.PerIP(0.083, 5), deps.CustomerPortalHandler.MyOrders` | [L210](../../services/marketplace-api/internal/handlers/storefront/routes.go#L210) |
| POST | `/api/v1/storefront/stores/:storeSlug/customer-erasure` | `ratelimit.PerIP(0.05, 3), deps.CustomerPortalHandler.CustomerErasure` | [L213](../../services/marketplace-api/internal/handlers/storefront/routes.go#L213) |
| GET | `/api/v1/storefront/stores/:storeSlug/loyalty/program` | `deps.LoyaltyHandler.GetProgram` | [L223](../../services/marketplace-api/internal/handlers/storefront/routes.go#L223) |
| POST | `/api/v1/storefront/stores/:storeSlug/loyalty/enroll` | `ratelimit.PerIP(0.167, 10), deps.LoyaltyHandler.Enroll` | [L224](../../services/marketplace-api/internal/handlers/storefront/routes.go#L224) |
| GET | `/api/v1/storefront/stores/:storeSlug/loyalty/me` | `ratelimit.PerIP(0.167, 10), deps.LoyaltyHandler.GetMe` | [L227](../../services/marketplace-api/internal/handlers/storefront/routes.go#L227) |
| POST | `/api/v1/storefront/stores/:storeSlug/loyalty/redeem` | `ratelimit.PerIP(0.167, 10), deps.LoyaltyHandler.Redeem` | [L230](../../services/marketplace-api/internal/handlers/storefront/routes.go#L230) |
| GET | `/api/v1/storefront/stores/:storeSlug/account` | `deps.CustomerAccountHandler.GetProfile` | [L245](../../services/marketplace-api/internal/handlers/storefront/routes.go#L245) |
| PATCH | `/api/v1/storefront/stores/:storeSlug/account` | `deps.CustomerAccountHandler.UpdateProfile` | [L246](../../services/marketplace-api/internal/handlers/storefront/routes.go#L246) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/addresses` | `deps.CustomerAccountHandler.ListAddresses` | [L247](../../services/marketplace-api/internal/handlers/storefront/routes.go#L247) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/addresses` | `deps.CustomerAccountHandler.CreateAddress` | [L248](../../services/marketplace-api/internal/handlers/storefront/routes.go#L248) |
| PATCH | `/api/v1/storefront/stores/:storeSlug/account/addresses/:id` | `deps.CustomerAccountHandler.UpdateAddress` | [L249](../../services/marketplace-api/internal/handlers/storefront/routes.go#L249) |
| DELETE | `/api/v1/storefront/stores/:storeSlug/account/addresses/:id` | `deps.CustomerAccountHandler.DeleteAddress` | [L250](../../services/marketplace-api/internal/handlers/storefront/routes.go#L250) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/gift-cards` | `deps.GiftCardHandler.MyGiftCards` | [L254](../../services/marketplace-api/internal/handlers/storefront/routes.go#L254) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/orders` | `deps.OrderDetailHandler.ListOrders` | [L259](../../services/marketplace-api/internal/handlers/storefront/routes.go#L259) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/notifications` | `deps.CustomerNotificationsHandler.List` | [L264](../../services/marketplace-api/internal/handlers/storefront/routes.go#L264) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/notifications/unread-count` | `deps.CustomerNotificationsHandler.UnreadCount` | [L265](../../services/marketplace-api/internal/handlers/storefront/routes.go#L265) |
| PATCH | `/api/v1/storefront/stores/:storeSlug/account/notifications/read-all` | `deps.CustomerNotificationsHandler.MarkAllRead` | [L266](../../services/marketplace-api/internal/handlers/storefront/routes.go#L266) |
| PATCH | `/api/v1/storefront/stores/:storeSlug/account/notifications/:id/read` | `deps.CustomerNotificationsHandler.MarkRead` | [L267](../../services/marketplace-api/internal/handlers/storefront/routes.go#L267) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/products/:handle/reviews` | `ratelimit.PerIP(0.167, 10), deps.ReviewsHandler.SubmitReview` | [L272](../../services/marketplace-api/internal/handlers/storefront/routes.go#L272) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/reviews/:id/reactions` | `ratelimit.PerIP(0.167, 10), deps.ReviewsHandler.AddReaction` | [L275](../../services/marketplace-api/internal/handlers/storefront/routes.go#L275) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/reviews/:id/replies` | `ratelimit.PerIP(0.167, 10), deps.ReviewsHandler.AddCustomerReply` | [L281](../../services/marketplace-api/internal/handlers/storefront/routes.go#L281) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/wishlist` | `deps.WishlistHandler.List` | [L288](../../services/marketplace-api/internal/handlers/storefront/routes.go#L288) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/wishlist` | `deps.WishlistHandler.Add` | [L289](../../services/marketplace-api/internal/handlers/storefront/routes.go#L289) |
| DELETE | `/api/v1/storefront/stores/:storeSlug/account/wishlist/:productId` | `deps.WishlistHandler.Remove` | [L290](../../services/marketplace-api/internal/handlers/storefront/routes.go#L290) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/wishlist/check/:productId` | `deps.WishlistHandler.Check` | [L291](../../services/marketplace-api/internal/handlers/storefront/routes.go#L291) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/tickets` | `ratelimit.PerIP(0.167, 10), deps.TicketsHandler.ListMine` | [L300](../../services/marketplace-api/internal/handlers/storefront/routes.go#L300) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/tickets/:id` | `ratelimit.PerIP(0.167, 10), deps.TicketsHandler.GetMine` | [L303](../../services/marketplace-api/internal/handlers/storefront/routes.go#L303) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/tickets/:id/reply` | `ratelimit.PerIP(0.083, 5), deps.TicketsHandler.AddMyReply` | [L306](../../services/marketplace-api/internal/handlers/storefront/routes.go#L306) |
| POST | `/api/v1/storefront/stores/:storeSlug/account/tickets/:id/status` | `ratelimit.PerIP(0.083, 5), deps.TicketsHandler.UpdateMyStatus` | [L314](../../services/marketplace-api/internal/handlers/storefront/routes.go#L314) |
| GET | `/api/v1/storefront/stores/:storeSlug/account/tickets/:id/transcript` | `ratelimit.PerIP(0.167, 10), deps.TicketsHandler.GetMyTranscript` | [L323](../../services/marketplace-api/internal/handlers/storefront/routes.go#L323) |
| POST | `/api/v1/webhooks/:storeSlug/:provider` | `deps.WebhookHandler.HandleScopedWebhook` | [L348](../../services/marketplace-api/internal/handlers/storefront/routes.go#L348) |
| POST | `/api/v1/legacy-webhooks/:provider` | `deps.WebhookHandler.HandleWebhook` | [L349](../../services/marketplace-api/internal/handlers/storefront/routes.go#L349) |
| GET | `/api/v1/public/supported-countries` | `deps.CountryHandler.ListSupported` | [L354](../../services/marketplace-api/internal/handlers/storefront/routes.go#L354) |

## services/marketplace-api/internal/handlers/testroutes/branding.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/branding` | `h.Seed` | [L103](../../services/marketplace-api/internal/handlers/testroutes/branding.go#L103) |

## services/marketplace-api/internal/health/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/health` | `h.health` | [L41](../../services/marketplace-api/internal/health/handler.go#L41) |
| GET | `<mount>/ready` | `h.ready` | [L42](../../services/marketplace-api/internal/health/handler.go#L42) |

## services/marketplace-api/internal/ottobridge/bridge.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/conversations` | `b.proxy(http.MethodPost, staticPath("/conversations"), resolve)` | [L55](../../services/marketplace-api/internal/ottobridge/bridge.go#L55) |
| GET | `<g>/resume` | `b.proxy(http.MethodGet, staticPath("/resume"), resolve)` | [L56](../../services/marketplace-api/internal/ottobridge/bridge.go#L56) |
| GET | `<g>/conversations/:id` | `b.proxy(http.MethodGet, convPath(""), resolve)` | [L57](../../services/marketplace-api/internal/ottobridge/bridge.go#L57) |
| GET | `<g>/conversations/:id/messages` | `b.proxy(http.MethodGet, convPath("/messages"), resolve)` | [L58](../../services/marketplace-api/internal/ottobridge/bridge.go#L58) |
| POST | `<g>/conversations/:id/messages` | `b.proxy(http.MethodPost, convPath("/messages"), resolve)` | [L59](../../services/marketplace-api/internal/ottobridge/bridge.go#L59) |
| POST | `<g>/conversations/:id/close` | `b.proxy(http.MethodPost, convPath("/close"), resolve)` | [L60](../../services/marketplace-api/internal/ottobridge/bridge.go#L60) |
| POST | `<g>/conversations/:id/feedback` | `b.proxy(http.MethodPost, convPath("/feedback"), resolve)` | [L61](../../services/marketplace-api/internal/ottobridge/bridge.go#L61) |
| GET | `<g>/conversations/:id/queue` | `b.proxy(http.MethodGet, convPath("/queue"), resolve)` | [L62](../../services/marketplace-api/internal/ottobridge/bridge.go#L62) |
| POST | `<g>/conversations/:id/ws-ticket` | `b.wsTicket(resolve)` | [L63](../../services/marketplace-api/internal/ottobridge/bridge.go#L63) |

## services/marketplace-api/internal/stores/internal_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/stores/upsert` | `h.upsert` | [L36](../../services/marketplace-api/internal/stores/internal_handler.go#L36) |

## services/marketplace-api/internal/ticket/internal_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/v1/tickets/from-conversation` | `h.fromConversation` | [L57](../../services/marketplace-api/internal/ticket/internal_handler.go#L57) |

## services/marketplace-api/internal/vendor/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<g>/tenants/:tenantID/ensure-self-vendor` | `h.ensureSelfVendor` | [L26](../../services/marketplace-api/internal/vendor/handler.go#L26) |
| GET | `<g>/tenants/:tenantID/self-vendor` | `h.getSelfVendor` | [L27](../../services/marketplace-api/internal/vendor/handler.go#L27) |
| GET | `<g>/vendors/:id` | `h.getByID` | [L28](../../services/marketplace-api/internal/vendor/handler.go#L28) |
| PATCH | `<g>/tenants/:tenantID/self-vendor` | `h.updateSelfVendor` | [L29](../../services/marketplace-api/internal/vendor/handler.go#L29) |

## services/otto/internal/conversation/admin_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/conversations` | `h.list` | [L74](../../services/otto/internal/conversation/admin_handler.go#L74) |
| GET | `<mount>/conversations/:id` | `h.get` | [L75](../../services/otto/internal/conversation/admin_handler.go#L75) |
| GET | `<mount>/conversations/:id/messages` | `h.listMessages` | [L76](../../services/otto/internal/conversation/admin_handler.go#L76) |
| POST | `<mount>/conversations/:id/accept` | `h.accept` | [L77](../../services/otto/internal/conversation/admin_handler.go#L77) |
| POST | `<mount>/conversations/:id/messages` | `h.postMessage` | [L78](../../services/otto/internal/conversation/admin_handler.go#L78) |
| POST | `<mount>/conversations/:id/close` | `h.close` | [L79](../../services/otto/internal/conversation/admin_handler.go#L79) |
| POST | `<mount>/conversations/:id/reopen` | `h.reopen` | [L80](../../services/otto/internal/conversation/admin_handler.go#L80) |
| POST | `<mount>/ws-ticket` | `h.inboxWSTicket` | [L81](../../services/otto/internal/conversation/admin_handler.go#L81) |
| POST | `<mount>/conversations/:id/ws-ticket` | `h.conversationWSTicket` | [L82](../../services/otto/internal/conversation/admin_handler.go#L82) |
| GET | `<mount>/me/availability` | `h.getAvailability` | [L85](../../services/otto/internal/conversation/admin_handler.go#L85) |
| POST | `<mount>/me/availability` | `h.setAvailability` | [L86](../../services/otto/internal/conversation/admin_handler.go#L86) |
| POST | `<mount>/accept-next` | `h.acceptNext` | [L87](../../services/otto/internal/conversation/admin_handler.go#L87) |
| GET | `<mount>/conversations/:id/audit` | `h.listAudit` | [L90](../../services/otto/internal/conversation/admin_handler.go#L90) |
| GET | `<mount>/audit` | `h.listAuditRecent` | [L91](../../services/otto/internal/conversation/admin_handler.go#L91) |
| GET | `<mount>/ws` | `h.inboxWebsocket` | [L144](../../services/otto/internal/conversation/admin_handler.go#L144) |
| GET | `<mount>/conversations/:id/ws` | `h.conversationWebsocket` | [L145](../../services/otto/internal/conversation/admin_handler.go#L145) |

## services/otto/internal/conversation/internal_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/conversations/:id/transcript` | `h.getTranscript` | [L49](../../services/otto/internal/conversation/internal_handler.go#L49) |

## services/otto/internal/conversation/storefront_handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/conversations` | `h.create` | [L82](../../services/otto/internal/conversation/storefront_handler.go#L82) |
| GET | `<mount>/resume` | `h.resume` | [L90](../../services/otto/internal/conversation/storefront_handler.go#L90) |
| GET | `<mount>/conversations/:id` | `h.get` | [L95](../../services/otto/internal/conversation/storefront_handler.go#L95) |
| GET | `<mount>/conversations/:id/messages` | `h.listMessages` | [L96](../../services/otto/internal/conversation/storefront_handler.go#L96) |
| POST | `<mount>/conversations/:id/messages` | `h.postMessage` | [L97](../../services/otto/internal/conversation/storefront_handler.go#L97) |
| POST | `<mount>/conversations/:id/close` | `h.close` | [L98](../../services/otto/internal/conversation/storefront_handler.go#L98) |
| GET | `<mount>/conversations/:id/queue` | `h.queue` | [L101](../../services/otto/internal/conversation/storefront_handler.go#L101) |
| POST | `<mount>/conversations/:id/feedback` | `h.feedback` | [L103](../../services/otto/internal/conversation/storefront_handler.go#L103) |
| POST | `<mount>/conversations/:id/ws-ticket` | `h.wsTicket` | [L108](../../services/otto/internal/conversation/storefront_handler.go#L108) |
| GET | `<mount>/conversations/:id/ws` | `h.websocket` | [L116](../../services/otto/internal/conversation/storefront_handler.go#L116) |

## services/otto/internal/httpserver/server.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/health` | `func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }` | [L60](../../services/otto/internal/httpserver/server.go#L60) |
| GET | `<mount>/readyz` | `func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }` | [L63](../../services/otto/internal/httpserver/server.go#L63) |

## services/otto/internal/otp/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/verify/start` | `h.start` | [L28](../../services/otto/internal/otp/handler.go#L28) |

## services/platform-api/internal/account/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| DELETE | `/internal/tenants/:id/account` | `h.delete` | [L34](../../services/platform-api/internal/account/handler.go#L34) |

## services/platform-api/internal/auth/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/internal/auth/password-reset/request` | `h.request` | [L32](../../services/platform-api/internal/auth/handler.go#L32) |
| POST | `/internal/auth/password-reset/confirm` | `h.confirm` | [L33](../../services/platform-api/internal/auth/handler.go#L33) |

## services/platform-api/internal/invitation/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/invitations/verify` | `h.verify` | [L35](../../services/platform-api/internal/invitation/handler.go#L35) |
| POST | `/api/v1/invitations/accept` | `h.accept` | [L36](../../services/platform-api/internal/invitation/handler.go#L36) |
| POST | `/internal/tenants/:id/invitations` | `h.create` | [L41](../../services/platform-api/internal/invitation/handler.go#L41) |
| GET | `/internal/tenants/:id/invitations` | `h.listPending` | [L42](../../services/platform-api/internal/invitation/handler.go#L42) |
| DELETE | `/internal/tenants/:id/invitations/:inv_id` | `h.revoke` | [L43](../../services/platform-api/internal/invitation/handler.go#L43) |
| GET | `/internal/tenants/:id/members` | `h.listMembers` | [L45](../../services/platform-api/internal/invitation/handler.go#L45) |
| PATCH | `/internal/tenants/:id/members/role` | `h.updateMemberRole` | [L46](../../services/platform-api/internal/invitation/handler.go#L46) |

## services/platform-api/internal/location/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/locations/countries` | `h.listCountries` | [L31](../../services/platform-api/internal/location/handler.go#L31) |
| GET | `<mount>/locations/countries/:code` | `h.getCountry` | [L32](../../services/platform-api/internal/location/handler.go#L32) |
| GET | `<mount>/locations/countries/:code/states` | `h.listStatesByCountry` | [L33](../../services/platform-api/internal/location/handler.go#L33) |
| GET | `<mount>/locations/states/:id` | `h.getState` | [L34](../../services/platform-api/internal/location/handler.go#L34) |
| GET | `<mount>/locations/currencies` | `h.listCurrencies` | [L35](../../services/platform-api/internal/location/handler.go#L35) |
| GET | `<mount>/locations/currencies/:code` | `h.getCurrency` | [L36](../../services/platform-api/internal/location/handler.go#L36) |
| GET | `<mount>/locations/timezones` | `h.listTimezones` | [L37](../../services/platform-api/internal/location/handler.go#L37) |
| GET | `<mount>/locations/timezones/*id` | `h.getTimezone` | [L41](../../services/platform-api/internal/location/handler.go#L41) |

## services/platform-api/internal/notification/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `/internal/templates/refresh` | `h.refresh` | [L55](../../services/platform-api/internal/notification/handler.go#L55) |
| POST | `/internal/templates/:key/test` | `h.testSend` | [L56](../../services/platform-api/internal/notification/handler.go#L56) |
| POST | `/internal/notifications/send` | `h.send` | [L58](../../services/platform-api/internal/notification/handler.go#L58) |

## services/platform-api/internal/onboarding/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/onboarding/sessions` | `h.createSession` | [L32](../../services/platform-api/internal/onboarding/handler.go#L32) |
| GET | `<mount>/onboarding/sessions/:id` | `h.getSession` | [L33](../../services/platform-api/internal/onboarding/handler.go#L33) |
| PATCH | `<mount>/onboarding/sessions/:id/draft` | `h.saveDraft` | [L34](../../services/platform-api/internal/onboarding/handler.go#L34) |
| POST | `<mount>/onboarding/sessions/:id/verification/send` | `h.sendVerification` | [L35](../../services/platform-api/internal/onboarding/handler.go#L35) |
| POST | `<mount>/onboarding/verify-token` | `h.verifyAndMarkSession` | [L39](../../services/platform-api/internal/onboarding/handler.go#L39) |
| POST | `<mount>/onboarding/sessions/:id/complete` | `h.completeSession` | [L40](../../services/platform-api/internal/onboarding/handler.go#L40) |

## services/platform-api/internal/store/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/stores/slug-available` | `h.checkSlugAvailable` | [L45](../../services/platform-api/internal/store/handler.go#L45) |
| GET | `/api/v1/stores/by-slug/:slug` | `h.getPublicStoreBySlug` | [L50](../../services/platform-api/internal/store/handler.go#L50) |
| GET | `/internal/stores/:id` | `h.getStore` | [L55](../../services/platform-api/internal/store/handler.go#L55) |
| PATCH | `/internal/stores/:id` | `h.updateStore` | [L56](../../services/platform-api/internal/store/handler.go#L56) |
| GET | `/internal/stores/by-slug/:slug` | `h.getInternalStoreBySlug` | [L61](../../services/platform-api/internal/store/handler.go#L61) |
| GET | `/internal/tenants/:id/stores` | `h.listByTenant` | [L66](../../services/platform-api/internal/store/handler.go#L66) |
| POST | `/internal/tenants/:id/stores` | `h.createForTenant` | [L67](../../services/platform-api/internal/store/handler.go#L67) |

## services/platform-api/internal/tenant/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `/api/v1/tenants/by-owner` | `h.getTenantByOwner` | [L51](../../services/platform-api/internal/tenant/handler.go#L51) |
| GET | `/api/v1/users/me/tenants` | `h.listMyTenants` | [L60](../../services/platform-api/internal/tenant/handler.go#L60) |
| GET | `/internal/tenants/:id` | `h.getTenant` | [L65](../../services/platform-api/internal/tenant/handler.go#L65) |
| PATCH | `/internal/tenants/:id` | `h.updateTenant` | [L66](../../services/platform-api/internal/tenant/handler.go#L66) |
| GET | `/internal/tenants/:id/me` | `h.getMe` | [L71](../../services/platform-api/internal/tenant/handler.go#L71) |

## services/platform-api/internal/test/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/test/verification/latest` | `h.latestToken` | [L27](../../services/platform-api/internal/test/handler.go#L27) |
| GET | `<mount>/test/invitations/latest` | `h.latestInvitation` | [L28](../../services/platform-api/internal/test/handler.go#L28) |

## services/platform-api/internal/verification/handler.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| POST | `<mount>/verification/send` | `h.sendMagicLink` | [L28](../../services/platform-api/internal/verification/handler.go#L28) |
| POST | `<mount>/verification/verify` | `h.verifyToken` | [L29](../../services/platform-api/internal/verification/handler.go#L29) |

## services/platform-api/pkg/httpserver/server.go

| Method | Declared path | Handler / route checks | Source |
|---|---|---|---|
| GET | `<mount>/health` | `func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }` | [L24](../../services/platform-api/pkg/httpserver/server.go#L24) |

## Admin UI pages

- [(admin)/customers/[id]/page.tsx](../../apps/admin/app/(admin)/customers/[id]/page.tsx)
- [(admin)/customers/page.tsx](../../apps/admin/app/(admin)/customers/page.tsx)
- [(admin)/customers/reviews/[id]/page.tsx](../../apps/admin/app/(admin)/customers/reviews/[id]/page.tsx)
- [(admin)/customers/reviews/page.tsx](../../apps/admin/app/(admin)/customers/reviews/page.tsx)
- [(admin)/dashboard/page.tsx](../../apps/admin/app/(admin)/dashboard/page.tsx)
- [(admin)/marketing/campaigns/[id]/page.tsx](../../apps/admin/app/(admin)/marketing/campaigns/[id]/page.tsx)
- [(admin)/marketing/campaigns/new/page.tsx](../../apps/admin/app/(admin)/marketing/campaigns/new/page.tsx)
- [(admin)/marketing/campaigns/page.tsx](../../apps/admin/app/(admin)/marketing/campaigns/page.tsx)
- [(admin)/marketing/coupons/[id]/page.tsx](../../apps/admin/app/(admin)/marketing/coupons/[id]/page.tsx)
- [(admin)/marketing/coupons/new/page.tsx](../../apps/admin/app/(admin)/marketing/coupons/new/page.tsx)
- [(admin)/marketing/coupons/page.tsx](../../apps/admin/app/(admin)/marketing/coupons/page.tsx)
- [(admin)/marketing/gift-cards/[id]/page.tsx](../../apps/admin/app/(admin)/marketing/gift-cards/[id]/page.tsx)
- [(admin)/marketing/gift-cards/new/page.tsx](../../apps/admin/app/(admin)/marketing/gift-cards/new/page.tsx)
- [(admin)/marketing/gift-cards/page.tsx](../../apps/admin/app/(admin)/marketing/gift-cards/page.tsx)
- [(admin)/marketing/loyalty/members/[id]/page.tsx](../../apps/admin/app/(admin)/marketing/loyalty/members/[id]/page.tsx)
- [(admin)/marketing/loyalty/page.tsx](../../apps/admin/app/(admin)/marketing/loyalty/page.tsx)
- [(admin)/marketing/page.tsx](../../apps/admin/app/(admin)/marketing/page.tsx)
- [(admin)/marketing/segments/[id]/edit/page.tsx](../../apps/admin/app/(admin)/marketing/segments/[id]/edit/page.tsx)
- [(admin)/marketing/segments/new/page.tsx](../../apps/admin/app/(admin)/marketing/segments/new/page.tsx)
- [(admin)/marketing/segments/page.tsx](../../apps/admin/app/(admin)/marketing/segments/page.tsx)
- [(admin)/orders/[id]/page.tsx](../../apps/admin/app/(admin)/orders/[id]/page.tsx)
- [(admin)/orders/page.tsx](../../apps/admin/app/(admin)/orders/page.tsx)
- [(admin)/orders/returns/page.tsx](../../apps/admin/app/(admin)/orders/returns/page.tsx)
- [(admin)/products/[id]/page.tsx](../../apps/admin/app/(admin)/products/[id]/page.tsx)
- [(admin)/products/categories/page.tsx](../../apps/admin/app/(admin)/products/categories/page.tsx)
- [(admin)/products/import/[jobId]/page.tsx](../../apps/admin/app/(admin)/products/import/[jobId]/page.tsx)
- [(admin)/products/import/page.tsx](../../apps/admin/app/(admin)/products/import/page.tsx)
- [(admin)/products/new/page.tsx](../../apps/admin/app/(admin)/products/new/page.tsx)
- [(admin)/products/page.tsx](../../apps/admin/app/(admin)/products/page.tsx)
- [(admin)/settings/account/page.tsx](../../apps/admin/app/(admin)/settings/account/page.tsx)
- [(admin)/settings/arbitrage/page.tsx](../../apps/admin/app/(admin)/settings/arbitrage/page.tsx)
- [(admin)/settings/attestation/page.tsx](../../apps/admin/app/(admin)/settings/attestation/page.tsx)
- [(admin)/settings/audit-logs/page.tsx](../../apps/admin/app/(admin)/settings/audit-logs/page.tsx)
- [(admin)/settings/billing/cancel/page.tsx](../../apps/admin/app/(admin)/settings/billing/cancel/page.tsx)
- [(admin)/settings/billing/page.tsx](../../apps/admin/app/(admin)/settings/billing/page.tsx)
- [(admin)/settings/billing/plan-change/page.tsx](../../apps/admin/app/(admin)/settings/billing/plan-change/page.tsx)
- [(admin)/settings/billing/pro-app-purchase/credentials/page.tsx](../../apps/admin/app/(admin)/settings/billing/pro-app-purchase/credentials/page.tsx)
- [(admin)/settings/billing/pro-app-purchase/page.tsx](../../apps/admin/app/(admin)/settings/billing/pro-app-purchase/page.tsx)
- [(admin)/settings/billing/pro-contact/page.tsx](../../apps/admin/app/(admin)/settings/billing/pro-contact/page.tsx)
- [(admin)/settings/domains/page.tsx](../../apps/admin/app/(admin)/settings/domains/page.tsx)
- [(admin)/settings/general/page.tsx](../../apps/admin/app/(admin)/settings/general/page.tsx)
- [(admin)/settings/notifications/page.tsx](../../apps/admin/app/(admin)/settings/notifications/page.tsx)
- [(admin)/settings/page.tsx](../../apps/admin/app/(admin)/settings/page.tsx)
- [(admin)/settings/pages/[id]/page.tsx](../../apps/admin/app/(admin)/settings/pages/[id]/page.tsx)
- [(admin)/settings/pages/page.tsx](../../apps/admin/app/(admin)/settings/pages/page.tsx)
- [(admin)/settings/payments/page.tsx](../../apps/admin/app/(admin)/settings/payments/page.tsx)
- [(admin)/settings/security/page.tsx](../../apps/admin/app/(admin)/settings/security/page.tsx)
- [(admin)/settings/shipping/page.tsx](../../apps/admin/app/(admin)/settings/shipping/page.tsx)
- [(admin)/settings/stores/page.tsx](../../apps/admin/app/(admin)/settings/stores/page.tsx)
- [(admin)/settings/subscription/page.tsx](../../apps/admin/app/(admin)/settings/subscription/page.tsx)
- [(admin)/settings/tax/page.tsx](../../apps/admin/app/(admin)/settings/tax/page.tsx)
- [(admin)/settings/tax-id/page.tsx](../../apps/admin/app/(admin)/settings/tax-id/page.tsx)
- [(admin)/settings/team/page.tsx](../../apps/admin/app/(admin)/settings/team/page.tsx)
- [(admin)/settings/themes/page.tsx](../../apps/admin/app/(admin)/settings/themes/page.tsx)
- [(admin)/stores/close-before-downgrade/page.tsx](../../apps/admin/app/(admin)/stores/close-before-downgrade/page.tsx)
- [(admin)/support/audit-log/page.tsx](../../apps/admin/app/(admin)/support/audit-log/page.tsx)
- [(admin)/support/help/[slug]/page.tsx](../../apps/admin/app/(admin)/support/help/[slug]/page.tsx)
- [(admin)/support/help/page.tsx](../../apps/admin/app/(admin)/support/help/page.tsx)
- [(admin)/support/live-chat/page.tsx](../../apps/admin/app/(admin)/support/live-chat/page.tsx)
- [(admin)/support/page.tsx](../../apps/admin/app/(admin)/support/page.tsx)
- [(admin)/support/platform/[id]/page.tsx](../../apps/admin/app/(admin)/support/platform/[id]/page.tsx)
- [(admin)/support/platform/page.tsx](../../apps/admin/app/(admin)/support/platform/page.tsx)
- [(admin)/support/tickets/[id]/page.tsx](../../apps/admin/app/(admin)/support/tickets/[id]/page.tsx)
- [(admin)/support/tickets/new/page.tsx](../../apps/admin/app/(admin)/support/tickets/new/page.tsx)
- [(admin)/support/tickets/page.tsx](../../apps/admin/app/(admin)/support/tickets/page.tsx)
- [accept-invite/page.tsx](../../apps/admin/app/accept-invite/page.tsx)
- [cli/login/page.tsx](../../apps/admin/app/cli/login/page.tsx)
- [forgot-password/page.tsx](../../apps/admin/app/forgot-password/page.tsx)
- [login/page.tsx](../../apps/admin/app/login/page.tsx)
- [page.tsx](../../apps/admin/app/page.tsx)
- [pick-tenant/page.tsx](../../apps/admin/app/pick-tenant/page.tsx)
- [pricing/page.tsx](../../apps/admin/app/pricing/page.tsx)
- [reset-password/page.tsx](../../apps/admin/app/reset-password/page.tsx)

## Admin Next.js API routes

These paths use browser-session authentication and are not interchangeable with the Go bearer endpoints.

- [/api/admin/otto/accept-next/route.ts](../../apps/admin/app/api/admin/otto/accept-next/route.ts)
- [/api/admin/otto/audit/route.ts](../../apps/admin/app/api/admin/otto/audit/route.ts)
- [/api/admin/otto/conversations/[id]/accept/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/accept/route.ts)
- [/api/admin/otto/conversations/[id]/audit/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/audit/route.ts)
- [/api/admin/otto/conversations/[id]/close/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/close/route.ts)
- [/api/admin/otto/conversations/[id]/messages/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/messages/route.ts)
- [/api/admin/otto/conversations/[id]/reopen/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/reopen/route.ts)
- [/api/admin/otto/conversations/[id]/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/route.ts)
- [/api/admin/otto/conversations/[id]/ws-ticket/route.ts](../../apps/admin/app/api/admin/otto/conversations/[id]/ws-ticket/route.ts)
- [/api/admin/otto/conversations/route.ts](../../apps/admin/app/api/admin/otto/conversations/route.ts)
- [/api/admin/otto/me/availability/route.ts](../../apps/admin/app/api/admin/otto/me/availability/route.ts)
- [/api/admin/otto/ws-ticket/route.ts](../../apps/admin/app/api/admin/otto/ws-ticket/route.ts)
- [/api/admin/stores/[storeId]/analytics/[tab]/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/analytics/[tab]/route.ts)
- [/api/admin/stores/[storeId]/app-credentials/apple/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/app-credentials/apple/route.ts)
- [/api/admin/stores/[storeId]/app-credentials/google/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/app-credentials/google/route.ts)
- [/api/admin/stores/[storeId]/arbitrage-appeal/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/arbitrage-appeal/route.ts)
- [/api/admin/stores/[storeId]/branding/upload-url/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/branding/upload-url/route.ts)
- [/api/admin/stores/[storeId]/close/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/close/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/invoice/email/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/invoice/email/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/invoice/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/invoice/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/receipt/email/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/receipt/email/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/receipt/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/receipt/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/label/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/label/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/pickup/schedule/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/pickup/schedule/route.ts)
- [/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/status/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/orders/[id]/shipments/[shipmentId]/status/route.ts)
- [/api/admin/stores/[storeId]/products/[productId]/media/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/products/[productId]/media/route.ts)
- [/api/admin/stores/[storeId]/products/[productId]/media/upload-url/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/products/[productId]/media/upload-url/route.ts)
- [/api/admin/stores/[storeId]/products/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/products/route.ts)
- [/api/admin/stores/[storeId]/returns/[id]/approve/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/returns/[id]/approve/route.ts)
- [/api/admin/stores/[storeId]/returns/[id]/pickup/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/returns/[id]/pickup/route.ts)
- [/api/admin/stores/[storeId]/returns/[id]/reject/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/returns/[id]/reject/route.ts)
- [/api/admin/stores/[storeId]/returns/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/returns/route.ts)
- [/api/admin/stores/[storeId]/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/route.ts)
- [/api/admin/stores/[storeId]/setup-progress/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/setup-progress/route.ts)
- [/api/admin/stores/[storeId]/setup-progress/stream/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/setup-progress/stream/route.ts)
- [/api/admin/stores/[storeId]/subscription/add-on/white-label-app/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/add-on/white-label-app/route.ts)
- [/api/admin/stores/[storeId]/subscription/bootstrap/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/bootstrap/route.ts)
- [/api/admin/stores/[storeId]/subscription/cancel/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/cancel/route.ts)
- [/api/admin/stores/[storeId]/subscription/change-plan/preflight/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/change-plan/preflight/route.ts)
- [/api/admin/stores/[storeId]/subscription/change-plan/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/change-plan/route.ts)
- [/api/admin/stores/[storeId]/subscription/complete-action/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/complete-action/route.ts)
- [/api/admin/stores/[storeId]/subscription/downgrade-preflight/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/downgrade-preflight/route.ts)
- [/api/admin/stores/[storeId]/subscription/invoices/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/invoices/route.ts)
- [/api/admin/stores/[storeId]/subscription/portal/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/portal/route.ts)
- [/api/admin/stores/[storeId]/subscription/pro-contact/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/pro-contact/route.ts)
- [/api/admin/stores/[storeId]/subscription/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/subscription/route.ts)
- [/api/admin/stores/[storeId]/tax/submit/route.ts](../../apps/admin/app/api/admin/stores/[storeId]/tax/submit/route.ts)
- [/api/admin/stores/route.ts](../../apps/admin/app/api/admin/stores/route.ts)
- [/api/health/route.ts](../../apps/admin/app/api/health/route.ts)
- [/api/locations/autocomplete/route.ts](../../apps/admin/app/api/locations/autocomplete/route.ts)
- [/api/locations/countries/[code]/states/route.ts](../../apps/admin/app/api/locations/countries/[code]/states/route.ts)
- [/api/locations/countries/route.ts](../../apps/admin/app/api/locations/countries/route.ts)
- [/api/marketing/campaigns/[id]/delete/route.ts](../../apps/admin/app/api/marketing/campaigns/[id]/delete/route.ts)
- [/api/marketing/campaigns/[id]/pause/route.ts](../../apps/admin/app/api/marketing/campaigns/[id]/pause/route.ts)
- [/api/marketing/campaigns/[id]/resume/route.ts](../../apps/admin/app/api/marketing/campaigns/[id]/resume/route.ts)
- [/api/marketing/campaigns/[id]/schedule/route.ts](../../apps/admin/app/api/marketing/campaigns/[id]/schedule/route.ts)
- [/api/marketing/campaigns/[id]/send/route.ts](../../apps/admin/app/api/marketing/campaigns/[id]/send/route.ts)
- [/api/marketing/campaigns/route.ts](../../apps/admin/app/api/marketing/campaigns/route.ts)
- [/api/marketing/gift-cards/route.ts](../../apps/admin/app/api/marketing/gift-cards/route.ts)
- [/api/marketing/segments/[id]/route.ts](../../apps/admin/app/api/marketing/segments/[id]/route.ts)
- [/api/marketing/segments/route.ts](../../apps/admin/app/api/marketing/segments/route.ts)
- [/api/notifications/read-all/route.ts](../../apps/admin/app/api/notifications/read-all/route.ts)
- [/api/notifications/route.ts](../../apps/admin/app/api/notifications/route.ts)
- [/api/notifications/unread-count/route.ts](../../apps/admin/app/api/notifications/unread-count/route.ts)
- [/api/otto-platform/[...path]/route.ts](../../apps/admin/app/api/otto-platform/[...path]/route.ts)
- [/api/platform-announcements/route.ts](../../apps/admin/app/api/platform-announcements/route.ts)
- [/api/products/csv-imports/[jobId]/errors.csv/route.ts](../../apps/admin/app/api/products/csv-imports/[jobId]/errors.csv/route.ts)
- [/api/products/csv-imports/[jobId]/route.ts](../../apps/admin/app/api/products/csv-imports/[jobId]/route.ts)
- [/api/products/csv-imports/route.ts](../../apps/admin/app/api/products/csv-imports/route.ts)

## Admin server actions and API clients

Named exported functions are indexed below; arrow exports and framework-generated action IDs are not parsed. These are source functions, not extra public REST endpoints. Review these adapters as well as route files when implementing a UI task.

- [apps/admin/app/(admin)/customers/[id]/actions.ts](../../apps/admin/app/(admin)/customers/[id]/actions.ts): updateTagsAction, updateNotesAction, blockCustomerAction, unblockCustomerAction
- [apps/admin/app/(admin)/customers/reviews/actions.ts](../../apps/admin/app/(admin)/customers/reviews/actions.ts): approveReviewAction, rejectReviewAction, toggleFeaturedAction, replyToReviewAction
- [apps/admin/app/(admin)/orders/[id]/actions.ts](../../apps/admin/app/(admin)/orders/[id]/actions.ts): confirmOrderAction, fulfillOrderAction, cancelOrderAction, refundOrderAction
- [apps/admin/app/(admin)/orders/[id]/document-actions.ts](../../apps/admin/app/(admin)/orders/[id]/document-actions.ts): resendDocumentEmail
- [apps/admin/app/(admin)/orders/[id]/shipping-actions.ts](../../apps/admin/app/(admin)/orders/[id]/shipping-actions.ts): getShipmentAction, createShipmentAction, updateShipmentStatusAction, emailShipmentLabelAction, refreshShipmentTrackingAction, schedulePickupAction, cancelShipmentAction, deleteShipmentAction
- [apps/admin/app/(admin)/products/actions.ts](../../apps/admin/app/(admin)/products/actions.ts): createProductAction, updateProductAction, deleteProductAction, copyProductAction, bulkArchiveAction, bulkUnarchiveAction, bulkPublishAction, bulkUnpublishAction, bulkDeleteAction, bulkAssignCategoryAction
- [apps/admin/app/(admin)/products/category-actions.ts](../../apps/admin/app/(admin)/products/category-actions.ts): createCategoryInline, setCategoryFeatured
- [apps/admin/app/(admin)/products/import/actions.ts](../../apps/admin/app/(admin)/products/import/actions.ts): submitCsvImportAction, cancelCsvImportAction
- [apps/admin/app/(admin)/settings/actions.ts](../../apps/admin/app/(admin)/settings/actions.ts): updateProfile, createAvatarUploadURL, enrollMFA, confirmMFA, disableMFAAction, revokeSessionAction, deleteAccountAction, deleteTenantAccountAction, validateDomainAction, addDomainAction, removeDomainAction, refreshDomainStatusAction, verifyDomainAction, createCheckout, createPortal, markNotificationReadAction, markAllNotificationsReadAction, updateNotificationPreferencesAction, exportAuditCSV
- [apps/admin/app/(admin)/settings/general/actions.ts](../../apps/admin/app/(admin)/settings/general/actions.ts): updateGeneralSettings
- [apps/admin/app/(admin)/settings/pages/actions.ts](../../apps/admin/app/(admin)/settings/pages/actions.ts): createPageAction, updatePageAction, deletePageAction, createDraftPageAndRedirect
- [apps/admin/app/(admin)/settings/payments/actions.ts](../../apps/admin/app/(admin)/settings/payments/actions.ts): savePaymentConfig, removePaymentConfig, testPayment
- [apps/admin/app/(admin)/settings/security/actions.ts](../../apps/admin/app/(admin)/settings/security/actions.ts): refreshProvidersAction
- [apps/admin/app/(admin)/settings/shipping/actions.ts](../../apps/admin/app/(admin)/settings/shipping/actions.ts): saveShippingConfig, removeShippingConfig
- [apps/admin/app/(admin)/settings/stores/actions.ts](../../apps/admin/app/(admin)/settings/stores/actions.ts): checkStoreSlug, createNewStore, switchToStore
- [apps/admin/app/(admin)/settings/tax/actions.ts](../../apps/admin/app/(admin)/settings/tax/actions.ts): saveTaxJarConfig
- [apps/admin/app/(admin)/settings/team/actions.ts](../../apps/admin/app/(admin)/settings/team/actions.ts): inviteTeammate, changeMemberRole, revokeInvite
- [apps/admin/app/(admin)/settings/themes/actions.ts](../../apps/admin/app/(admin)/settings/themes/actions.ts): updateStorefrontTheme, updateBrandingAction
- [apps/admin/app/(admin)/support/actions.ts](../../apps/admin/app/(admin)/support/actions.ts): createTicketAction, replyToTicketAction, updateTicketStatusAction
- [apps/admin/app/(admin)/support/platform/[id]/actions.ts](../../apps/admin/app/(admin)/support/platform/[id]/actions.ts): replyToPlatformTicketAction
- [apps/admin/app/(admin)/support/platform/actions.ts](../../apps/admin/app/(admin)/support/platform/actions.ts): filePlatformTicketAction
- [apps/admin/app/accept-invite/actions.ts](../../apps/admin/app/accept-invite/actions.ts): acceptInvite
- [apps/admin/app/cli/login/actions.ts](../../apps/admin/app/cli/login/actions.ts): approveCLIConnection
- [apps/admin/app/forgot-password/actions.ts](../../apps/admin/app/forgot-password/actions.ts): requestPasswordResetAction
- [apps/admin/app/login/actions.ts](../../apps/admin/app/login/actions.ts): signIn, confirmMFALogin, confirmEmailLogin
- [apps/admin/app/pick-tenant/actions.ts](../../apps/admin/app/pick-tenant/actions.ts): switchToTenant
- [apps/admin/app/reset-password/actions.ts](../../apps/admin/app/reset-password/actions.ts): confirmPasswordResetAction
- [apps/admin/lib/api/campaigns-api.ts](../../apps/admin/lib/api/campaigns-api.ts): listCampaigns, getCampaign, createCampaign, updateCampaign, deleteCampaign, sendCampaign, scheduleCampaign, pauseCampaign, resumeCampaign, listSegments, createSegment, getSegment, updateSegment, deleteSegment
- [apps/admin/lib/api/client.ts](../../apps/admin/lib/api/client.ts): registerSubscriptionInactiveHandler, createApiClient
- [apps/admin/lib/api/coupons-api.ts](../../apps/admin/lib/api/coupons-api.ts): listCoupons, getCoupon, createCoupon, patchCoupon, deleteCoupon
- [apps/admin/lib/api/csvImports.ts](../../apps/admin/lib/api/csvImports.ts): submitCsvImport, listCsvImports, getCsvImportStatus, cancelCsvImport, downloadErrorCsv, exportProductsCsv
- [apps/admin/lib/api/loyalty-api.ts](../../apps/admin/lib/api/loyalty-api.ts): getLoyaltyProgram, updateLoyaltyProgram, getLoyaltyMembers, getLoyaltyMember, adjustPoints, getLoyaltyReferrals
- [apps/admin/lib/api/marketplace-api.ts](../../apps/admin/lib/api/marketplace-api.ts): listProducts, getProduct, createProduct, updateProduct, deleteProduct, listCategories, createCategory, updateCategory, requestMediaUploadUrl, requestBrandingUploadUrl, finalizeMedia, updateMedia, deleteMedia, recropMedia, listMyStores, copyProduct, bulkProductAction, listPages, getPage, createPage, updatePage, deletePage, listOrders, getOrder, confirmOrder, fulfillOrder, cancelOrder, refundOrder, listGiftCards, getGiftCard, listCustomers, getCustomer, updateCustomerTags, updateCustomerNotes, blockCustomer, unblockCustomer, issueGiftCard, fetchDashboard, fetchSalesMetrics, fetchOrdersMetrics, fetchCustomersMetrics, fetchReviewsMetrics, listTickets, getTicket, createTicket, replyToTicket, updateTicketStatus, getBranding, updateBranding, listReviews, approveReview, rejectReview, getReview, setReviewFeatured, replyToReview, listReturns, getReturn, approveReturn, rejectReturn, setReturnPickup
- [apps/admin/lib/api/order-doc-api.ts](../../apps/admin/lib/api/order-doc-api.ts): sendOrderDocumentEmail
- [apps/admin/lib/api/platform-api.ts](../../apps/admin/lib/api/platform-api.ts): fetchTenant, listStoresByTenant, fetchStore, createStore, updateStore, listMemberTenants, fetchTenantMe, createInvitation, listPendingInvitations, listTeamMembers, updateMemberRole, revokeInvitation, deleteTenantAccount, verifyInvitationToken, acceptInvitation, getTenantByOwner, requestPasswordReset, confirmPasswordReset, listCountries, listStatesByCountry, listCurrencies, listTimezones, isStoreSlugAvailable
- [apps/admin/lib/api/server/platformInternal.ts](../../apps/admin/lib/api/server/platformInternal.ts): platformInternalHeaders, platformInternalFetch
- [apps/admin/lib/api/server/proxyAdminApi.ts](../../apps/admin/lib/api/server/proxyAdminApi.ts): proxyAdminApi
- [apps/admin/lib/api/settings-api.ts](../../apps/admin/lib/api/settings-api.ts): getSupportedProviders, listPaymentConfigs, upsertPaymentConfig, deletePaymentConfig, testPaymentConnection, listShippingConfigs, upsertShippingConfig, deleteShippingConfig, getTaxConfig, upsertTaxJarConfig
- [apps/admin/lib/api/settings-tier2-api.ts](../../apps/admin/lib/api/settings-tier2-api.ts): getAccountProfile, updateAccountProfile, createAvatarUploadURL, listAccountSessions, enableMFA, verifyMFA, disableMFA, revokeSession, deleteAccount, listDomains, validateDomain, addDomain, removeDomain, verifyDomain, refreshDomainStatus, getSubscription, createCheckoutSession, createPortalSession, listAuditLogs, exportAuditLogsCSV, listNotifications, getUnreadCount, markNotificationRead, markAllNotificationsRead, getNotificationPreferences, updateNotificationPreferences
- [apps/admin/lib/api/shipping-api.ts](../../apps/admin/lib/api/shipping-api.ts): getOrderShipment, createShipment, updateShipmentStatus, downloadShipmentLabel, emailShipmentLabel, refreshShipmentTracking, cancelShipment, schedulePickup, deleteShipment
- [apps/admin/lib/api/subscription/appCredentials.ts](../../apps/admin/lib/api/subscription/appCredentials.ts): uploadAppleCredentials, uploadGoogleCredentials
- [apps/admin/lib/api/subscription/arbitrage.ts](../../apps/admin/lib/api/subscription/arbitrage.ts): submitArbitrageAppeal
- [apps/admin/lib/api/subscription/attestation.ts](../../apps/admin/lib/api/subscription/attestation.ts): signAttestation
- [apps/admin/lib/api/subscription/billing.ts](../../apps/admin/lib/api/subscription/billing.ts): getSubscription, bootstrapSubscription, listInvoices, openPortal
- [apps/admin/lib/api/subscription/cancellation.ts](../../apps/admin/lib/api/subscription/cancellation.ts): submitCancellation, revertCancellation
- [apps/admin/lib/api/subscription/dunning.ts](../../apps/admin/lib/api/subscription/dunning.ts): getCompleteActionUrl
- [apps/admin/lib/api/subscription/hooks/useAppCredentials.ts](../../apps/admin/lib/api/subscription/hooks/useAppCredentials.ts): useUploadAppleCredentials, useUploadGoogleCredentials
- [apps/admin/lib/api/subscription/hooks/useArbitrage.ts](../../apps/admin/lib/api/subscription/hooks/useArbitrage.ts): useArbitrageFlag, useSubmitArbitrageAppeal
- [apps/admin/lib/api/subscription/hooks/useAttestation.ts](../../apps/admin/lib/api/subscription/hooks/useAttestation.ts): useAttestation, useSignAttestation
- [apps/admin/lib/api/subscription/hooks/useBilling.ts](../../apps/admin/lib/api/subscription/hooks/useBilling.ts): useCurrentPlan, useBootstrapSubscription, useInvoices, useOpenPortal
- [apps/admin/lib/api/subscription/hooks/useCancellation.ts](../../apps/admin/lib/api/subscription/hooks/useCancellation.ts): useSubmitCancellation, useRevertCancellation
- [apps/admin/lib/api/subscription/hooks/useDunning.ts](../../apps/admin/lib/api/subscription/hooks/useDunning.ts): usePastDueState, usePaymentActionRequiredState, useCompleteActionUrl
- [apps/admin/lib/api/subscription/hooks/usePlanChange.ts](../../apps/admin/lib/api/subscription/hooks/usePlanChange.ts): useProrationPreview, useApplyPlanChange
- [apps/admin/lib/api/subscription/hooks/usePricing.ts](../../apps/admin/lib/api/subscription/hooks/usePricing.ts): usePricing
- [apps/admin/lib/api/subscription/hooks/useProApp.ts](../../apps/admin/lib/api/subscription/hooks/useProApp.ts): usePurchaseProApp
- [apps/admin/lib/api/subscription/hooks/useProContact.ts](../../apps/admin/lib/api/subscription/hooks/useProContact.ts): useSubmitProContact
- [apps/admin/lib/api/subscription/hooks/useStoreDowngrade.ts](../../apps/admin/lib/api/subscription/hooks/useStoreDowngrade.ts): useDowngradeBlockList, useCloseStore, useDeleteStore
- [apps/admin/lib/api/subscription/hooks/useTaxId.ts](../../apps/admin/lib/api/subscription/hooks/useTaxId.ts): useTaxIdStatus, useSubmitTaxId
- [apps/admin/lib/api/subscription/hooks/useTrial.ts](../../apps/admin/lib/api/subscription/hooks/useTrial.ts): deriveTrialStatus, useTrialStatus
- [apps/admin/lib/api/subscription/planChange.ts](../../apps/admin/lib/api/subscription/planChange.ts): getProrationPreview, applyPlanChange
- [apps/admin/lib/api/subscription/pricing-fallback.ts](../../apps/admin/lib/api/subscription/pricing-fallback.ts): 
- [apps/admin/lib/api/subscription/pricing.ts](../../apps/admin/lib/api/subscription/pricing.ts): getPricing
- [apps/admin/lib/api/subscription/proApp.ts](../../apps/admin/lib/api/subscription/proApp.ts): purchaseProApp
- [apps/admin/lib/api/subscription/proContact.ts](../../apps/admin/lib/api/subscription/proContact.ts): submitProContact
- [apps/admin/lib/api/subscription/schemas/appCredentials.ts](../../apps/admin/lib/api/subscription/schemas/appCredentials.ts): 
- [apps/admin/lib/api/subscription/schemas/arbitrage.ts](../../apps/admin/lib/api/subscription/schemas/arbitrage.ts): 
- [apps/admin/lib/api/subscription/schemas/attestation.ts](../../apps/admin/lib/api/subscription/schemas/attestation.ts): 
- [apps/admin/lib/api/subscription/schemas/billing.ts](../../apps/admin/lib/api/subscription/schemas/billing.ts): featureLimit, featureEnabled, featureUnlimited, minPlanForFeature, toCurrentPlan
- [apps/admin/lib/api/subscription/schemas/cancellation.ts](../../apps/admin/lib/api/subscription/schemas/cancellation.ts): 
- [apps/admin/lib/api/subscription/schemas/dunning.ts](../../apps/admin/lib/api/subscription/schemas/dunning.ts): 
- [apps/admin/lib/api/subscription/schemas/plan.ts](../../apps/admin/lib/api/subscription/schemas/plan.ts): 
- [apps/admin/lib/api/subscription/schemas/planChange.ts](../../apps/admin/lib/api/subscription/schemas/planChange.ts): isImmediateChange, isBlockingDecision
- [apps/admin/lib/api/subscription/schemas/proApp.ts](../../apps/admin/lib/api/subscription/schemas/proApp.ts): 
- [apps/admin/lib/api/subscription/schemas/proContact.ts](../../apps/admin/lib/api/subscription/schemas/proContact.ts): 
- [apps/admin/lib/api/subscription/schemas/stores.ts](../../apps/admin/lib/api/subscription/schemas/stores.ts): 
- [apps/admin/lib/api/subscription/schemas/taxId.ts](../../apps/admin/lib/api/subscription/schemas/taxId.ts): 
- [apps/admin/lib/api/subscription/stores.ts](../../apps/admin/lib/api/subscription/stores.ts): getDowngradeBlockList, closeStore, deleteStore
- [apps/admin/lib/api/subscription/taxId.ts](../../apps/admin/lib/api/subscription/taxId.ts): submitTaxId
- [apps/admin/lib/api/tesserix.ts](../../apps/admin/lib/api/tesserix.ts): filePlatformTicket, listMyPlatformTickets, getMyPlatformTicket, replyToPlatformTicket, listActivePlatformAnnouncements
