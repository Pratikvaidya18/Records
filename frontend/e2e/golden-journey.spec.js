// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// GJ-01..GJ-12 golden journey: one continuous synthetic flow from signing up
// and onboarding a group to validation, applicability, registers, returns,
// notices, the advisory report, an information request, approval, delivery,
// locking and the binder, with assertions at every step. It is the first
// item of the release pipeline: run it alone on a private stack
// (docs/project/RUNBOOK.md, "Golden journey"). The API twin is
// backend/platform/golden_flow_test.go.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { Api, email, PASSWORD, runTag, readZip, parseCsv, pdfText, outDir, here as scenariosDir, tableWorkbook, waitJob, sha256 } from './scenarios/lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(900_000)

const repo = path.join(scenariosDir, '..', '..', '..')
const SHOTS = path.join(repo, 'docs', 'evidence', 'phase2', 'screens', 'G')
const P = '2025-10' // a whole wage month before the Labour Codes: CLRA registers are kept per contractor
const S = {} // state carried through the journey

// ---------- synthetic group ----------
const LOCS = {
  PNQF: { name: 'Golden Pune factory', state: 'Maharashtra', pin: '411001', city: 'Pune', types: 'factory', gov: 'state', company: 'GIND', zone: 'Zone I' },
  BLRO: { name: 'Golden Bengaluru office', state: 'Karnataka', pin: '560001', city: 'Bengaluru', types: 'shop;commercial', gov: 'state', company: 'GIND', zone: 'Zone I' },
  CHNC: { name: 'Golden Chennai contract site', state: 'Tamil Nadu', pin: '600032', city: 'Chennai', types: 'contractor_site', gov: 'state', company: 'GSRV', zone: 'Zone A', pe: 'Golden Industries Pvt Ltd (synthetic)' },
  GGNC: { name: 'Golden Gurugram CPSU site', state: 'Haryana', pin: '122002', city: 'Gurugram', types: 'contractor_site', gov: 'central', company: 'GSRV', zone: '', pe: 'Synthetic Central PSU Ltd' },
}
const CON = { 'Golden Chennai contract site': ['Alpha Facility Services LLP (synthetic)', 'Beta Logistics LLP (synthetic)'], 'Golden Gurugram CPSU site': ['Gamma Services LLP (synthetic)'] }
const XLSX = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'

function onboardingWorkbook() {
  const L = [['Location Code*', 'Location Name*', 'Company Code', 'Establishment Code', 'Address*', 'Pincode*', 'State', 'City', 'District', 'MW Zone', 'Establishment Types*', 'Appropriate Government', 'Activity Type', 'Industry Tags', 'Scenario tags', 'Headcount band', 'Start Date', 'Principal Employer', 'ISMW Licence', 'ISMW Home States', 'BOCW Project', 'BOCW Estimated Cost', 'BOCW Start', 'BOCW End', 'BOCW Cess Registration', 'Country']]
  const C = [['Location Code*', 'Contractor Name*', 'Address', 'Licence No', 'Licence Valid To', 'Nature of Work', 'Max Workers']]
  const R = [['Location Code*', 'Registration Key*', 'Number*', 'Valid To'], ['PNQF', 'factory_licence', 'SYN-MH-FAC-1', '2027-12-31'], ['PNQF', 'pt_registration', 'SYN-MH-PT-1', ''],
    ['BLRO', 'se', 'SYN-KA-SE-1', ''], ['BLRO', 'pt_registration', 'SYN-KA-PT-1', ''], ['CHNC', 'clra_rc', 'SYN-TN-CLRA-RC-1', ''], ['GGNC', 'clra_rc', 'SYN-CL-CLRA-RC-1', '']]
  for (const [code, l] of Object.entries(LOCS)) {
    L.push([code, l.name, l.company, '', `Synthetic address: ${code} Demo Road`, l.pin, l.state, l.city, l.city, l.zone, l.types, l.gov,
      code === 'PNQF' ? 'factory' : code === 'BLRO' ? 'office' : 'project', 'manufacturing', l.pe ? 'pe;contractor' : '', '20-49', '2024-04-01', l.pe || '', '', '', '', '', '', '', '', 'IN'])
    ;(CON[l.name] || []).forEach((n, i) => C.push([code, n, `Synthetic contractor address ${i + 1}`, `SYN-CLRA-${code}-${i + 1}`, '2027-03-31', 'Housekeeping', '30']))
    R.push([code, 'pf_code', `SYN-PF-${code}`, ''], [code, 'esi_code', `SYN-ESI-${code}`, ''])
  }
  return tableWorkbook(`golden-onboarding-${runTag}.xlsx`, {
    Entities: [['Company Code*', 'Legal Name*', 'Common Name', 'PAN', 'GSTIN', 'CIN', 'Legal Form', 'Registered Address', 'State', 'Parent Company Code', 'Industry', 'Country'],
      ['GIND', 'Golden Industries Pvt Ltd (synthetic)', 'Golden Industries', '', '', '', 'private_limited', 'Synthetic address: 1 Demo Road, Pune', 'Maharashtra', '', 'manufacturing', 'IN'],
      ['GSRV', 'Golden Services Pvt Ltd (synthetic)', 'Golden Services', '', '', '', 'private_limited', 'Synthetic address: 2 Demo Road, Chennai', 'Tamil Nadu', 'GIND', 'facility_services', 'IN']],
    Locations: L, Contractors: C, Registrations: R,
  })
}

// ---------- client-format payroll ----------
// Figures reconcile by construction: gross = basic + DA + HRA + conveyance;
// PF = 12% of min(basic + DA, 15000); ESI = 0.75% of gross rounded up;
// PT = 200 for a man in Maharashtra; net = gross − PF − ESI − PT.
const NAMES = ['Arjun Rao', 'Bina Kale', 'Chetan Nair', 'Divya Menon', 'Eshan Iyer', 'Farah Ali', 'Gopal Joshi', 'Hema Patil']
const DAYS = Array.from({ length: 31 }, (_, i) => String(i + 1))
const H = ['Emp ID', 'Employee Name', 'Father/Husband Name', 'Gender', 'DOB', 'Date of Joining', 'Designation', 'Dept', 'Branch', 'Agency Firm Nm', 'Address', 'Mobile No', 'PAN No', 'Bank A/c No', 'Nominee',
  'Wage Month', 'Monthly Rate', 'Paid Days', 'Days Present', 'Basic Salary', 'D.A.', 'HRA', 'CNV-ALW', 'Gross Earnings', 'PF Deduction', 'ESIC-EE Amt', 'Prof Tax', 'Total Deductions', 'Net Pay', 'Pay Date', 'Pay Mode',
  'UAN No', 'ESI IP No', 'Skill', ...DAYS]
const sunday = d => new Date(Date.UTC(2025, 9, d)).getUTCDay() === 0
const PRESENT = DAYS.filter(d => !sunday(+d)).length
const money = n => n.toFixed(2)

function payroll() {
  const rows = []
  let n = 0
  for (const l of Object.values(LOCS).sort((a, b) => a.name.localeCompare(b.name))) {
    for (let k = 0; k < 2; k++) {
      n++
      const basic = 9000 + n * 250, da = 2000, hra = 4000, conv = 1600, gross = basic + da + hra + conv
      const pf = Math.round(Math.min(basic + da, 15000) * 0.12), esi = Math.ceil(gross * 0.0075)
      const gender = k ? 'F' : 'M', pt = l.state === 'Maharashtra' && gender === 'M' ? 200 : 0
      const cons = CON[l.name] || []
      const r = { 'Emp ID': `GJ${String(n).padStart(3, '0')}`, 'Employee Name': NAMES[n - 1], 'Father/Husband Name': `Synthetic Parent ${n}`, Gender: gender, DOB: `1990-0${1 + (n % 8)}-15`,
        'Date of Joining': '2024-04-01', Designation: 'Operator', Dept: 'Operations', Branch: l.name, 'Agency Firm Nm': cons.length ? cons[k % cons.length] : '', Address: `Synthetic address ${n} Demo Road`,
        'Mobile No': String(9000000000 + n), 'PAN No': `ABCPE${1000 + n}F`, 'Bank A/c No': `XXXXXX${1000 + n}`, Nominee: `Synthetic Nominee ${n}`, 'Wage Month': P, 'Monthly Rate': String(basic + da),
        'Paid Days': '31', 'Days Present': String(PRESENT), 'Basic Salary': money(basic), 'D.A.': money(da), HRA: money(hra), 'CNV-ALW': money(conv), 'Gross Earnings': money(gross),
        'PF Deduction': money(pf), 'ESIC-EE Amt': money(esi), 'Prof Tax': money(pt), 'Total Deductions': money(pf + esi + pt), 'Net Pay': money(gross - pf - esi - pt), 'Pay Date': '2025-11-07',
        'Pay Mode': 'bank_transfer', 'UAN No': String(101100000000 + n), 'ESI IP No': String(3100000000 + n), Skill: 'skilled',
        _n: { basic, da, gross, pf, esi, pt, net: gross - pf - esi - pt, location: l.name } }
      for (const d of DAYS) r[d] = sunday(+d) ? 'WO' : 'P'
      rows.push(r)
    }
  }
  return rows
}
function csv(name, headers, rows) {
  fs.mkdirSync(outDir, { recursive: true })
  const f = path.join(outDir, name)
  fs.writeFileSync(f, [headers.join(','), ...rows.map(r => headers.map(h => r[h] ?? '').join(','))].join('\n') + '\n')
  return f
}
const multipart = (f, mimeType = 'text/csv') => ({ file: { name: path.basename(f), mimeType, buffer: fs.readFileSync(f) } })
const shot = (page, name) => page.screenshot({ path: path.join(SHOTS, `GJ-${name}.png`) })
const sum = (rows, f) => rows.reduce((a, r) => a + f(r._n), 0)
const ofLoc = name => S.rows.filter(r => r._n.location === name)

async function importJob(api, file) {
  const r = await api.call('POST', '/onboarding/imports', { multipart: multipart(file, XLSX) })
  expect(r.status, JSON.stringify(r.body)).toBe(202)
  for (let i = 0; i < 200; i++) {
    const j = (await api.get('/onboarding/imports/' + r.body.id)).body
    if (!['queued', 'validating'].includes(j.status)) return j
    await new Promise(res => setTimeout(res, 300))
  }
  throw new Error('import did not finish')
}

let api, page, ctx
// A fresh tab per screen: the dev server serves hundreds of unbundled modules,
// and one long-lived tab can run out of browser resources (ERR_INSUFFICIENT_RESOURCES).
async function freshPage() {
  if (page) await page.close()
  page = await ctx.newPage()
  page.on('pageerror', e => S.pageErrors.push(`${page.url()}: ${String(e).slice(0, 400)}`))
  page.on('console', m => { if (m.type() === 'error') S.console.push(`${page.url()}: ${m.text().slice(0, 300)}`) })
  page.on('requestfailed', r => S.console.push(`failed ${r.url()}: ${r.failure()?.errorText}`))
}
test.beforeAll(async ({ browser }) => {
  ctx = await browser.newContext({ acceptDownloads: true })
  S.pageErrors = []
  S.console = []
  await freshPage()
  api = new Api(ctx.request)
  fs.mkdirSync(SHOTS, { recursive: true })
})
test.afterEach(async () => { expect(S.pageErrors, 'uncaught errors in the pages').toEqual([]) })
test.afterAll(async () => { await ctx?.close() })

test('GJ-01 sign up, then onboard a group by bulk upload: 2 companies, 4 locations, 3 contractors, a central-sphere site', async () => {
  S.admin = email('golden')
  await page.goto('/records/sign-up')
  await page.getByLabel('Your name').fill('Golden Admin (synthetic)')
  await page.getByLabel('Work email').fill(S.admin)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByLabel('Organisation name').fill(`Golden Group ${runTag} (synthetic)`)
  await page.getByRole('button', { name: 'Create account' }).click()
  await page.waitForURL(/\/records\/onboarding/)
  const me = await api.me()
  expect(me.role).toBe('company_admin')
  const book = onboardingWorkbook()
  const job = await importJob(api, book)
  expect(job.status, job.message).toBe('ready')
  expect(job.counts).toMatchObject({ entities_new: 2, locations_new: 4, contractors: 3 })
  const commit = await api.post(`/onboarding/imports/${job.id}/commit`, {})
  expect(commit.status).toBe(200)
  expect(commit.body.status).toBe('done')
  S.ent = Object.fromEntries((await api.get('/entities')).body.items.filter(e => e.code).map(e => [e.code, e.id]))
  expect(Object.keys(S.ent).sort()).toEqual(['GIND', 'GSRV'])
  const locs = await api.locations()
  S.loc = {}
  for (const [code, l] of Object.entries(LOCS)) {
    const x = locs.find(y => y.name === l.name)
    expect(x, l.name).toBeTruthy()
    S.loc[l.name] = x.id
    expect(x.state).toBe(l.state)
    expect(x.entity_id).toBe(S.ent[l.company])
    expect(x.appropriate_government).toBe(l.gov)
    const prof = (await api.get(`/locations/${x.id}/profile`)).body.location.profile
    expect((prof.contractors || []).map(c => c.name), code).toEqual(CON[l.name] || [])
  }
  // re-uploading the same workbook changes nothing
  const again = await importJob(api, book)
  expect(again.counts.locations_unchanged).toBe(4)
  expect(again.counts.locations_new ?? 0).toBe(0)
  await freshPage()
  await page.goto('/records/workspace/locations')
  for (const l of Object.values(LOCS)) await expect(page.getByText(l.name).first()).toBeVisible()
  await shot(page, '01-group-locations')
  expect((await api.post('/checkout', { plan_id: 'platinum', tier: 'platinum', months: 1 })).status).toBe(201)
})

test('GJ-02 tailored template, a client-format file, mapping with synonyms and a saved template', async () => {
  const tpl = await api.call('POST', '/templates/input.xlsx', { data: { location_ids: Object.values(S.loc), period: P, tier: 'basic' }, headers: { Accept: '*/*' } })
  expect(tpl.status).toBe(200)
  expect(tpl.body.subarray(0, 2).toString()).toBe('PK')
  S.rows = payroll()
  const up = await api.call('POST', '/mapping/uploads', { multipart: multipart(csv(`golden-client-${runTag}.csv`, H, S.rows)) })
  expect(up.status, JSON.stringify(up.body).slice(0, 300)).toBe(201)
  const col = h => up.body.columns.find(c => c.header === h)
  expect(col('Emp ID').target).toBe('employee_code')
  expect(col('Basic Salary').target).toBe('earn_basic')
  expect(col('Branch').target).toBe('location_name')
  // headers the dictionaries do not know become organisation synonyms; one a dictionary already maps must map to the right field
  let synonyms = 0
  for (const [label, target] of [['CNV-ALW', 'earn_conveyance'], ['Agency Firm Nm', 'contractor'], ['ESIC-EE Amt', 'deduct_esi']]) {
    if (col(label).target) { expect(col(label).target, label).toBe(target); continue }
    const r = await api.post('/mapping/synonyms', { label, target })
    expect(r.status, `${label}: ${JSON.stringify(r.body)}`).toBe(201)
    synonyms++
  }
  expect(synonyms, 'at least one header needed an organisation synonym').toBeGreaterThan(0)
  // an ambiguous header is a decision, never a synonym
  const amb = await api.post('/mapping/synonyms', { label: 'Days Present', target: 'days_worked' })
  expect(amb.status).toBe(422)
  expect(amb.body.code).toBe('ambiguous_label')
  const v = (await api.get(`/mapping/uploads/${up.body.id}`)).body
  for (const [h, t] of [['CNV-ALW', 'earn_conveyance'], ['Agency Firm Nm', 'contractor'], ['ESIC-EE Amt', 'deduct_esi']]) expect(v.columns.find(c => c.header === h).target, h).toBe(t)
  const m = Object.fromEntries(v.columns.map(c => [c.header, DAYS.includes(c.header) ? 'd' + c.header : c.target]))
  Object.assign(m, { 'Bank A/c No': 'bank_account_masked', 'Paid Days': 'days_payable', 'Days Present': 'days_worked' })
  expect(Object.entries(m).filter(([, t]) => !t).map(([h]) => h), 'every column is decided').toEqual([])
  const t = await api.post('/mapping/templates', { name: 'Golden client payroll', mappings: m, defaults: {} })
  expect(t.status, JSON.stringify(t.body).slice(0, 300)).toBe(201)
  expect(t.body.gate.mandatory_mapped).toBe(t.body.gate.mandatory_total)
  S.template = t.body.id
  await freshPage()
  await page.goto('/records/workspace/runs/new/mapping')
  await expect(page.getByRole('button', { name: 'Upload and classify' })).toBeVisible()
  await shot(page, '02-mapping')
})

test('GJ-03 a revised file: the template is matched, drift is shown and only the new columns need a decision', async () => {
  const H2 = H.filter(h => h !== 'Skill').map(h => (h === 'Net Pay' ? 'Net Salary' : h)).concat(['OT Hours'])
  const rows = S.rows.map(r => ({ ...r, 'Net Salary': r['Net Pay'], 'OT Hours': '0' }))
  const up = await api.call('POST', '/mapping/uploads', { multipart: multipart(csv(`golden-client-${runTag}-revised.csv`, H2, rows)) })
  expect(up.status).toBe(201)
  expect(up.body.template_matches.find(m => m.id === S.template)?.overlap_pct).toBeGreaterThanOrEqual(80)
  const v = (await api.get(`/mapping/uploads/${up.body.id}?template_id=${S.template}`)).body
  // PG-L06: OT Hours carries only zeros, so it is counted apart as a new empty column
  expect(v.template.drift).toMatchObject({ changed: true, missing_in_file: ['net pay', 'skill'], new_in_file: ['Net Salary'], renamed: [], new_empty_columns: 1 })
  expect(v.columns.filter(c => c.source !== 'template').map(c => c.header).sort()).toEqual(['Net Salary', 'OT Hours'])
  const m = Object.fromEntries(v.columns.map(c => [c.header, c.target]))
  expect(m['Net Salary']).toBe('net_paid')
  expect(m['OT Hours']).toBe('ot_hours')
  const c = await api.post(`/mapping/uploads/${up.body.id}/convert`, { mappings: m, defaults: {}, name: `golden payroll ${P}`, template_id: S.template, template_version: 1 })
  expect(c.status, JSON.stringify(c.body).slice(0, 400)).toBe(201)
  S.ds = c.body.dataset.id
  expect(c.body.dataset.provenance).toContain('Golden client payroll')
})

test('GJ-04 validate at Free, Basic, Premium and Platinum; each lower tier lists the checks that did not run', async () => {
  const ds = (await api.get('/datasets/' + S.ds)).body
  expect(ds.employees).toHaveLength(8)
  for (const r of S.rows) {
    const m = ds.months.find(x => x.employee_code === r['Emp ID'])
    expect(m.gross, r['Emp ID']).toBe(r['Gross Earnings'])
    expect(m.net_paid).toBe(r['Net Pay'])
    expect(m.earnings.conveyance).toBe('1600.00')
    expect(m.days_worked).toBe(String(PRESENT))
    expect(ds.employees.find(e => e.code === r['Emp ID']).contractor ?? '').toBe(r['Agency Firm Nm'])
  }
  const ranks = ['free', 'basic', 'premium', 'platinum']
  let prev = 0
  for (const tier of ranks) {
    const r = await api.post('/validations', { dataset_id: S.ds, periods: [P], tier })
    expect(r.status, tier).toBe(200)
    const locked = new Set(r.body.rules.filter(x => x.status === 'locked').map(x => x.tier))
    for (const h of ranks.slice(ranks.indexOf(tier) + 1)) expect([...locked], `${tier}: ${h} rules listed as not run`).toContain(h)
    for (const h of ranks.slice(0, ranks.indexOf(tier) + 1)) expect([...locked], `${tier}: own tier locked`).not.toContain(h)
    if (tier === 'platinum') expect(r.body.checks_run).toBeGreaterThanOrEqual(prev) // Platinum's rules may not apply to this data
    else expect(r.body.checks_run).toBeGreaterThan(prev)
    prev = r.body.checks_run
    const bad = r.body.findings.filter(f => /^FREE_(GROSS|NET|DED)/.test(f.check) || ['STAT-103', 'STAT-104', 'RECON-006', 'PF-005', 'ESI-004'].includes(f.check))
    expect(bad.map(f => `${f.check}: ${f.message}`), `${tier}: findings contradicted by the data`).toEqual([])
  }
  await freshPage()
  await page.goto('/records/workspace/runs/new/validation')
  await expect(page.getByRole('form', { name: 'Validation settings' }), S.pageErrors.join('\n')).toBeVisible({ timeout: 30_000 })
  await shot(page, '04-validation')
})

test('GJ-05 applicability per location, the central sphere and the why view', async () => {
  expect((await api.post('/scope/versions', { period: P, note: 'golden journey' })).status).toBe(201)
  const rows = (await api.get('/scope/applicability')).body.rows.filter(x => x.status === 'applicable')
  const acts = {}
  for (const x of rows) (acts[x.location_name] ||= new Set()).add(x.act_code)
  const want = {
    'Golden Pune factory': [['factories', 'pf', 'esi'], ['clra', 'se']],
    'Golden Bengaluru office': [['se', 'pf', 'esi'], ['clra', 'factories']],
    'Golden Chennai contract site': [['clra'], ['factories', 'se']],
    'Golden Gurugram CPSU site': [['clra'], ['factories', 'se']],
  }
  for (const [n, [yes, no]] of Object.entries(want)) {
    for (const a of yes) expect([...acts[n]], `${n} has ${a}`).toContain(a)
    for (const a of no) expect([...acts[n]], `${n} has no ${a}`).not.toContain(a)
  }
  const gg = rows.filter(x => /Gurugram/.test(x.location_name) && x.act_code === 'clra')
  const ch = rows.filter(x => /Chennai/.test(x.location_name) && x.act_code === 'clra')
  for (const x of gg) expect(x.format_id).toContain('central')
  for (const x of ch) expect(x.format_id).toContain('tamil-nadu')
  const why = (await api.get(`/scope/items/${gg[0].item_id}/why`)).body.why
  expect(why.triggers.join(' ')).toContain('contractor_site')
  expect(why.regime).toBe('pre_code')
  expect(why.variant).toContain('Central')
})

test('GJ-06 quick bundles: registers per location and per contractor; a sample register reconciles row by row and in total', async () => {
  // the month for every location, previewed (the full month is about 130 registers: the API twin renders it with a fake renderer)
  const pv = await api.post('/quick-bundles/preview', { preset: 'month_registers', dataset_id: S.ds, period_from: P, period_to: P })
  expect(pv.status).toBe(200)
  expect(pv.body.locations).toBe(4)
  expect(pv.body.location_names.sort()).toEqual(Object.values(LOCS).map(l => l.name).sort())
  for (const a of ['CLRA', 'FACTORIES', 'SE']) expect(pv.body.by_act[a], a).toBeGreaterThan(0)
  const qb = (await api.get('/quick-bundles')).body
  expect(qb.contractors.map(c => c.name).sort()).toEqual(Object.values(CON).flat().sort())
  const perCon = {}
  for (const [site, cons] of Object.entries(CON)) {
    for (const c of cons) {
      const r = await api.post('/quick-bundles/preview', { preset: 'clra', dataset_id: S.ds, contractor: c, period_from: P, period_to: P })
      expect(r.status, c).toBe(200)
      expect(r.body.location_names).toEqual([site])
      expect(r.body.registers, c).toBeGreaterThan(0)
      perCon[c] = r.body.registers
    }
  }
  expect(perCon[CON['Golden Chennai contract site'][0]]).toBe(perCon[CON['Golden Chennai contract site'][1]])
  // rendered: the contractor pack for one contractor at the two-contractor site
  const alpha = CON['Golden Chennai contract site'][0]
  const run = await api.post('/quick-bundles/run', { preset: 'clra', dataset_id: S.ds, contractor: alpha, period_from: P, period_to: P })
  expect(run.status, JSON.stringify(run.body)).toBe(202)
  const b = await waitJob(api, '/bundles/' + run.body.id, 840_000)
  S.bundle = b
  expect(b.items).toHaveLength(perCon[alpha])
  for (const it of b.items) {
    expect(it.location_name).toBe('Golden Chennai contract site')
    if (it.status !== 'done') expect(it.error, `${it.format_id} failed`).toMatch(/blocked/)
    if (it.contractor) {
      expect(it.contractor).toBe(alpha)
      expect(it.pdf_path).toContain(`/Contractor - ${alpha}/`)
    }
  }
  expect(b.items.filter(x => x.contractor === alpha && x.status === 'done').length).toBeGreaterThan(0)
  // a sample register: Tamil Nadu CLRA Form XXVII for one contractor lists only its workers, and its total reconciles
  const wages = b.items.filter(x => x.contractor === alpha && x.status === 'done' && /xxvii.*wages/.test(x.format_id))
  const it = wages.find(x => x.format_id === 'clra-tamil-nadu-form-xxvii-register-of-wages') || wages[0]
  expect(it, 'Form XXVII for Alpha').toBeTruthy()
  const xl = await api.get(`/bundles/${b.id}/files/${it.n}?type=xlsx`)
  expect(xl.status).toBe(200)
  const f = path.join(outDir, `golden-xxvii-${runTag}.xlsx`)
  fs.writeFileSync(f, xl.body)
  const sheet = Object.values(JSON.parse(execFileSync('python3', ['-I', path.join(scenariosDir, 'xlsx_tool.py'), 'cells', f], { encoding: 'utf-8' })).sheets)[0]
  const head = sheet.find(r => r.includes('Gross wages'))
  const gi = head.indexOf('Gross wages'), ni = head.indexOf('Net wages'), pi = head.indexOf('Provident Fund'), ei = head.indexOf('E.S.I')
  const mine = ofLoc('Golden Chennai contract site').filter(r => r['Agency Firm Nm'] === alpha)
  const body = sheet.filter(r => mine.some(m => r.includes(m['Employee Name'])))
  expect(body).toHaveLength(mine.length)
  for (const r of mine) {
    const row = body.find(x => x.includes(r['Employee Name']))
    expect(+row[gi]).toBe(r._n.gross)
    expect(+row[ni]).toBe(r._n.net)
    expect(+row[pi]).toBe(r._n.pf)
    expect(+row[ei]).toBe(r._n.esi)
  }
  for (const other of S.rows.filter(r => r['Agency Firm Nm'] && r['Agency Firm Nm'] !== alpha)) expect(sheet.flat().join('|')).not.toContain(other['Employee Name'])
  const total = sheet.find(r => r[0] === 'Total' && r.length > gi && r[gi] !== '')
  expect(+total[gi]).toBe(sum(mine, n => n.gross))
  expect(+total[ni]).toBe(sum(mine, n => n.net))
  const pdf = await api.get(`/bundles/${b.id}/files/${it.n}`)
  expect(pdf.body.subarray(0, 5).toString()).toBe('%PDF-')
  expect(pdfText(pdf.body, 'xxvii.pdf')).toContain(alpha.split(' ')[0])
  await freshPage()
  await page.goto(`/records/workspace/runs/${b.id}/preview`)
  await expect(page.getByRole('region', { name: 'Bundle items' }).locator('tbody tr'), S.console.slice(-15).join('\n')).toHaveCount(b.items.length, { timeout: 30_000 })
  await shot(page, '06-contractor-pack')
})

test('GJ-07 returns files: ECR, ESIC and PT reconcile; LWF says it is not generated; qa/verify_ecr.py passes', async () => {
  const items = (await api.get(`/returns?from=${P}&to=${P}`)).body.items
  const dir = path.join(outDir, `golden-ecr-${runTag}`)
  fs.rmSync(dir, { recursive: true, force: true })
  fs.mkdirSync(dir, { recursive: true })
  const seen = { ecr: 0, esi: 0, pt: 0, lwf: 0 }
  for (const x of items) {
    const r = await api.post(`/returns/${x.id}/generate`, { dataset_id: S.ds })
    if (/^LWF/.test(x.obligation)) {
      seen.lwf++
      expect(r.status).toBe(422)
      expect(r.body.code).toBe('format_not_supported')
      continue
    }
    expect(r.status, `${x.obligation} ${x.location_name}: ${JSON.stringify(r.body).slice(0, 300)}`).toBe(200)
    expect(['ready', 'ready_with_warnings']).toContain(r.body.status)
    const mine = ofLoc(x.location_name), t = r.body.totals
    if (/^EPF/.test(x.obligation)) {
      seen.ecr++
      expect(+t.members).toBe(mine.length)
      expect(+t.gross_wages).toBe(sum(mine, n => n.gross))
      expect(+t.epf_wages).toBe(sum(mine, n => Math.min(n.basic + n.da, 15000)))
      expect(+t.epf_contri_remitted).toBe(sum(mine, n => n.pf))
      for (const f of r.body.files.filter(f => f.name.endsWith('.txt'))) fs.writeFileSync(path.join(dir, f.name), (await api.get(`/returns/${x.id}/files/${encodeURIComponent(f.name)}`)).body)
    } else if (/^ESI/.test(x.obligation)) {
      seen.esi++
      expect(+t.members).toBe(mine.length)
      expect(t.ee_contribution).toBe(money(sum(mine, n => n.esi)))
      expect(t.total_monthly_wages).toBe(money(sum(mine, n => n.gross)))
    } else if (/^Professional/.test(x.obligation)) {
      seen.pt++
      expect(t.pt_payable).toBe(money(sum(mine, n => n.pt)))
    }
  }
  expect(seen).toEqual({ ecr: 4, esi: 4, pt: 2, lwf: 1 })
  fs.writeFileSync(path.join(dir, 'ds.json'), JSON.stringify((await api.get('/datasets/' + S.ds)).body))
  fs.writeFileSync(path.join(dir, 'locs.json'), JSON.stringify((await api.get('/locations')).body))
  const out = execFileSync('python3', ['-I', path.join(repo, 'qa', 'verify_ecr.py'), path.join(dir, 'ds.json'), path.join(dir, 'locs.json'), dir], { encoding: 'utf-8' })
  expect(out).toContain('8 member lines verified')
  expect(out).not.toMatch(/^FAIL/m)
})

test('GJ-08 notices for every location', async () => {
  const r = await api.post('/notices/packs', { location_ids: Object.values(S.loc), languages: ['en'] })
  expect(r.status, JSON.stringify(r.body)).toBe(202)
  const pk = await waitJob(api, '/notices/packs/' + r.body.id, 600_000)
  expect(['done', 'partial']).toContain(pk.status)
  for (const id of Object.values(S.loc)) expect(pk.files.filter(f => f.location_id === id).length, id).toBeGreaterThan(0)
  const zip = await api.get(`/notices/packs/${pk.id}/download.zip`)
  expect(zip.status).toBe(200)
  expect(readZip(zip.body).size).toBeGreaterThanOrEqual(pk.files.length)
})

test('GJ-09 advisory report for each audience: citations, penalties and next steps; the PDF', async () => {
  for (const aud of ['payroll', 'compliance', 'management']) {
    const r = await api.get(`/advisory?period=${P}&dataset_id=${S.ds}&audience=${aud}`)
    expect(r.status, aud).toBe(200)
    expect(r.body).toMatchObject({ label: 'Advisory, not legal advice', regime: 'pre_code', audience: aud })
    expect(r.body.groups.length, `${aud} groups`).toBeGreaterThan(0)
    expect(r.body.next_steps.length, `${aud} next steps`).toBeGreaterThan(0)
    expect(r.body.penalties.length, `${aud} penalties`).toBeGreaterThan(0)
    for (const g of r.body.groups) for (const pa of g.paras) {
      expect(pa.provision?.citation?.legal_ref, `${aud} ${pa.no} citation`).toBeTruthy()
      expect(pa.recommendation, `${aud} ${pa.no} recommendation`).toBeTruthy()
    }
    for (const p of r.body.penalties) {
      expect(p.fine_imprisonment, `${aud} penalty ${p.id}`).toBeTruthy()
      expect(p.sources.length, `${aud} penalty ${p.id} sources`).toBeGreaterThan(0)
    }
    for (const n of r.body.next_steps) {
      expect(n.action).toBeTruthy()
      expect(n.owner).toBeTruthy()
    }
    if (aud === 'management') expect(JSON.stringify(r.body), 'no employee data for management').not.toMatch(/"GJ0\d\d/)
    const pdf = await api.get(`/advisory/report.pdf?period=${P}&dataset_id=${S.ds}&audience=${aud}`)
    expect(pdf.status, `${aud} PDF`).toBe(200)
    expect(pdf.body.subarray(0, 5).toString()).toBe('%PDF-')
    const text = pdfText(pdf.body, `advisory-${aud}.pdf`).replace(/\s+/g, ' ')
    expect(text).toContain('not legal advice')
    expect(text).toContain(r.body.audience_label)
  }
  expect((await api.get(`/advisory?period=${P}&dataset_id=${S.ds}&audience=board`)).status).toBe(400)
})

test('GJ-10 a missing-information request is answered by another member and creates a new dataset version', async () => {
  S.prep = email('goldenprep')
  S.rev = email('goldenrev')
  const p = await api.post('/members', { email: S.prep, name: 'Golden preparer (synthetic)', role: 'company_user', initial_password: PASSWORD })
  expect(p.status).toBe(201)
  const v = await api.post('/members', { email: S.rev, name: 'Golden reviewer (synthetic)', role: 'reviewer', initial_password: PASSWORD })
  expect(v.status).toBe(201)
  S.revId = v.body.id
  const cand = (await api.get('/requests/candidates?bundle_id=' + S.bundle.id)).body
  expect(cand.groups.map(g => g.field)).toContain('emp.bank_ifsc')
  const rq = await api.post('/requests', { bundle_id: S.bundle.id, fields: ['emp.bank_ifsc'], assignee_id: p.body.id, title: 'Bank IFSC for the wage registers', message: 'Please supply the IFSC codes.', due_date: '2026-10-31' })
  expect(rq.status, JSON.stringify(rq.body)).toBe(201)
  expect(rq.body.item_count).toBeGreaterThan(0)
  const asked = new Set(rq.body.items.map(x => x.employee_code))
  for (const c of asked) expect(ofLoc('Golden Chennai contract site').map(r => r['Emp ID']), 'only the pack\'s workers are asked').toContain(c)
  const pc = await ctx.browser().newContext()
  const papi = new Api(pc.request)
  await papi.login(S.prep)
  const ans = await papi.post(`/requests/${rq.body.id}/answer`, { answers: rq.body.items.map((_, i) => ({ index: i, value: `SYNB0000${100 + i}` })), submit: true })
  expect(ans.status).toBe(200)
  expect(ans.body.status).toBe('answered')
  await pc.close()
  const d = await api.post(`/requests/${rq.body.id}/decision`, { decision: 'accept', note: 'checked against the bank letters' })
  expect(d.status).toBe(200)
  expect(d.body.status).toBe('validated') // R11.06: answers checked and applied (stored "accepted" reads as validated)
  const nd = (await api.get('/datasets/' + d.body.result_dataset_id)).body
  expect(nd.id).not.toBe(S.ds)
  expect(nd.name).toContain('v2')
  expect(nd.provenance).toContain('Golden preparer')
  for (const e of nd.employees) {
    if (asked.has(e.code)) expect(e.bank_ifsc).toMatch(/^SYNB0000/)
    else expect(e.bank_ifsc ?? '').toBe('')
  }
  for (const e of (await api.get('/datasets/' + S.ds)).body.employees) expect(e.bank_ifsc ?? '').toBe('')
  // R11.06 / R12.04: resolving needs output from the new version, and an approval covers the dataset version
  const early = await api.post(`/requests/${rq.body.id}/decision`, { decision: 'resolve', note: 'regenerated' })
  expect(early.status).toBe(409)
  expect(early.body.code).toBe('not_regenerated')
  const regen = await api.post('/quick-bundles/run', { preset: 'clra', dataset_id: nd.id, contractor: CON['Golden Chennai contract site'][0], period_from: P, period_to: P })
  expect(regen.status, JSON.stringify(regen.body)).toBe(202)
  S.bundle = await waitJob(api, '/bundles/' + regen.body.id, 840_000)
  expect(S.bundle.items.filter(x => x.status === 'done').length).toBeGreaterThan(0)
  const res = await api.post(`/requests/${rq.body.id}/decision`, { decision: 'resolve', note: 'the regenerated pack uses the answers' })
  expect(res.status, JSON.stringify(res.body)).toBe(200)
  expect(res.body.status).toBe('resolved')
  expect(res.body.resolved_bundle_id).toBeTruthy()
})

test('GJ-11 approved by a different user, signed digitally and by hand (D-025), delivered by link, the receipt recorded', async ({ browser }) => {
  const early = await api.post('/delivery/links', { subject_type: 'bundle', subject_id: S.bundle.id, recipient: { kind: 'external', name: 'Synthetic Auditor' } })
  expect(early.status).toBe(409)
  const ap = await api.post('/approvals', { subject_type: 'bundle', subject_id: S.bundle.id, reviewer_id: S.revId, note: 'October 2025 registers' })
  expect(ap.status, JSON.stringify(ap.body)).toBe(201)
  const self = await api.post(`/approvals/${ap.body.id}/decision`, { decision: 'approve', note: 'self check', expected_version_hash: ap.body.version_hash })
  expect(self.status).toBe(403)
  expect(self.body.code).toBe('maker_checker')
  const rc = await browser.newContext()
  const rapi = new Api(rc.request)
  await rapi.login(S.rev)
  const dec = await rapi.post(`/approvals/${ap.body.id}/decision`, { decision: 'approve', note: 'totals and contractor registers checked', expected_version_hash: ap.body.version_hash })
  expect(dec.status).toBe(200)
  expect(dec.body.status).toBe('approved')
  expect(dec.body.decided_by_name).toContain('Golden reviewer')
  S.rapi = rapi
  S.rctx = rc
  // D-025 (enforced): nothing is delivered or locked while a register is unsigned
  let sig = (await api.get(`/bundles/${S.bundle.id}/signatures`)).body
  expect(sig).toMatchObject({ blocked: true, enforcement: 'enforce' })
  expect(sig.unsigned).toBe(sig.registers.length)
  const undelivered = await api.post('/delivery/links', { subject_type: 'bundle', subject_id: S.bundle.id, recipient: { kind: 'external', name: 'Synthetic Auditor' } })
  expect(undelivered.status).toBe(409)
  expect(undelivered.body.code).toBe('unsigned_registers')
  const unlocked = await rapi.post(`/bundles/${S.bundle.id}/lock`, { confirm: true, comment: 'unsigned' })
  expect(unlocked.status).toBe(409)
  expect(unlocked.body.code).toBe('unsigned_registers')
  // sign in the pack page: one register by hand (scan of its signed pages), the rest digitally with the test certificate
  await freshPage()
  await page.goto(`/records/workspace/runs/${S.bundle.id}/delivery`) // the sign step is part of Delivery
  const box = page.locator('[data-test=bundle-sign]')
  await expect(box.locator('[data-test=bs-blocker]')).toBeVisible({ timeout: 30_000 })
  const scanFile = path.join(outDir, `golden-signed-scan-${runTag}.pdf`)
  fs.writeFileSync(scanFile, (await api.get(`/bundles/${S.bundle.id}/files/${sig.registers[0].n}`)).body)
  await box.locator('[data-test=bs-hand] summary').click()
  await box.getByLabel('Signed by').fill('Asha Rao (synthetic signatory)')
  await box.locator(`[data-test=bs-scan-${sig.registers[0].n}]`).setInputFiles(scanFile)
  await expect(box.locator('[data-test=bs-msg]')).toContainText(`Register ${sig.registers[0].n} recorded as signed by hand`)
  await box.locator('[data-test=bs-sign]').click()
  await expect(box.locator('[data-test=bs-msg]')).toContainText(/Signed \d+ register\(s\) as version 1/, { timeout: 120_000 })
  await shot(page, '11-signed')
  // registers the employer may not sign (a contractor's own) are signed by hand by that party and scanned
  sig = (await api.get(`/bundles/${S.bundle.id}/signatures`)).body
  for (const r of sig.registers.filter(x => !x.signed)) {
    const up = await api.call('POST', `/bundles/${S.bundle.id}/items/${r.n}/hand-signed`, { multipart: { file: { name: 'signed-pages.pdf', mimeType: 'application/pdf', buffer: fs.readFileSync(scanFile) }, signatory: 'Contractor signatory (synthetic)' } })
    expect(up.status, JSON.stringify(up.body)).toBe(201)
  }
  sig = (await api.get(`/bundles/${S.bundle.id}/signatures`)).body
  expect(sig).toMatchObject({ blocked: false, unsigned: 0 })
  const kinds = sig.registers.map(r => r.signed)
  expect(kinds).toContain('digital')
  expect(kinds).toContain('hand')
  const ln = await api.post('/delivery/links', { subject_type: 'bundle', subject_id: S.bundle.id, expires_in_hours: 48, note: 'October registers', recipient: { kind: 'external', name: 'Synthetic Auditor', email: 'auditor@example.test' } })
  expect(ln.status, JSON.stringify(ln.body)).toBe(201)
  const tok = ln.body.token || String(ln.body.url).split('/').pop()
  const pub = await browser.newContext({ acceptDownloads: true })
  const ppage = await pub.newPage()
  await ppage.goto('/records/shared/' + tok)
  await expect(ppage.locator('[data-test=shared-info]')).toBeVisible()
  await shot(ppage, '11-shared-link')
  const papi = new Api(pub.request)
  const info = await papi.get('/shared/' + tok)
  expect(info.body.approved).toBe(true)
  // D-025: the recipient downloads the signed registers, not the unsigned render
  expect(ln.body).toMatchObject({ signed_pack: true, artefact_sha256: info.body.artefact_sha256, approval_id: ap.body.id, version_hash: ap.body.version_hash })
  expect(info.body).toMatchObject({ signed_pack: true, approved_sha256: S.bundle.zip_sha256 })
  expect(info.body.artefact_sha256).not.toBe(S.bundle.zip_sha256)
  await expect(ppage.locator('[data-test=shared-signed]')).toContainText('SIGNATURES-MANIFEST.json')
  const [download] = await Promise.all([ppage.waitForEvent('download'), ppage.getByRole('button', { name: 'Download file' }).click()])
  expect(download.suggestedFilename()).toMatch(/-signed\.zip$/)
  const got = fs.readFileSync(await download.path())
  expect(sha256(got)).toBe(info.body.artefact_sha256)
  await pub.close()
  const files = readZip(got)
  const man = JSON.parse(files.get('SIGNATURES-MANIFEST.json').toString('utf8'))
  expect(man.approved).toMatchObject({ approval_id: ap.body.id, version_hash: ap.body.version_hash, zip_sha256: S.bundle.zip_sha256 })
  expect(man.registers).toHaveLength(sig.registers.length)
  expect(man.unsigned).toBe(0)
  expect(man.digital).toBeGreaterThan(0)
  expect(man.hand).toBeGreaterThan(0)
  const state = Object.fromEntries(sig.registers.map(r => [r.n, r.signed]))
  const scanBytes = fs.readFileSync(scanFile)
  for (const m of man.registers) {
    const f = files.get(m.path)
    expect(f, `register ${m.n} in the pack`).toBeTruthy()
    expect(sha256(f), `register ${m.n} hash`).toBe(m.sha256)
    expect(m.signature, `register ${m.n} signature`).toBe(state[m.n])
    if (m.signature === 'digital') {
      expect(m.format).toBe('PAdES (ETSI.CAdES.detached)')
      expect(f.toString('latin1')).toContain('/ETSI.CAdES.detached')
      expect(m.sha256).not.toBe(m.approved_sha256)
    } else {
      expect(f.equals(scanBytes), `register ${m.n} is the uploaded scan`).toBe(true)
    }
  }
  const rcpt = (await api.get('/delivery/receipts?subject_id=' + S.bundle.id)).body.receipts
  expect(rcpt).toHaveLength(1)
  expect(rcpt[0]).toMatchObject({ channel: 'link', approved: true, artefact_sha256: info.body.artefact_sha256 })
  // the approval keeps its decision and hash and records the signed pack made from it
  const apv = (await api.get(`/approvals/${ap.body.id}`)).body
  expect(apv).toMatchObject({ status: 'approved', version_hash: ap.body.version_hash })
  expect(apv.signed_copies.map(c => c.sha256)).toEqual([info.body.artefact_sha256])
  // the member's in-app ZIP is now the unsigned working copy, and says so
  expect((await api.get(`/bundles/${S.bundle.id}`)).body.signed_pack).toBe(true)
  expect(rcpt[0].who_label).toContain('Synthetic Auditor')
})

test('GJ-12 locked as final, the signed registers are the registers of record, the binder holds every register and return, the audit trail verifies', async () => {
  // a preparer cannot lock; the approver locks the approved version as final
  const pc = await ctx.browser().newContext()
  const papi = new Api(pc.request)
  await papi.login(S.prep)
  expect((await papi.post(`/bundles/${S.bundle.id}/lock`, { confirm: true, comment: 'x' })).status).toBe(403)
  await pc.close()
  const lk = await S.rapi.post(`/bundles/${S.bundle.id}/lock`, { confirm: true, comment: 'Final October 2025 registers, approved' })
  expect(lk.status).toBe(201)
  expect(lk.body.zip_sha256).toBe(S.bundle.zip_sha256)
  expect(lk.body.locked_name).toContain('Golden reviewer')
  await S.rctx.close()
  expect((await api.post(`/bundles/${S.bundle.id}/lock`, { confirm: true, comment: 'again' })).status).toBe(409)
  expect((await api.get(`/bundles/${S.bundle.id}/lock`)).body.intact).toBe(true)
  // D-025: the latest signed copy of each register is the employer's register of record
  const done = S.bundle.items.filter(x => x.status === 'done').length
  // with a retention period of 36 months, each record is kept until its signing date plus three years
  const ret = await api.put('/privacy/retention', { bundles_months: 36, datasets_months: 0 })
  expect(ret.status, JSON.stringify(ret.body)).toBe(200)
  const recs = (await api.get(`/registers-of-record?period=${P}`)).body.registers
  expect(recs).toHaveLength(done)
  expect(new Set(recs.map(r => r.signed))).toEqual(new Set(['digital', 'hand']))
  for (const r of recs) expect(r.keep_until, `retention of ${r.title}`).toBe(`${Number(r.signed_at.slice(0, 4)) + 3}${r.signed_at.slice(4, 10)}`)
  const dig = recs.find(r => r.signed === 'digital')
  const file = await api.get(dig.download.replace(/^\/api\/v2/, ''))
  expect(file.status).toBe(200)
  expect(file.body.subarray(0, 5).toString()).toBe('%PDF-')
  expect(file.body.toString('latin1')).toContain('/ByteRange')
  await freshPage()
  await page.goto('/records/workspace/inspection-packs/new')
  const ror = page.locator('[data-test=registers-of-record]')
  await expect(ror).toBeVisible({ timeout: 30_000 })
  await ror.scrollIntoViewIfNeeded()
  await shot(page, '12-registers-of-record')
  const bz = await api.get(`/binder/export.zip?period_from=${P}&period_to=${P}&include=registers,returns,records`)
  expect(bz.status).toBe(200)
  const files = readZip(bz.body)
  for (const it of S.bundle.items.filter(x => x.status === 'done')) expect(files.has('Registers/' + it.pdf_path), it.pdf_path).toBe(true)
  const [head, ...man] = parseCsv(files.get('manifest.csv').toString('utf8'))
  expect(head[0]).toBe('section')
  const regs = man.filter(r => r[0] === 'register'), rets = man.filter(r => r[0] === 'return')
  expect(regs.length).toBe(S.bundle.items.filter(x => x.status === 'done').length)
  for (const r of regs) expect(r[7]).toContain('locked')
  expect(rets.length).toBeGreaterThan(0)
  for (const r of man.filter(r => r[5])) if (files.has(r[5])) expect(sha256(files.get(r[5])), r[5]).toBe(r[6])
  const verify = await api.get('/audit/verify')
  expect(verify.body.ok).toBe(true)
  const audit = (await api.get('/audit?limit=500')).body.items.map(e => e.action)
  expect(audit).toContain('pack.lock')
  const csvR = await api.get('/audit/export.csv')
  expect(csvR.status).toBe(200)
  expect(csvR.body.toString('utf8')).toMatch(/^time,org_id/)
})
