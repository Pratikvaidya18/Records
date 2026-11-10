// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream E (phase 2): administration screens and the owner-sitemap
// screens E builds (docs/project/SITEMAP_CROSSWALK.md). nav.js merges these
// into SCREENS, IMPLEMENTATION and the sidebar; Root.vue maps them to pages
// (pages/admin/index.js). Hiding an item is never the control: the API
// enforces every capability.

const s = (id, title, route, caps, goal) => ({id, title, proposedRoute: route, requiredCapabilities: caps, goal,
  scopePolicy: 'server_verified_tenant_membership_and_resource_scope', source: 'owner-sitemap'});

/** Owner-sitemap screens built by E (not in MENU_CONFIG). */
export const E_SCREENS = Object.fromEntries([
  s('DL-01', 'Download centre', '/records/workspace/download-centre', ['repository.read'], 'Bulk registers by period, act and location, as a ZIP with an index.'),
  s('CL-NTF-01', 'Notifications', '/records/workspace/notifications', ['workspace.read'], 'System, operations and billing alerts for your organisation.'),
  s('CL-MAIL-01', 'Letters', '/records/workspace/alerts/letters', ['alerts.configure'], 'Edit the welcome, want-of-documents, chaser and reminder letters for this organisation.'),
  s('CL-OUTBOX-01', 'Outbox', '/records/workspace/alerts/outbox', ['alerts.outbox'], 'Every email and WhatsApp message Records prepared, and whether it was sent. Run reminders and repeat chasers now.'),
  s('CL-SEC-01', 'Sign-in security', '/records/workspace/account/security', ['mfa.manage'], 'Turn the authenticator code on or off for your own sign-in.'),
  s('OPS-CC-01', 'Ops control centre', '/records/workspace/ops', ['service.read'], 'Clients that granted Karma access: onboarding, scope, mapping, data, validation, risk, returns and billing queues.'),
  s('CL-ACT-01', 'Activity log', '/records/workspace/activity', ['activity.read'], 'Who did what, in plain words, from the tamper-evident audit trail.'),
  s('CL-BILL-01', 'Plan and subscription', '/records/workspace/billing/plan', ['billing.read'], 'Your credits plan, included credits, limits and term. TEST MODE only.'),
  s('CL-BILL-02', 'Credits wallet', '/records/workspace/billing/wallet', ['billing.read'], 'Credits available, reserved and included this month. Credits deduct only on successful generation.'),
  s('CL-BILL-03', 'Usage and consumption', '/records/workspace/billing/usage', ['billing.read'], 'Every credit reserved, deducted, released, refunded or purchased, per register pack.'),
  s('CL-BILL-04', 'Checkout', '/records/workspace/billing/checkout', ['billing.manage'], 'Buy credits or a credits plan in TEST MODE: no real payment is taken.'),
  s('CL-BILL-05', 'Invoices and GST', '/records/workspace/billing/invoices', ['billing.read'], 'TEST-MODE invoices with the GST breakup; download the invoice or the receipt.'),
  s('CL-BILL-06', 'Payment status and receipts', '/records/workspace/billing/payments', ['billing.read'], 'The status of every TEST-MODE payment and its receipt.'),
  s('CL-BILL-07', 'Billing settings', '/records/workspace/billing/settings', ['billing.read'], 'Legal name, GSTIN, billing address, contacts, purchase orders and cost centres.'),
  s('ADM-DASH-01', 'Admin dashboard', '/records/workspace/admin/dashboard', ['admin.dashboard'], 'Library coverage, missing templates, pending releases and platform health.'),
  s('ADM-AUD-01', 'Change log', '/records/workspace/admin/changes', ['changelog.read'], 'Who changed which configuration, with rollback that publishes a new version.'),
  s('ADM-PRC-02', 'Credit packs (SKUs)', '/records/workspace/admin/pricing/credits', ['pricing.read'], 'Credit packs and credits plans offered at checkout.'),
  s('ADM-PRC-03', 'Credit consumption rules', '/records/workspace/admin/pricing/consumption', ['pricing.read'], 'Credits per register, Act multipliers, per-format weights and return credits.'),
  s('ADM-INV-01', 'Invoice configuration', '/records/workspace/admin/invoices', ['billing.manage_platform'], 'Seller details, GST rate and invoice numbering for TEST-MODE invoices.'),
].map(x => [x.id, x]));

/** Capabilities E's server routes enforce (nav.js KNOWN_CAPS). */
export const E_CAPS = ['content.read', 'content.write', 'pricing.read', 'pricing.write', 'audit.read', 'privacy.manage', 'support.grant', 'support.access',
  'operations.read', 'operations.manage', 'billing.manage_platform', 'activity.read', 'notifications.ack', 'admin.dashboard', 'changelog.read',
  'mfa.manage', 'service.read'];

/** What E built: all live. ADM02 is the owner's ADM-PRC-01 (plans config). */
export const E_IMPLEMENTATION = {ADM01: 'live', ADM02: 'live', ADM04: 'live', ADM05: 'live', ...Object.fromEntries(Object.keys(E_SCREENS).map(id => [id, 'live']))};

/** Extra sidebar items per menu id and group id (appended after MENU_CONFIG's). */
export const E_MENU = {
  myspace: {myspace: ['CL-NTF-01', 'CL-ACT-01', 'DL-01', 'CL-SEC-01']},
  company: {organization: ['ADM04', 'CL-MAIL-01', 'CL-OUTBOX-01'], commercial: ['CL-BILL-02', 'CL-BILL-05']},
  // KAR01 and OPS-CC-01 need service.read: the vertical head and the system
  // administrator see them on the desk; a consultant administrator does not.
  consultant: {work: ['KAR01', 'OPS-CC-01'], setup: ['ADM04', 'CL-MAIL-01', 'CL-OUTBOX-01'], account: ['CL-BILL-02', 'CL-BILL-05']},
  contractor: {setup: ['ADM04', 'CL-MAIL-01', 'CL-OUTBOX-01'], account: ['CL-BILL-02', 'CL-BILL-05']},
  karma: {service: ['OPS-CC-01']},
  administration: {commercial: ['ADM-PRC-02', 'ADM-PRC-03', 'ADM-INV-01'], platform: ['ADM-DASH-01', 'ADM-AUD-01', 'KAR01', 'OPS-CC-01']},
};

/** Billing area tabs (CL-BILL-01..07 and the tier plans of ADM03). */
export const BILLING_TABS = [
  ['ADM03', 'Validation plans', '/records/workspace/billing'],
  ['CL-BILL-01', 'Credits plan', '/records/workspace/billing/plan'],
  ['CL-BILL-02', 'Wallet', '/records/workspace/billing/wallet'],
  ['CL-BILL-03', 'Usage', '/records/workspace/billing/usage'],
  ['CL-BILL-04', 'Checkout', '/records/workspace/billing/checkout'],
  ['CL-BILL-05', 'Invoices and GST', '/records/workspace/billing/invoices'],
  ['CL-BILL-06', 'Payments', '/records/workspace/billing/payments'],
  ['CL-BILL-07', 'Settings', '/records/workspace/billing/settings'],
];

/** Pricing area tabs (ADM-PRC-01..03). */
export const PRICING_TABS = [
  ['ADM02', 'Plans', '/records/workspace/admin/pricing'],
  ['ADM-PRC-02', 'Credit packs and plans', '/records/workspace/admin/pricing/credits'],
  ['ADM-PRC-03', 'Consumption rules', '/records/workspace/admin/pricing/consumption'],
];
