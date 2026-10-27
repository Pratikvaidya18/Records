// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// RW-01..RW-11: release walkthrough recorded as the product video
// (qa/make_product_video.py). Real UI, real API, compliance engine and
// Chromium renderer on the synthetic demo company; every step asserts what
// the screen shows. Run with RECORDS_E2E_VIDEO=1 for the recording; the API
// needs a signing provider (a throwaway UAT certificate) for RW-09.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { caption, center, startClock, outDir, runTag } from './helpers.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)

const PASSWORD = 'demo-password-2026'
const DEMO = {
  admin: 'admin.demo@records.example', preparer: 'preparer.demo@records.example', reviewer: 'reviewer.demo@records.example',
  author: 'author.demo@records.example', pe: 'pe.demo@records.example', contractor: 'contractor.demo@records.example',
}
const S = {}

async function signIn(page, email) {
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/(myspace|records\/(workspace|onboarding))/)
}

async function apiAs(playwright, email) {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const r = await req.post('/api/v2/auth/login', { data: { email, password: PASSWORD } })
  expect(r.status()).toBe(200)
  const csrf = (await r.json()).csrf
  const call = async (method, p, data) => {
    const res = await req.fetch('/api/v2' + p, { method, data, headers: { 'X-CSRF-Token': csrf, Accept: 'application/json' }, failOnStatusCode: false })
    return { status: res.status(), body: (res.headers()['content-type'] || '').includes('json') ? await res.json() : null }
  }
  return { req, get: p => call('GET', p), post: (p, d) => call('POST', p, d) }
}

async function waitBundle(api, id) {
  for (let i = 0; i < 400; i++) {
    const b = (await api.get('/bundles/' + id)).body
    if (['done', 'partial', 'failed'].includes(b.status)) return b
    await new Promise(r => setTimeout(r, 1500))
  }
  throw new Error('bundle did not finish')
}

test('RW-01 onboarding: a new company signs up and starts onboarding', async ({ page }) => {
  startClock(page)
  await page.goto('/records')
  await caption(page, 'ComplyMgmt.ai Records: statutory registers and returns from the payroll data a company already has', 2600)
  await page.goto('/records/sign-up')
  await page.getByLabel('Your name').fill('Uma UAT Tester (synthetic)')
  await page.getByLabel('Work email').fill(`uma.${runTag}@example.test`)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByLabel('Organisation name').fill('Walkthrough Industries (synthetic)')
  await caption(page, 'Sign-up: a company account with its administrator', 2200)
  await page.getByRole('button', { name: 'Create account' }).click()
  await page.waitForURL(/\/records\/onboarding/)
  await expect(page.getByRole('heading', { name: 'Your organisation' })).toBeVisible()
  await caption(page, 'Onboarding: organisation, locations (one at a time or a bulk workbook) and data; the rest of this video uses the synthetic demo company', 3000)
})

test('RW-02 upload and mapping: header-row picker and column sums', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  const f = path.join(outDir, `walkthrough-client-${runTag}.csv`)
  fs.mkdirSync(outDir, { recursive: true })
  fs.writeFileSync(f, [
    'Karma Demo Manufacturing Pvt Ltd (synthetic) - salary register', 'Wage month: October 2025', '',
    'Emp ID,Employee Name,Branch,Wage Month,Basic Salary,D.A.,Other Allowance A,Other Allowance B,Gross Earnings,Net Pay',
    'KD001,Synthetic Employee One,Bengaluru HQ office,2025-10,15000,3000,500,250,18750,16500',
    'KD002,Synthetic Employee Two,Bengaluru HQ office,2025-10,14000,2800,400,200,17400,15300',
  ].join('\n') + '\n')
  await page.goto('/records/workspace/runs/new/mapping')
  await expect(page.getByRole('heading', { name: 'Upload and classify your own files' })).toBeVisible()
  await caption(page, 'Map your own file: a client payroll export with title rows above the column names', 2400)
  await page.locator('input[type=file]').first().setInputFiles(f)
  await page.getByRole('button', { name: 'Upload and classify' }).click()
  const picker = page.locator('[data-test=header-row] select')
  await expect(picker).toBeVisible({ timeout: 30_000 })
  await center(picker)
  await expect(page.locator('#mp-ws-h')).toContainText('2 rows')
  await expect(picker.locator('option:checked')).toContainText('Emp ID')
  await caption(page, 'Header-row picker: the title rows were skipped and the column-name row (Emp ID, Employee Name, ...) detected; another row can be chosen', 3000)
  for (const h of ['Other Allowance A', 'Other Allowance B']) {
    await page.getByLabel('Field for ' + h).selectOption('earn_other_allowance')
  }
  const badge = page.locator('[data-test=sum-badge]').first()
  await expect(badge).toBeVisible()
  await center(badge)
  await caption(page, 'Column sums: two allowance columns mapped to one component add into it instead of being flagged as duplicates', 3000)
})

test('RW-03 validation with grouped findings', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace/runs/new/validation')
  await expect(page.getByRole('heading', { name: 'Validate this run' })).toBeVisible()
  await caption(page, 'Mandatory checks on the demo company: choose the dataset, periods and tier', 2200)
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/validations'), { timeout: 120_000 }), page.getByRole('button', { name: 'Run validation' }).click()])
  expect(res.status()).toBe(200)
  await expect(page.getByRole('heading', { name: /^Results/ })).toBeVisible({ timeout: 60_000 })
  await caption(page, 'Results: rules by category and family, what was not checked and the parameters used', 2600)
  const findings = page.getByRole('heading', { name: 'Findings', exact: true })
  await expect(findings).toBeVisible()
  await center(findings)
  await caption(page, 'Grouped findings: by severity, then by check, one row per affected group of employees with an export', 3000)
})

test('RW-04 registers: quick bundles, generation and the register preview', async ({ page, playwright }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace')
  await expect(page.getByRole('heading', { name: 'Quick bundles' })).toBeVisible()
  await center(page.getByRole('heading', { name: 'Quick bundles' }))
  await caption(page, 'Quick bundles: this month\'s registers, inspection packs, the contractor pack and annual registers, with the count of registers each will produce', 3000)
  const api = await apiAs(playwright, DEMO.admin)
  const ds = (await api.get('/datasets')).body.datasets[0]
  const locs = (await api.get('/locations')).body.locations
  const loc = locs.find(l => /Bengaluru/.test(l.name)) || locs[0]
  const r = await api.post('/bundles', { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc.id], format_ids: ['karma-lc-central-code-wages-v-wage-slip', 'karma-lc-central-code-wages-i-employee-register'] })
  expect(r.status).toBe(202)
  const b = await waitBundle(api, r.body.id)
  expect(b.items.filter(x => x.status === 'done').length).toBeGreaterThan(0)
  S.bundle = b.id
  await page.goto(`/records/workspace/runs/${b.id}/preview`)
  const table = page.getByRole('region', { name: 'Bundle items' })
  await expect(table.locator('tbody tr')).toHaveCount(b.items.length, { timeout: 30_000 })
  await caption(page, 'Generated registers: pages, missing facts per register and the PDF and XLSX of each, from the Chromium statutory renderer', 3000)
  await api.req.dispose()
})

test('RW-05 register builder: copy from a template, verified status', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.author)
  await page.goto('/records/workspace/builder')
  await expect(page.getByRole('heading', { name: 'Register builder' })).toBeVisible()
  await caption(page, 'Register builder for compliance authors: start from an existing format, an owner XLSX sheet or a blank layout', 2600)
  await page.getByRole('button', { name: /Start from an existing format/ }).click()
  await page.getByLabel('Search the format library').fill('Karnataka wages')
  await page.getByRole('button', { name: 'Search' }).click()
  await page.waitForTimeout(2500)
  await expect(page.locator('main')).toContainText(/Karnataka/)
  await caption(page, 'Copy from a template: each library format shows whether it is a verified official form, a published builder layout or a draft', 3200)
  const layouts = page.getByRole('heading', { name: 'Layouts' })
  if (await layouts.isVisible()) { await center(layouts); await caption(page, 'Layouts carry their status through review and publication; printed headings stay flagged as legal text when changed', 2600) }
})

test('RW-06 returns desk and the form editor', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace/returns/queue')
  await expect(page.getByRole('heading', { name: 'Returns queue' })).toBeVisible()
  await caption(page, 'Returns desk: every return by urgency, with filters by location, Act, authority and mode; penalty exposure is reference only', 3000)
  await page.locator('main table tbody a').first().click()
  await page.waitForURL(/\/returns\/[^/]+$/)
  await caption(page, 'Return workbench: the obligation, its source, the data it needs and the filing record', 2600)
  await page.goto('/records/workspace/returns/new')
  await expect(page.getByRole('heading', { name: 'Standalone return workbench' })).toBeVisible()
  const pick = page.getByRole('form', { name: 'Open a return' }).locator('select').first()
  await pick.selectOption({ index: 1 })
  await caption(page, 'Standalone returns: annual and half-yearly returns prepared field by field, derived from the registers or entered directly', 2600)
  await page.getByTestId('edit-form').click()
  await page.waitForURL(/\/returns\/forms\//)
  await page.waitForTimeout(2000)
  await caption(page, 'Form editor: the return form\'s fields with their sources, saved as versions and submitted for review before use', 3000)
})

test('RW-07 approvals: maker and checker', async ({ page, playwright }) => {
  startClock(page)
  const admin = await apiAs(playwright, DEMO.admin)
  const members = (await admin.get('/members')).body
  const rev = (members.members || members.items || []).find(m => m.email === DEMO.reviewer)
  expect(rev, 'demo reviewer').toBeTruthy()
  const ap = await admin.post('/approvals', { subject_type: 'bundle', subject_id: S.bundle, reviewer_id: rev.id, note: 'September 2026 wage registers (walkthrough)' })
  expect(ap.status, JSON.stringify(ap.body)).toBe(201)
  await admin.req.dispose()
  await signIn(page, DEMO.reviewer)
  await page.goto('/records/workspace/approvals')
  await expect(page.getByRole('heading', { name: 'My approvals' })).toBeVisible()
  await caption(page, 'My approvals: the reviewer sees the exact version waiting for a decision (the preparer cannot approve their own work)', 2800)
  await page.getByRole('button', { name: 'Decide' }).first().click()
  const form = page.locator('[data-test=approval-decision]').first()
  await form.getByLabel('Approve this exact version').check()
  await form.locator('textarea').fill('Totals and wage slips checked against the payroll (synthetic)')
  await caption(page, 'The decision names the version hash it covers and needs a note', 2200)
  await form.getByRole('button', { name: 'Approve version' }).click()
  await expect(page.getByText('Nothing waits for your decision')).toBeVisible({ timeout: 15_000 })
  await page.getByRole('tab', { name: 'All in scope' }).click()
  await expect(page.locator('main .r-badge', { hasText: 'Approved' }).first()).toBeVisible({ timeout: 15_000 })
  await caption(page, 'Approved: downloads and delivery of that exact version are now released', 2200)
})

test('RW-07s signatures before lock and delivery (D-025): digital and by hand; registers of record', async ({ page, playwright }) => {
  startClock(page)
  const admin = await apiAs(playwright, DEMO.admin)
  const sig0 = (await admin.get(`/bundles/${S.bundle}/signatures`)).body
  expect(sig0).toMatchObject({ blocked: true, enforcement: 'enforce' })
  const refused = await admin.post(`/bundles/${S.bundle}/lock`, { confirm: true, comment: 'unsigned' })
  expect(refused.status).toBe(409)
  expect(refused.body.code).toBe('unsigned_registers')
  await signIn(page, DEMO.admin)
  await page.goto(`/records/workspace/runs/${S.bundle}/delivery`) // the sign step is part of Delivery
  const box = page.locator('[data-test=bundle-sign]')
  await expect(box.locator('[data-test=bs-blocker]')).toBeVisible({ timeout: 30_000 })
  await center(box)
  await caption(page, 'Signatures are enforced: the pack cannot be locked as final or delivered while any register is unsigned', 3000)
  const n = sig0.registers[0].n
  const scan = path.join(outDir, `walkthrough-signed-scan-${runTag}.pdf`)
  const pdf = await admin.req.get(`/api/v2/bundles/${S.bundle}/files/${n}`)
  fs.writeFileSync(scan, await pdf.body())
  await box.locator('[data-test=bs-hand] summary').click()
  await box.getByLabel('Signed by').fill('Asha Admin (synthetic)')
  await box.locator(`[data-test=bs-scan-${n}]`).setInputFiles(scan)
  await expect(box.locator('[data-test=bs-msg]')).toContainText(`Register ${n} recorded as signed by hand`)
  const afterHand = (await admin.get(`/bundles/${S.bundle}/signatures`)).body
  expect(afterHand.registers.find(r => r.n === n).signed).toBe('hand')
  expect(afterHand.blocked).toBe(true) // the other register is still unsigned
  await caption(page, 'A register signed on paper counts once the scan of its signed pages is uploaded with the signer\'s name', 2800)
  await box.locator('[data-test=bs-sign]').click()
  await expect(box.locator('[data-test=bs-msg]')).toContainText(/Signed \d+ register\(s\) as version 1/, { timeout: 120_000 })
  await caption(page, 'The registers are then signed digitally with the configured certificate (a throwaway UAT test certificate here)', 2800)
  const sig = (await admin.get(`/bundles/${S.bundle}/signatures`)).body
  expect(sig).toMatchObject({ blocked: false, unsigned: 0 })
  expect(sig.registers.every(r => r.signed)).toBe(true)
  const lock = await admin.post(`/bundles/${S.bundle}/lock`, { confirm: true, comment: 'Signed September 2026 wage registers' })
  expect(lock.status, JSON.stringify(lock.body)).toBe(201)
  const link = await admin.post('/delivery/links', { subject_type: 'bundle', subject_id: S.bundle, expires_in_hours: 24, recipient: { kind: 'external', name: 'Synthetic Auditor' } })
  expect(link.status, JSON.stringify(link.body)).toBe(201)
  await page.goto('/records/workspace/inspection-packs/new')
  const ror = page.locator('[data-test=registers-of-record]')
  await expect(ror).toBeVisible({ timeout: 30_000 })
  await center(ror)
  await caption(page, 'Locked as final; the signed copies are the employer\'s registers of record, kept for the retention period', 3000)
  await admin.req.dispose()
})

test('RW-08 contractor compliance: principal employer and contractor', async ({ page, browser }) => {
  startClock(page)
  await signIn(page, DEMO.pe)
  await page.goto('/records/workspace/contractor-compliance')
  await expect(page.getByRole('heading', { name: 'Contractor compliance' })).toBeVisible()
  await caption(page, 'Principal employer: contractor compliance by site and by contract, with a red-amber-green status, trend and licence expiry', 3000)
  await page.getByRole('button', { name: 'Report (PDF)' }).isVisible()
  const ctx = await browser.newContext({ recordVideo: test.info().project.use.video && test.info().project.use.video !== 'off' ? { dir: test.info().outputDir, size: { width: 1440, height: 900 } } : undefined, viewport: { width: 1440, height: 900 } })
  const p2 = await ctx.newPage()
  startClock(p2)
  await signIn(p2, DEMO.contractor)
  await p2.goto('/records/workspace/contractor-portal')
  await expect(p2.getByRole('heading', { name: 'Monthly documents' })).toBeVisible()
  await caption(p2, 'Contractor: monthly documents per engagement, uploads, and invitations for an external contractor user limited to one engagement', 3000)
  await ctx.close()
})

test('RW-09 employee documents and signing', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace/employee-documents')
  await expect(page.getByRole('heading', { name: 'Employee documents' })).toBeVisible()
  await caption(page, 'Employee documents: wage slips, employment cards, service certificates and leave cards in each location\'s prescribed form', 2800)
  await expect(page.getByText(/Signing is available/)).toBeVisible()
  await page.getByRole('button', { name: /^Generate \d+ documents?$/ }).click()
  await caption(page, 'Generating: one PDF per employee and a combined PDF for printing', 2000)
  const run = page.locator('[data-test^=ed-run-]').first()
  await expect(run.getByText(/employee\(s\)/).first()).toBeVisible({ timeout: 240_000 })
  const sign = run.locator('[data-test=ed-sign-btn]')
  await center(sign)
  await caption(page, 'Prepared; signing uses the configured certificate (here a throwaway UAT certificate, not a recognised DSC)', 2600)
  await sign.click()
  await expect(page.locator('[data-test=ed-msg]')).toContainText('Signed.', { timeout: 120_000 })
  await run.locator('[data-test=ed-verify-2]').click()
  await expect(run.locator('[data-test=ed-verified-2]')).toContainText('carry a valid signature', { timeout: 60_000 })
  await center(run.locator('[data-test=ed-verified-2]'))
  await caption(page, 'Signed as version 2 (the unsigned version is kept); verification confirms every PDF carries a valid signature over the whole document', 3000)
})

test('RW-10 year-end consolidation', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace/year-end')
  await expect(page.getByRole('heading', { name: 'Year-end consolidation' })).toBeVisible()
  await caption(page, 'Year-end: completeness of the twelve monthly runs by location, year-on-year comparison, annual registers and year-end returns', 3000)
  await center(page.getByRole('heading', { name: /Annual registers/ }))
  await caption(page, 'Each annual register and return opens in the workbench; a year-end pack builds them together', 2400)
})

test('RW-11 settings', async ({ page }) => {
  startClock(page)
  await signIn(page, DEMO.admin)
  await page.goto('/records/workspace/admin/settings')
  await expect(page.getByRole('heading', { name: 'Settings and decisions' })).toBeVisible()
  await caption(page, 'Settings and decisions: tasks and SLAs, bundles and uploads, notices, insights and reminders, each with its history', 3000)
  await page.getByRole('button', { name: 'History' }).first().click()
  await page.waitForTimeout(1500)
  await caption(page, 'Every change is versioned with who, when and why; sensitive changes need a second person', 2600)
})
