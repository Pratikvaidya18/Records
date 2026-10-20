// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-090..SC-112: bundles — every inspection preset, by Act, location,
// zone and period range, the trial download limit, the item PDF paywall, the
// per-organisation active cap (429), and the ZIP's structure checked with a
// small Node unzip (index.csv, README.txt, hashes) plus openpyxl for the XLSX.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, signedInContext, makeBundle, bundleZip, checkBundleZip, inspectXlsx, waitJob, outDir } from './lib.js'

test.setTimeout(400_000)

let o, L
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'bundles', demo: true, plan: 'basic' })
  await o.api.post('/locations', { name: 'Thane tower site', state: 'Maharashtra', city: 'Thane', zone: 'West', establishment_types: ['bocw_site'] })
  L = Object.fromEntries((await o.api.locations()).map(l => [l.name, l]))
})

const PRESETS = [
  ['SC-090', 'labour', 'Labour inspection', '2026-09', 'Bengaluru HQ office'],
  ['SC-091', 'pf', 'PF', '2026-09', 'Pune plant'],
  ['SC-092', 'esi', 'ESI', '2026-09', 'Chennai contractor site'],
  ['SC-093', 'factory', 'Factory', '2026-09', 'Pune plant'],
  ['SC-094', 'bocw', 'BOCW', '2025-10', 'Thane tower site'],
]

for (const [id, preset, label, period, locName] of PRESETS) {
  test(`${id} inspection preset "${label}": applicability in the UI, then a real bundle limited to that preset`, async ({ browser }) => {
    const { ctx, page } = await signedInContext(browser, o.email)
    await page.goto('/records/workspace/runs/new/documents')
    await page.getByLabel('Period from').selectOption(period)
    await page.getByLabel('Period to').selectOption(period)
    const scope = page.getByRole('group', { name: 'Scope' })
    await scope.getByRole('radio', { name: 'By location' }).check()
    for (const b of await scope.getByRole('checkbox').all()) await b.uncheck()
    await scope.getByRole('checkbox', { name: new RegExp('^' + locName) }).check()
    await page.getByRole('group', { name: 'Inspection presets' }).getByRole('button', { name: label, exact: true }).click()
    await expect(page.getByRole('group', { name: 'Inspection presets' }).getByRole('button', { pressed: true })).toHaveText(new RegExp(label + '$'))
    const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/applicability')), page.getByRole('button', { name: 'Check applicability' }).click()])
    const sent = res.request().postDataJSON()
    expect(sent.inspection).toBe(preset)
    const items = (await res.json()).items
    const applicable = items.filter(i => i.state === 'applicable')
    expect(applicable.length, `${preset} has applicable formats`).toBeGreaterThan(0)
    await expect(page.getByRole('region', { name: 'Applicable list', exact: true }).locator('tbody tr')).toHaveCount(applicable.length)
    // generate a small real bundle inside the preset
    const pick = [...new Set(applicable.map(i => i.format_id))].slice(0, 2)
    const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: period, period_to: period, location_ids: [L[locName].id], inspection: preset, format_ids: pick })
    if (preset === 'bocw') {
      // the BOCW site has no wage records in the dataset: register-blocking rule MAPP-023 refuses
      // every register before rendering instead of printing empty ones
      expect(b.status).toBe('blocked')
      for (const it of b.items) expect(it.blocked).toContain('MAPP-023')
      await ctx.close()
      return
    }
    expect(b.status).toBe('done')
    const z = await bundleZip(o.api, b.id)
    expect(z.index.map(r => r.format_id).sort()).toEqual([...pick].sort())
    for (const r of z.index) expect(r.location).toBe(locName)
    await ctx.close()
  })
}

test('SC-095 PT and LWF are not register presets: the page says why and points to Returns; the API refuses a PT pack (422) (PG-18)', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/runs/new/documents')
  const presets = page.getByRole('group', { name: 'Inspection presets' })
  await expect(presets.getByRole('button').first()).toBeVisible()
  for (const label of ['PT', 'LWF']) await expect(presets.getByRole('button', { name: label, exact: true })).toHaveCount(0)
  const why = page.locator('[data-test=no-register-presets]')
  await expect(why).toContainText('Professional Tax is a return and a challan, not a register')
  await expect(why).toContainText('Labour Welfare Fund is a contribution return, not a register')
  await expect(why.getByRole('link', { name: 'Returns' })).toHaveAttribute('href', '/records/workspace/returns/reminders')
  for (const inspection of ['pt', 'lwf']) {
    const r = await o.api.post('/bundles', { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', inspection })
    expect(r.status, inspection).toBe(422)
  }
  await ctx.close()
})

test('SC-096 by Act: only Minimum Wages Act formats are generated', async () => {
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2025-10', period_to: '2025-10', location_ids: [L['Bengaluru HQ office'].id], act_codes: ['mw'] })
  const z = await bundleZip(o.api, b.id)
  expect(z.index.length).toBeGreaterThan(0)
  for (const r of z.index) expect(r.act_code).toBe('mw')
})

test('SC-097 by location and by zone: the ZIP holds exactly the chosen sites', async () => {
  const fmt = ['karma-lc-central-code-wages-v-wage-slip']
  const byLoc = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [L['Pune plant'].id, L['Gurugram sales office'].id], format_ids: fmt })
  const z1 = await bundleZip(o.api, byLoc.id)
  expect([...new Set(z1.index.map(r => r.location))].sort()).toEqual(['Gurugram sales office', 'Pune plant'])
  const byZone = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', zones: ['North'], format_ids: fmt })
  const z2 = await bundleZip(o.api, byZone.id)
  expect([...new Set(z2.index.map(r => r.location))]).toEqual(['Gurugram sales office'])
  expect(z2.readme).toMatch(/North/)
})

test('SC-098 period range: Aug–Sep 2026 gives one item per period, each in its own folder', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/runs/new/documents')
  await page.getByLabel('Period from').selectOption('2026-08')
  await page.getByLabel('Period to').selectOption('2026-09')
  const scope = page.getByRole('group', { name: 'Scope' })
  for (const b of await scope.getByRole('checkbox').all()) await b.uncheck()
  await scope.getByRole('checkbox', { name: /^Gurugram sales office/ }).check()
  await page.getByRole('checkbox', { name: 'Payment of Wages Act' }).check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/applicability')), page.getByRole('button', { name: 'Check applicability' }).click()])
  expect(res.request().postDataJSON()).toMatchObject({ period_from: '2026-08', period_to: '2026-09', act_codes: ['pow'] })
  await ctx.close()
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-08', period_to: '2026-09', location_ids: [L['Gurugram sales office'].id], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  const z = await bundleZip(o.api, b.id)
  expect(z.index.map(r => r.period).sort()).toEqual(['2026-08', '2026-09'])
  for (const r of z.index) expect(r.pdf_path.split('/')[2]).toBe(r.period)
})

test('SC-099 ZIP structure: README.txt, index.csv with every item and hash, Location/ACT/period/Form paths; the XLSX opens', async ({ browser }) => {
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [L['Bengaluru HQ office'].id], format_ids: ['se-karnataka-form-t-part-ii-register-of-wages', 'karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine'] })
  const { ctx, page } = await signedInContext(browser, o.email, { acceptDownloads: true })
  await page.goto(`/records/workspace/runs/${b.id}/delivery`)
  await expect(page.getByRole('heading', { name: 'What the ZIP contains' })).toBeVisible()
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download ZIP' }).click()])
  const f = path.join(outDir, 'SC-099.zip')
  await dl.saveAs(f)
  const z = checkBundleZip(fs.readFileSync(f))
  expect(z.index).toHaveLength(b.total)
  expect([...z.files.keys()].filter(k => k.endsWith('.pdf'))).toHaveLength(b.total)
  for (const r of z.index) expect(r.pdf_path).toMatch(/^Bengaluru HQ office\/(SE|CODE_WAGES)\/2026-09\/Form .+\.pdf$/)
  expect(z.readme).toContain(b.id)
  expect(z.readme).toMatch(/index\.csv/)
  expect(z.readme).toMatch(/not legally certified|legal/i)
  const xlsx = path.join(outDir, 'SC-099-item.xlsx')
  fs.writeFileSync(xlsx, z.files.get(z.index[0].xlsx_path))
  const book = inspectXlsx(xlsx)
  expect(Object.keys(book.sheets).length).toBeGreaterThan(0)
  expect(Math.max(...Object.values(book.sheets))).toBeGreaterThan(3)
  // missing facts reported per item in index.csv match the bundle status
  for (const it of b.items) expect(z.index.find(r => r.format_id === it.format_id).missing_count).toBe(String(it.missing_count))
  await ctx.close()
})

test('SC-100 preview: every register with pages and missing facts, PDF opened from the same files', async ({ browser }) => {
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [L['Pune plant'].id], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto(`/records/workspace/runs/${b.id}/preview`)
  const table = page.getByRole('region', { name: 'Bundle items' })
  await expect(table.locator('tbody tr')).toHaveCount(1)
  await expect(table.locator('tbody tr').first()).toContainText('Done')
  const [popup] = await Promise.all([page.waitForEvent('popup'), table.getByRole('link', { name: 'Open PDF' }).click()])
  await popup.waitForURL(/^blob:/)
  const r = await o.api.get(`/bundles/${b.id}/items/1.pdf`)
  expect(r.status).toBe(200)
  expect(r.body.subarray(0, 5).toString()).toBe('%PDF-')
  await ctx.close()
})

test('SC-101 a bundle of another id is "not found" in the page (404), with no download offered', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/runs/bdl_000000000000000000000000/preview')
  await expect(page.getByText('Bundle not found.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Download ZIP' })).toHaveCount(0)
  await ctx.close()
})

test.describe('trial allowance and the per-organisation cap', () => {
  let t
  test.beforeAll(async ({ playwright }) => {
    const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
    t = await newOrg(req, { who: 'trial', demo: true })
    const locs = await t.api.locations()
    t.loc = locs.find(l => l.name === 'Gurugram sales office').id
  })
  const small = (period = '2026-09') => ({ dataset_id: t.dataset.id, period_from: period, period_to: period, location_ids: [t.loc], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })

  test('SC-102 trial: three ZIP downloads, the fourth is refused (402) with the upgrade route; a charged bundle stays free', async ({ browser }) => {
    const ids = []
    for (const p of ['2026-09', '2026-08', '2025-12', '2026-09']) ids.push((await makeBundle(t.api, small(p))).id)
    for (const id of ids.slice(0, 3)) expect((await t.api.get(`/bundles/${id}/download.zip`)).status).toBe(200)
    expect((await t.api.me()).subscription.trial_bundles_left).toBe(0)
    const { ctx, page } = await signedInContext(browser, t.email, { acceptDownloads: true })
    await page.goto(`/records/workspace/runs/${ids[3]}/delivery`)
    const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/download.zip')), page.getByRole('button', { name: 'Download ZIP' }).click()])
    expect(res.status()).toBe(402)
    expect((await res.json()).code).toBe('trial_limit_reached')
    await expect(page.getByRole('alert')).toContainText('This needs the Basic plan or higher.')
    await expect(page.getByRole('alert').getByRole('link', { name: /Compare plans in Billing/ })).toBeVisible()
    // re-downloading an already charged bundle is not charged again
    expect((await t.api.get(`/bundles/${ids[0]}/download.zip`)).status).toBe(200)
    t.unpaid = ids[3]
    await ctx.close()
  })

  test('SC-103 item PDF paywall: an uncharged bundle\'s register PDF needs a plan once the trial is used (402 in the page)', async ({ browser }) => {
    test.skip(!t.unpaid, 'depends on SC-102 using up the trial')
    const { ctx, page } = await signedInContext(browser, t.email)
    await page.goto(`/records/workspace/runs/${t.unpaid}/preview`)
    const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/items/1.pdf')), page.getByRole('region', { name: 'Bundle items' }).getByRole('link', { name: 'Open PDF' }).click()])
    expect(res.status()).toBe(402)
    await expect(page.getByRole('alert')).toContainText('Not available.')
    await expect(page.getByRole('alert')).toContainText('This needs the Basic plan or higher.')
    expect((await t.api.get(`/bundles/${t.unpaid}/items/1.pdf`)).status).toBe(402)
    await ctx.close()
  })

  test('SC-104 per-organisation cap: a fourth bundle while three are being prepared is refused with 429 and Retry-After', async () => {
    const big = { dataset_id: t.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [t.loc] }
    const rs = []
    for (let i = 0; i < 4; i++) rs.push(await t.api.post('/bundles', big))
    expect(rs.slice(0, 3).map(r => r.status)).toEqual([202, 202, 202])
    expect(rs[3].status).toBe(429)
    expect(rs[3].body.code).toBe('too_many_active_bundles')
    expect(rs[3].headers['retry-after']).toBe('30')
    for (const r of rs.slice(0, 3)) await waitJob(t.api, '/bundles/' + r.body.id, 400_000)
    expect((await t.api.post('/bundles', small())).status).toBe(202)
  })
})
