// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// SC-216 (RB-71, Flexability 14 Dec 2026): contractor sites in several states,
// October 2026 (a Labour Code month), the repealed Contract Labour (R&A) Act
// ticked. The run must offer the Code formats that replaced it and generate a
// bundle; it must not answer "no format is applicable to this request".
import { test, expect } from '@playwright/test'
import { newOrg, signedInContext, buildWorkbook, workforce, sheets, uploadFile, makeBundle, readZip, parseCsv, sha256 } from './lib.js'

test.setTimeout(1_000_000)

const SITES = [['Flex Kohima site', 'Nagaland', 'Kohima'], ['Flex Gangtok site', 'Sikkim', 'Gangtok'], ['Flex Dehradun site', 'Uttarakhand', 'Dehradun'], ['Flex Mumbai BNP site', 'Maharashtra', 'Mumbai']]
let o, L

test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'repealed-acts' })
  for (const [name, state, city] of SITES) {
    const r = await o.api.post('/locations', { name, state, city, establishment_types: ['contractor_site'], principal_employer: 'BNP Paribas India Solutions Limited', contractor: 'Flexability HR Solutions Pvt Ltd', appropriate_government: 'state' })
    expect(r.status, JSON.stringify(r.body).slice(0, 300)).toBeLessThan(300)
  }
  L = Object.fromEntries((await o.api.locations()).map(l => [l.name, l]))
  const file = await buildWorkbook(o.api, 'repealed-acts-oct-2026.xlsx', { sheets: sheets(...SITES.map(([name], i) => workforce({ location: name, periods: ['2026-10'], n: 2, prefix: 'FX' + i + '_' }))) })
  const up = await uploadFile(o.api, file)
  expect(up.status, JSON.stringify(up.body).slice(0, 400)).toBe(201)
  o.dataset = up.body
})

test('SC-216 ticking the repealed Contract Labour (R&A) Act for Oct 2026 offers the replacing Code formats and generates a bundle', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/runs/new/documents')
  await page.getByLabel('Period from').selectOption('2026-10')
  await page.getByLabel('Period to').selectOption('2026-10')
  const scope = page.getByRole('group', { name: 'Scope' })
  await scope.getByRole('radio', { name: 'By location' }).check()
  for (const b of await scope.getByRole('checkbox').all()) await b.uncheck()
  for (const [name] of SITES) await scope.getByRole('checkbox', { name: new RegExp('^' + name) }).check()
  // the tick-box says the Act is repealed and what replaced it
  const clra = page.getByRole('checkbox', { name: /Contract Labour \(R&A\) Act \(old law, up to 20-11-2025; from 21-11-2025: OSH & Working Conditions Code, 2020\)/ })
  await clra.check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/applicability')), page.getByRole('button', { name: 'Check applicability' }).click()])
  expect(res.request().postDataJSON()).toMatchObject({ period_from: '2026-10', period_to: '2026-10', act_codes: ['clra'] })
  const items = (await res.json()).items
  const applicable = items.filter(i => i.state === 'applicable')
  expect(applicable.length, 'applicable formats for CLRA in Oct 2026').toBeGreaterThan(0)
  expect(new Set(applicable.map(i => i.location_id)).size, 'every site has applicable formats').toBe(SITES.length)
  expect(items.filter(i => String(i.format_id).startsWith('format_not_supplied:')), 'no Code reported missing').toEqual([])
  expect(applicable.every(i => /repealed and replaced by the OSH & Working Conditions Code/.test(i.reason))).toBe(true)
  await expect(page.getByRole('region', { name: 'Applicable list', exact: true }).locator('tbody tr')).toHaveCount(applicable.length)
  // generating is accepted, not 422 no_applicable_formats
  const pick = [...new Set(applicable.map(i => i.format_id))].slice(0, 1)
  const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-10', period_to: '2026-10', location_ids: [Object.values(L)[0].id], act_codes: ['clra'], format_ids: pick }, 900_000)
  expect(b.status).toBe('done')
  // downloads are gated on approval by default since 11 Dec 2026; this synthetic org turns the gate off to inspect the ZIP
  expect((await o.api.put('/review/settings', { require_approval_before_download: false })).status).toBe(200)
  // the ZIP carries the PDF; the Excel copy is released separately, so check the PDF and index rows here rather than bundleZip's PDF+XLSX check
  const dl = await o.api.get('/bundles/' + b.id + '/download.zip')
  expect(dl.status).toBe(200)
  const files = readZip(dl.body)
  const [head, ...rows] = parseCsv(files.get('index.csv').toString('utf8'))
  const index = rows.map(r => Object.fromEntries(head.map((h, i) => [h, r[i]])))
  expect(index.length).toBeGreaterThan(0)
  expect(index.every(r => r.status === 'done' && r.act_code === 'code_oshwc')).toBe(true)
  for (const r of index) expect(sha256(files.get(r.pdf_path)), r.pdf_path).toBe(r.pdf_sha256)
  await ctx.close()
})

test('SC-217 the same request without a format filter is accepted (POST /bundles 202), and Oct 2025 still uses the old CLRA formats', async () => {
  const body = { dataset_id: o.dataset.id, period_from: '2026-10', period_to: '2026-10', location_ids: Object.values(L).map(l => l.id), act_codes: ['clra', 'er', 'mb', 'bonus'] }
  const r = await o.api.post('/bundles', body)
  expect(r.status, JSON.stringify(r.body).slice(0, 300)).toBe(202)
  const old = (await o.api.post('/applicability', { ...body, period_from: '2025-10', period_to: '2025-10', act_codes: ['clra'] })).body.items
  const formats = await Promise.all([...new Set(old.filter(i => i.state === 'applicable').map(i => i.format_id))].slice(0, 20).map(async f => (await o.api.get('/library/' + f)).body))
  expect(formats.length).toBeGreaterThan(0)
  expect(formats.every(f => f.act_code === 'clra')).toBe(true)
})
