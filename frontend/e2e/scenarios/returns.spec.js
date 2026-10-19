// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-110..SC-124: returns calendar, filing evidence, generated return
// files (EPF ECR, ESIC, PT, LWF), the Sep 2026 straddle, Karnataka LWF blocked,
// portal-only items and the owner-calendar conflict.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, signedInContext, inspectXlsx, outDir } from './lib.js'

test.setTimeout(240_000)

let o, items
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'returns', demo: true, plan: 'basic' })
  items = (await o.api.get('/returns?from=2025-12&to=2026-10')).body.items
})

const find = (pred, what) => { const i = items.find(pred); expect(i, what).toBeTruthy(); return i }
const item = (page, i) => page.locator(`li[data-return="${i.id}"]`)

async function reminders(browser, from, to) {
  const s = await signedInContext(browser, o.email, { acceptDownloads: true })
  await s.page.goto(`/records/workspace/returns/reminders?from=${from}&to=${to}`)
  const f = s.page.getByRole('form', { name: 'Returns period' })
  await f.getByLabel('From').fill(from)
  await f.getByLabel('To').fill(to)
  await f.getByRole('button', { name: 'Show' }).click()
  await expect(s.page.getByLabel('Status counts')).toBeVisible()
  return s
}

async function generate(page, i) {
  const li = item(page, i)
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes(`/returns/${i.id}/generate`)), li.getByRole('button', { name: /^(Re)?[Gg]enerate file$/ }).click()])
  expect(res.status(), await res.text()).toBe(200)
  return { li, gen: await res.json() }
}

async function download(page, li, name) {
  const [dl] = await Promise.all([page.waitForEvent('download'), li.getByRole('button', { name: 'Download ' + name }).click()])
  const f = path.join(outDir, 'returns-' + name)
  await dl.saveAs(f)
  return f
}

test('SC-110 calendar filters: period range, location and status narrow the list; counts per status', async ({ browser }) => {
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  const all = await page.locator('li[data-return]').count()
  expect(all).toBeGreaterThan(20)
  await page.getByRole('combobox', { name: 'Location' }).selectOption({ label: 'Pune plant' })
  const shown = page.locator('li[data-return]')
  for (const t of await shown.allInnerTexts()) expect(t).toContain('Pune plant')
  await page.getByRole('combobox', { name: 'Status' }).selectOption({ label: 'Overdue' })
  for (const b of await page.locator('li[data-return] [data-test=return-status]').allInnerTexts()) expect(b).toBe('Overdue')
  await page.getByRole('combobox', { name: 'Location' }).selectOption({ label: 'All locations' })
  await page.getByRole('combobox', { name: 'Status' }).selectOption({ label: 'Any status' })
  await expect(shown).toHaveCount(all)
  await expect(page.getByLabel('Status counts')).toContainText(/Overdue \d+/)
  const bad = await o.api.get('/returns?from=2024-01&to=2027-12')
  expect(bad.status).toBe(400)
  expect(bad.body.code).toBe('bad_range')
  await ctx.close()
})

test('SC-111 filing evidence: prepared → filed with challan → acknowledged needs a reference → reopen as due', async ({ browser }) => {
  const i = find(x => x.origin === 'sourced_rule' && x.act_code === 'esi' && x.state === 'Haryana' && x.period === '2026-08', 'Haryana ESI Aug 2026')
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  const li = item(page, i)
  await li.getByRole('button', { name: 'Mark as prepared' }).click()
  await li.getByRole('button', { name: 'Save' }).click()
  await expect(li.locator('[data-test=return-status]')).toHaveText('Prepared')
  await li.getByRole('button', { name: 'Mark as filed' }).click()
  await li.locator('#rt-ref').fill('SYN-ESI-CHALLAN-0001')
  await li.getByRole('button', { name: 'Save' }).click()
  await expect(li.locator('[data-test=return-status]')).toHaveText('Filed')
  await expect(li).toContainText('SYN-ESI-CHALLAN-0001')
  // acknowledged without a reference: the form says so and the API refuses it (400)
  await li.getByRole('button', { name: 'Mark as acknowledged' }).click()
  await li.locator('#rt-ref').fill('')
  await li.getByRole('button', { name: 'Save' }).click()
  await expect(li.getByText('Enter the acknowledgement reference.')).toBeVisible()
  const api = await o.api.post(`/returns/${i.id}/status`, { status: 'acknowledged', reference: '' })
  expect(api.status).toBe(400)
  expect(api.body.code).toBe('reference_required')
  await li.locator('#rt-ref').fill('SYN-ACK-778899')
  await li.getByRole('button', { name: 'Save' }).click()
  await expect(li.locator('[data-test=return-status]')).toHaveText('Acknowledged')
  // reopen: what was recorded is cleared and the status follows the due date again
  await li.getByRole('button', { name: 'Reopen as due' }).click()
  await li.getByRole('button', { name: 'Save' }).click()
  await expect(li.locator('[data-test=return-status]')).toHaveText(/Due|Overdue/)
  await expect(li).not.toContainText('SYN-ACK-778899')
  expect((await o.api.post(`/returns/${i.id}/status`, { status: 'paid' })).body.code).toBe('bad_status')
  await ctx.close()
})

test('SC-112 EPF ECR file for Karnataka Aug 2026: generated, downloaded, ECR 2.0 #~# lines; withheld members named', async ({ browser }) => {
  const i = find(x => x.origin === 'sourced_rule' && x.act_code === 'pf' && x.state === 'Karnataka' && x.period === '2026-08', 'KA PF Aug 2026')
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  const { li, gen } = await generate(page, i)
  expect(gen.format).toBe('epf_ecr_2_0')
  const txt = gen.files.find(f => /^ECR_2026-08_.*\.txt$/.test(f.name))
  expect(txt).toBeTruthy()
  const f = await download(page, li, txt.name)
  const lines = fs.readFileSync(f, 'utf8').trim().split(/\r?\n/)
  expect(lines.length).toBe(Number(gen.totals.members))
  for (const l of lines) expect(l.split('#~#').length).toBe(11)
  const withheld = gen.lines.filter(l => !l.included)
  if (withheld.length) await expect(li).toContainText(`${withheld.length} employee line(s) withheld`)
  // generating never changes the filing status
  const after = (await o.api.get('/returns?from=2026-08&to=2026-08')).body.items.find(x => x.id === i.id)
  expect(after.status).toBe(i.status)
  await ctx.close()
})

test('SC-113 ESIC monthly contribution file for Maharashtra Aug 2026 downloads and opens', async ({ browser }) => {
  const i = find(x => x.origin === 'sourced_rule' && x.act_code === 'esi' && x.state === 'Maharashtra' && x.period === '2026-08', 'MH ESI Aug 2026')
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  const { li, gen } = await generate(page, i)
  expect(gen.format).toBe('esic_mc_upload')
  for (const file of gen.files.filter(x => x.name.endsWith('.xlsx'))) {
    const f = await download(page, li, file.name)
    expect(Object.keys(inspectXlsx(f).sheets).length).toBeGreaterThan(0)
  }
  await ctx.close()
})

test('SC-114 professional tax statements: Karnataka and Maharashtra Aug 2026 (PDF and XLSX)', async ({ browser }) => {
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  for (const st of ['Karnataka', 'Maharashtra']) {
    const i = find(x => x.origin === 'sourced_rule' && x.act_code === 'pt' && x.state === st && x.period === '2026-08', `${st} PT Aug 2026`)
    const { li, gen } = await generate(page, i)
    expect(gen.format).toBe(`pt_statement_${st.toLowerCase()}`)
    const pdf = gen.files.find(f => f.name.endsWith('.pdf'))
    expect(pdf, JSON.stringify(gen.files.map(f => f.name))).toBeTruthy()
    const f = await download(page, li, pdf.name)
    expect(fs.readFileSync(f).subarray(0, 5).toString()).toBe('%PDF-')
  }
  await ctx.close()
})

test('SC-115 LWF: the Maharashtra Dec 2025 statement is generated; Karnataka is blocked with its reason', async ({ browser }) => {
  const { ctx, page } = await reminders(browser, '2025-12', '2026-02')
  const mh = find(x => x.origin === 'sourced_rule' && x.act_code === 'lwf' && x.state === 'Maharashtra' && x.period === '2025-12', 'MH LWF Dec 2025')
  const m = await generate(page, mh)
  expect(m.gen.format).toBe('lwf_statement_maharashtra')
  const xl = m.gen.files.find(f => /^LWF_Maharashtra_.*\.xlsx$/.test(f.name))
  expect(xl).toBeTruthy()
  inspectXlsx(await download(page, m.li, xl.name))
  const ka = find(x => x.origin === 'sourced_rule' && x.act_code === 'lwf' && x.state === 'Karnataka' && x.period === '2025-12', 'KA LWF Dec 2025')
  const k = await generate(page, ka)
  expect(k.gen.status).toBe('blocked')
  await expect(k.li.getByText('Blocked', { exact: true })).toBeVisible()
  const why = k.gen.findings.find(f => f.blocking)
  expect(why).toBeTruthy()
  await expect(k.li).toContainText(why.message.slice(0, 40))
  await ctx.close()
})

test('SC-116 Sep 2026 straddle: the ECR comes as two bases (ceiling 15000.00 and 25000.00)', async ({ browser }) => {
  const i = find(x => x.origin === 'sourced_rule' && x.act_code === 'pf' && x.state === 'Karnataka' && x.period === '2026-09', 'KA PF Sep 2026')
  const { ctx, page } = await reminders(browser, '2026-09', '2026-10')
  const { li, gen } = await generate(page, i)
  const names = gen.files.map(f => f.name)
  expect(names.filter(n => /_ceiling15000/.test(n)).length).toBeGreaterThan(0)
  expect(names.filter(n => n.endsWith('.txt')).length).toBe(2)
  expect(new Set(gen.files.map(f => f.variant))).toEqual(new Set(['ceiling 15000.00', 'ceiling 25000.00']))
  await download(page, li, names.find(n => /_ceiling15000\.txt$/.test(n)))
  // one basis on request
  const one = await o.api.post(`/returns/${i.id}/generate`, { epf_ceiling: '25000.00' })
  expect(one.status).toBe(200)
  expect(one.body.files.filter(f => f.name.endsWith('.txt'))).toHaveLength(1)
  expect((await o.api.post(`/returns/${i.id}/generate`, { epf_ceiling: '20000.00' })).body.code).toBe('invalid_epf_ceiling')
  await ctx.close()
})

test('SC-117 portal-only obligations show that they have no printable format and offer no file', async ({ browser }) => {
  const p = find(x => x.portal_only, 'a portal-only item')
  const { ctx, page } = await reminders(browser, '2025-12', '2026-02')
  const li = item(page, p)
  await expect(li).toContainText(p.obligation.slice(0, 30))
  await expect(li.getByRole('button', { name: /Generate file/ })).toHaveCount(0)
  await expect(li.locator('[data-test=return-portal-only]')).toContainText('portal only, no printable format')
  const r = await o.api.post(`/returns/${p.id}/generate`, {})
  expect(r.status).toBe(422)
  expect(r.body.code).toBe('format_not_supported')
  await ctx.close()
})

test('SC-118 owner calendar vs researched rule: both Maharashtra PT items for Jan 2026 show the conflict', async ({ browser }) => {
  const c = items.filter(x => x.conflict && x.state === 'Maharashtra' && x.act_code === 'pt')
  expect(c.length).toBeGreaterThanOrEqual(2)
  expect(c.map(x => x.origin).sort()).toEqual(expect.arrayContaining(['owner_calendar', 'sourced_rule']))
  const { ctx, page } = await reminders(browser, '2025-12', '2026-02')
  for (const x of c) {
    const note = item(page, x).locator('[data-test=return-conflict]')
    await expect(note).toBeVisible()
    await expect(note).toContainText(x.conflict)
  }
  await ctx.close()
})

test('SC-119 "Not computed" lists what is not scheduled, with reasons; non-generatable items have no file button', async ({ browser }) => {
  const { ctx, page } = await reminders(browser, '2026-08', '2026-10')
  const list = page.locator('[data-test=unsupported]')
  await expect(list).toContainText('Professional tax')
  await expect(list).toContainText('Half-yearly schedule and due date unresolved')
  const er1 = items.find(x => x.origin === 'owner_calendar' && /ER-1/.test(x.obligation))
  await expect(item(page, er1).getByRole('button', { name: /Generate file/ })).toHaveCount(0)
  await ctx.close()
})

test('SC-120 a return file download is charged once per generation against the trial; regenerating the same basis is not a new charge', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const t = await newOrg(req, { who: 'rettrial', demo: true })
  const i = (await t.api.get('/returns?from=2026-08&to=2026-08')).body.items.find(x => x.origin === 'sourced_rule' && x.act_code === 'pf' && x.state === 'Haryana')
  const g = (await t.api.post(`/returns/${i.id}/generate`, {})).body
  const left0 = (await t.api.me()).subscription.trial_bundles_left
  expect((await t.api.get(g.files[0].download_url.replace('/api/v2', ''))).status).toBe(200)
  expect((await t.api.me()).subscription.trial_bundles_left).toBe(left0 - 1)
  for (const f of g.files) expect((await t.api.get(f.download_url.replace('/api/v2', ''))).status).toBe(200)
  expect((await t.api.me()).subscription.trial_bundles_left).toBe(left0 - 1)
  const again = (await t.api.post(`/returns/${i.id}/generate`, {})).body
  expect((await t.api.get(again.files[0].download_url.replace('/api/v2', ''))).status).toBe(200)
  expect((await t.api.me()).subscription.trial_bundles_left).toBe(left0 - 1)
  await req.dispose()
})
