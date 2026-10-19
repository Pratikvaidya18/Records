// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-200..SC-215: onboarding at scale. Companies with 1, 1,000 and
// 10,000 locations of mixed types (S&E in several states, factory, contractor
// sites with several contractors, BOCW construction, ISMW, multi-type sites,
// central versus state appropriate government) are bulk-uploaded (CL-LOC-02),
// then employees, then a register bundle per type with the expected Acts.
// Timings are written to scale-timings.jsonl in the scenario artifacts.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, tableWorkbook, buildWorkbook, workforce, sheets, uploadFile, makeBundle, bundleZip, record, requireApiBin, startApi, stop, freePort, outDir } from './lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(900_000)

const HEAD = ['Location Code*', 'Location Name*', 'Address*', 'Pincode*', 'State', 'City', 'District', 'Activity Type*', 'Establishment Type*', 'Start Date', 'Scenario tags', 'Headcount band']
const PLACES = [['Karnataka', 'Bengaluru', '560001'], ['Maharashtra', 'Pune', '411001'], ['Tamil Nadu', 'Chennai', '600032'], ['Haryana', 'Gurugram', '122002'],
  ['Telangana', 'Hyderabad', '500032'], ['Gujarat', 'Ahmedabad', '380001'], ['West Bengal', 'Kolkata', '700001'], ['Uttar Pradesh', 'Lucknow', '226001'],
  ['Rajasthan', 'Jaipur', '302001'], ['Kerala', 'Kochi', '682001'], ['Odisha', 'Bhubaneswar', '751001'], ['Bihar', 'Patna', '800001']]
// [label, activity, establishment category, scenario tags] — the mix every company gets
const KINDS = [
  ['se', 'store', 'se', ''], ['office', 'office', 'se', ''], ['factory', 'factory', 'factory', ''], ['contractor', 'project', 'other', 'contractor'],
  ['bocw', 'project', 'construction', 'bocw'], ['multi', 'warehouse', 'se', 'contractor'], ['factory+contractor', 'factory', 'factory', 'pe;contractor'],
]

function locationRows(n, prefix) {
  const rows = [HEAD]
  for (let i = 0; i < n; i++) {
    const [state, city, pin] = PLACES[i % PLACES.length]
    const [label, act, est, tags] = KINDS[i % KINDS.length]
    rows.push([`${prefix}${String(i + 1).padStart(5, '0')}`, `${prefix} ${label} ${city} ${i + 1}`, `Synthetic address ${i + 1}`, pin, state, city, city, act, est, '2026-04-01', tags, '20-49'])
  }
  return rows
}

async function bulk(api, file) {
  const ent = (await api.get('/entities')).body.default_entity_id
  const t0 = Date.now()
  const r = await api.call('POST', `/entities/${ent}/locations/upload`, { multipart: { file: { name: file.split('/').pop(), mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: fs.readFileSync(file) } }, timeout: 600_000 })
  return { ...r, ms: Date.now() - t0 }
}

// A private API with an empty DATA_DIR, so the timings measure this suite alone.
let apiProc, base, stackDir
test.beforeAll(async () => {
  requireApiBin()
  const port = await freePort()
  stackDir = path.join(outDir, `stack-scale-${process.pid}-${Date.now()}`)
  apiProc = await startApi({ dataDir: path.join(stackDir, 'data'), port })
  base = `http://127.0.0.1:${port}`
})
test.afterAll(async () => { await stop(apiProc); if (stackDir) fs.rmSync(stackDir, { recursive: true, force: true }) })

const orgs = {}
for (const [id, n] of [['SC-200', 1], ['SC-201', 1000], ['SC-202', 10000]]) {
  test(`${id} bulk upload of ${n.toLocaleString('en-IN')} location(s) of mixed types and states`, async ({ playwright }) => {
    const req = await playwright.request.newContext({ baseURL: base, timeout: 600_000 })
    const o = await newOrg(req, { who: 'scale' + n, plan: 'basic' })
    const file = tableWorkbook(`locations-${n}.xlsx`, { Locations: locationRows(n, 'L') })
    const size = fs.statSync(file).size
    const r = await bulk(o.api, file)
    expect(r.status, JSON.stringify(r.body).slice(0, 500)).toBe(201)
    expect(r.body.items).toHaveLength(n)
    const t0 = Date.now()
    const locs = await o.api.locations()
    const listMs = Date.now() - t0
    expect(locs).toHaveLength(n)
    if (n >= KINDS.length) {
      const types = new Set(locs.flatMap(l => l.establishment_types))
      for (const t of ['shop', 'commercial', 'factory', 'contractor_site', 'bocw_site']) expect(types, t).toContain(t)
      expect(new Set(locs.map(l => l.state)).size).toBe(Math.min(n, PLACES.length))
      const multi = locs.find(l => l.name.includes(' multi '))
      expect(multi.establishment_types).toEqual(expect.arrayContaining(['shop', 'commercial', 'contractor_site']))
    }
    record('scale-timings.jsonl', { scenario: id, locations: n, file_bytes: size, upload_ms: r.ms, list_ms: listMs })
    test.info().annotations.push({ type: 'timing', description: `${n} locations: upload ${r.ms} ms (${size} bytes), list ${listMs} ms` })
    orgs[n] = { ...o, locs }
  })
}

test('SC-203 re-uploading the same locations file creates nothing twice', async () => {
  const o = orgs[1000]
  test.skip(!o, 'needs SC-201')
  const file = tableWorkbook('locations-1000-again.xlsx', { Locations: locationRows(1000, 'L') })
  const r = await bulk(o.api, file)
  expect((await o.api.locations())).toHaveLength(1000)
  expect(r.status).toBe(200) // PG-20 fixed: rows upsert by location code
  expect(r.body.counts).toEqual({ added: 0, updated: 0, unchanged: 1000 })
  record('scale-timings.jsonl', { scenario: 'SC-203', reupload_status: r.status, reupload_ms: r.ms, unchanged: r.body?.counts?.unchanged })
})

test('SC-204 re-upload is idempotent: the same file is accepted as "no change" (PG-20)', async () => {
  const o = orgs[1]
  test.skip(!o, 'needs SC-200')
  const r = await bulk(o.api, tableWorkbook('locations-1-again.xlsx', { Locations: locationRows(1, 'L') }))
  expect(r.status).toBeLessThan(300)
  expect(r.body.counts).toEqual({ added: 0, updated: 0, unchanged: 1 })
})

test('SC-205 bad rows produce a per-row error report and nothing is saved', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: base })
  const o = await newOrg(req, { who: 'badrows' })
  const rows = locationRows(6, 'B')
  rows[2][3] = '12AB'               // row 3: bad PIN
  rows[3][8] = 'spaceport'          // row 4: unknown establishment category
  rows[5][0] = rows[1][0]           // row 6: duplicate code of row 2
  rows[6][4] = ''; rows[6][3] = '110001'.replace('110001', '999999') // row 7: no state, PIN that identifies none
  const r = await bulk(o.api, tableWorkbook('locations-bad.xlsx', { Locations: rows }))
  expect(r.status).toBe(422)
  const errs = r.body.errors.join('\n')
  expect(errs).toContain('Invalid pincode in row 3.')
  expect(errs).toMatch(/Row 4: establishment type must be one of/)
  expect(errs).toContain(`Duplicate location code found: ${rows[1][0]} (rows 2 and 6).`)
  expect(errs).toMatch(/Row 7: .*state is needed|Invalid pincode in row 7/)
  expect(await o.api.locations()).toHaveLength(0)
  const missing = await bulk(o.api, tableWorkbook('locations-missing-col.xlsx', { Locations: rows.map(x => x.slice(0, 3)) }))
  expect(missing.status).toBe(422)
  expect(JSON.stringify(missing.body)).toContain('Missing required column: Pincode.')
})

test('SC-206 employees for 1,000 locations: one input-template upload, every location gets its people', async () => {
  const o = orgs[1000]
  test.skip(!o, 'needs SC-201')
  const parts = o.locs.map((l, i) => workforce({ location: l.name, periods: ['2025-10', '2026-09'], n: 1, prefix: 'E' + String(i).padStart(4, '0') + '_' }))
  const spec = { sheets: sheets(...parts) }
  const t0 = Date.now()
  const file = await buildWorkbook(o.api, 'employees-1000.xlsx', spec)
  const buildMs = Date.now() - t0
  const t1 = Date.now()
  const r = await uploadFile(o.api, file)
  const ms = Date.now() - t1
  expect(r.status, JSON.stringify(r.body).slice(0, 500)).toBe(201)
  expect(r.body.employee_count).toBe(1000)
  expect(new Set(r.body.location_ids).size).toBe(1000)
  expect((await o.api.locations())).toHaveLength(1000) // no new locations from the employee file
  o.dataset = r.body
  record('scale-timings.jsonl', { scenario: 'SC-206', employees: 1000, file_bytes: fs.statSync(file).size, build_ms: buildMs, upload_ms: ms })
})

// [scenario, kind label, period, Acts at least one of which must apply]
const PER_TYPE = [
  ['SC-207', 'se', '2025-10', ['se']],
  ['SC-208', 'factory', '2025-10', ['factories']],
  ['SC-209', 'contractor', '2025-10', ['clra']],
  ['SC-210', 'bocw', '2025-10', ['bocw']],
  ['SC-211', 'multi', '2025-10', ['se', 'clra']],
  ['SC-212', 'factory', '2026-09', ['code_oshwc', 'code_wages']],
]
for (const [id, kind, period, acts] of PER_TYPE) {
  test(`${id} register bundle for a ${kind} location (${period}): ${acts.join(' and ')} formats apply and are generated`, async () => {
    const o = orgs[1000]
    test.skip(!o?.dataset, 'needs SC-206')
    const loc = o.locs.find(l => l.name.includes(` ${kind} `) && l.state === 'Maharashtra') || o.locs.find(l => l.name.includes(` ${kind} `))
    const app = (await o.api.post('/applicability', { dataset_id: o.dataset.id, period_from: period, period_to: period, location_ids: [loc.id] })).body.items
    const applicable = app.filter(i => i.state === 'applicable')
    const lib = await Promise.all([...new Set(applicable.map(i => i.format_id))].map(async f => (await o.api.get('/library/' + f)).body))
    const actsSeen = new Set(lib.map(f => f.act_code))
    for (const a of acts) {
      const gap = app.find(i => i.state === 'format_not_supplied' && (i.reason || '').toLowerCase().includes(a === 'factories' ? 'factories' : a))
      expect(actsSeen.has(a) || Boolean(gap), `${a} applies (or is reported as format_not_supplied) for ${loc.name}`).toBe(true)
    }
    const pick = acts.map(a => lib.find(f => f.act_code === a)?.id).filter(Boolean).slice(0, 2)
    test.skip(!pick.length, 'no format of these Acts in the library for this state')
    const b = await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: period, period_to: period, location_ids: [loc.id], format_ids: pick })
    expect(b.status, JSON.stringify(b.items.map(i => [i.format_id, i.status, i.error]))).toBe('done')
    const z = await bundleZip(o.api, b.id)
    expect(z.index.map(r => r.act_code).every(a => acts.includes(a))).toBe(true)
    for (const r of z.index) expect(r.location).toBe(loc.name)
  })
}

test('SC-213 a contractor site with several contractors keeps each one on its profile', async () => {
  const o = orgs[1000]
  test.skip(!o, 'needs SC-201')
  const loc = o.locs.find(l => l.establishment_types.includes('contractor_site'))
  const prof = (await o.api.get(`/locations/${loc.id}/profile`)).body.location
  const body = { ...prof, ...prof.profile, principal_employer: 'Synthetic Principal Employer Ltd',
    contractors: [1, 2, 3].map(k => ({ name: `Synthetic Contractor ${k} LLP`, address: `Contractor road ${k}`, licence_no: `SYN-CLRA-${k}`, nature_of_work: 'Housekeeping', max_workers: 20 * k })) }
  const r = await o.api.put(`/locations/${loc.id}/profile`, body)
  expect(r.status, JSON.stringify(r.body).slice(0, 400)).toBe(200)
  const after = (await o.api.get(`/locations/${loc.id}/profile`)).body.location.profile
  expect(after.contractors.map(c => c.name)).toEqual(['Synthetic Contractor 1 LLP', 'Synthetic Contractor 2 LLP', 'Synthetic Contractor 3 LLP'])
})

test('SC-214 appropriate government: a central-sphere contractor site uses Central CLRA formats, a state one the state formats', async () => {
  const o = orgs[1000]
  test.skip(!o?.dataset, 'needs SC-206')
  const mk = async g => (await o.api.post('/locations', { name: `CLRA ${g} sphere site`, state: 'Karnataka', city: 'Mysuru', establishment_types: ['contractor_site'], principal_employer: 'Synthetic PE', contractor: 'Synthetic Contractor LLP', appropriate_government: g })).body
  const central = await mk('central'), stateSite = await mk('state')
  expect(central.appropriate_government).toBe('central')
  const appFor = async id => (await o.api.post('/applicability', { dataset_id: o.dataset.id, period_from: '2025-10', period_to: '2025-10', location_ids: [id] })).body.items
  const clraOf = async items => (await Promise.all(items.filter(i => i.state === 'applicable').map(async i => (await o.api.get('/library/' + i.format_id)).body))).filter(f => f.act_code === 'clra')
  const cApp = await appFor(central.id)
  const c = await clraOf(cApp), s = await clraOf(await appFor(stateSite.id))
  expect(c.length).toBeGreaterThan(0)
  for (const f of c) expect(f.state, f.id).toBe('Central')
  expect(s.some(f => f.state === 'Karnataka'), 'state site: ' + s.map(f => f.id).join(', ')).toBe(true)
})

test('SC-215 ISMW: an inter-state migrant workmen site gets ISMW formats (or an explicit gap), a plain contractor site does not', async () => {
  const o = orgs[1000]
  test.skip(!o?.dataset, 'needs SC-206')
  const mk = async (name, types) => (await o.api.post('/locations', { name, state: 'Odisha', city: 'Cuttack', establishment_types: types, principal_employer: 'Synthetic PE', contractor: 'Synthetic Contractor LLP' })).body
  const ismw = await mk('ISMW camp site', ['contractor_site', 'ismw']), plain = await mk('Plain contractor site', ['contractor_site'])
  expect(ismw.establishment_types).toContain('ismw')
  const appFor = async id => (await o.api.post('/applicability', { dataset_id: o.dataset.id, period_from: '2025-10', period_to: '2025-10', location_ids: [id] })).body.items
  const actsOf = async items => new Set(await Promise.all(items.filter(i => i.state === 'applicable').map(async i => (await o.api.get('/library/' + i.format_id)).body.act_code)))
  const withIsmw = await appFor(ismw.id)
  const a = await actsOf(withIsmw)
  expect(a.has('ismw') || withIsmw.some(i => i.state === 'format_not_supplied' && /Inter-State Migrant/i.test(i.reason || ''))).toBe(true)
  expect((await actsOf(await appFor(plain.id))).has('ismw')).toBe(false)
})
