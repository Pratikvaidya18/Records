// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-300..SC-306: the mapping loop for a client-format payroll file
// (RUN05/RUN06, CL-RUN-05..07, CL-MAP-LIB-01). Upload with non-canonical
// headers → proposals by source → override and an organisation synonym →
// convert → save as template → a similar file is pre-mapped from the template →
// a revised file shows drift and only its new or renamed columns need a
// decision, reusing the synonym → template v2, compare, restore v1 → convert
// and validate. Synthetic data; captures go to docs/evidence/phase2/screens/G.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, signedInContext, outDir, repoRoot } from './lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(180_000)
const SHOTS = path.join(repoRoot, 'docs', 'evidence', 'phase2', 'screens', 'G')

const H1 = ['Emp ID', 'Employee Name', 'Branch', 'Wage Month', 'Basic Salary', 'D.A.', 'HRA', 'Conv Allow', 'Gross Earnings', 'PF Deduction', 'PT', 'Total Deductions', 'Net Pay', 'Days Present', 'Quirky Bonus X']
const LOC = 'Pune client unit'
// basic, da, hra, conveyance → gross; pf 12% of min(basic+da, 15000); pt 200 → net
function row(code, name, basic) {
  const da = 4000, hra = Math.round(basic * 0.4), conv = 1600, gross = basic + da + hra + conv
  const pf = Math.round(Math.min(basic + da, 15000) * 0.12), pt = 200
  return { 'Emp ID': code, 'Employee Name': name, Branch: LOC, 'Wage Month': '2026-09', 'Basic Salary': basic.toFixed(2), 'D.A.': da.toFixed(2), HRA: hra.toFixed(2),
    'Conv Allow': conv.toFixed(2), 'Gross Earnings': gross.toFixed(2), 'PF Deduction': pf.toFixed(2), PT: pt.toFixed(2), 'Total Deductions': (pf + pt).toFixed(2),
    'Net Pay': (gross - pf - pt).toFixed(2), 'Days Present': '26', 'Quirky Bonus X': '0' }
}
function csv(name, headers, rows, rename = {}) {
  const out = [headers.join(',')]
  for (const r of rows) out.push(headers.map(h => r[rename[h] || h] ?? '').join(','))
  fs.mkdirSync(outDir, { recursive: true })
  const f = path.join(outDir, name)
  fs.writeFileSync(f, out.join('\n') + '\n')
  return f
}

let o, ctx, page, first, second, revised, tpl, synonym, mappings1
const view = async (id, tplId) => (await o.api.get(`/mapping/uploads/${id}` + (tplId !== undefined ? `?template_id=${tplId}` : ''))).body
const col = (v, h) => v.columns.find(c => c.header === h)

test.beforeAll(async ({ browser }) => {
  const req = await (await import('@playwright/test')).request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'mapping' })
  expect((await o.api.post('/locations', { name: LOC, state: 'Maharashtra', city: 'Pune', establishment_types: ['shop'] })).status).toBe(201)
  ;({ ctx, page } = await signedInContext(browser, o.email))
})
test.afterAll(async () => { await ctx?.close() })

async function uiUpload(file) {
  await page.goto('/records/workspace/runs/new/mapping')
  await page.locator('[data-test=map-file]').setInputFiles(file)
  await page.locator('#r-map-consent').check() // privacy notice checkbox
  const [res] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/v2/mapping/uploads') && r.request().method() === 'POST'), page.getByRole('button', { name: 'Upload and classify' }).click()])
  expect(res.status()).toBe(201)
  const body = await res.json()
  const id = body.id || body.uploads?.[0]?.id || body.items?.[0]?.id
  expect(id).toBeTruthy()
  const map = page.getByRole('button', { name: 'Map', exact: true })
  if (await map.count()) await map.first().click()
  await expect(page.getByRole('list', { name: 'Columns' })).toBeVisible({ timeout: 30_000 })
  return id
}

test('SC-300 a client-format file gets proposals from every source; unmatched columns stay open', async () => {
  const f = csv('client-payroll-2026-09.csv', H1, [row('E101', 'Asha Kulkarni (synthetic)', 15000), row('E102', 'Ravi Patil (synthetic)', 12000)])
  first = await uiUpload(f)
  await page.screenshot({ path: path.join(SHOTS, 'G-10-mapping-proposals.png'), fullPage: false })
  const v = await view(first)
  const src = h => col(v, h).source
  expect(col(v, 'Emp ID')).toMatchObject({ target: 'employee_code', source: 'dictionary' })
  expect(col(v, 'Basic Salary')).toMatchObject({ target: 'earn_basic', source: 'dictionary' })
  expect(col(v, 'HRA')).toMatchObject({ target: 'earn_hra', source: 'canonical' })
  expect(col(v, 'Branch')).toMatchObject({ target: 'location_name', source: 'suggestion' })
  expect(col(v, 'Wage Month')).toMatchObject({ target: 'period', source: 'suggestion' })
  expect(src('Conv Allow')).toBe('none')
  expect(col(v, 'Conv Allow').status).toBe('unresolved')
  expect(col(v, 'Quirky Bonus X').status).toBe('unresolved')
  expect(col(v, 'Days Present').status).toBe('ambiguous')
  expect(col(v, 'Days Present').candidates.length).toBeGreaterThan(0)
  expect(v.precedence).toEqual(['template', 'synonym', 'canonical', 'dictionary', 'suggestion'])
  expect(new Set(v.columns.map(c => c.source))).toEqual(new Set(['dictionary', 'canonical', 'suggestion', 'none']))
})

test('SC-301 override an ambiguous column, leave one unused and add an organisation synonym', async () => {
  const r = await o.api.post('/mapping/synonyms', { label: 'Conv Allow', target: 'earn_conveyance' })
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  synonym = r.body.id || r.body.synonym?.id
  const v = await view(first)
  expect(col(v, 'Conv Allow')).toMatchObject({ target: 'earn_conveyance', source: 'synonym', status: 'proposed' })
  mappings1 = Object.fromEntries(v.columns.map(c => [c.header, c.target]))
  mappings1['Days Present'] = 'days_worked' // the reviewer decides the ambiguous column
  mappings1['Quirky Bonus X'] = '' // left unused on purpose
})

test('SC-302 convert to a dataset, then save the mapping as a template (v1)', async () => {
  const c = await o.api.post(`/mapping/uploads/${first}/convert`, { mappings: mappings1, defaults: {}, name: 'client payroll Sep 2026' })
  expect(c.status, JSON.stringify(c.body).slice(0, 400)).toBe(201)
  const dsId = c.body.dataset_id || c.body.id || c.body.dataset?.id
  const ds = (await o.api.get('/datasets/' + dsId)).body
  expect(ds.employees.map(e => e.code).sort()).toEqual(['E101', 'E102'])
  const m = ds.months.find(x => x.employee_code === 'E101')
  expect(m.earnings.conveyance).toBe('1600.00')
  expect(m.gross).toBe('26600.00') // 15000 + 4000 + 6000 + 1600
  const t = await o.api.post('/mapping/templates', { name: 'Client payroll layout', mappings: mappings1, defaults: {}, source_file: 'client-payroll-2026-09.csv', note: 'v1 from the first file' })
  expect(t.status, JSON.stringify(t.body).slice(0, 300)).toBe(201)
  tpl = t.body.id
  expect(t.body.version ?? t.body.versions?.at(-1)?.version).toBe(1)
})

test('SC-303 a similar file is matched by header overlap and every column is pre-mapped from the template', async () => {
  const f = csv('client-payroll-2026-09-b.csv', H1, [row('E103', 'Meena Iyer (synthetic)', 14000)])
  second = await uiUpload(f)
  const v0 = await view(second)
  const match = v0.template_matches.find(m => m.id === tpl)
  expect(match?.overlap_pct).toBe(100)
  await expect(page.getByRole('button', { name: /Use “Client payroll layout” \(100% match\)/ })).toBeVisible()
  await page.getByRole('button', { name: /Use “Client payroll layout”/ }).click()
  await page.waitForTimeout(1500)
  await page.screenshot({ path: path.join(SHOTS, 'G-11-mapping-template-applied.png') })
  const v = await view(second, tpl)
  for (const c of v.columns) {
    expect(c.source, c.header).toBe('template')
    expect(c.target, c.header).toBe(mappings1[c.header])
  }
  expect(v.template.drift.changed).toBe(false)
})

test('SC-304 a revised file shows drift; only the renamed and new columns need a decision and the synonym is reused', async () => {
  // renamed: Conv Allow → Conveyance Allow; dropped: Quirky Bonus X; added: OT Hours
  const H3 = H1.filter(h => h !== 'Quirky Bonus X').map(h => h === 'Conv Allow' ? 'Conveyance Allow' : h).concat(['OT Hours'])
  // the organisation also keeps the other spelling the client uses
  expect((await o.api.post('/mapping/synonyms', { label: 'Conveyance Allow', target: 'earn_conveyance' })).status).toBe(201)
  const rows = [row('E101', 'Asha Kulkarni (synthetic)', 15000), row('E104', 'Imran Shaikh (synthetic)', 13000)].map(r => ({ ...r, 'Conveyance Allow': r['Conv Allow'], 'OT Hours': '4' }))
  revised = await uiUpload(csv('client-payroll-2026-09-revised.csv', H3, rows))
  await page.getByLabel('Apply a saved mapping').selectOption({ index: 1 })
  await expect(page.locator('[data-test=drift]')).toBeVisible({ timeout: 15_000 })
  await page.screenshot({ path: path.join(SHOTS, 'G-12-mapping-drift.png') })
  const v = await view(revised, tpl)
  expect(v.template.drift.changed).toBe(true)
  expect(v.template.drift.missing_in_file.sort()).toEqual(['conv allow', 'quirky bonus x'])
  expect(v.template.drift.new_in_file.sort()).toEqual(['Conveyance Allow', 'OT Hours'])
  const notTemplate = v.columns.filter(c => c.source !== 'template').map(c => c.header).sort()
  expect(notTemplate).toEqual(['Conveyance Allow', 'OT Hours'])
  expect(col(v, 'Conveyance Allow')).toMatchObject({ source: 'synonym', target: 'earn_conveyance' })
})

test('SC-305 save template v2, compare v1 with v2, restore v1 (as v3)', async () => {
  const v = await view(revised, tpl)
  const mappings2 = Object.fromEntries(v.columns.map(c => [c.header, c.target]))
  mappings2['OT Hours'] = 'ot_hours'
  const put = await o.api.put(`/mapping/templates/${tpl}`, { name: 'Client payroll layout', mappings: mappings2, defaults: {}, expected_version: 1, confirm: true, note: 'renamed conveyance, OT added' })
  expect(put.status, JSON.stringify(put.body).slice(0, 300)).toBe(200)
  const cmp = await o.api.get(`/mapping/templates/${tpl}/compare?from=1&to=2`)
  expect(cmp.status).toBe(200)
  const changed = JSON.stringify(cmp.body.changes)
  for (const k of ['conv allow', 'conveyance allow', 'ot hours', 'quirky bonus x']) expect(changed).toContain(k)
  const restore = await o.api.post(`/mapping/templates/${tpl}/restore`, { version: 1, expected_version: 2, note: 'back to v1' })
  expect(restore.status, JSON.stringify(restore.body).slice(0, 300)).toBe(200)
  const t = (await o.api.get(`/mapping/templates/${tpl}`)).body
  const byV = Object.fromEntries(t.versions.map(x => [x.version, x]))
  expect(Object.keys(byV).map(Number).sort()).toEqual([1, 2, 3])
  expect(byV[3].mappings).toEqual(byV[1].mappings)
  const back = await o.api.get(`/mapping/templates/${tpl}/compare?from=1&to=3`)
  expect(back.body.changes).toEqual([])
  // a stale expected_version is refused
  expect((await o.api.put(`/mapping/templates/${tpl}`, { name: 'x', mappings: mappings2, expected_version: 1, confirm: true })).status).toBe(409)
})

test('SC-306 convert the revised file and validate the dataset', async () => {
  const v = await view(revised, tpl)
  const mappings = Object.fromEntries(v.columns.map(c => [c.header, c.target]))
  mappings['OT Hours'] = 'ot_hours'
  const c = await o.api.post(`/mapping/uploads/${revised}/convert`, { mappings, defaults: {}, name: 'client payroll Sep 2026 revised' })
  expect(c.status, JSON.stringify(c.body).slice(0, 400)).toBe(201)
  const dsId = c.body.dataset_id || c.body.id || c.body.dataset?.id
  const ds = (await o.api.get('/datasets/' + dsId)).body
  expect(ds.employees.map(e => e.code).sort()).toEqual(['E101', 'E104'])
  expect(ds.months.find(m => m.employee_code === 'E104').earnings.conveyance).toBe('1600.00')
  const val = await o.api.post('/validations', { dataset_id: dsId, periods: ['2026-09'], tier: 'free' })
  expect(val.status).toBe(200)
  expect(val.body.checks_run).toBeGreaterThan(0)
  expect(val.body.findings.filter(f => /^FREE_(GROSS_SUM|DED_SUM|NET)/.test(f.check))).toEqual([])
  await page.goto('/records/workspace/data?dataset=' + dsId)
  await expect(page.getByRole('heading', { name: 'client payroll Sep 2026 revised' })).toBeVisible()
  await page.screenshot({ path: path.join(SHOTS, 'G-13-mapping-converted-dataset.png') })
})
