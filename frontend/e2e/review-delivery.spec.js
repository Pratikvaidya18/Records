// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B journeys through the real UI, API, compliance engine and
// renderer, with the seeded synthetic demo personas (demo password):
// PR-14 review and delivery, PR-15 map your own file. Synthetic data only.
import { test, expect } from '@playwright/test'
import path from 'node:path'
import { caption, shot, center, startClock, here } from './helpers.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)

const password = process.env.RECORDS_DEMO_PASSWORD || '' // seeded demo password; set RECORDS_DEMO_PASSWORD
const tag = Date.now().toString(36)
const video = () => process.env.RECORDS_E2E_VIDEO ? { recordVideo: { dir: test.info().outputDir, size: { width: 1440, height: 900 } }, viewport: { width: 1440, height: 900 } } : {}

async function pick(select, text) {
  const value = await select.locator('option', { hasText: text }).first().getAttribute('value')
  await select.selectOption(value)
}

async function signInAs(page, who) {
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(`${who}.demo@records.example`)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/(myspace|records\/workspace)/)
}

test('PR-14 review and delivery: classification, missing-information request, approval by reviewer, secure delivery with receipt', async ({ page, browser }) => {
  startClock(page)
  await signInAs(page, 'preparer')

  // a labour pack for Bengaluru, September 2026
  await page.goto('/records/workspace/runs/new/documents')
  await page.getByRole('button', { name: 'Labour inspection' }).click()
  for (const name of ['Chennai contractor site Tamil Nadu', 'Gurugram sales office Haryana', 'Pune plant Maharashtra', 'Hyderabad warehouse Telangana']) {
    const box = page.getByRole('checkbox', { name })
    if (await box.count() && await box.isChecked()) await box.uncheck()
  }
  await page.getByRole('button', { name: 'Check applicability' }).click()
  await expect(page.getByRole('heading', { name: 'Applicability' })).toBeVisible()
  await page.getByRole('button', { name: 'Generate bundle' }).click()
  await page.waitForURL(/\/runs\/.+\/processing/)
  await expect(page.getByRole('heading', { name: /^Status\s+(Done|Partial)/ })).toBeVisible({ timeout: 240_000 })
  const bundleId = page.url().split('/runs/')[1].split('/')[0]
  await caption(page, 'The preparer generated a labour inspection pack for Bengaluru, September 2026. Next: classify pay components, ask for missing facts, get it approved and deliver it', 2600)

  // RUN07 facts and the s.2(y) classification
  await page.goto(`/records/workspace/runs/${bundleId}/facts`)
  await expect(page.locator('[data-test=facts-earnings]')).toBeVisible()
  await caption(page, 'Facts: every employee-month exactly as stored. Blank stays “not supplied”, never zero, and each row shows where it came from', 2600)
  await shot(page, 'B14-facts')
  await page.locator('[data-tab=classification]').click()
  const special = page.locator('[data-test=classification-table] tr[data-key=special]')
  await expect(special).toContainText('Not classified')
  await caption(page, 'Component classification under the Code on Wages s.2(y): nothing is inferred from a name. Without a decision the engine default is shown', 2800)
  await special.getByRole('button', { name: /Decide|Change/ }).click()
  const form = page.getByRole('form', { name: 'Decision for Special allowance' })
  await form.locator('select').first().selectOption('excluded')
  await form.locator('select').nth(1).selectOption('e')
  await form.locator('textarea').fill('Synthetic policy SP-1: special allowance reimburses site travel expenses')
  await form.getByRole('button', { name: 'Save decision' }).click()
  await expect(special).toContainText('Excluded under s.2(y)')
  await center(special)
  await caption(page, 'Decision recorded with its reason and author: special allowance excluded under clause (e). The Platinum 50% rule now reads this decision', 2800)
  await shot(page, 'B14-classification')

  // RUN09 missing-information request to the reviewer (in-app only)
  await page.goto(`/records/workspace/runs/${bundleId}/requests`)
  const group = page.locator('[data-test=requests-step] fieldset input[type=checkbox]:not([disabled])').first()
  await expect(group).toBeVisible({ timeout: 30_000 })
  await group.check()
  await pick(page.locator('[data-test=requests-step] select').first(), 'Rekha Reviewer')
  await page.getByLabel('Message (optional)').fill('Please supply these from the HR file')
  await caption(page, 'Missing facts grouped by field: only the employees who miss it are asked. The request goes to a member in the app; nothing is emailed', 2800)
  await page.getByRole('button', { name: /Prepare request/ }).click()
  await expect(page.getByText(/prepared for Rekha Reviewer/)).toBeVisible()
  await shot(page, 'B14-request')

  // RUN12 request review of the exact version
  await page.goto(`/records/workspace/runs/${bundleId}/approval`)
  await expect(page.locator('[data-test=review-state]')).toHaveText('Preview')
  await pick(page.locator('[data-test=approval-step] select').first(), 'Rekha Reviewer')
  await page.getByLabel('Note to the reviewer').fill('Labour pack for Bengaluru, September 2026')
  await page.getByRole('button', { name: 'Request review' }).click()
  await expect(page.locator('[data-test=review-state]')).toHaveText('Submitted')
  await caption(page, 'Review requested for this exact version (hash shown). The preparer cannot approve their own request', 2600)
  await shot(page, 'B14-submitted')

  // the reviewer answers the request and approves
  const rctx = await browser.newContext(video())
  const rp = await rctx.newPage()
  startClock(rp)
  await signInAs(rp, 'reviewer')
  await rp.goto('/records/workspace/approvals')
  await expect(rp.locator('[data-test=approval-list]')).toContainText(bundleId)
  await caption(rp, 'The reviewer’s inbox: approvals waiting for her decision, and the information requests addressed to her', 2600)
  await shot(rp, 'B14-inbox')
  await rp.locator('[data-test=my-requests]').getByRole('link', { name: 'Answer' }).first().click()
  const detail = rp.locator('[data-test=request-detail]')
  await expect(detail).toBeVisible()
  const first = detail.locator('tbody tr').first().locator('input, select').first()
  const kind = await first.evaluate(el => el.tagName === 'SELECT' ? 'select' : el.type === 'date' ? 'date' : el.inputMode === 'decimal' ? 'number' : 'text')
  if (kind === 'select') await first.selectOption({ index: 1 })
  else await first.fill(kind === 'date' ? '2024-01-15' : kind === 'number' ? '100.00' : 'Synthetic value 1')
  await caption(rp, 'She answers in a form, per employee and field. Values are checked with the same rules as an upload', 2400)
  await detail.getByRole('button', { name: 'Submit answers' }).click()
  await expect(rp.getByText(/Answers submitted/)).toBeVisible()
  await rp.goto(`/records/workspace/runs/${bundleId}/approval`)
  const decision = rp.locator('[data-test=approval-decision]')
  await decision.locator('textarea').fill('Checked the registers, scope and missing facts for this version')
  await caption(rp, 'Approval binds the exact version hash, and every decision carries a note', 2400)
  await decision.getByRole('button', { name: 'Approve version' }).click()
  await expect(rp.locator('[data-test=review-state]')).toHaveText('Approved')
  await shot(rp, 'B14-approved')
  await rctx.close()

  // the preparer accepts the answers into a new dataset version
  await page.goto(`/records/workspace/runs/${bundleId}/requests`)
  await page.locator('[data-test=request-list] li').first().getByRole('button', { name: 'Open' }).click()
  await page.getByRole('button', { name: 'Accept answers' }).click()
  await expect(page.getByText(/new dataset version ds_/i).first()).toBeVisible()
  await caption(page, 'Accepted answers become a new dataset version with “supplied via request … by Rekha Reviewer”. The original dataset is unchanged', 2800)
  await shot(page, 'B14-accepted')

  // RUN15 share by link, open it as the external recipient, see the receipt
  await page.goto(`/records/workspace/runs/${bundleId}/delivery`)
  const share = page.locator('[data-test=delivery-step]')
  await share.getByLabel('Name').fill(`Client HR ${tag} (synthetic)`)
  await share.getByLabel('Expires after').selectOption({ label: '3 days' })
  await share.getByRole('button', { name: 'Create share link' }).click()
  const url = await page.locator('[data-test=share-url]').inputValue()
  expect(url).toContain('/records/shared/')
  await caption(page, 'A time-limited link for an external recipient: shown once to copy, no email sent. It can be revoked at any time', 2600)
  await shot(page, 'B14-link')
  const ectx = await browser.newContext(video())
  const ep = await ectx.newPage()
  startClock(ep)
  await ep.goto(url)
  await expect(ep.locator('[data-test=shared-info]')).toContainText(`Client HR ${tag}`)
  await caption(ep, 'The recipient needs only the link: one approved file, its SHA-256, and a clear note that delivery is not a filing', 2600)
  const [dl] = await Promise.all([ep.waitForEvent('download'), ep.getByRole('button', { name: 'Download file' }).click()])
  expect(await dl.suggestedFilename()).toContain(bundleId)
  await shot(ep, 'B14-shared')
  await ectx.close()
  await page.reload()
  await expect(page.locator('[data-test=receipt-table]')).toContainText(`Client HR ${tag} (synthetic) (external, by link)`)
  await center(page.locator('[data-test=receipt-table]'))
  await caption(page, 'The delivery log records the download as a receipt: who, when, a hash of the IP address and the exact file hash', 2800)
  await shot(page, 'B14-receipt')
})

test('PR-15 map your own file: upload a client-format sheet, map with suggestions and overrides, save the mapping, validate', async ({ page }) => {
  startClock(page)
  await signInAs(page, 'preparer')
  await page.goto('/records/workspace/runs/new/mapping')
  await page.locator('[data-test=map-file]').setInputFiles(path.join(here, 'fixtures', 'client-format-payroll-2026-09.xlsx'))
  await page.locator('#r-map-consent').check() // privacy notice checkbox
  await page.getByRole('button', { name: 'Upload and classify' }).click()
  await expect(page.locator('[data-test=intake-table]')).toContainText('client-format-payroll-2026-09.xlsx')
  await caption(page, 'A payroll export in the client’s own layout. Upload intake classifies it (employee + earnings) and lists it with its site tags', 2600)
  await shot(page, 'B15-intake')
  const row = h => page.locator(`[data-header="${h}"]`)
  await expect(row('Emp No')).toContainText('Owner dictionary')
  await center(row('HRA'))
  await caption(page, 'Each column: sample values on the left, the proposed field with its source, rationale and strength in the centre, your decision on the right', 3000)
  await shot(page, 'B15-proposals')
  // keyboard: Enter accepts the focused proposal
  await row('Emp No').focus()
  await page.keyboard.press('Enter')
  await expect(row('Emp No')).toContainText('Accepted suggestion')
  await page.getByRole('button', { name: /Accept all proposals/ }).click()
  await row('Branch').getByRole('button', { name: 'Accept proposal' }).click()
  await row('Salary Month').getByRole('button', { name: 'Accept proposal' }).click()
  await expect(row('Paid Days')).toContainText('Ambiguous')
  await row('Paid Days').getByRole('button', { name: 'days_payable' }).click()
  await expect(row('Paid Days')).toContainText('Your override')
  await center(row('Paid Days'))
  await caption(page, '“Paid days” is ambiguous, so nothing was picked. The preparer chooses days payable; the override is marked as hers', 2800)
  await shot(page, 'B15-override')
  await expect(page.locator('[data-test=map-gate]')).toContainText(/Mandatory mapped: (\d+)\/\1/)
  await page.getByRole('button', { name: 'Validate' }).click()
  await expect(page.getByText(/Valid: 3 employee/)).toBeVisible()
  await caption(page, 'Validate runs the same parser as a template upload: 3 employees for September 2026, nothing saved yet', 2400)
  await page.getByLabel('Name', { exact: true }).fill(`Client payroll export ${tag}`)
  await page.getByPlaceholder('YYYY-MM').last().fill('2026-09')
  await page.getByRole('button', { name: 'Save mapping template' }).click()
  await expect(page.getByText(/saved as version 1/)).toBeVisible()
  await caption(page, 'Saved as a named mapping template, version 1. Next month’s file in this layout is proposed from it', 2400)
  await page.getByPlaceholder('Dataset name (optional)').fill(`Client September ${tag}`)
  await page.getByRole('button', { name: 'Convert to a dataset' }).click()
  await expect(page.getByText(/created through the template parser/)).toBeVisible()
  await shot(page, 'B15-converted')

  await page.goto('/records/workspace/input-templates')
  await expect(page.locator('[data-test=template-list]')).toContainText(`Client payroll export ${tag}`)
  await caption(page, 'Input templates and synonyms: saved mappings with versions, compare, restore and an approval gate; org synonyms stay private', 2400)
  await shot(page, 'B15-templates')

  await page.goto('/records/workspace/runs/new/validation')
  await page.getByLabel(/^Dataset/).selectOption({ label: `Client September ${tag}` })
  await page.getByRole('button', { name: 'Run validation' }).click()
  await expect(page.getByText(/checks? (ran|run)|passed/i).first()).toBeVisible({ timeout: 30_000 })
  await caption(page, 'The mapped data runs through the mandatory checks like any upload: totals, net pay and dates reconcile', 2600)
  await shot(page, 'B15-validated')
})
