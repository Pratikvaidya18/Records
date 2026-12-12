// Pilot journey PJ-01: source workbook to reviewed draft register, through the
// real UI, real API and real renderer. Synthetic data only. Nothing is mocked.
import { test, expect } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import fs from 'node:fs'

const here = path.dirname(fileURLToPath(import.meta.url))
const fixture = name => path.join(here, 'fixtures', name)
const expected = JSON.parse(fs.readFileSync(fixture('expected-pilot-clra-2026-09.json'), 'utf8'))
const outDir = process.env.RECORDS_E2E_ARTIFACTS || path.join(here, '..', 'test-results', 'pilot-artifacts')
const runTag = process.env.RECORDS_E2E_RUN_TAG || Date.now().toString(36)
const build = process.env.RECORDS_E2E_BUILD || 'local'

// On-screen caption. Captions describe what is happening; they never claim success
// the page itself does not show.
const captionStart = new WeakMap()
async function caption(page, text, hold = Number(process.env.RECORDS_E2E_CAPTION_MS || 900)) {
  if (!captionStart.has(page)) captionStart.set(page, Date.now())
  fs.mkdirSync(outDir, { recursive: true })
  fs.appendFileSync(path.join(outDir, 'captions.jsonl'), JSON.stringify({ test: test.info().title.slice(0, 5), ms: Date.now() - captionStart.get(page), text }) + '\n')
  await page.evaluate(([t, b]) => {
    let el = document.getElementById('e2e-caption')
    if (!el) {
      el = document.createElement('div')
      el.id = 'e2e-caption'
      el.setAttribute('aria-hidden', 'true')
      el.style.cssText = 'position:fixed;left:50%;bottom:18px;transform:translateX(-50%);z-index:99999;max-width:1100px;padding:12px 20px;border-radius:10px;background:rgba(21,40,63,.94);color:#fff;font:600 19px/1.4 system-ui,sans-serif;box-shadow:0 6px 24px rgba(0,0,0,.3);pointer-events:none;text-align:center'
      document.body.appendChild(el)
    }
    el.innerHTML = ''
    const tag = document.createElement('div')
    tag.style.cssText = 'font:500 12px/1.3 system-ui,sans-serif;opacity:.75;margin-bottom:2px'
    tag.textContent = `Records pilot · build ${b} · synthetic data only`
    el.append(tag, document.createTextNode(t))
  }, [text, build])
  await page.waitForTimeout(hold)
}

async function shot(page, name) {
  fs.mkdirSync(outDir, { recursive: true })
  await page.screenshot({ path: path.join(outDir, `${name}.png`), fullPage: false })
}

// The classic mapping workspace is part of the signed-in product; the
// pilot uses the seeded synthetic demo administrator.
async function signInDemo(page) {
  await page.goto('/records/sign-in?next=/records/workspace/classic-mapping')
  await page.getByLabel('Email', { exact: true }).fill('admin.demo@records.example')
  await page.getByLabel('Password', { exact: true }).fill(process.env.RECORDS_DEMO_PASSWORD || '')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(u => u.pathname === '/records/workspace/classic-mapping')
}

async function newRun(page, client, file) {
  if (new URL(page.url()).pathname !== '/records/workspace/classic-mapping') await signInDemo(page)
  await page.goto('/records/workspace/classic-mapping')
  await expect(page.getByText('Local API connected')).toBeVisible()
  await page.getByRole('button', { name: '+ New run' }).click()
  await page.getByLabel('Client workspace').fill(client)
  await page.getByLabel('Reporting period').fill('2026-09')
  await page.getByRole('button', { name: /Continue to source files/ }).click()
  await page.locator('input[type=file]').setInputFiles(fixture(file))
  await page.getByRole('button', { name: /Inspect and map files/ }).click()
  await expect(page.getByText('Review your source layout')).toBeVisible()
}

async function confirmLayout(page) {
  await page.getByRole('button', { name: /^Continue/ }).last().click()
  await expect(page.getByText('Review source mappings')).toBeVisible()
}

async function mapPilotColumns(page) {
  await page.getByRole('button', { name: 'Use suggested fields' }).click()
  // Two client labels have no curated rule; the reviewer decides their meaning.
  await page.getByLabel('Map DA (J)').selectOption('dearness_allowance')
  await page.getByLabel('Map Other Allowances (L)').selectOption('other_cash_allowances')
  await page.locator('label.grain select').selectOption('monthly')
}

async function saveMapping(page) {
  await page.getByRole('button', { name: /Save mapping and run checks/ }).click()
  await expect(page.getByRole('heading', { name: /Your data checks are ready|A few things need attention/ })).toBeVisible()
}

test('PJ-01 happy path: upload, map with override, validate, generate, verify and review', async ({ page }) => {
  captionStart.set(page, Date.now())
  const client = `pilot-${runTag}`

  await page.goto('/records')
  await caption(page, 'Records landing page (synthetic development build, not a production site)')
  await shot(page, '01-landing')

  await newRun(page, client, 'pilot-clra-2026-09.csv')
  await caption(page, 'A client-format CSV is uploaded. The original bytes are hashed and every row and column is kept as evidence')
  await shot(page, '02-intake-layout')
  await confirmLayout(page)

  await caption(page, 'Suggestions come from canonical labels and curated aliases. Each one needs review and none is saved automatically')
  await shot(page, '03-mapping-suggestions')
  await mapPilotColumns(page)
  await page.getByLabel('Map DA (J)').scrollIntoViewIfNeeded()
  await caption(page, 'Manual decision: "DA" → dearness allowance and "Other Allowances" → other cash allowances. The label alone does not decide this')
  await shot(page, '04-mapping-override')
  await saveMapping(page)

  await expect(page.getByRole('heading', { name: 'Your data checks are ready' })).toBeVisible()
  await expect(page.locator('.check-summary')).toContainText('3')
  await expect(page.locator('.readiness-card[data-template="clra-form-xvii-draft-v2"]')).toContainText('Ready: output scope still needed')
  await caption(page, 'Mandatory data-quality checks ran with exact decimal arithmetic. They are data checks only, not statutory compliance')
  await shot(page, '05-checks')

  const toPreview = page.getByRole('button', { name: /preview/i }).last()
  if (await page.locator('label.acknowledgement input').count()) await page.locator('label.acknowledgement input').check()
  await toPreview.click()
  await expect(page.getByText('Total gross wages')).toBeVisible()
  await expect(page.locator('.document-total')).toContainText(expected.totals.gross_wages)
  await caption(page, `Preview total ${expected.totals.gross_wages} matches the hand-worked expected value`)
  await shot(page, '06-preview')

  // Form XVII draft: scope facts the source does not contain are asked for explicitly.
  await page.getByLabel('Output template').selectOption('clra-form-xvii-draft-v2')
  const scope = {
    'contractor name address': 'Synthetic Contractor Services, 1 Example Road, Bengaluru',
    'nature location work': 'Housekeeping, SYN-SITE-BLR-01',
    'establishment name address': 'Synthetic Establishment, 2 Sample Street, Bengaluru',
    'principal employer name address': 'Synthetic Principal Employer, 3 Demo Avenue, Bengaluru',
  }
  for (const [label, value] of Object.entries(scope)) await page.getByLabel(label, { exact: true }).fill(value)
  await page.getByLabel('wage period from', { exact: true }).fill('2026-09-01')
  await page.getByLabel('wage period to', { exact: true }).fill('2026-09-30')
  await page.getByLabel('Declared currency').selectOption('INR')
  await page.getByLabel('Amounts to 2 decimal places').selectOption('2')
  await caption(page, 'Establishment and contractor facts not in the payroll file are entered explicitly. Currency and scale are declared, never assumed')
  await shot(page, '07-output-scope')

  await page.getByRole('button', { name: 'Prepare draft XLSX and PDF' }).click()
  await expect(page.getByText(/IMMUTABLE OUTPUT/)).toBeVisible({ timeout: 120_000 })
  await expect(page.locator('.version-summary')).toContainText('clra-form-xvii-draft-v2')
  await caption(page, 'The renderer produced an immutable version with SHA-256 hashes. It is labelled legally unqualified')
  await shot(page, '08-output-version')

  // Download every format through the same links a user clicks.
  fs.mkdirSync(outDir, { recursive: true })
  const saved = {}
  for (const [label, key] of [['Download PDF', 'pdf'], ['Download XLSX', 'xlsx'], ['Download ZIP package', 'zip']]) {
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: label }).click()])
    saved[key] = path.join(outDir, `${client}-${download.suggestedFilename()}`)
    await download.saveAs(saved[key])
  }
  fs.writeFileSync(path.join(outDir, 'last-run.json'), JSON.stringify({ client, files: saved }, null, 2))
  expect(fs.readFileSync(saved.pdf).subarray(0, 5).toString()).toBe('%PDF-')
  expect(fs.readFileSync(saved.xlsx).subarray(0, 2).toString()).toBe('PK')
  expect(fs.readFileSync(saved.zip).subarray(0, 2).toString()).toBe('PK')

  // Show the actual generated PDF, served inline by the API from the stored bytes,
  // zoomed to the register rows so its figures can be read against the source.
  const pdfHref = await page.getByRole('link', { name: 'Open this version PDF' }).getAttribute('href')
  await page.goto(pdfHref + '#page=1&zoom=80')
  await page.waitForTimeout(2000)
  await caption(page, 'The generated PDF itself, served from the stored, hash-checked bytes. Page 1 states its draft status', 2200)
  await shot(page, '09-generated-pdf')
  await page.goto('about:blank')
  await page.goto(pdfHref + '#page=2&zoom=160,0,200')
  await page.waitForTimeout(2000)
  await caption(page, 'Form XVII rows as in the source: days 26 / 24 / 25, daily rates 1000.00 / 750.50 / 1400.00, DA 2000.00 / 1500.00 / 3500.00', 3500)
  await shot(page, '09b-generated-pdf-rows')
  await page.goto('about:blank')
  await page.goto(pdfHref + '#page=2&zoom=160,820,200')
  await page.waitForTimeout(2000)
  await caption(page, 'Total deductions 2025.00 / 2473.16 / 2000.00 and net paid 27975.00 / 19089.59 / 38000.00 match the hand-worked expected values', 3500)
  await shot(page, '09c-generated-pdf-totals')

  // Return and reopen the run from history: the output version is restored from the API.
  await page.goto('/records/workspace/classic-mapping')
  // Known gap PG-06: queue/history have no client switcher; the client is set via the run form.
  await page.getByRole('button', { name: '+ New run' }).click()
  await page.getByLabel('Client workspace').fill(client)
  await page.getByRole('button', { name: /Back to workspace/ }).click()
  await page.getByRole('button', { name: /Run history/ }).click()
  await page.getByLabel('Search runs').fill(client)
  await page.locator('.runs-table tr', { hasText: client }).getByRole('button', { name: /Open/ }).click()
  await expect(page.locator('.version-summary')).toContainText('Version 1')
  await caption(page, 'Reopened from run history: version 1 and its hashes are loaded back from the API')

  await page.getByLabel('Review note').fill('Totals reconciled against the hand-worked expected values for the synthetic fixture.')
  await page.getByLabel('Development reviewer label').fill('Pilot reviewer (unverified label)')
  await page.getByRole('button', { name: 'Mark version reviewed' }).click()
  await expect(page.locator('.version-badges')).toContainText('reviewed')
  await caption(page, 'Review is recorded against this exact version. The label is self-entered: trusted identity arrives in Wave C')
  await shot(page, '10-reviewed')

  await page.getByRole('button', { name: /Run history/ }).click()
  await page.getByLabel('Search runs').fill(client)
  await expect(page.locator('.runs-table')).toContainText(client)
  await caption(page, 'Run history keeps the run, its source revision and its reviewed output version')
  await shot(page, '11-history')
})

test('PJ-02 missing data: a blank DA value blocks the register output and names the exact source fact', async ({ page }) => {
  captionStart.set(page, Date.now())
  const client = `pilot-missing-${runTag}`
  await newRun(page, client, 'pilot-clra-2026-09-missing-da.csv')
  await caption(page, 'Missing-data path: the same file, but employee E102 has a blank DA cell')
  await confirmLayout(page)
  await mapPilotColumns(page)
  await saveMapping(page)

  // Generic data-quality checks pass (DA is only required by the Form XVII output),
  // but the per-output readiness panel names the missing fact right here (PG-01).
  await expect(page.getByRole('heading', { name: 'Your data checks are ready' })).toBeVisible()
  const formCard = page.locator('.readiness-card[data-template="clra-form-xvii-draft-v2"]')
  await expect(formCard).toContainText('Blocked: named reasons below')
  await expect(formCard).toContainText('dearness_allowance')
  await expect(formCard).toContainText('employee E102')
  await expect(page.locator('.readiness-card[data-template="data-quality-summary-v2"]')).toContainText('Ready: output scope still needed')
  await formCard.evaluate(el => el.scrollIntoView({ block: 'center' }))
  await caption(page, 'Before any output details are entered, readiness shows that the Form XVII draft is blocked: E102 has no dearness allowance')
  await shot(page, '12a-readiness-on-checks')
  await page.getByRole('button', { name: /preview/i }).last().click()
  await expect(page.getByText('Total gross wages')).toBeVisible()
  await page.getByLabel('Output template').selectOption('clra-form-xvii-draft-v2')
  for (const label of ['contractor name address', 'nature location work', 'establishment name address', 'principal employer name address']) await page.getByLabel(label, { exact: true }).fill('Synthetic value for ' + label)
  await page.getByLabel('wage period from', { exact: true }).fill('2026-09-01')
  await page.getByLabel('wage period to', { exact: true }).fill('2026-09-30')
  await page.getByLabel('Declared currency').selectOption('INR')
  await page.getByLabel('Amounts to 2 decimal places').selectOption('2')
  await page.getByRole('button', { name: 'Prepare draft XLSX and PDF' }).click()
  const blocking = page.locator('article.finding.blocking')
  const daBlocker = blocking.filter({ hasText: 'Field dearness_allowance' })
  await expect(daBlocker.first()).toBeVisible({ timeout: 30_000 })
  await expect(daBlocker.first()).toContainText('Employee E102')
  await expect(daBlocker.first()).toContainText('pilot-clra-2026-09-missing-da.csv/CSV/')
  await expect(daBlocker.first()).toContainText('/row:3/hash:')
  await expect(page.getByText(/IMMUTABLE OUTPUT/)).toHaveCount(0)
  await daBlocker.first().evaluate(el => el.scrollIntoView({ block: 'center' }))
  await caption(page, 'The Form XVII draft is blocked: E102 dearness allowance is missing. A blank is never treated as zero and no file is produced')
  await shot(page, '12-missing-data-blocker')

  await page.getByRole('button', { name: 'View checks' }).click()
  const [report] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: /Download anomaly report/ }).click()])
  const reportPath = path.join(outDir, `${client}-anomalies.csv`)
  await report.saveAs(reportPath)
  expect(fs.readFileSync(reportPath, 'utf8').length).toBeGreaterThan(0)
})
