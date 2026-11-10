// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream E screen registry: route name (screen id) → [component, props].
// Root.vue spreads it into its PAGES table.
import AdminContent from './AdminContent.vue';
import AdminPricing from './AdminPricing.vue';
import AdminSecurity from './AdminSecurity.vue';
import AdminOperations from './AdminOperations.vue';
import AdminDashboard from './AdminDashboard.vue';
import AdminChanges from './AdminChanges.vue';
import AdminInvoices from './AdminInvoices.vue';
import Notifications from './Notifications.vue';
import Letters from './Letters.vue';
import Activity from './Activity.vue';
import BillingPlan from './BillingPlan.vue';
import BillingWallet from './BillingWallet.vue';
import BillingUsage from './BillingUsage.vue';
import BillingCheckout from './BillingCheckout.vue';
import BillingInvoices from './BillingInvoices.vue';
import BillingSettings from './BillingSettings.vue';
import Outbox from './Outbox.vue';
import AccountSecurity from './AccountSecurity.vue';

export const ADMIN_PAGES = {
  ADM01: [AdminContent], ADM02: [AdminPricing, {section: 'plans'}], ADM04: [AdminSecurity], ADM05: [AdminOperations],
  'ADM-PRC-02': [AdminPricing, {section: 'credits'}], 'ADM-PRC-03': [AdminPricing, {section: 'consumption'}],
  'ADM-DASH-01': [AdminDashboard], 'ADM-AUD-01': [AdminChanges], 'ADM-INV-01': [AdminInvoices],
  'CL-NTF-01': [Notifications], 'CL-MAIL-01': [Letters], 'CL-ACT-01': [Activity],
  'CL-BILL-01': [BillingPlan], 'CL-BILL-02': [BillingWallet], 'CL-BILL-03': [BillingUsage], 'CL-BILL-04': [BillingCheckout],
  'CL-BILL-05': [BillingInvoices, {view: 'invoices'}], 'CL-BILL-06': [BillingInvoices, {view: 'payments'}], 'CL-BILL-07': [BillingSettings],
  'CL-OUTBOX-01': [Outbox], 'CL-SEC-01': [AccountSecurity],
};
