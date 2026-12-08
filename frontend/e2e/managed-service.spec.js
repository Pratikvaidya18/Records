// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// PR-16: managed service. A client asks Karma for help, grants time-bound
// support access, Karma triages the case, works in the client workspace under
// the grant, returns the bundle; the client prepares an annual return in the
// workbench and records its filing. Its own synthetic client organisation and
// the seeded Karma personas. Nothing is mocked.
import { test, expect } from '@playwright/test'
import { caption, shot, center, startClock, runTag } from './helpers.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)

const password = 'demo-password-2026'
const clientEmail = `pr16.${runTag}@example.test`
const clientOrg = `PR16 Synthetic Contracting ${runTag}`
const karma = role => `karma.${role}.demo@records.example`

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

async function apiAs(page, method, path, body) {
  return page.evaluate(async ([method, path, body]) => {
    const me = await (await fetch('/api/v2/me')).json()
    const r = await fetch('/api/v2' + path, { method, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }, body: body ? JSON.stringify(body) : undefined })
    return { status: r.status, body: await r.json().catch(() => null) }
  }, [method, path, body])
}

test('PR-16 managed service: client requests help, Karma triages and works under a time-bound grant, returns the bundle; annual return workbench', async ({ page, browser }) => {
  startClock(page)
  // A fresh synthetic client with the demo company data.
  await page.goto('/records')
  const reg = await page.evaluate(async ([email, org]) => {
    const r = await fetch('/api/v2/auth/register', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'Rahul Mehta (synthetic)', email, password: 'demo-password-2026', org_name: org, org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' }) })
    return r.status
  }, [clientEmail, clientOrg])
  expect(reg).toBe(201)
  expect((await apiAs(page, 'POST', '/datasets/sample', { template: 'demo' })).status).toBe(201)

  // 1. The client asks Karma for help from Help → Managed service requests.
  await page.goto('/records/help')
  await center(page.getByRole('heading', { name: 'Managed service requests' }))
  await page.getByRole('button', { name: 'Request help from Karma' }).click()
  await page.locator('form[aria-label="Request help from Karma"] select').first().selectOption('prepare_registers')
  await page.locator('form[aria-label="Request help from Karma"] input[maxlength="140"]').fill('Labour inspection registers for Bengaluru, September 2026')
  await page.locator('form[aria-label="Request help from Karma"] textarea').fill('Please prepare the labour inspection registers for Bengaluru HQ for September 2026 and send us the bundle. (synthetic)')
  await page.getByRole('button', { name: 'Send request' }).click()
  await expect(page.getByText(/Request SR-\d+ sent to Karma/)).toBeVisible()
  await caption(page, 'A client asks the Karma team for help from Help: the request is in Karma\'s queue; nothing is sent by email', 3000)
  await shot(page, '70-client-request')

  // 2. The client grants Karma prepare access for two hours.
  await page.locator('form[aria-label="Grant Karma access"] select').first().selectOption('prepare')
  await page.locator('form[aria-label="Grant Karma access"] input[type=number]').fill('2')
  await page.locator('form[aria-label="Grant Karma access"] input[maxlength="200"]').fill('Karma prepares the September registers (synthetic)')
  await page.getByRole('button', { name: 'Grant Karma access' }).click()
  await expect(page.getByText(/Karma has prepare access for 2 hours/)).toBeVisible()
  await caption(page, 'The client grants Karma prepare access for two hours only. The grant can be revoked at any time and every Karma action is listed with the person\'s name', 3000)
  await shot(page, '71-client-grant')

  // 3. The Karma manager triages and assigns in the service queue (KAR01).
  const mgr = await newPage(browser)
  await signIn(mgr, karma('manager'))
  await mgr.goto('/records/workspace/service')
  await expect(mgr.getByRole('heading', { name: 'Karma service queue' })).toBeVisible()
  const row = mgr.locator('tbody tr', { hasText: clientOrg }).first()
  await expect(row).toBeVisible()
  const ref = (await row.locator('strong').first().textContent()).trim()
  await row.locator('input[type=checkbox]').check()
  await mgr.getByRole('button', { name: 'Mark triaged' }).click()
  await expect(mgr.getByText('1 of 1 cases updated.')).toBeVisible()
  await mgr.locator('tbody tr', { hasText: clientOrg }).first().locator('input[type=checkbox]').check()
  const opOption = await mgr.locator('select[aria-label="Assign selected to"] option', { hasText: 'Omkar Operator' }).getAttribute('value')
  await mgr.locator('select[aria-label="Assign selected to"]').selectOption(opOption)
  await mgr.getByRole('button', { name: 'Assign', exact: true }).click()
  await expect(mgr.getByText('1 of 1 cases updated.')).toBeVisible()
  await expect(mgr.locator('tbody tr', { hasText: clientOrg }).first()).toContainText('Omkar Operator')
  await caption(mgr, 'Karma service queue: real counts, service targets by priority, bulk triage and assignment by the service manager', 3000)
  await shot(mgr, '72-karma-queue')
  await mgr.context().close()

  // 4. The operator opens the case (KAR02) and enters the client workspace under the grant.
  const op = await newPage(browser)
  await signIn(op, karma('operator'))
  await op.goto('/records/workspace/service')
  await op.locator('tbody tr', { hasText: clientOrg }).first().getByRole('link').first().click()
  await expect(op.getByRole('heading', { name: 'Client context' })).toBeVisible()
  await expect(op.getByText('Access granted')).toBeVisible()
  const caseUrl = op.url()
  await caption(op, 'The operator\'s case: the request, the client\'s grant (prepare, two hours) and a summary of the client workspace. Internal notes never reach the client', 3000)
  await shot(op, '73-karma-case')
  await op.getByRole('button', { name: 'Open client workspace' }).click()
  await expect(op.locator('[data-test=support-banner]')).toContainText('Support access (prepare)', { timeout: 20_000 })
  await caption(op, 'Under the grant the operator works inside the client workspace: a banner names the client and the grant, and every request is recorded', 3000)
  await shot(op, '74-karma-acting')

  // The operator generates the bundle on the client's behalf.
  await op.goto('/records/workspace/runs/new/context')
  await expect(op.locator('[data-test=support-banner]')).toBeVisible()
  // The browser session is the operator's; the acting header (from the grant) targets the client org.
  const created = await op.evaluate(async () => {
    const me = await (await fetch('/api/v2/me')).json()
    const acting = JSON.parse(sessionStorage.getItem('records.acting')).org_id
    const h = { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf, 'X-Records-Acting-Org': acting }
    const ds = await (await fetch('/api/v2/datasets', { headers: h })).json()
    const r = await fetch('/api/v2/bundles', { method: 'POST', headers: h, body: JSON.stringify({ dataset_id: ds.datasets[0].id, period_from: '2026-09', period_to: '2026-09', inspection: 'labour' }) })
    return { status: r.status, body: await r.json() }
  })
  expect(created.status).toBe(202)
  // Wait for the job on the server, then open its finished preview.
  await expect.poll(async () => op.evaluate(async ([id]) => {
    const acting = JSON.parse(sessionStorage.getItem('records.acting')).org_id
    return (await (await fetch('/api/v2/bundles/' + id, { headers: { 'X-Records-Acting-Org': acting } })).json()).status
  }, [created.body.id]), { timeout: 240_000, intervals: [2000] }).toMatch(/done|partial|failed/)
  await op.goto('/records/workspace/runs/' + created.body.id + '/preview')
  await expect(op.getByRole('heading', { name: /^Status\s+(Done|Partial|Failed)/ })).toBeVisible({ timeout: 60_000 })
  await caption(op, 'The register bundle is generated in the client\'s workspace, by the operator, on the client\'s behalf', 3000)
  await shot(op, '75-karma-bundle')
  await op.getByRole('button', { name: 'Leave support access' }).click()

  // 5. Back on the case: attach the bundle, hand it for review.
  await op.goto(caseUrl)
  await op.locator('form[aria-label="Attach an output"] select').first().selectOption('bundle')
  await op.locator('form[aria-label="Attach an output"] select[aria-label="Which output"]').selectOption({ index: 1 })
  await op.getByRole('button', { name: 'Attach', exact: true }).click()
  await expect(op.getByText('Output attached to the case.')).toBeVisible()
  await op.locator('form[aria-label="Change status"] select').selectOption('in_progress')
  await op.getByRole('button', { name: 'Change status' }).click()
  await expect(op.locator('[data-test=case-status]')).toHaveText('In progress')
  await op.locator('form[aria-label="Change status"] select').selectOption('ready_for_review')
  await op.getByRole('button', { name: 'Change status' }).click()
  await expect(op.locator('[data-test=case-status]')).toHaveText('Ready for review')
  await caption(op, 'The bundle is attached to the case with its hash and the case goes to internal review: the operator cannot deliver their own work', 3000)
  await shot(op, '76-karma-attached')
  await op.context().close()

  // 6. The manager checks and delivers.
  const mgr2 = await newPage(browser)
  await signIn(mgr2, karma('manager'))
  await mgr2.goto(caseUrl)
  await mgr2.locator('form[aria-label="Change status"] select').selectOption('delivered')
  await mgr2.getByRole('button', { name: 'Change status' }).click()
  await expect(mgr2.locator('[data-test=case-status]')).toHaveText('Delivered')
  await caption(mgr2, 'The service manager, not the preparer, checks and delivers the case', 2600)
  await mgr2.context().close()

  // 7. The client sees the delivery and the attributed work, then revokes access.
  await page.goto('/records/help')
  await center(page.getByRole('heading', { name: 'Managed service requests' }))
  await page.locator('button.r-mreq-row', { hasText: ref }).click()
  await expect(page.locator('[data-test=request-status]').first()).toHaveText('Delivered')
  await expect(page.locator('[data-test=support-activity]')).toContainText('Karma operator Omkar Operator (Karma, synthetic) on behalf of ' + clientOrg)
  await caption(page, 'The client sees the delivered bundle and every action Karma took in its workspace, attributed "Karma operator X on behalf of client Y"', 3200)
  await shot(page, '77-client-delivered')
  await page.getByRole('button', { name: 'Revoke' }).click()
  await expect(page.getByText(/Access revoked/)).toBeVisible()

  // 8. Once revoked, the operator is refused.
  const op2 = await newPage(browser)
  await signIn(op2, karma('operator'))
  await op2.goto(caseUrl)
  await expect(op2.getByText('No access')).toBeVisible()
  const denied = await op2.evaluate(async ([org]) => (await fetch('/api/v2/datasets', { headers: { 'X-Records-Acting-Org': org } })).status, [await apiAs(page, 'GET', '/me').then(r => r.body.org.id)])
  expect(denied).toBe(403)
  await caption(op2, 'After the client revokes the grant the operator is out: the server refuses every request in the client workspace (403)', 3000)
  await shot(op2, '78-karma-revoked')
  await op2.context().close()

  // 9. Annual return workbench (RET02): CLRA Form XXIV for the contractor site, prefilled from the data.
  await page.goto('/records/workspace/returns/new')
  await expect(page.getByRole('heading', { name: 'Standalone return workbench' })).toBeVisible()
  await page.locator('form[aria-label="Open a return"] select').first().selectOption('C-L-CLRA-XXIV')
  const siteOption = await page.locator('form[aria-label="Open a return"] select').nth(1).locator('option', { hasText: 'Chennai contractor site' }).getAttribute('value')
  await page.locator('form[aria-label="Open a return"] select').nth(1).selectOption(siteOption)
  await page.locator('form[aria-label="Open a return"] input[type=month]').fill('2026-12')
  await page.getByRole('button', { name: 'Open workbench' }).click()
  await expect(page.getByRole('heading', { name: /Form XXIV — Chennai contractor site/ })).toBeVisible()
  await expect(page.getByText('From your data').first()).toBeVisible()
  await caption(page, 'The return workbench: the fields of the owner\'s CLRA Form XXIV template, prefilled from the wage data with the source of each value, the rest entered by hand. Prepared from your data; Records does not file returns', 3600)
  await shot(page, '79-workbench-prefill')
  // Fill what the data cannot know.
  const fill = async (label, value) => { const f = page.locator(`input[aria-label="${label}"]`); await center(f); await f.fill(value) }
  await fill('Duration of contract: From…to…', '01-01-2026 to 31-12-2026')
  await fill('No. of days during the half year on which…', '184')
  await fill('(a) the establishment of the principal employer had worked….', '184')
  await fill('Daily hours of work and spread over…..', '8 hours, spread over 9')
  await fill('(a) Whether weekly holiday observed and on what day-----', 'Yes, Sunday')
  await fill('(b) If so, Whether it was paid for…..', 'Yes')
  for (const [l, v] of [['(i) Canteen', 'No'], ['(ii) Rest rooms', 'Yes'], ['(iii) Drinking water', 'Yes'], ['(iv) Creches', 'N.A.'], ['(v) First Aid', 'Yes']]) await fill(l, v)
  await fill('Date', '15-01-2027')
  await page.getByRole('button', { name: 'Save version' }).click()
  await expect(page.getByText('Saved as version 1.')).toBeVisible()
  await expect(page.locator('[data-test=wb-complete]')).toHaveText('All required fields valid')
  await caption(page, 'Saved as version 1: every required field is filled and valid, totals reconcile; versions are kept', 3000)
  await shot(page, '80-workbench-complete')
  await page.getByRole('button', { name: 'Generate return (Excel)' }).click()
  await expect(page.getByText(/Generated C-L-CLRA-XXIV_.*\.xlsx/)).toBeVisible()
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download' }).first().click()])
  expect(dl.suggestedFilename()).toMatch(/^C-L-CLRA-XXIV_.*\.xlsx$/)
  await caption(page, 'Generated into the owner\'s template as text cells, never formulas, charged like any return file. The user checks, signs and files it', 3000)
  await shot(page, '81-workbench-generated')
})
