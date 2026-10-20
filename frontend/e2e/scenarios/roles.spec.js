// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-140..SC-152: roles. Each persona sees exactly its MENU_CONFIG
// menu filtered by the capabilities the server grants; forbidden actions are
// hidden and refused by the API (403); a location user is limited to its
// locations across data, bundles, returns and notices; the auditor is read-only.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, addMember, signedInContext, Api, makeBundle, PASSWORD, repoRoot } from './lib.js'

test.setTimeout(300_000)

const MENU = JSON.parse(fs.readFileSync(path.join(repoRoot, 'docs', 'design', 'Records_UI_UX', 'MENU_CONFIG.json'), 'utf8'))
const SCREENS = Object.fromEntries(MENU.screens.map(s => [s.id, s]))
const MENUS = Object.fromEntries(MENU.menus.map(m => [m.id, m]))

let o, adminCaps, members = {}, L
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'roles', demo: true, plan: 'basic' })
  adminCaps = new Set((await o.api.me()).capabilities)
  L = Object.fromEntries((await o.api.locations()).map(l => [l.name, l]))
  for (const role of ['preparer', 'reviewer', 'auditor', 'company_user']) members[role] = await addMember(o.api, role)
  members.location_user = await addMember(o.api, 'location_user', { locationIds: [L['Bengaluru HQ office'].id] })
  members.company_admin = o.email
})

/** The menu a user must see: MySpace + the workspace menu, screens whose server-known required capabilities are all granted. */
function expectedMenu(me) {
  const caps = new Set(me.capabilities)
  const known = new Set([...adminCaps, ...caps])
  const groups = [...MENUS.myspace.groups, ...(MENUS[me.workspace] || MENUS.company).groups]
  const must = [], mustNot = [], all = []
  for (const g of groups) for (const id of g.screenIds) {
    all.push(id)
    const req = (SCREENS[id].requiredCapabilities || []).filter(c => known.has(c))
    if (req.every(c => caps.has(c))) must.push(id); else mustNot.push(id)
  }
  return { must, mustNot, all }
}

async function menuOf(page) {
  await page.goto('/myspace/records')
  const nav = page.locator('nav[aria-label=Workspace]')
  await expect(nav).toBeVisible()
  return nav.locator('[data-nav]').evaluateAll(els => els.map(e => e.getAttribute('data-nav')))
}

for (const [id, role] of [['SC-140', 'company_admin'], ['SC-141', 'preparer'], ['SC-142', 'reviewer'], ['SC-143', 'auditor'], ['SC-144', 'location_user'], ['SC-145', 'company_user']]) {
  test(`${id} ${role} sees exactly its MENU_CONFIG menu for the capabilities the server grants`, async ({ browser }) => {
    const { ctx, page, api } = await signedInContext(browser, members[role])
    const me = await api.me()
    expect(me.role).toBe(role)
    // Screens added by later workstreams (notifications, employee documents,
    // year-end, ...) are appended to the MENU_CONFIG groups by design; the
    // MENU_CONFIG screens themselves must match the capabilities exactly.
    const { must, mustNot, all } = expectedMenu(me)
    const shown = (await menuOf(page)).filter(s => all.includes(s))
    expect(shown, 'menu order follows MENU_CONFIG').toEqual(all.filter(s => shown.includes(s)))
    for (const s of must) expect(shown, `${role} must see ${s}`).toContain(s)
    for (const s of mustNot) expect(shown, `${role} must not see ${s} (needs ${SCREENS[s].requiredCapabilities.join(', ')})`).not.toContain(s)
    await ctx.close()
  })
}

test('SC-146 the seeded demo personas each see their own menu (read-only check)', async ({ browser }) => {
  for (const who of ['admin', 'preparer', 'reviewer', 'auditor', 'location']) {
    const { ctx, page, api } = await signedInContext(browser, `${who}.demo@records.example`)
    const me = await api.me()
    const shown = await menuOf(page)
    const { must, mustNot } = expectedMenu(me)
    for (const s of must) expect(shown, `${who}.demo must see ${s}`).toContain(s)
    for (const s of mustNot) expect(shown, `${who}.demo must not see ${s}`).not.toContain(s)
    await ctx.close()
  }
})

// [method, path, body, capability] — paths filled per test
const MUTATIONS = (x) => [
  ['POST', '/locations', { name: 'Forbidden site', state: 'Goa', city: 'Panaji', establishment_types: ['shop'] }, 'location.manage'],
  ['PUT', `/locations/${x.blr}/notice-data`, { fields: {}, lists: {} }, 'location.manage'],
  ['POST', '/members', { email: 'x.' + Date.now() + '@example.test', name: 'X', role: 'preparer', initial_password: PASSWORD }, 'access.manage'],
  ['POST', '/checkout', { plan_id: 'basic', tier: 'basic', months: 1 }, 'billing.manage'],
  ['POST', '/datasets/sample', { template: 'demo' }, 'source.write'],
  ['POST', '/validations', { dataset_id: x.ds, periods: ['2026-09'], tier: 'free' }, 'validation.run'],
  ['POST', '/bundles', { dataset_id: x.ds, period_from: '2026-09', period_to: '2026-09', location_ids: [x.blr], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] }, 'output.create'],
  ['POST', '/notices/packs', { location_ids: [x.blr], languages: ['en'] }, 'output.create'],
  ['POST', `/returns/${x.ret}/status`, { status: 'prepared' }, 'return.write'],
  ['POST', `/returns/${x.ret}/generate`, {}, 'output.create'],
]

test('SC-147 every mutation a role lacks is refused by the API with 403 and the capability; granted ones succeed', async ({ playwright }) => {
  const ret = (await o.api.get('/returns?from=2026-09&to=2026-09')).body.items.find(i => i.origin === 'sourced_rule' && i.act_code === 'pf' && i.location_id === L['Bengaluru HQ office'].id)
  const x = { blr: L['Bengaluru HQ office'].id, ds: o.dataset.id, ret: ret.id }
  for (const role of ['preparer', 'reviewer', 'auditor', 'company_user', 'location_user']) {
    const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
    const api = new Api(req)
    await api.login(members[role])
    const caps = new Set((await api.me()).capabilities)
    for (const [method, p, body, cap] of MUTATIONS(x)) {
      if (role === 'location_user' && p === '/datasets/sample') continue // refused as out of scope, checked in SC-148
      const r = await api.call(method, p, { data: body })
      if (caps.has(cap)) expect(r.status, `${role} ${method} ${p} is allowed (${cap})`).toBeLessThan(400)
      else {
        expect(r.status, `${role} ${method} ${p} needs ${cap}: ${JSON.stringify(r.body)}`).toBe(403)
        expect(r.body.capability).toBe(cap)
      }
    }
    await req.dispose()
  }
})

test('SC-148 location user: only Bengaluru exists across locations, data, bundles, returns and notices', async ({ browser }) => {
  const all = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  const mine = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [L['Bengaluru HQ office'].id], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  const { ctx, page, api } = await signedInContext(browser, members.location_user)
  const blr = L['Bengaluru HQ office'].id, pune = L['Pune plant'].id
  expect((await api.locations()).map(l => l.name)).toEqual(['Bengaluru HQ office'])
  expect((await api.get(`/locations/${pune}`)).status).toBe(404)
  const ds = (await api.get(`/datasets/${o.dataset.id}`)).body
  expect(new Set(ds.employees.map(e => e.location_id))).toEqual(new Set([blr]))
  expect(new Set(ds.months.map(m => m.location_id))).toEqual(new Set([blr]))
  expect((await api.get(`/bundles/${all.id}`)).status).toBe(404)
  expect((await api.get(`/bundles/${all.id}/download.zip`)).status).toBe(404)
  expect((await api.get(`/bundles/${mine.id}`)).status).toBe(200)
  const ids = (await api.get('/bundles')).body.bundles?.map(b => b.id) ?? (await api.get('/bundles')).body.map(b => b.id)
  expect(ids).toContain(mine.id)
  expect(ids).not.toContain(all.id)
  const rets = (await api.get('/returns?from=2026-08&to=2026-10')).body.items
  expect(rets.length).toBeGreaterThan(0)
  for (const r of rets) expect(r.location_id).toBe(blr)
  const otherRet = (await o.api.get('/returns?from=2026-09&to=2026-09')).body.items.find(i => i.location_id === pune && i.origin === 'sourced_rule')
  expect((await api.post(`/returns/${otherRet.id}/status`, { status: 'prepared' })).status).toBe(404)
  expect((await api.get(`/locations/${pune}/notice-data`)).status).toBe(404)
  const pk = await api.post('/notices/packs', { location_ids: [pune] })
  expect(pk.status).toBe(403)
  expect(pk.body.code).toBe('out_of_scope')
  expect((await api.post('/datasets/sample', { template: 'demo' })).status).toBe(403)
  const v = await api.post('/validations', { dataset_id: o.dataset.id, periods: ['2026-09'], tier: 'free', location_ids: [pune] })
  expect([403, 404]).toContain(v.status)
  // the UI shows the same scope
  await page.goto('/records/workspace/locations')
  await expect(page.getByText('Bengaluru HQ office').first()).toBeVisible()
  await expect(page.getByText('Pune plant')).toHaveCount(0)
  await page.goto('/records/workspace/returns/reminders')
  await expect(page.locator('li[data-return]').first()).toBeVisible()
  for (const t of await page.locator('li[data-return]').allInnerTexts()) expect(t).toContain('Bengaluru HQ office')
  await ctx.close()
})

test('SC-149 auditor: read-only everywhere — actions are hidden or disabled in the pages, reads work', async ({ browser }) => {
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [L['Pune plant'].id], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  expect((await o.api.get(`/bundles/${b.id}/download.zip`)).status).toBe(200) // charged once by the admin
  const { ctx, page, api } = await signedInContext(browser, members.auditor)
  expect((await api.get(`/bundles/${b.id}/download.zip`)).status).toBe(200)
  await page.goto('/records/workspace/data')
  await expect(page.getByRole('button', { name: 'Upload and check' })).toBeDisabled()
  await page.goto('/records/workspace/runs/new/documents')
  await expect(page.getByRole('button', { name: 'Generate bundle' })).toBeDisabled()
  await page.goto('/records/workspace/inspection-packs/new')
  await page.getByRole('checkbox', { name: 'Notices for Pune plant' }).check()
  await expect(page.getByRole('button', { name: 'Generate notices pack' })).toBeDisabled()
  await expect(page.getByText('Your role can view and download notices packs but not generate them.')).toBeVisible()
  await page.goto('/records/workspace/returns/reminders')
  await expect(page.locator('li[data-return]').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Mark as filed' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Generate file/ })).toHaveCount(0)
  await page.goto(`/records/workspace/locations/${L['Pune plant'].id}/notice-data`)
  await expect(page.getByText('Read only: changing notice data needs an administrator (location.manage).')).toBeVisible()
  await page.goto('/records/workspace/access')
  await expect(page.getByRole('button', { name: 'Add a person' })).toHaveCount(0)
  await page.goto('/records/workspace/locations')
  await expect(page.getByRole('button', { name: 'Add location' })).toHaveCount(0)
  await ctx.close()
})

test('SC-150 a read-only role cannot spend the trial: an uncharged bundle download is refused (403)', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const t = await newOrg(req, { who: 'rotrial', demo: true })
  const aud = await addMember(t.api, 'auditor')
  const loc = (await t.api.locations())[0].id
  const b = await makeBundle(t.api, { dataset_id: t.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  const r2 = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const a = new Api(r2)
  await a.login(aud)
  const r = await a.get(`/bundles/${b.id}/download.zip`)
  expect(r.status).toBe(403)
  expect((await t.api.me()).subscription.trial_bundles_left).toBe(3)
  await req.dispose(); await r2.dispose()
})

test('SC-151 people and access: role change, location scoping and the last-admin guard', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/access')
  const addr = members.company_user
  await page.getByRole('combobox', { name: 'Role of ' + addr }).selectOption('reviewer')
  await expect.poll(async () => (await o.api.get('/members')).body.items.find(m => m.email === addr).role).toBe('reviewer')
  const me = (await o.api.me()).user.id
  const r = await o.api.patch(`/members/${me}`, { role: 'preparer' })
  expect([403, 409]).toContain(r.status)
  expect((await o.api.del(`/members/${me}`)).status).toBe(409)
  const bad = await o.api.post('/members', { email: 'lu.' + Date.now() + '@example.test', name: 'LU', role: 'location_user', location_ids: [], initial_password: PASSWORD })
  expect(bad.status).toBe(400)
  expect(bad.body.code).toBe('invalid_location_ids')
  await page.getByRole('button', { name: 'Add a person' }).click()
  const form = page.getByRole('form', { name: 'Add a person' })
  await form.locator('#mb-role').selectOption('location_user')
  await expect(form.getByRole('group', { name: 'Locations this person may see' }).first()).toBeVisible()
  await ctx.close()
})
