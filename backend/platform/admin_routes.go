// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Routes of the administration area (phase 2, workstream E): ADM01 CMS,
// ADM02 pricing, ADM04 audit/privacy/retention/support access, ADM05
// operations, plus the platform billing view behind ADM03.

import (
	"net/http"
	"sort"
	"sync"
)

// adminRuntime is the Server's administration state that is not stored.
type adminRuntime struct {
	auditOnce sync.Once
	audit     *auditLog
	sweepMu   sync.Mutex
	quit      chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup
	payments  PaymentProvider // nil: online payment not configured
}

func (s *Server) registerAdminRoutes(rt *router) {
	// ADM01 CMS and product labels
	rt.add("GET", "/content", false, s.handlePublicContent)
	rt.addCap("GET", "/admin/content/schema", "content.read", s.handleContentSchema)
	s.configRoutes(rt, "/admin/content", "content.read", "content.write", cmsContentKind)
	// ADM02 pricing and entitlements
	rt.addCap("GET", "/admin/pricing/impact", "pricing.read", s.handlePricingImpact)
	s.configRoutes(rt, "/admin/pricing", "pricing.read", "pricing.write", pricingKind)
	// ADM03 platform billing (TEST MODE orders across orgs, read-only)
	rt.addCap("GET", "/admin/billing/orders", "billing.manage_platform", s.handleAdminOrders)
	// ADM04 audit log
	rt.addCap("GET", "/audit", "audit.read", s.handleAuditList)
	rt.addCap("GET", "/audit/export.csv", "audit.read", s.handleAuditExport)
	rt.addCap("GET", "/audit/verify", "audit.read", s.handleAuditVerify)
	// ADM04 support access grants
	rt.addCap("GET", "/support/grants", "support.grant", s.handleListGrants)
	rt.addCap("POST", "/support/grants", "support.grant", s.handleCreateGrant)
	rt.addCap("POST", "/support/grants/{id}/revoke", "support.grant", s.handleRevokeGrant)
	rt.addCap("GET", "/support/access", "support.access", s.handleSupportAccess)
	// per-client register branding (system administrator only): K watermark on/off
	rt.addCap("GET", "/admin/branding", "branding.manage", s.handleAdminBranding)
	rt.addCap("GET", "/admin/orgs/{id}/branding", "branding.manage", s.handleAdminOrgBranding)
	rt.addCap("PUT", "/admin/orgs/{id}/branding", "branding.manage", s.handlePutOrgBranding)
	// Admin Settings: session-cookie flags (system administrator only)
	rt.addCap("GET", "/admin/security-settings", "security.manage", s.handleGetSecuritySettings)
	rt.addCap("PUT", "/admin/security-settings", "security.manage", s.handlePutSecuritySettings)
	s.registerDPDPRoutes(rt) // DPDP policy and data subject requests (dpdp.go)
	// ADM04 privacy, retention and legal hold
	rt.addCap("GET", "/privacy", "privacy.manage", s.handlePrivacy)
	rt.addCap("PUT", "/privacy/retention", "privacy.manage", s.handlePutRetention)
	rt.addCap("GET", "/privacy/retention/dry-run", "privacy.manage", s.handleRetentionDryRun)
	rt.addCap("POST", "/privacy/export", "privacy.manage", s.handlePrivacyExport)
	rt.addCap("POST", "/privacy/delete-requests", "privacy.manage", s.handleCreateDeleteRequest)
	rt.addCap("POST", "/privacy/delete-requests/{id}/cancel", "privacy.manage", s.handleCancelDeleteRequest)
	rt.addCap("GET", "/admin/privacy", "privacy.manage", s.handleAdminPrivacy)
	rt.addCap("POST", "/admin/privacy/orgs/{id}/hold", "privacy.manage", s.handleAdminHold)
	rt.addCap("POST", "/admin/privacy/sweep", "privacy.manage", s.handleAdminSweep)
	// ADM05 processing operations
	rt.addCap("GET", "/admin/operations", "operations.read", s.handleOperations)
	rt.addCap("POST", "/admin/operations/bundles/{id}/retry", "operations.manage", s.handleOpsRetryBundle)
	rt.addCap("POST", "/admin/operations/bundles/{id}/cancel", "operations.manage", s.handleOpsCancelBundle)
	rt.addCap("POST", "/admin/operations/notice-packs/{id}/cancel", "operations.manage", s.handleOpsCancelNoticePack)
	rt.addCap("POST", "/admin/operations/intake", "operations.manage", s.handleOpsIntake)

	// owner sitemap: notifications, activity, credits and billing (CL-*)
	rt.addCap("GET", "/notifications", "workspace.read", s.handleNotifications)
	rt.addCap("POST", "/notifications/read", "notifications.ack", s.handleNotificationsRead)
	rt.addCap("GET", "/activity", "activity.read", s.handleActivity)
	rt.addCap("GET", "/billing/wallet", "billing.read", s.handleWallet)
	rt.addCap("POST", "/billing/credits/estimate", "output.create", s.handleCreditEstimate)
	rt.addCap("GET", "/billing/usage", "billing.read", s.handleUsage)
	rt.addCap("POST", "/billing/credits/quote", "billing.manage", s.handleCreditQuote)
	rt.addCap("POST", "/billing/credits/checkout", "billing.manage", s.handleCreditCheckout)
	rt.addCap("GET", "/billing/invoices", "billing.read", s.handleInvoices)
	rt.addCap("GET", "/billing/invoices/{id}/{doc}", "billing.read", s.handleInvoicePDF)
	rt.addCap("GET", "/billing/settings", "billing.read", s.handleGetBillingSettings)
	rt.addCap("PUT", "/billing/settings", "billing.manage", s.handlePutBillingSettings)
	rt.addCap("GET", "/billing/queries", "billing.read", s.handleListBillingQueries)
	rt.addCap("POST", "/billing/queries", "billing.manage", s.handleCreateBillingQuery)
	// plan checkout quote shown before purchase (admin_plan_quote.go)
	rt.addCap("POST", "/checkout/quote", "billing.manage", s.handleCheckoutQuote)
	// online payment (admin_payments.go)
	rt.addCap("GET", "/billing/payments/config", "billing.read", s.handlePaymentConfig)
	rt.addCap("POST", "/billing/payments/orders", "billing.manage", s.handleCreatePaymentOrder)
	rt.addCap("POST", "/billing/payments/plan-orders", "billing.manage", s.handleCreatePlanPaymentOrder)
	rt.addCap("POST", "/billing/payments/verify", "billing.manage", s.handleVerifyPayment)
	rt.addCap("POST", "/billing/payments/bank-transfer", "billing.manage", s.handleBankTransferInvoice)
	rt.addCap("GET", "/billing/payments/collection-account", "billing.read", s.handleGetCollectionAccount)
	rt.addCap("PUT", "/admin/billing/collection-account", "billing.manage_platform", s.handlePutCollectionAccount)
	rt.addCap("POST", "/billing/payments/remittance", "billing.manage", s.handleAdviseRemittance)
	rt.addCap("POST", "/admin/billing/remittances/{id}/decide", "billing.manage_platform", s.handleDecideRemittance)
	rt.add("POST", "/billing/payments/razorpay/webhook", false, s.handleRazorpayWebhook)
	rt.addCap("GET", "/admin/billing/unpaid", "billing.manage_platform", s.handleUnpaidInvoices)
	rt.addCap("POST", "/admin/billing/invoices/{id}/record-payment", "billing.manage_platform", s.handleRecordBankPayment)
	// owner sitemap: admin console (ADM-*)
	rt.addCap("GET", "/admin/dashboard", "admin.dashboard", s.handleAdminDashboard)
	rt.addCap("GET", "/admin/changes", "changelog.read", s.handleChangeLog)
	rt.addCap("GET", "/admin/invoices/next-number", "billing.manage_platform", s.handleInvoiceNumberPreview)
	s.configRoutes(rt, "/admin/invoices", "billing.manage_platform", "billing.manage_platform", invoiceKind)

	s.startSweeper()
}

// GET /admin/billing/orders — every org's TEST-MODE orders (no payment data
// exists: no real payment is ever taken).
func (s *Server) handleAdminOrders(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, o := range orgs {
		os, err := s.repo.ListOrders(o.ID)
		if err != nil {
			return repoErr(err)
		}
		for _, x := range os {
			out = append(out, map[string]any{"org_id": o.ID, "org_name": o.Name, "invoice_number": x.InvoiceNumber, "plan_id": x.PlanID, "tier": x.Tier,
				"months": x.Months, "headcount": x.Headcount, "unit_price": x.UnitPrice, "amount": x.Amount, "status": x.Status, "test_mode": x.TestMode,
				"created_at": x.CreatedAt})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["invoice_number"].(string) > out[j]["invoice_number"].(string) })
	writeJSON(w, http.StatusOK, map[string]any{"orders": out, "test_mode": true, "payments": s.paymentsMode()})
	return nil
}
