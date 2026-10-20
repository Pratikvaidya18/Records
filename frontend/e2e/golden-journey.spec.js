// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// GJ-01..GJ-12 golden journey: one continuous synthetic flow from onboarding a
// group to the advisory report, registers, returns, notices, information
// requests, approval, delivery, locking and the binder, with assertions at
// every step. It is the first item of the release pipeline; run it alone on
// a private stack (docs/project/RUNBOOK.md, "Golden journey"). The Go API
// twin is backend/platform/golden_flow_test.go.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { Api, email, PASSWORD, runTag, readZip, parseCsv, inspectXlsx, pdfText, outDir, here as scenariosDir, tableWorkbook, waitJob } from './scenarios/lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)

const SHOTS = path.join(scenariosDir, '..', '..', '..', 'docs', 'evidence', 'phase2', 'screens', 'G')
const repo = path.join(scenariosDir, '..', '..', '..')
const P = '2026-08' // a whole wage month before the EPF ceiling change
const S = {} // state carried through the journey

// ---------- synthetic group and payroll ----------
const LOCS = {
  PNQF: { name: 'Golden Pune factory', state: 'Maharashtra', pin: '411001', city: 'Pune', types: 'factory', gov: 'state', company: 'GIND' },
  BLRO: { name: 'Golden Bengaluru office', state: 'Karnataka', pin: '560001', city: 'Bengaluru', types: 'shop;commercial', gov: 'state', company: 'GIND' },
  CHNC: { name: 'Golden Chennai contract site', state: 'Tamil Nadu', pin: '600032', city: 'Chennai', types: 'contractor_site', gov: 'state', company: 'GSRV', pe: 'Golden Industries Pvt Ltd (synthetic)' },
  GGNC: { name: 'Golden Gurugram CPSU site', state: 'Haryana', pin: '122002', city: 'Gurugram', types: 'contractor_site', gov: 'central', company: 'GSRV', pe: 'Synthetic Central PSU Ltd' },
}
const CONTRACTORS = { CHNC: ['Alpha Facility Services LLP', 'Beta Logistics LLP'], GGNC: ['Gamma Services LLP'] }

function onboardingWorkbook() {
  const L = [['Location Code*', 'Location Name*', 'Company Code', 'Establishment Code', 'Address*', 'Pincode*', 'State', 'City', 'District', 'MW Zone', 'Establishment Types*', 'Appropriate Government', 'Activity Type', 'Industry Tags', 'Scenario tags', 'Headcount band', 'Start Date', 'Principal Employer', 'ISMW Licence', 'ISMW Home States', 'BOCW Project', 'BOCW Estimated Cost', 'BOCW Start', 'BOCW End', 'BOCW Cess Registration', 'Country']]
  for (const [code, l] of Object.entries(LOCS)) {
    L.push([code, l.name, l.company, '', `Synthetic address: ${code} Demo Road`, l.pin, l.state, l.city, l.city, code === 'PNQF' ? 'Zone I' : '', l.types, l.gov,
      code === 'PNQF' ? 'factory' : code === 'BLRO' ? 'office' : 'project', 'manufacturing', l.pe ? 'pe;contractor' : '', '20-49', '2024-04-01', l.pe || '', '', '', '', '', '', '', '', 'IN'])
  }
  const C = [['Location Code*', 'Contractor Name*', 'Address', 'Licence No', 'Licence Valid To', 'Nature of Work', 'Max Workers']]
  for (const [code, names] of Object.entries(CONTRACTORS)) names.forEach((n, i) => C.push([code, n, `Synthetic contractor address ${i + 1}`, `SYN-CLRA-${code}-${i + 1}`, '2027-03-31', 'Housekeeping', '30']))
  return tableWorkbook(`golden-onboarding-${runTag}.xlsx`, {
    Entities: [['Company Code*', 'Legal Name*', 'Common Name', 'PAN', 'GSTIN', 'CIN', 'Legal Form', 'Registered Address', 'State', 'Parent Company Code', 'Industry', 'Country'],
      ['GIND', 'Golden Industries Pvt Ltd (synthetic)', 'Golden Industries', '', '', '', 'private_limited', 'Synthetic address: 1 Demo Road, Pune', 'Maharashtra', '', 'manufacturing', 'IN'],
      ['GSRV', 'Golden Services Pvt Ltd (synthetic)', 'Golden Services', '', '', '', 'private_limited', 'Synthetic address: 2 Demo Road, Chennai', 'Tamil Nadu', 'GIND', 'facility_services', 'IN']],
    Locations: L, Contractors: C,
    Registrations: [['Location Code*', 'Registration Key*', 'Number*', 'Valid To'], ['PNQF', 'factory_licence', 'SYN-MH-FAC-1', '2027-12-31'], ['PNQF', 'pf_code', 'SYN-MH-PF-1', ''], ['PNQF', 'esi_code', 'SYN-MH-ESI-1', ''],
      ['BLRO', 'se', 'SYN-KA-SE-1', ''], ['CHNC', 'clra_rc', 'SYN-TN-CLRA-RC-1', ''], ['GGNC', 'clra_rc', 'SYN-CL-CLRA-RC-1', '']],
  })
}

// Client-format payroll: two employees per location; contractor sites carry the contractor firm.
// Figures reconcile by construction and are re-derived by hand in the checks below:
// gross = basic + DA + HRA + conveyance; PF = 12% of min(basic+DA, 15000); ESI = 0.75% of gross rounded up (gross ≤ 21000);
// PT = 200 in Maharashtra for men above 10,000 (0 elsewhere here); net = gross − PF − ESI − PT.
const H = ['Emp ID', 'Employee Name', 'Gender', 'DOB', 'Date of Joining', 'Branch', 'Contractor Firm', 'Wage Month', 'Basic Salary', 'D.A.', 'HRA', 'Conv Allow', 'Gross Earnings', 'PF Deduction', 'ESIC Ded', 'Prof Tax', 'Total Deductions', 'Net Pay', 'Days Present', 'UAN No', 'ESI IP No', 'Skill']
function people() {
  const rows = []
  let n = 0
  for (const [code, l] of Object.entries(LOCS)) {
    for (let k = 0; k < 2; k++) {
      n++
      const basic = 9000 + n * 250, da = 2000, hra = 4000, conv = 1600
      const gross = basic + da + hra + conv
      const pf = Math.round(Math.min(basic + da, 15000) * 0.12)
      const esi = gross <= 21000 ? Math.ceil(gross * 0.0075) : 0
      const gender = k ? 'F' : 'M'
      const pt = l.state === 'Maharashtra' && gender === 'M' && gross > 10000 ? 200 : 0
      const contractor = CONTRACTORS[code] ? CONTRACTORS[code][k % CONTRACTORS[code].length] : ''
      rows.push({ 'Emp ID': `GJ${String(n).padStart(3, '0')}`, 'Employee Name': `Golden Employee ${n}`, Gender: gender, DOB: `199${n % 9}-0${1 + (n % 8)}-15`, 'Date of Joining': '2024-04-01',
        Branch: l.name, 'Contractor Firm': contractor, 'Wage Month': P, 'Basic Salary': basic.toFixed(2), 'D.A.': da.toFixed(2), HRA: hra.toFixed(2), 'Conv Allow': conv.toFixed(2),
        'Gross Earnings': gross.toFixed(2), 'PF Deduction': pf.toFixed(2), 'ESIC Ded': esi.toFixed(2), 'Prof Tax': pt.toFixed(2), 'Total Deductions': (pf + esi + pt).toFixed(2),
        'Net Pay': (gross - pf - esi - pt).toFixed(2), 'Days Present': '26', 'UAN No': String(101100000000 + n), 'ESI IP No': String(3100000000 + n), Skill: 'skilled' })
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
const multipart = (f, type = 'text/csv') => ({ file: { name: path.basename(f), mimeType: type, buffer: fs.readFileSync(f) } })
const shot = (page, name) => page.screenshot({ path: path.join(SHOTS, `GJ-${name}.png`) })

let api, admin, page, ctx
test.beforeAll(async ({ browser }) => {
  ctx = await browser.newContext({ acceptDownloads: true })
  page = await ctx.newPage()
  api = new Api(ctx.request)
})
test.afterAll(async () => { await ctx?.close() })

test('GJ-01 sign up and onboard a group: 2 companies, 4 locations, contractors, central sphere, by bulk upload', async () => {
  admin = email('golden')
  await page.goto('/records/sign-up')
  await page.getByLabel('Your name').fill('Golden Admin (synthetic)')
  await page.getByLabel('Work email').fill(admin)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByLabel('Organisation name').fill(`Golden Group ${runTag} (synthetic)`)
  await page.getByRole('button', { name: 'Create account' }).click()
  await page.waitForURL(/\/records\/onboarding/)
  const me = await api.me()
  expect(me.role).toBe('company_admin')
  api.csrf = me.csrf
  const imp = await api.call('POST', '/onboarding/imports', { multipart: multipart(onboardingWorkbook(), 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet') })
  expect(imp.status, JSON.stringify(imp.body)).toBe(202)
  let job
  for (let i = 0; i < 100; i++) { job = (await api.get('/onboarding/imports/' + imp.body.id)).body; if (!['queued', 'validating'].includes(job.status)) break; await page.waitForTimeout(300) }
  expect(job.status, job.message).toBe('ready')
  expect(job.counts).toMatchObject({ entities_new: 2, locations_new: 4, contractors: 3 })
  const commit = await api.post(`/onboarding/imports/${imp.body.id}/commit`, {})
  expect(commit.status).toBe(200)
  expect(commit.body.status).toBe('done')
  const ents = (await api.get('/entities')).body.items
  S.ent = Object.fromEntries(ents.filter(e => e.code).map(e => [e.code, e.id]))
  expect(Object.keys(S.ent).sort()).toEqual(['GIND', 'GSRV'])
  const locs = await api.locations()
  S.loc = Object.fromEntries(Object.entries(LOCS).map(([code, l]) => [code, locs.find(x => x.name === l.name)]))
  for (const [code, l] of Object.entries(LOCS)) {
    const x = S.loc[code]
    expect(x, l.name).toBeTruthy()
    expect(x.state).toBe(l.state)
    expect(x.entity_id).toBe(S.ent[l.company])
    expect(x.appropriate_government).toBe(l.gov)
  }
  const prof = (await api.get(`/locations/${S.loc.CHNC.id}/profile`)).body.location.profile
  expect(prof.contractors.map(c => c.name).sort()).toEqual(CONTRACTORS.CHNC)
  // re-uploading the same workbook is idempotent
  const again = await api.call('POST', '/onboarding/imports', { multipart: multipart(onboardingWorkbook(), 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet') })
  let j2
  for (let i = 0; i < 100; i++) { j2 = (await api.get('/onboarding/imports/' + again.body.id)).body; if (!['queued', 'validating'].includes(j2.status)) break; await page.waitForTimeout(300) }
  expect(j2.counts.locations_unchanged).toBe(4)
  await page.goto('/records/workspace/locations')
  for (const l of Object.values(LOCS)) await expect(page.getByText(l.name).first()).toBeVisible()
  await shot(page, '01-group-locations')
  // a Basic+ plan for the downloads and checks later in the journey (TEST MODE)
  expect((await api.post('/checkout', { plan_id: 'platinum', tier: 'platinum', months: 1 })).status).toBe(201)
})

test('GJ-02 tailored template, client-format upload, mapping with synonyms and a saved template', async () => {
  const tpl = await api.call('POST', '/templates/input.xlsx', { data: { location_ids: Object.values(S.loc).map(l => l.id), period: P, tier: 'basic' }, headers: { Accept: '*/*' } })
  expect(tpl.status).toBe(200)
  const tf = path.join(outDir, `golden-tailored-${runTag}.xlsx`)
  fs.writeFileSync(tf, tpl.body)
  const sheets = inspectXlsx(tf).sheets
  for (const s of ['Employees', 'Monthly']) expect(Object.keys(sheets)).toContain(s)
  S.rows = people()
  const up = await api.call('POST', '/mapping/uploads', { multipart: multipart(csv(`golden-client-${P}.csv`, H, S.rows)) })
  expect(up.status, JSON.stringify(up.body).slice(0, 300)).toBe(201)
  S.upload1 = up.body.id
  const v = up.body
  const by = h => v.columns.find(c => c.header === h)
  expect(by('Emp ID').target).toBe('employee_code')
  expect(by('Basic Salary').target).toBe('earn_basic')
  expect(by('Branch').target).toBe('location_name')
  expect(by('Conv Allow').source).toBe('none')
  // organisation synonyms for the headers the dictionaries do not know
  for (const [label, target] of [['Conv Allow', 'earn_conveyance'], ['Contractor Firm', 'contractor'], ['ESIC Ded', 'deduct_esi'], ['ESI IP No', 'esi_no'], ['Prof Tax', 'deduct_pt'], ['Skill', 'skill_category'], ['Date of Joining', 'doj'], ['Days Present', 'days_worked']]) {
    const r = await api.post('/mapping/synonyms', { label, target })
    expect([201, 409], `${label}: ${JSON.stringify(r.body)}`).toContain(r.status)
  }
  const v2 = (await api.get(`/mapping/uploads/${S.upload1}`)).body
  expect(v2.columns.find(c => c.header === 'Conv Allow')).toMatchObject({ source: 'synonym', target: 'earn_conveyance' })
  S.mappings = Object.fromEntries(v2.columns.map(c => [c.header, c.target]))
  const open = v2.columns.filter(c => !c.target).map(c => c.header)
  expect(open, 'every column is decided').toEqual([])
  const t = await api.post('/mapping/templates', { name: 'Golden client payroll', mappings: S.mappings, defaults: {}, source_file: `golden-client-${P}.csv` })
  expect(t.status, JSON.stringify(t.body).slice(0, 300)).toBe(201)
  S.template = t.body.id
  await page.goto('/records/workspace/runs/new/mapping')
  await expect(page.getByRole('heading', { name: 'Upload and classify your own files' })).toBeVisible()
  await shot(page, '02-mapping')
})

test('GJ-03 a revised client file: template matched, drift shown, only the changed columns need a decision', async () => {
  // renamed: Net Pay → Net Salary; dropped: Skill; added: OT Hours
  const H2 = H.filter(h => h !== 'Skill').map(h => h === 'Net Pay' ? 'Net Salary' : h).concat(['OT Hours'])
  const rows = S.rows.map(r => ({ ...r, 'Net Salary': r['Net Pay'], 'OT Hours': '0' }))
  const up = await api.call('POST', '/mapping/uploads', { multipart: multipart(csv(`golden-client-${P}-revised.csv`, H2, rows)) })
  expect(up.status).toBe(201)
  S.upload2 = up.body.id
  expect(up.body.template_matches.find(m => m.id === S.template)?.overlap_pct).toBeGreaterThanOrEqual(80)
  const v = (await api.get(`/mapping/uploads/${S.upload2}?template_id=${S.template}`)).body
  expect(v.template.drift.changed).toBe(true)
  expect(v.template.drift.missing_in_file.sort()).toEqual(['net pay', 'skill'])
  expect(v.template.drift.new_in_file.sort()).toEqual(['Net Salary', 'OT Hours'])
  expect(v.columns.filter(c => c.source !== 'template').map(c => c.header).sort()).toEqual(['Net Salary', 'OT Hours'])
  S.mappings2 = Object.fromEntries(v.columns.map(c => [c.header, c.target]))
  S.mappings2['Net Salary'] = 'net_paid'
  S.mappings2['OT Hours'] = 'ot_hours'
  const put = await api.put(`/mapping/templates/${S.template}`, { name: 'Golden client payroll', mappings: S.mappings2, defaults: {}, expected_version: 1, confirm: true, note: 'revised layout' })
  expect(put.status).toBe(200)
})

test('GJ-04 convert, then validate at Free, Basic, Premium and Platinum; lower tiers show what did not run', async () => {
  const c = await api.post(`/mapping/uploads/${S.upload2}/convert`, { mappings: S.mappings2, defaults: {}, name: `golden payroll ${P}` })
  expect(c.status, JSON.stringify(c.body).slice(0, 400)).toBe(201)
  S.ds = c.body.dataset_id || c.body.id || c.body.dataset?.id
  const ds = (await api.get('/datasets/' + S.ds)).body
  expect(ds.employees).toHaveLength(8)
  for (const r of S.rows) {
    const m = ds.months.find(x => x.employee_code === r['Emp ID'])
    expect(m.gross, r['Emp ID']).toBe(r['Gross Earnings'])
    expect(m.net_paid).toBe(r['Net Pay'])
    expect(m.earnings.conveyance).toBe('1600.00')
  }
  expect(ds.employees.filter(e => e.contractor).map(e => e.contractor).sort()).toEqual(['Alpha Facility Services LLP', 'Beta Logistics LLP', 'Gamma Services LLP', 'Gamma Services LLP'])
  const ranks = ['free', 'basic', 'premium', 'platinum']
  S.validation = {}
  for (const tier of ranks) {
    const r = await api.post('/validations', { dataset_id: S.ds, periods: [P], tier })
    expect(r.status, tier).toBe(200)
    S.validation[tier] = r.body
    expect(r.body.checks_run).toBeGreaterThan(0)
    const higher = ranks.slice(ranks.indexOf(tier) + 1)
    const locked = (r.body.rules || []).filter(x => x.status === 'locked').map(x => x.tier)
    for (const h of higher) expect(locked, `${tier}: ${h} rules listed as not run`).toContain(h)
    if (!higher.length) expect(locked).toEqual([])
    for (const f of r.body.findings.filter(f => /^FREE_(GROSS_SUM|DED_SUM|NET)/.test(f.check))) throw new Error('arithmetic finding on reconciled data: ' + f.message)
  }
  expect(S.validation.free.checks_run).toBeLessThan(S.validation.platinum.checks_run)
  await page.goto('/records/workspace/runs/new/validation')
  await page.getByRole('form', { name: 'Validation settings' }).getByLabel('Dataset').selectOption({ label: `golden payroll ${P}` })
  await page.getByRole('radio', { name: /^Free/ }).check()
  await page.getByRole('button', { name: 'Run validation' }).click()
  await expect(page.getByRole('heading', { name: /^Results/ })).toBeVisible({ timeout: 60_000 })
  await shot(page, '04-validation-free')
})
