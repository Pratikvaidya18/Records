// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// PR-19: scope, evidence and insights through the real UI and API with its own
// synthetic account and the built-in demo company.
import { test, expect } from '@playwright/test'
import { caption, shot, center, startClock, runTag } from './helpers.js'

test.setTimeout(600_000)

const email = `scope.${runTag}@example.test`
const password = 'demo-password-2026'
// A tiny, valid, inert PDF for the synthetic evidence uploads.
const pdf = (label) => ({ name: `${label}.pdf`, mimeType: 'application/pdf',
  buffer: Buffer.from(`%PDF-1.4\n1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n2 0 obj << /Type /Pages /Kids [] /Count 0 >> endobj\ntrailer << /Root 1 0 R >>\n% synthetic ${label}\n%%EOF\n`) })

async function api(page, method, path, csrf, body) {
  const r = await page.request.fetch('/api/v2' + path, { method, data: body, headers: csrf ? { 'X-CSRF-Token': csrf } : {} })
  expect(r.ok(), `${method} ${path}: ${r.status()}`).toBeTruthy()
  return r.json()
}

test('PR-19 scope, evidence and insights: scope matrix with why-applicable, override with evidence, records upload, lock pack as final, compliance score with breakdown, task from a finding', async ({ page }) => {
  startClock(page)
  // Own account and data: a new company with the synthetic demo dataset.
  const reg = await api(page, 'POST', '/auth/register', '', { name: 'Meera Scope', email, password, org_name: 'Scope Demo Industries Pvt Ltd', org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
  const csrf = reg.csrf
  const ds = await api(page, 'POST', '/datasets/sample', csrf, {})

  // Scope builder
  await page.goto('/records/workspace/scope/build')
  await expect(page.getByRole('heading', { name: 'Scope builder', level: 1 })).toBeVisible()
  await page.getByLabel('Effective period').fill('2025-10')
  await caption(page, 'Scope builder: the inputs come from each location and the demo dataset — establishment type, headcount, registrations and detected scenarios', 2600)
  await page.getByRole('button', { name: 'Generate scope now' }).click()
  await expect(page.getByText(/Scope version 1 generated/)).toBeVisible({ timeout: 60_000 })
  await caption(page, 'One click builds the obligation matrix for every location from the owner obligation library and the applicability engine', 2400)
  await shot(page, '19-01-scope-builder')

  // Scope matrix and why-applicable
  await page.getByRole('link', { name: 'Open the matrix' }).click()
  await expect(page.getByRole('heading', { name: 'Scope matrix', level: 1 })).toBeVisible()
  const locs = await api(page, 'GET', '/locations', '', undefined)
  const blr = (Array.isArray(locs) ? locs : locs.items || locs.locations).find(l => l.name === 'Bengaluru HQ office')
  await page.getByLabel('Location', { exact: true }).selectOption(blr.id)
  await caption(page, 'Scope matrix: Location, then Act, then each register, return and record with its status, frequency, retention and template', 2600)
  await shot(page, '19-02-scope-matrix')
  await page.getByRole('button', { name: 'Why applicable: Muster Roll cum Register of Wages at Bengaluru HQ office', exact: true }).click()
  const why = page.getByRole('dialog', { name: 'Why applicable' })
  await expect(why).toContainText('old law: wage period ends on/before 20-11-2025')
  await expect(why).toContainText('REGISTER_MASTER row')
  await caption(page, 'Why applicable: the Act rule, the triggers that matched this location, the format variant and the regime basis from the engine', 3000)
  await shot(page, '19-03-why-applicable')
  await why.getByRole('button', { name: 'Close' }).click()

  // Override with evidence
  await page.getByRole('button', { name: 'Hold or exclude: Register Of Leave with Wages at Bengaluru HQ office', exact: true }).click()
  const ovr = page.getByRole('dialog', { name: /obligation/ })
  await ovr.getByLabel('Exclude (logged to the audit trail)').check()
  await ovr.getByLabel('Reason').selectOption('exempt')
  await ovr.getByLabel('Notes').fill('Exemption order for this register (synthetic)')
  await ovr.getByLabel('Evidence file').setInputFiles(pdf('exemption-order'))
  await caption(page, 'Excluding an obligation needs a reason, notes and evidence; the file is checked and stored with its SHA-256 before the exclusion is recorded', 2800)
  await ovr.getByRole('button', { name: 'Confirm exclude' }).click()
  await expect(page.getByText('Excluded: Register Of Leave with Wages — Bengaluru HQ office')).toBeVisible()
  await shot(page, '19-04-override-excluded')

  // The exclusion takes effect on bundle generation
  const lib = await api(page, 'GET', '/scope/matrix', '', undefined)
  const fmt = name => lib.items.find(x => x.item.location_id === blr.id && x.item.name === name && x.item.format_id).item.format_id
  const bundle = await api(page, 'POST', '/bundles', csrf, { dataset_id: ds.id, period_from: '2025-10', period_to: '2025-10', location_ids: [blr.id],
    format_ids: [fmt('Muster Roll cum Register of Wages'), fmt('Register Of Leave with Wages')] })
  await page.goto(`/records/workspace/runs/${bundle.id}/preview`)
  await expect(page.getByRole('heading', { name: /^Status\s+(Done|Partial)/ })).toBeVisible({ timeout: 240_000 })
  await expect(page.getByText('1 of 1 registers generated')).toBeVisible()
  const done = await api(page, 'GET', `/bundles/${bundle.id}`, '', undefined)
  expect(done.not_rendered.find(x => x.format_id === fmt('Register Of Leave with Wages')).state).toBe('excluded_by_scope_override')
  await caption(page, 'Generating the pack: the excluded register is not rendered and the bundle states why, with the override reference', 2800)
  await shot(page, '19-05-bundle-respects-override')

  // Records upload
  await page.goto('/records/workspace/maintain-records')
  await expect(page.getByRole('heading', { name: 'Records workspace', level: 1 })).toBeVisible()
  await caption(page, 'Records workspace: obligations kept rather than generated — licences, display proof of notices and registers kept by hand', 2600)
  await shot(page, '19-06-records-workspace')
  await page.getByRole('link', { name: 'Upload or replace evidence: Shops & Establishments registration certificate at Bengaluru HQ office' }).click()
  await page.getByLabel('Evidence file').setInputFiles(pdf('se-registration-certificate'))
  await page.getByLabel('Evidence type').selectOption('licence')
  await page.getByLabel('Valid until', { exact: true }).fill('2027-03-31')
  await page.getByRole('button', { name: 'Upload', exact: true }).click()
  await expect(page.getByText(/Stored as version 1 · SHA-256/)).toBeVisible()
  await caption(page, 'Evidence upload: PDF, PNG, JPG, XLSX or DOCX up to 10 MB, scanned for macros and active content, versioned with its SHA-256', 2800)
  await shot(page, '19-07-records-upload')

  // Lock pack as final
  await page.goto('/records/workspace/repository')
  await page.getByRole('button', { name: `Lock pack as final ${bundle.id}` }).click()
  const lock = page.getByRole('dialog', { name: 'Lock pack as final' })
  await lock.getByLabel('I confirm this pack is final for this month.').check()
  await lock.getByLabel('Lock comment').fill('October 2025 Bengaluru pack reviewed and final')
  await caption(page, 'Lock pack as final: the pack becomes immutable with its ZIP hash bound; regenerating creates a new version', 2600)
  await lock.getByRole('button', { name: 'Lock pack' }).click()
  await expect(page.locator('.h-lock .r-badge', { hasText: 'Locked' }).first()).toBeVisible()
  await shot(page, '19-08-pack-locked')

  // Compliance score with its breakdown
  await page.goto('/records/workspace/insights/score')
  await page.getByRole('button', { name: 'Compute score' }).click()
  await expect(page.locator('[data-test=company-score]')).toBeVisible({ timeout: 60_000 })
  await center(page.getByRole('table', { name: 'Score components' }))
  await caption(page, 'Compliance score: every point deducted is listed — open findings by severity, overdue returns and records without evidence', 3000)
  await shot(page, '19-09-compliance-score')
  await center(page.getByRole('heading', { name: 'Drill down' }))
  await caption(page, 'The same score by location, Act and domain, with open critical and high findings and the change from last month', 2600)

  // Task from a finding
  const findings = page.getByRole('region', { name: 'Findings' })
  await center(findings)
  await findings.getByRole('button', { name: /^Create task for / }).first().click()
  await expect(page.getByText(/^Task created:/)).toBeVisible()
  await page.goto('/records/workspace/tasks?view=all')
  await page.getByRole('tab', { name: 'All tasks' }).click()
  await expect(page.getByRole('region', { name: 'Task list' }).getByText('finding:', { exact: false }).first()).toBeVisible()
  await caption(page, 'A finding becomes a task with a due date from its severity; overdue tasks get in-app chasers and escalate — no email or SMS is sent', 3000)
  await shot(page, '19-10-task-from-finding')
})
