// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// PR-18: administration — audit trail, support access grant, CMS copy change,
// pricing version and operations retry, through the real UI and API. Its own
// synthetic client organisation and the seeded platform personas
// (<role>.demo@records.example). The CMS copy and the prices are restored to
// the built-in defaults at the end, so the other journeys are unaffected.
import { test, expect } from '@playwright/test'
import { caption, shot, startClock, runTag } from './helpers.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)

const password = 'demo-password-2026'
const clientEmail = `pr18.${runTag}@example.test`
const clientOrg = `PR18 Synthetic Traders ${runTag}`
const persona = role => `${role}.demo@records.example`

async function signIn(page, email, pw = password) {
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(pw)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/(myspace|records\/workspace)/)
}

async function newPage(browser) {
  const ctx = await browser.newContext(process.env.RECORDS_E2E_VIDEO ? { recordVideo: { dir: test.info().outputDir, size: { width: 1440, height: 900 } }, viewport: { width: 1440, height: 900 } } : {})
  const p = await ctx.newPage()
  startClock(p)
  return p
}

// API call in the page's session (CSRF from /me).
async function apiAs(page, method, path, body) {
  return page.evaluate(async ([method, path, body]) => {
    const me = await (await fetch('/api/v2/me')).json()
    const r = await fetch('/api/v2' + path, { method, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }, body: body ? JSON.stringify(body) : undefined })
    return { status: r.status, body: await r.json().catch(() => null) }
  }, [method, path, body])
}

// Restore the CMS copy and the prices to the built-in defaults.
async function restoreDefaults(browser) {
  for (const [role, base] of [['cms_editor', '/admin/content'], ['pricing_editor', '/admin/pricing']]) {
    const p = await newPage(browser)
    await signIn(p, persona(role))
    const st = await apiAs(p, 'GET', base)
    if (st.body?.draft) await apiAs(p, 'DELETE', base + '/draft')
    if (st.body?.published?.version) await apiAs(p, 'POST', base + '/versions/0/rollback')
    await p.context().close()
  }
}

test.afterAll(async ({ browser }) => { await restoreDefaults(browser) })

test('PR-18 administration: audit trail, support access grant, CMS copy change, pricing version, operations retry', async ({ page, browser }) => {
  startClock(page)
  // a fresh synthetic client organisation with the demo data
  await page.goto('/records')
  const reg = await page.evaluate(async ([email, org]) => {
    const r = await fetch('/api/v2/auth/register', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'Pooja Rao (synthetic)', email, password: 'demo-password-2026', org_name: org, org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' }) })
    return r.status
  }, [clientEmail, clientOrg])
  expect(reg).toBe(201)
  expect((await apiAs(page, 'POST', '/datasets/sample', { template: 'demo' })).status).toBe(201)

  // 1. the audit trail of the client organisation
  await page.goto('/records/workspace/admin/security?tab=audit')
  await expect(page.getByRole('heading', { name: 'Audit, privacy, retention and support access' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Audit entries' })).toContainText('/datasets/sample')
  await page.getByRole('button', { name: 'Verify integrity' }).click()
  await expect(page.getByText('Integrity verified.')).toBeVisible()
  await caption(page, 'Audit log: every change in this organisation with who, what, outcome and time. Each line is chained to the previous one by its hash, and the chain verifies', 3000)
  await shot(page, '60-audit-log')

  // 2. the client administrator grants the platform support team read-only access
  await page.getByRole('tab', { name: 'Support access' }).click()
  await page.locator('#sg-grantee').selectOption({ label: 'Records platform (synthetic) (platform support)' })
  await page.locator('#sg-hours').selectOption('24')
  await page.locator('#sg-reason').fill('Help with the September upload (synthetic)')
  await page.getByRole('button', { name: 'Grant access' }).click()
  await expect(page.getByText('Access granted to Records platform (synthetic)')).toBeVisible()
  await caption(page, 'The client administrator grants the platform support team read-only access for one day, with a reason. It can be revoked at any time', 3000)
  await shot(page, '61-support-grant')

  // 3. the support operator opens the client workspace read-only under the grant
  const sup = await newPage(browser)
  await signIn(sup, persona('support_operator'))
  await sup.goto('/records/workspace/admin/security?tab=support')
  await sup.getByRole('button', { name: `Open workspace of ${clientOrg}` }).click()
  await expect(sup.locator('[data-test=support-banner]')).toContainText('Support access (read-only)', { timeout: 20_000 })
  await sup.goto('/records/workspace/locations')
  await expect(sup.getByText('Bengaluru', { exact: false }).first()).toBeVisible()
  await caption(sup, 'The support operator opens the client workspace under the grant: a banner says it is read-only and that every request is recorded in the client\'s audit log', 3000)
  await shot(sup, '62-support-acting')
  await sup.getByRole('button', { name: 'Leave support access' }).click()
  await sup.context().close()

  // 4. the client sees the support operator's requests, attributed
  await page.getByRole('tab', { name: 'Audit log' }).click()
  await page.getByLabel('Support access only').check()
  await page.getByRole('button', { name: 'Apply filters' }).click()
  await expect(page.getByRole('region', { name: 'Audit entries' })).toContainText(persona('support_operator'))
  await expect(page.getByRole('region', { name: 'Audit entries' }).getByText('support access').first()).toBeVisible()
  await caption(page, 'Back in the client\'s audit log: each request the support operator made is listed with their name and the grant', 3000)
  await shot(page, '63-audit-support')

  // 5. a CMS editor changes the landing copy, publishes it and restores it
  const cms = await newPage(browser)
  await signIn(cms, persona('cms_editor'))
  await cms.goto('/records/workspace/admin/content')
  const eyebrow = `Synthetic copy check ${runTag}`
  await cms.locator('[id="cb-landing.hero.eyebrow"]').fill(eyebrow)
  await expect(cms.locator('[data-test=cms-preview]')).toContainText(eyebrow)
  await cms.getByRole('button', { name: 'Publish' }).click()
  await expect(cms.getByText(/Version \d+ published/)).toBeVisible()
  await caption(cms, 'CMS: the editor changes the landing hero line, previews it at desktop, tablet and phone width and publishes a new version', 3000)
  await shot(cms, '64-cms-publish')
  await cms.goto('/records')
  await expect(cms.getByText(eyebrow)).toBeVisible()
  await caption(cms, 'The public landing page now shows the published copy; text is escaped and only bold, italic and http(s) links are allowed', 2600)
  await cms.goto('/records/workspace/admin/content')
  await cms.getByRole('button', { name: 'Restore built-in text' }).click()
  await cms.getByRole('button', { name: 'Confirm rollback' }).click()
  await expect(cms.getByText(/published with the copy of the built-in text/)).toBeVisible()
  await cms.goto('/records')
  await expect(cms.getByText('From everyday files to a reviewable record')).toBeVisible()
  await caption(cms, 'Rollback publishes a new version with the built-in text: the history is kept and the landing page is back to its default', 2600)
  await cms.context().close()

  // 6. a pricing editor publishes a new price version for new checkouts only
  const pe = await newPage(browser)
  await signIn(pe, persona('pricing_editor'))
  await pe.goto('/records/workspace/admin/pricing')
  await expect(pe.locator('[data-test=pricing-policy]')).toContainText('new checkouts only')
  await pe.locator('#pr-price-basic').fill('21.00')
  await pe.locator('#pr-note').fill('Synthetic PR-18 price check')
  await pe.getByRole('button', { name: 'Publish to new checkouts' }).click()
  await expect(pe.getByText(/Pricing version \d+ published/)).toBeVisible()
  await caption(pe, 'Pricing: a new version with Basic at ₹21 per employee per month. It applies to new checkouts only; existing orders and entitlements do not change. Payments stay in TEST MODE', 3200)
  await shot(pe, '65-pricing-version')
  await pe.goto('/records/pricing')
  await expect(pe.getByRole('article', { name: 'Basic' })).toContainText('21')
  await pe.goto('/records/workspace/admin/pricing')
  await pe.getByRole('button', { name: 'Restore built-in plans' }).click()
  await pe.getByRole('button', { name: 'Confirm rollback' }).click()
  await expect(pe.getByText(/with the built-in plans/)).toBeVisible()
  await pe.context().close()

  // 7. operations: cancel queued work of a large pack, then retry one item
  const big = await apiAs(page, 'POST', '/bundles', { dataset_id: (await apiAs(page, 'GET', '/datasets')).body.datasets[0].id, period_from: '2025-10', period_to: '2026-09' })
  expect(big.status).toBe(202)
  const bundleId = big.body.id
  const ops = await newPage(browser)
  await signIn(ops, persona('platform_admin'))
  await ops.goto('/records/workspace/admin/operations')
  await ops.getByRole('button', { name: `Cancel queued items of ${bundleId}` }).click()
  await ops.getByRole('button', { name: `Confirm cancel ${bundleId}` }).click()
  await expect(ops.getByText(/Cancelled \d+ queued item/)).toBeVisible()
  await caption(ops, 'Processing operations: queues across the workers with counts, durations and active jobs per organisation. The platform administrator cancels the queued items of a large pack', 3000)
  const failure = ops.getByRole('region', { name: 'Failures' }).getByRole('row').filter({ hasText: bundleId }).filter({ hasText: 'CANCELLED' }).first()
  await expect(failure.getByRole('button', { name: 'Retry item' })).toBeVisible({ timeout: 90_000 })
  await failure.getByRole('button', { name: 'Retry item' }).click()
  await failure.getByRole('button', { name: 'Confirm retry' }).click()
  await expect(ops.getByText(/Retrying 1 item\(s\)/)).toBeVisible()
  await caption(ops, 'Each failure shows its error code and the renderer\'s blocker details. Retrying an item re-runs it in the same pack under the same file name; every action is in the audit log', 3200)
  await shot(ops, '66-operations')
  await ops.context().close()
})
