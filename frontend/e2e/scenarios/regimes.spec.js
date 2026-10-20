// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-080..SC-085: applicability and regimes, each with a real bundle
// generated, downloaded and checked (index.csv, README, hashes, PDF text).
// Effective dating (docs/project/CONTRACTS_V2.md): the Labour Codes commence on
// 21 Nov 2025, so Oct 2025 is old law, Nov 2025 straddles the date, and later
// periods use the Codes — the state's final rules where recorded (Bihar), the
// Central Code format otherwise (Karnataka), while continuing state S&E Acts stay.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, signedInContext, buildWorkbook, workforce, sheets, uploadFile, makeBundle, bundleZip, checkBundleZip, pdfText, outDir } from './lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(400_000)

const BLR = 'Bengaluru branch', PATNA = 'Patna depot'
let o, ds, loc
const names = { BL001: 'ರವಿ ಕುಮಾರ್', BL002: 'Meera Nair', PT001: 'Sunita Kumari', PT002: 'Rakesh Yadav' }

test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'regimes', plan: 'basic' })
  const periods = ['2025-10', '2025-11', '2026-09']
  const spec = {
    sheets: sheets(
      { Locations: [
        { location_name: BLR, state: 'Karnataka', city: 'Bengaluru', zone: 'South', pin: '560001', establishment_types: 'shop;commercial', headcount: '2', reg_se: 'SYN-KA-SE-9', reg_pf_code: 'SYN-KA-PF-9' },
        { location_name: PATNA, state: 'Bihar', city: 'Patna', zone: 'East', pin: '800001', establishment_types: 'shop', headcount: '2', reg_se: 'SYN-BR-SE-9' },
      ] },
      workforce({ location: BLR, periods, n: 2, prefix: 'BL', names: [names.BL001, names.BL002], doj: '2024-01-15' }),
      workforce({ location: PATNA, periods, n: 2, prefix: 'PT', names: [names.PT001, names.PT002], doj: '2024-01-15' }),
    ),
  }
  const up = await uploadFile(o.api, await buildWorkbook(o.api, 'qa-regimes.xlsx', spec))
  expect(up.status, JSON.stringify(up.body)).toBe(201)
  ds = up.body
  loc = Object.fromEntries((await o.api.locations()).map(l => [l.name, l.id]))
})

const ofRegime = (index, re) => index.filter(r => re.test(r.format_id))

test('SC-080 Oct 2025 (old law): the S&E pack for Bengaluru through the UI — pre-code Karnataka formats, generated and downloaded', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email, { acceptDownloads: true })
  await page.goto('/records/workspace/runs/new/documents')
  await page.getByLabel('Dataset').selectOption({ label: 'qa-regimes' })
  await page.getByLabel('Period from').selectOption({ label: 'Oct 2025' })
  await page.getByLabel('Period to').selectOption({ label: 'Oct 2025' })
  await page.getByRole('checkbox', { name: 'Shops & Establishments' }).check()
  const scope = page.getByRole('group', { name: 'Scope' })
  await scope.getByRole('radio', { name: 'By location' }).check()
  for (const b of await scope.getByRole('checkbox').all()) await b.uncheck()
  await scope.getByRole('checkbox', { name: new RegExp('^' + BLR) }).check()
  await page.getByRole('button', { name: 'Check applicability' }).click()
  const appl = page.getByRole('region', { name: 'Applicable list', exact: true })
  await expect(appl).toContainText('se-karnataka-form-t-part-ii-register-of-wages')
  await expect(appl).toContainText('old law: wage period ends on/before 20-11-2025')
  await expect(appl).not.toContainText('karma-lc-')
  await page.getByRole('button', { name: 'Generate bundle' }).click()
  await page.waitForURL(/\/runs\/bdl_[^/]+\/processing/)
  await expect(page.getByRole('heading', { name: /^Status\s+Done/ })).toBeVisible({ timeout: 300_000 })
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download ZIP' }).click()])
  const f = path.join(outDir, 'SC-080-oct-2025.zip')
  await dl.saveAs(f)
  const z = checkBundleZip(fs.readFileSync(f))
  expect(z.index.length).toBeGreaterThanOrEqual(4)
  for (const r of z.index) {
    expect(r.format_id).toMatch(/^(se-karnataka-|otpl-karnataka-se-)/) // the owner template library adds Karnataka S&E layouts
    expect(r.regime).toBe('pre_code')
    expect(r.status).toBe('done')
    expect(r.pdf_path.startsWith(`${BLR}/SE/2025-10/`)).toBe(true)
  }
  const wages = z.index.find(r => r.format_id === 'se-karnataka-form-t-part-ii-register-of-wages')
  // independent figures: BL002 basic 16100.00 + DA 4000.00 + HRA 6440.00 + conveyance 1600.00 = gross 28140.00
  const text = pdfText(z.files.get(wages.pdf_path), 'formt.pdf')
  expect(text).toContain('BL002')
  expect(text).toContain('28140.00')
  await ctx.close()
})

test('SC-081 Nov 2025 (transition): both old-law and Code formats apply and every item says to split the period', async () => {
  const req = { dataset_id: ds.id, period_from: '2025-11', period_to: '2025-11', location_ids: [loc[BLR]] }
  const app = (await o.api.post('/applicability', req)).body.items
  const old = app.filter(i => i.state === 'applicable' && /^se-karnataka-/.test(i.format_id))
  const code = app.filter(i => i.state === 'applicable' && /^karma-lc-central-/.test(i.format_id))
  expect(old.length).toBeGreaterThan(0)
  expect(code.length).toBeGreaterThan(0)
  for (const i of old) expect(i.reason).toContain('transition month: wage period contains 2025-11-21; split the period')
  expect((await o.api.get('/regime?period=2025-11')).body.regime).toBe('transition')
  const b = await makeBundle(o.api, { ...req, format_ids: ['se-karnataka-form-t-part-ii-register-of-wages', 'karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine'] })
  expect(b.status).toBe('done')
  const z = await bundleZip(o.api, b.id)
  expect(z.index.map(r => r.format_id).sort()).toEqual(['karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine', 'se-karnataka-form-t-part-ii-register-of-wages'])
  for (const r of z.index) expect(r.regime).toBe('transition')
})

test('SC-082 Sep 2026 Karnataka (Labour Codes, no final state rules): the Central Code format is used and the state draft is not', async () => {
  const req = { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc[BLR]] }
  const app = (await o.api.post('/applicability', req)).body.items
  const central = app.find(i => i.format_id === 'karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine')
  expect(central.state).toBe('applicable')
  expect(central.reason).toContain('Central fallback')
  const draft = app.filter(i => /^karma-lc-karnataka-/.test(i.format_id))
  expect(draft.length).toBeGreaterThan(0)
  for (const d of draft) { expect(d.state).toBe('not_applicable'); expect(d.reason).toContain('State draft not used') }
  const b = await makeBundle(o.api, { ...req, format_ids: [central.format_id] })
  const z = await bundleZip(o.api, b.id)
  expect(z.index).toHaveLength(1)
  expect(z.index[0].regime).toBe('labour_code')
  expect(z.index[0].pdf_path.startsWith(`${BLR}/CODE_WAGES/2026-09/`)).toBe(true)
  const text = pdfText(z.files.get(z.index[0].pdf_path), 'central.pdf')
  expect(text).toContain('BL002')
  expect(text).toContain('28140.00')
  expect(text).toContain('Code on Wages (Central) Rules')
})

test('SC-083 Sep 2026 Bihar (state final rules in force): Bihar Code formats, not the Central fallback', async () => {
  const req = { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc[PATNA]] }
  const app = (await o.api.post('/applicability', req)).body.items
  const applicable = app.filter(i => i.state === 'applicable')
  expect(applicable.filter(i => /^karma-lc-bihar-/.test(i.format_id)).length).toBeGreaterThan(0)
  expect(applicable.filter(i => /^karma-lc-central-code-wages/.test(i.format_id))).toHaveLength(0)
  const wages = applicable.find(i => i.format_id === 'karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine')
  expect(wages.reason).toMatch(/State final: Bihar code_wages final rules in force from 2026-07-01/)
  // PG-17: the Bihar Form IV layout has no data bindings. The renderer now
  // refuses it (NO_DATA_BINDINGS) instead of printing an empty register.
  const b = await makeBundle(o.api, { ...req, format_ids: [wages.format_id] })
  expect(b.items[0].format_id).toBe(wages.format_id)
  expect(b.items[0].status).toBe('failed')
  expect(b.items[0].blockers.map(x => x.code)).toEqual(['NO_DATA_BINDINGS'])
  // Nov 2025 in Bihar: the final rules were not yet in force, so the state Code formats are not used
  const nov = (await o.api.post('/applicability', { ...req, period_from: '2025-11', period_to: '2025-11' })).body.items
  for (const i of nov.filter(x => /^karma-lc-bihar-/.test(x.format_id))) expect(i.state).toBe('not_applicable')
})

test('SC-084 continuing S&E after the Codes: Karnataka Form T and Bihar Form IX stay in use in Sep 2026', async () => {
  const req = { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc[BLR], loc[PATNA]] }
  const app = (await o.api.post('/applicability', req)).body.items
  const cont = app.filter(i => i.state === 'applicable' && /Continuing state Act/.test(i.reason))
  expect(cont.map(i => i.format_id)).toEqual(expect.arrayContaining(['se-karnataka-form-t-part-ii-register-of-wages', 'se-bihar-form-ix-register-of-leave-bihar']))
  const b = await makeBundle(o.api, { ...req, format_ids: ['se-karnataka-form-t-part-ii-register-of-wages', 'se-bihar-form-ix-register-of-leave-bihar'] })
  expect(b.status).toBe('done')
  const z = await bundleZip(o.api, b.id)
  expect(z.index.map(r => `${r.location}|${r.format_id}|${r.regime}`).sort()).toEqual([
    `${BLR}|se-karnataka-form-t-part-ii-register-of-wages|labour_code`,
    `${PATNA}|se-bihar-form-ix-register-of-leave-bihar|labour_code`,
  ])
  expect(pdfText(z.files.get(z.index.find(r => r.location === BLR).pdf_path), 'ka-formt-2026.pdf')).toContain('28140.00')
})

test('SC-085 the applicability step shows the regime of each wage period with its source', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/runs/new/context')
  for (const p of ['Oct 2025', 'Nov 2025', 'Sep 2026']) await page.getByRole('checkbox', { name: p }).check()
  await page.getByRole('button', { name: 'Continue to Applicability' }).or(page.locator('[data-step=applicability]')).first().click()
  const list = page.locator('.r-reg-list')
  const item = p => list.locator('li').filter({ has: page.locator('strong', { hasText: new RegExp('^' + p + '$') }) })
  await expect(item('Oct 2025').locator('.r-badge').first()).toHaveText('Pre-code Acts')
  await expect(item('Nov 2025').locator('.r-badge').first()).toHaveText('Transition month (Codes from 21 Nov 2025)')
  await expect(item('Sep 2026').locator('.r-badge').first()).toHaveText('Labour Codes')
  await ctx.close()
})

test('SC-083b the Bihar Code wage register carries the Patna employees (known defect PG-17)', async () => {
  test.fail(true, 'PG-17: the catalogue entry for Bihar Code on Wages Form IV has one extracted column ("(29) (30) (3l) (32) (33)") and no bindings, so the register cannot be generated (refused as NO_DATA_BINDINGS)')
  const b = await makeBundle(o.api, { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc[PATNA]], format_ids: ['karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine'] })
  const z = await bundleZip(o.api, b.id)
  const text = pdfText(z.files.get(z.index[0].pdf_path), 'bihar-iv.pdf')
  expect(text).toContain('PT001')
  expect(text).toContain('28000.00') // PT001: 16000.00 + 4000.00 + 6400.00 + 1600.00
})
