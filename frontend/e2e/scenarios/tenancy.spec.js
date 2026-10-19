// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-160..SC-166: tenant isolation. A second organisation can neither
// read nor change the first one's bundles, datasets, returns, notices, MySpace
// conversation or members: every direct id answers 404 and no list leaks them.
import { test, expect } from '@playwright/test'
import { newOrg, addMember, makeBundle, waitJob, signedInContext } from './lib.js'

test.setTimeout(300_000)

let a, b, A = {}
test.beforeAll(async ({ playwright }) => {
  const mk = async () => newOrg(await playwright.request.newContext({ baseURL: test.info().project.use.baseURL }), { who: 'tenant', demo: true, plan: 'basic' })
  a = await mk()
  b = await mk()
  const locs = await a.api.locations()
  A.loc = locs.find(l => l.name === 'Pune plant').id
  A.ds = a.dataset.id
  A.bundle = (await makeBundle(a.api, { dataset_id: A.ds, period_from: '2026-09', period_to: '2026-09', location_ids: [A.loc], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })).id
  A.ret = (await a.api.get('/returns?from=2026-09&to=2026-09')).body.items.find(i => i.origin === 'sourced_rule' && i.act_code === 'pf' && i.location_id === A.loc).id
  expect((await a.api.post(`/returns/${A.ret}/status`, { status: 'filed', reference: 'SYN-A-ONLY' })).status).toBe(200)
  expect((await a.api.post(`/returns/${A.ret}/generate`, {})).status).toBe(200)
  const pk = await a.api.post('/notices/packs', { location_ids: [A.loc], languages: ['en'] })
  A.pack = pk.body.id
  await waitJob(a.api, '/notices/packs/' + A.pack)
  expect((await a.api.post('/myspace/messages', { role: 'user', text: 'Organisation A private question', source: 'typed' })).status).toBe(201)
  await addMember(a.api, 'preparer')
  A.member = (await a.api.get('/members')).body.items.find(m => m.role === 'preparer').id
})

test('SC-160 bundles: another organisation gets 404 for the bundle, its ZIP and its item PDFs; lists do not include it', async () => {
  for (const p of [`/bundles/${A.bundle}`, `/bundles/${A.bundle}/download.zip`, `/bundles/${A.bundle}/items/1.pdf`]) expect((await b.api.get(p)).status, p).toBe(404)
  const list = (await b.api.get('/bundles')).body
  expect(JSON.stringify(list)).not.toContain(A.bundle)
})

test('SC-161 datasets and locations: 404 by id, and A\'s dataset cannot be validated or bundled from B', async () => {
  expect((await b.api.get(`/datasets/${A.ds}`)).status).toBe(404)
  expect((await b.api.get(`/locations/${A.loc}`)).status).toBe(404)
  expect((await b.api.put(`/locations/${A.loc}`, { name: 'Hijack', state: 'Goa', city: 'Panaji', establishment_types: ['shop'] })).status).toBe(404)
  expect((await b.api.del(`/locations/${A.loc}`)).status).toBe(404)
  expect((await b.api.post('/validations', { dataset_id: A.ds, periods: ['2026-09'], tier: 'free' })).status).toBe(404)
  const bundle = await b.api.post('/bundles', { dataset_id: A.ds, period_from: '2026-09', period_to: '2026-09', location_ids: [A.loc] })
  expect([404, 422]).toContain(bundle.status)
  expect(JSON.stringify((await b.api.get('/datasets')).body)).not.toContain(A.ds)
  expect((await a.api.get(`/locations/${A.loc}`)).body.name).toBe('Pune plant')
})

test('SC-162 returns: A\'s item cannot be marked, generated or downloaded by B, and B\'s calendar has its own ids', async () => {
  expect((await b.api.post(`/returns/${A.ret}/status`, { status: 'due' })).status).toBe(404)
  expect((await b.api.post(`/returns/${A.ret}/generate`, {})).status).toBe(404)
  expect((await b.api.get(`/returns/${A.ret}/generation`)).status).toBe(404)
  const gen = (await a.api.get(`/returns/${A.ret}/generation`)).body
  expect((await b.api.get(gen.files[0].download_url.replace('/api/v2', ''))).status).toBe(404)
  const theirs = (await b.api.get('/returns?from=2026-09&to=2026-09')).body
  expect(JSON.stringify(theirs)).not.toContain(A.ret)
  expect(JSON.stringify(theirs)).not.toContain('SYN-A-ONLY')
})

test('SC-163 notices: A\'s pack, its files and A\'s notice data are 404 for B; B cannot include A\'s location in a pack', async () => {
  for (const p of [`/notices/packs/${A.pack}`, `/notices/packs/${A.pack}/download.zip`, `/notices/packs/${A.pack}/files/1`, `/locations/${A.loc}/notice-data`]) expect((await b.api.get(p)).status, p).toBe(404)
  expect((await b.api.put(`/locations/${A.loc}/notice-data`, { fields: {}, lists: {} })).status).toBe(404)
  const r = await b.api.post('/notices/packs', { location_ids: [A.loc] })
  expect(r.status).toBe(422)
  expect(JSON.stringify((await b.api.get('/notices/packs')).body)).not.toContain(A.pack)
})

test('SC-164 MySpace: each organisation\'s conversation is its own; clearing B\'s does not touch A\'s', async () => {
  const conv = (await b.api.get('/myspace/conversation')).body
  expect(JSON.stringify(conv)).not.toContain('Organisation A private question')
  expect((await b.api.del('/myspace/conversation')).status).toBe(204)
  expect(JSON.stringify((await a.api.get('/myspace/conversation')).body)).toContain('Organisation A private question')
})

test('SC-165 members: B cannot list, change or remove A\'s people (404)', async () => {
  expect(JSON.stringify((await b.api.get('/members')).body)).not.toContain(A.member)
  expect((await b.api.patch(`/members/${A.member}`, { role: 'auditor' })).status).toBe(404)
  expect((await b.api.del(`/members/${A.member}`)).status).toBe(404)
  expect((await a.api.get('/members')).body.items.find(m => m.id === A.member).role).toBe('preparer')
})

test('SC-166 in the browser, B opening A\'s dataset and notice data links sees "not found", never A\'s data', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, b.email)
  await page.goto(`/records/workspace/data?dataset=${A.ds}`)
  await expect(page.getByRole('alert')).toContainText(/Not found|not found/)
  await expect(page.getByText('KD0')).toHaveCount(0)
  await page.goto(`/records/workspace/locations/${A.loc}/notice-data`)
  await expect(page.getByRole('alert')).toContainText(/not found/i)
  await ctx.close()
})
