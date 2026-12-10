// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// PR-17 (workstream D): the governed register builder end to end through the
// real UI, API, statutory renderer and validation engine. Three platform
// personas in separate browser contexts; a tenant persona sees the result.
// The test sets up its own data (a fresh layout and release per run).
import { test, expect } from '@playwright/test'
import { caption, shot, startClock, runTag } from './helpers.js'

test.setTimeout(600_000)
const password = process.env.RECORDS_DEMO_PASSWORD || '' // seeded demo password; set RECORDS_DEMO_PASSWORD
const ctxOpts = () => (process.env.RECORDS_E2E_VIDEO ? { recordVideo: { dir: test.info().outputDir, size: { width: 1440, height: 900 } }, viewport: { width: 1440, height: 900 } } : { viewport: { width: 1440, height: 900 } })

async function signInAs(browser, who) {
  const ctx = await browser.newContext(ctxOpts())
  const page = await ctx.newPage()
  startClock(page)
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(`${who}.demo@records.example`)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/(myspace|records\/workspace)/)
  return { ctx, page }
}

test('PR-17 governance: author builds a register from blocks, previews, tests, checker reviews with sandbox evidence, publisher publishes; the new register appears in the library and a bundle', async ({ browser }) => {
  const title = `Wage sheet, client format ${runTag}`
  // ---------- author ----------
  const { ctx: actx, page: a } = await signInAs(browser, 'author')
  await a.goto('/records/workspace/builder')
  await expect(a.getByRole('heading', { name: 'Register builder' })).toBeVisible()
  await caption(a, 'A compliance author opens the register builder: start from a library format, import an owner sheet, or start blank', 2600)
  await a.getByRole('button', { name: /Start blank/ }).click()
  await a.getByLabel('Register name').fill(title)
  await a.getByRole('button', { name: 'Create blank draft' }).click()
  await expect(a.getByRole('heading', { name: '2. What it is and where it applies' })).toBeVisible()
  const formatId = (await a.locator('.gb-title .r-eyebrow').textContent()).match(/rb-[0-9a-f]+/i)[0].toLowerCase()

  await a.getByLabel('Form number').fill('Client form W-1')
  await a.getByLabel('Act', { exact: true }).selectOption('se')
  await a.getByLabel('State', { exact: true }).selectOption('Karnataka')
  await a.getByRole('checkbox', { name: 'Shop', exact: true }).check()
  await a.getByRole('checkbox', { name: 'Commercial establishment' }).check()
  await a.getByRole('button', { name: '+ Name of the establishment' }).click()
  await a.getByRole('button', { name: '+ Wage period' }).click()
  await caption(a, 'Step 2, scope in plain words: a client format for Karnataka shops under the Shops and Establishments Act, with a header block', 2600)

  await a.getByRole('button', { name: /Next: Sections and columns/ }).click()
  await a.getByRole('button', { name: 'Add block Employee identity' }).click()
  await a.getByRole('button', { name: 'Add block Wage components' }).click()
  await a.getByLabel('Second language').selectOption('kn')
  await a.getByLabel('Column 3 local heading').fill('ಕಾರ್ಮಿಕನ ಹೆಸರು')
  await a.getByRole('button', { name: 'Move column 9 up' }).click()
  await expect(a.locator('[data-test="save-state"]')).toHaveText(/Saved · revision/, { timeout: 15_000 })
  await caption(a, 'Step 3: whole blocks of columns are added at once (employee identity, wage components); headings can be bilingual and reordered; every change autosaves', 3000)
  await a.getByRole('button', { name: 'Undo' }).click()
  await a.getByRole('button', { name: 'Redo' }).click()

  await a.getByRole('button', { name: /Next: Bind fields/ }).click()
  await expect(a.getByText(/still need a field/)).toHaveCount(0)
  await caption(a, 'Step 4: each column is bound to a canonical field, described in plain words; no column is left without a source', 2400)

  await a.getByRole('button', { name: /Next: Calculations/ }).click()
  await a.getByLabel('Operation').selectOption('sum')
  await a.getByRole('button', { name: 'Operand 1' }).click()
  await a.getByLabel('Search fields').fill('basic wages')
  await a.getByRole('option', { name: /Basic wages/ }).first().click()
  await a.getByRole('button', { name: 'Operand 2' }).click()
  await a.getByLabel('Search fields').fill('house rent')
  await a.getByRole('option', { name: /House rent allowance/ }).first().click()
  await a.getByLabel('Calculated column heading').fill('Basic + HRA')
  await a.getByRole('button', { name: 'Add calculated column' }).click()
  await caption(a, 'Step 5: a safe calculation from an approved list (add, subtract, multiply, count days) — picked from fields, never typed as code', 2800)

  await a.getByRole('button', { name: /Next: Page setup/ }).click()
  await a.getByLabel('Left margin').fill('12')
  await a.getByRole('button', { name: /Next: Preview/ }).click()
  await a.getByLabel('Preview test case').selectOption({ index: 1 })
  await a.getByRole('button', { name: 'Render preview' }).click()
  await expect(a.getByText(/page\(s\) · .* missing value/)).toBeVisible({ timeout: 120_000 })
  await a.locator('.gb-pageimg').scrollIntoViewIfNeeded()
  await caption(a, 'Step 7: the preview is printed on the server by the real statutory renderer, from invented demo employees for Bengaluru, September 2026', 3200)
  await shot(a, 'pr17-preview')

  await a.getByRole('button', { name: /Next: Test and validate/ }).click()
  await a.getByRole('button', { name: '+ Expected value' }).first().click()
  await a.getByLabel('Test 1 expectation 1 row').fill('1')
  await a.getByLabel('Test 1 expectation 1 value').fill('1')
  await a.getByRole('button', { name: 'Validate layout and run tests' }).click()
  await expect(a.getByText('Ready for approval.')).toBeVisible({ timeout: 120_000 })
  await caption(a, 'Step 8: a stored test case states the exact value a cell must print; validation runs it through the renderer and checks bindings and overflow', 3000)

  await a.getByRole('button', { name: /Next: Submit for approval/ }).click()
  await a.getByLabel('Release title').fill(title)
  await a.getByRole('button', { name: 'Create release' }).click()
  await a.getByRole('button', { name: 'Run the sandbox' }).click()
  await expect(a.getByText(/Sandbox Passed/)).toBeVisible({ timeout: 180_000 })
  await caption(a, 'Step 9: the sandbox runs every test, renders a page snapshot and stores the evidence with hashes; only then can the author submit', 2800)
  await a.getByRole('button', { name: 'Submit for approval', exact: true }).click()
  await expect(a.getByText(/Submitted\. An independent checker/)).toBeVisible()
  await shot(a, 'pr17-submitted')
  await actx.close()

  // ---------- checker ----------
  const { ctx: cctx, page: c } = await signInAs(browser, 'checker')
  await c.goto('/records/workspace/governance/releases')
  await c.getByRole('button', { name: new RegExp(title) }).click()
  await expect(c.locator('[data-test="release-status"]')).toHaveText('Awaiting checker')
  await expect(c.getByText(/tests passed · baseline/)).toBeVisible()
  await caption(c, 'A different person, the compliance checker, reviews the exact content with the sandbox evidence: who ran it, when, and the hashes', 3000)
  await c.getByLabel('Review note').fill('Columns, bindings and test evidence checked against the client format.')
  await c.getByRole('button', { name: 'Approve', exact: true }).click()
  await expect(c.locator('[data-test="release-status"]')).toHaveText('Approved, awaiting publisher')
  await expect(c.getByRole('button', { name: 'Publish release' })).toHaveCount(0)
  await caption(c, 'Approved. The checker has no publish button: the server would refuse it anyway (maker ≠ checker ≠ publisher)', 2600)
  await cctx.close()

  // ---------- publisher ----------
  const { ctx: pctx, page: p } = await signInAs(browser, 'publisher')
  await p.goto('/records/workspace/governance/releases')
  await p.getByRole('button', { name: new RegExp(title) }).click()
  await p.getByRole('button', { name: 'Publish release' }).click()
  await expect(p.locator('[data-test="release-status"]')).toHaveText('Published')
  await expect(p.getByText(/Rollback/).first()).toBeVisible()
  await caption(p, 'A third person, the release publisher, publishes it: a new library version, with a rollback ready if it is ever needed', 2800)
  await shot(p, 'pr17-published')
  await pctx.close()

  // ---------- tenant: library and bundle ----------
  const { ctx: tctx, page: t } = await signInAs(browser, 'admin')
  await t.goto(`/records/workspace/library/${formatId}`)
  await expect(t.getByText('Client form W-1').first()).toBeVisible()
  await caption(t, 'A company now finds the new register in the format library', 2400)
  const bundleId = await t.evaluate(async (fid) => {
    const me = await (await fetch('/api/v2/me', { credentials: 'same-origin' })).json()
    const ds = await (await fetch('/api/v2/datasets', { credentials: 'same-origin' })).json()
    const list = ds.items || ds.datasets || ds
    const r = await fetch('/api/v2/bundles', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf },
      body: JSON.stringify({ dataset_id: list[0].id, period_from: '2026-09', period_to: '2026-09', format_ids: [fid] }) })
    return (await r.json()).id
  }, formatId)
  expect(bundleId).toMatch(/^bdl_/)
  await t.goto(`/records/workspace/runs/${bundleId}/preview`)
  await expect(t.getByRole('heading', { name: /^Status\s+(Done|Partial)/ })).toBeVisible({ timeout: 240_000 })
  await expect(t.getByText(/Client form W-1/).first()).toBeVisible()
  await t.getByText(/Client form W-1/).first().scrollIntoViewIfNeeded()
  await caption(t, 'And in a bundle: the published register is rendered for the demo company\'s Karnataka shop for September 2026', 3000)
  await shot(t, 'pr17-bundle')
  await tctx.close()
})
