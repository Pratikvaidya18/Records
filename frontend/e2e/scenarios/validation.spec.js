// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-060..SC-072: validation tiers, the 402 paywall, "not checked",
// the Sep 2026 EPF ceiling straddle, minimum wages per state and Platinum restructuring.
// Expected figures are worked by hand from the synthetic demo data
// (docs/project/PRODUCT_WALKTHROUGH.md): KD013 gross 24112.90 vs Σ earnings 23612.90;
// KD005 total 31500.00, exclusions 17000.00 > 50% (15750.00) by 1250.00, PF base
// 13500.00 → 15000.00 (ceiling), employer PF Δ 12% × 1500.00 = 180.00.
import { test, expect } from '@playwright/test'
import { newOrg, signedInContext, buy, buildWorkbook, workforce, sheets, uploadFile } from './lib.js'

async function validationPage(browser, addr) {
  const s = await signedInContext(browser, addr)
  await s.page.goto('/records/workspace/runs/new/validation')
  await expect(s.page.getByRole('form', { name: 'Validation settings' })).toBeVisible()
  return s
}

async function choosePeriods(page, periods) {
  const boxes = page.getByRole('form', { name: 'Validation settings' }).getByRole('group', { name: 'Periods' }).getByRole('checkbox')
  for (const b of await boxes.all()) {
    const label = (await b.locator('xpath=..').innerText()).trim()
    if (periods.includes(label)) await b.check(); else await b.uncheck()
  }
}

async function run(page) {
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/validations')), page.getByRole('button', { name: 'Run validation' }).click()])
  return res
}

test.describe('Free and the paywall', () => {
  let o
  test.beforeAll(async ({ playwright }) => {
    const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
    o = await newOrg(req, { who: 'valfree', demo: true })
  })

  test('SC-060 Free mandatory checks find the planted gross error and show locked counts of deeper tiers', async ({ browser }) => {
    const { ctx, page } = await validationPage(browser, o.email)
    await choosePeriods(page, ['Aug 2026'])
    await page.getByRole('radio', { name: /^Free/ }).check()
    const res = await run(page)
    expect(res.status()).toBe(200)
    const table = page.getByRole('region', { name: 'Findings for FREE_GROSS_SUM' })
    const row = table.getByRole('row', { name: /KD013/ })
    await expect(row).toContainText('24112.90')
    await expect(row).toContainText('23612.90')
    await expect(page.getByRole('heading', { name: 'More findings are available' })).toBeVisible()
    const body = await res.json()
    expect(body.findings.map(f => f.check)).toContain('FREE_GROSS_SUM')
    expect(Object.keys(body.locked_by_tier).sort()).toEqual(['basic', 'platinum', 'premium'])
    // locked findings are counted, never shown
    for (const [tier, n] of Object.entries(body.locked_by_tier)) await expect(page.getByText(new RegExp(`${n} ${tier} findings? available`))).toBeVisible()
    await ctx.close()
  })

  test('SC-061 Basic on the Free plan: the server answers 402 and the page offers Free checks or an upgrade', async ({ browser }) => {
    const { ctx, page, api } = await validationPage(browser, o.email)
    await choosePeriods(page, ['Sep 2026'])
    await page.getByRole('radio', { name: /^Basic/ }).check()
    await expect(page.getByText('not in your current plan; the server will ask you to upgrade')).toBeVisible()
    const res = await run(page)
    expect(res.status()).toBe(402)
    expect((await res.json()).required_tier).toBe('basic')
    await expect(page.getByRole('heading', { name: 'Basic checks need an upgrade' })).toBeVisible()
    for (const l of await page.getByRole('link', { name: 'Compare plans' }).all()) await expect(l).toHaveAttribute('href', '/records/workspace/billing')
    const [again] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/validations')), page.getByRole('button', { name: 'Run Free checks instead' }).click()])
    expect(again.status()).toBe(200)
    await expect(page.getByRole('heading', { name: /^Results/ })).toBeVisible()
    for (const tier of ['premium', 'platinum']) {
      const r = await api.post('/validations', { dataset_id: o.dataset.id, periods: ['2026-09'], tier })
      expect(r.status).toBe(402)
      expect(r.body.required_tier).toBe(tier)
    }
    expect((await api.post('/validations', { dataset_id: o.dataset.id, periods: ['2026-09'], tier: 'gold' })).status).toBe(400)
    await ctx.close()
  })

  test('SC-062 restructuring is Platinum only: the button explains why, and the API answers 402', async ({ browser }) => {
    const { ctx, page, api } = await validationPage(browser, o.email)
    await expect(page.getByRole('button', { name: 'Run restructure analysis' })).toBeDisabled()
    await expect(page.getByRole('region', { name: /Wage restructuring/ }).or(page.locator('.r-restr')).getByRole('link', { name: 'Upgrade' })).toBeVisible()
    const r = await api.post('/restructure', { dataset_id: o.dataset.id, period: '2026-09' })
    expect(r.status).toBe(402)
    expect(r.body.required_tier).toBe('platinum')
    await ctx.close()
  })
})

test.describe('paid tiers', () => {
  let o
  test.beforeAll(async ({ playwright }) => {
    const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
    o = await newOrg(req, { who: 'valplat', demo: true, plan: 'platinum' })
  })

  test('SC-063 Basic: September 2026 straddles the EPF ceiling change (₹15,000 → ₹25,000 from 17 Sep 2026)', async ({ browser }) => {
    const { ctx, page } = await validationPage(browser, o.email)
    await choosePeriods(page, ['Sep 2026'])
    await page.getByRole('radio', { name: /^Basic/ }).check()
    const res = await run(page)
    expect(res.status()).toBe(200)
    const pf = page.getByRole('region', { name: 'Findings for BASIC_PF_BASE' })
    await expect(pf.getByRole('row', { name: /KD001/ })).toContainText('straddles an EPF wage-ceiling change')
    await expect(pf.getByRole('row', { name: /KD001/ })).toContainText('2026-09-17')
    const params = (await res.json()).parameters.filter(p => p.key === 'epf.wage_ceiling')
    expect(params.map(p => [p.value, p.effective_from])).toEqual(expect.arrayContaining([['15000.00', expect.any(String)], ['25000.00', '2026-09-17']]))
    // August 2026 is entirely before the change: no straddle finding
    await choosePeriods(page, ['Aug 2026'])
    const aug = await (await run(page)).json()
    expect(aug.findings.filter(f => f.check === 'BASIC_PF_BASE' && /straddles/.test(f.message))).toHaveLength(0)
    await ctx.close()
  })

  test('SC-064 Premium: the Tamil Nadu minimum wage cites the owner table it used; uncovered checks are listed as Not checked', async ({ browser }) => {
    const { ctx, page } = await validationPage(browser, o.email)
    await choosePeriods(page, ['Sep 2026'])
    await page.getByRole('radio', { name: /^Premium/ }).check()
    const res = await run(page)
    const body = await res.json()
    const mw = page.getByRole('region', { name: 'Findings for PREM_MIN_WAGE' })
    // Tamil Nadu now uses the owner's notified tables (owner table rows cited); the research sample stays as a note
    await expect(mw.getByRole('row', { name: /KD020/ }).first()).toContainText('owner table')
    for (const f of body.findings.filter(x => x.check === 'PREM_MIN_WAGE')) expect(['engineering_default', 'owner_supplied_unverified', 'records_research_unverified', 'corroborated_secondary', 'official_verified']).toContain(f.rule.status)
    const nc = page.getByRole('region', { name: 'Not checked' }).or(page.locator('section', { has: page.getByRole('heading', { name: 'Not checked' }) }))
    await expect(nc.getByText('These checks could not run. They are not passes.')).toBeVisible()
    // every reason the server reports is shown on the page (the list shrinks as sourced tables are added)
    for (const u of body.unchecked) await expect(nc.getByText(u.slice(0, 60), { exact: false }).first()).toBeVisible()
    expect(body.unchecked.length).toBeGreaterThanOrEqual(5)
    await ctx.close()
  })

  test('SC-065 minimum wage: Haryana (researched) and Bihar (owner table) rates flag underpayment with their sources', async ({ browser }) => {
    const { ctx, page, api } = await validationPage(browser, o.email)
    const spec = {
      sheets: sheets(
        { Locations: [
          { location_name: 'Faridabad shop', state: 'Haryana', city: 'Faridabad', zone: 'North', establishment_types: 'shop' },
          { location_name: 'Gaya shop', state: 'Bihar', city: 'Gaya', zone: 'East', establishment_types: 'shop' },
        ] },
        // Haryana unskilled minimum from 1 Apr 2026 is 15,220.71 a month (corroborated_secondary); 9,000 + 1,000 is below it
        workforce({ location: 'Faridabad shop', periods: ['2026-09'], n: 1, prefix: 'FB', skill: 'unskilled', basic: 9000, da: 1000 }),
        workforce({ location: 'Gaya shop', periods: ['2026-09'], n: 1, prefix: 'GY', skill: 'unskilled', basic: 9000, da: 1000 }),
      ),
    }
    const up = await uploadFile(api, await buildWorkbook(api, 'minwage-haryana-bihar.xlsx', spec))
    expect(up.status, JSON.stringify(up.body)).toBe(201)
    await page.reload()
    await page.getByRole('form', { name: 'Validation settings' }).getByLabel('Dataset').selectOption({ label: 'minwage-haryana-bihar' })
    await choosePeriods(page, ['Sep 2026'])
    await page.getByRole('radio', { name: /^Premium/ }).check()
    const body = await (await run(page)).json()
    const hr = body.findings.filter(f => f.check === 'PREM_MIN_WAGE' && f.employee === 'FB001')
    expect(hr.length).toBeGreaterThan(0)
    // D-022: the notified rate (researched row RMW-…) is applied; the source is research, not yet verified
    expect(hr[0].rule.status).toBe('records_research_unverified')
    expect(hr[0].message).toMatch(/researched row RMW-\d+/)
    expect(hr[0].message).toContain('15220.71')
    expect(hr[0].message).not.toContain('SAMPLE')
    // Bihar now has a minimum-wage table as well (owner table) (11,336.00 for unskilled), so GY001 is flagged too
    const by = body.findings.filter(f => f.check === 'PREM_MIN_WAGE' && f.employee === 'GY001')
    expect(by.length).toBeGreaterThan(0)
    expect(by[0].expected).toBe('≥ 11336.00')
    expect(by[0].message).toMatch(/owner table MW-\d+|researched row RMW-\d+/)
    await expect(page.getByRole('region', { name: 'Findings for PREM_MIN_WAGE' }).getByRole('row', { name: /FB001/ }).first()).toBeVisible()
    await ctx.close()
  })

  test('SC-066 Platinum: the s.2(y) 50% rule restructure for KD005 after classifying its special allowance (excess 2250.00, employer PF Δ 180.00)', async ({ browser }) => {
    const { ctx, page, api } = await validationPage(browser, o.email)
    // R08.06: a component s.2(y) does not name is unknown until classified, and the
    // 50% rule is not computed for its records; classify the demo's special allowance
    const cls = await api.put('/facts/classification/special', { class: 'excluded', clause: 'e', note: 'synthetic: special allowance treated as an excluded allowance' })
    expect(cls.status, JSON.stringify(cls.body)).toBe(200)
    await page.reload()
    await page.locator('.r-restr').getByLabel('Period').selectOption({ label: 'Sep 2026' })
    const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/restructure')), page.getByRole('button', { name: 'Run restructure analysis' }).click()])
    expect(res.status()).toBe(200)
    const row = page.getByRole('region', { name: 'Restructure per employee' }).getByRole('row', { name: /KD005/ })
    // independent: remuneration 31500.00; excluded HRA + conveyance + special 18000.00; cap 50% = 15750.00
    // → excess 2250.00; PF base 13500.00 → 15750.00 capped at 15000.00: employer PF Δ 12% × 1500.00 = 180.00
    await expect(row).toContainText('31500.00')
    await expect(row).toContainText('18000.00')
    await expect(row).toContainText('2250.00')
    await expect(row).toContainText('180.00')
    await expect(page.getByText('Proposals only.', { exact: true })).toBeVisible()
    const body = await res.json()
    expect(body.employees.filter(e => Number(e.excess_over_50pct) > 0).map(e => e.employee)).toEqual(['KD005'])
    await ctx.close()
  })

  test('SC-067 validation of a clean uploaded dataset: mandatory checks run and pass, no invented findings', async ({ browser }) => {
    const { ctx, page, api } = await validationPage(browser, o.email)
    const spec = { sheets: sheets({ Locations: [{ location_name: 'Belagavi unit', state: 'Karnataka', city: 'Belagavi', establishment_types: 'shop' }] }, workforce({ location: 'Belagavi unit', periods: ['2026-08'], n: 4, prefix: 'BG' })) }
    expect((await uploadFile(api, await buildWorkbook(api, 'belagavi-clean.xlsx', spec))).status).toBe(201)
    await page.reload()
    await page.getByRole('form', { name: 'Validation settings' }).getByLabel('Dataset').selectOption({ label: 'belagavi-clean' })
    await choosePeriods(page, ['Aug 2026'])
    await page.getByRole('radio', { name: /^Free/ }).check()
    const body = await (await run(page)).json()
    expect(body.checks_run).toBeGreaterThan(0)
    // The synthetic file carries no address, nominee, PAN, bank account, mobile or working hours, and
    // marks 15 August as a working day: the owner's data rules report exactly those, and nothing else is found.
    //
    // the owner's data-completeness rules report exactly those, and nothing else is found.
    const completeness = new Set(['DATA-121', 'DATA-122', 'DATA-125', 'INTE-010', 'INTE-013', 'INTE-014', 'ATTE-051'])
    expect(body.findings.filter(f => !completeness.has(f.check)).map(f => `${f.check}: ${f.message}`)).toEqual([])
    expect(body.checks_passed).toBe(body.checks_run - new Set(body.findings.map(f => f.check + '|' + (f.employee || '') + '|' + (f.location_id || ''))).size)
    await ctx.close()
  })
})
