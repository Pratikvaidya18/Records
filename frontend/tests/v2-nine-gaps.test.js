// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Team gaps, nine items (Records Product requirements 9 Dec 2026, defaults
// D1–D12 approved by Pratik). Synthetic data only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';
import {rightsMessage, RIGHT_PHRASES} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const BASE = ['workspace.read', 'organization.read', 'location.read', 'context.set'];
const me = (caps, role = 'company_user') => ({me: {workspace: 'company', role, role_label: role, capabilities: [...BASE, ...caps], location_ids: []}});
const tenants = canCreate => ({
  'GET /tenants': () => ok(200, {items: [{org_id: 'org-1', name: 'Synthetic Group', role: 'company_user', role_label: 'Company user', current: true, home: true, billing_mode: 'tenant', companies: 1, last_used_at: null}],
    can_create: canCreate, note: ''}),
});

// Item 1 — group creation
test('item 1: disabled Create button names the right, not the wrong roles', async () => {
  const {w} = await mountAt('/records/workspace/groups', {routes: tenants(false), ...me([])});
  await settle();
  const b = w.find('[data-test=create-group-disabled]');
  expect(b.exists()).toBe(true);
  expect(b.attributes('title')).toBe('Your role does not include the right to create a group. Ask an administrator to add it under Access.');
  expect(w.html()).not.toContain('Only group or company administrators');
});

test('item 1: create form shows the name hint and the switch note', async () => {
  const {w} = await mountAt('/records/workspace/groups/new', {routes: tenants(true), ...me(['tenant.create'], 'company_admin')});
  await settle();
  expect(w.find('[data-test=group-name-hint]').text()).toBe('Up to 160 characters. You cannot reuse the name of another group you belong to.');
  expect(w.find('[data-test=group-switch-note]').text()).toBe('You will be switched into the new group and join it as group administrator.');
});

test('items 1 and 6: a 403 names the right in plain words; unknown keys keep the key', () => {
  const msg = cap => rightsMessage(403, {code: 'forbidden', capability: cap, error: 'your role does not allow this action'});
  expect(msg('tenant.create')).toBe('Your role does not include the right to create a group. Ask an administrator to add it under Access.');
  expect(msg('location.manage')).toContain('the right to add or change locations.');
  expect(msg('organization.manage')).toContain('the right to manage companies.');
  expect(msg('client.manage')).toContain('the right to manage clients.');
  expect(msg('source.write')).toContain('the right to upload data.');
  expect(msg('mapping.write')).toContain('the right to map columns.');
  expect(msg('layout.write')).toContain('the right to edit register layouts.');
  expect(msg('billing.manage')).toContain('(billing.manage)');
  expect(Object.keys(RIGHT_PHRASES)).toHaveLength(7);
});
