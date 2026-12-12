// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-001..SC-016: sign-up, sign-in and session.
import { test, expect } from '@playwright/test'
import { Api, newOrg, email, PASSWORD, uiSignIn } from './lib.js'

test('SC-001 sign-up: client-side validation names each problem before anything is sent', async ({ page }) => {
  let posted = false
  page.on('request', r => { if (r.url().includes('/api/v2/auth/register')) posted = true })
  await page.goto('/records/sign-up')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.locator('#su-name-e')).toHaveText('Enter your name.')
  await expect(page.locator('#su-email-e')).toHaveText('Enter a valid email address.')
  await expect(page.locator('#su-password-e')).toHaveText('Password must be at least 10 characters.')
  await expect(page.locator('#su-org-e')).toHaveText('Enter your organisation name.')
  await expect(page.locator('#su-name')).toBeFocused()
  // after the errors show, the labels include their messages: address the inputs by id
  await page.locator('#su-password').fill('short')
  await page.locator('#su-confirm').fill('different')
  await expect(page.locator('#su-confirm-e')).toHaveText('Passwords do not match.')
  await expect(page.getByRole('list', { name: 'Password rules' })).toContainText('At least 10 characters (not met)')
  expect(posted).toBe(false)
})

test('SC-002 sign-up happy path for a company lands on onboarding with an admin role', async ({ page }) => {
  const addr = email('signup')
  await page.goto('/records/sign-up')
  await page.getByLabel('Your name').fill('Asha Signup (synthetic)')
  await page.getByLabel('Work email').fill(addr)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByLabel('Organisation name').fill('QA Signup Pvt Ltd (synthetic)')
  await page.locator("#su-consent").check()
  await page.getByRole('button', { name: 'Create account' }).click()
  await page.waitForURL(/\/records\/onboarding/)
  await expect(page.getByRole('heading', { name: 'Your organisation' })).toBeVisible()
  await expect(page.getByText(addr)).toBeVisible()
  const me = await new Api(page.context().request).me()
  expect(me.role).toBe('company_admin')
  expect(me.subscription.trial_bundles_left).toBe(3)
})

test('SC-003 duplicate email: 409 shown on the email field with a sign-in link, no second account', async ({ page, playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const first = await newOrg(req, { who: 'dup' })
  await page.goto('/records/sign-up')
  await page.getByLabel('Your name').fill('Someone Else')
  await page.getByLabel('Work email').fill(first.email.toUpperCase())
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByLabel('Organisation name').fill('Duplicate Org')
  await page.locator("#su-consent").check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/auth/register')), page.getByRole('button', { name: 'Create account' }).click()])
  expect(res.status()).toBe(409)
  await expect(page.locator('#su-email-e')).toContainText('An account with this email already exists. Sign in instead.')
  await expect(page.locator('#su-email-e').getByRole('link', { name: 'Sign in' })).toBeVisible()
  await expect(page).toHaveURL(/\/records\/sign-up/)
  await req.dispose()
})

test('SC-004 wrong password: "Email or password is incorrect", password cleared and focused, 401 from the API', async ({ page, playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'wrongpw' })
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(o.email)
  await page.getByLabel('Password', { exact: true }).fill('not-the-password-1')
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/auth/login')), page.getByRole('button', { name: 'Sign in' }).click()])
  expect(res.status()).toBe(401)
  await expect(page.getByRole('alert')).toHaveText(/Email or password is incorrect\./)
  await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Password', { exact: true })).toBeFocused()
  // unknown account gives the same answer (no account enumeration at sign-in)
  const api = new Api(req)
  const r = await api.post('/auth/login', { email: email('nobody'), password: 'whatever-password' })
  expect(r.status).toBe(401)
  expect(r.body.code).toBe('invalid_credentials')
  await req.dispose()
})

test('SC-005 lockout after 5 failures shows the rate-limit message; recovery after Retry-After with the right password', async ({ page, playwright }) => {
  test.setTimeout(150_000)
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'lockout' })
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(o.email)
  for (let i = 0; i < 5; i++) {
    await page.getByLabel('Password', { exact: true }).fill(`wrong-password-${i}`)
    const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/auth/login')), page.getByRole('button', { name: 'Sign in' }).click()])
    expect(res.status()).toBe(401)
  }
  // the account is now locked: even the right password is refused with 429 and Retry-After
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  const [locked] = await Promise.all([page.waitForResponse(r => r.url().includes('/auth/login')), page.getByRole('button', { name: 'Sign in' }).click()])
  expect(locked.status()).toBe(429)
  const retry = Number(locked.headers()['retry-after'])
  expect(retry).toBeGreaterThan(0)
  expect(retry).toBeLessThanOrEqual(30)
  await expect(page.getByRole('alert')).toContainText('too many failed sign-in attempts; try again later')
  await expect(page).toHaveURL(/\/records\/sign-in/)
  // recovery: after the lock expires the correct password works and resets the counter
  await page.waitForTimeout((retry + 1) * 1000)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/myspace\/records/)
  await req.dispose()
})

test('SC-006 sign-out ends the session: protected pages send you to sign-in and the old cookie is dead', async ({ browser, playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'logout' })
  const ctx = await browser.newContext()
  const page = await ctx.newPage()
  await uiSignIn(page, o.email)
  await page.goto('/records/workspace')
  const cookies = await ctx.cookies()
  const sess = cookies.find(c => c.name === 'records_session')
  expect(sess?.httpOnly).toBe(true)
  expect(sess?.sameSite).toBe('Strict')
  await page.getByRole('button', { name: 'Sign out' }).click()
  await page.waitForURL(/\/records(\/sign-in)?(\?|$)/)
  await page.goto('/records/workspace/data')
  await page.waitForURL(/\/records\/sign-in\?next=/)
  await expect(page.getByText('Sign in to continue to the page you asked for.')).toBeVisible()
  // replaying the old cookie is refused by the server
  const replay = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL, extraHTTPHeaders: { Cookie: `records_session=${sess.value}` } })
  expect((await replay.get('/api/v2/me')).status()).toBe(401)
  await replay.dispose(); await ctx.close(); await req.dispose()
})

test('SC-007 sign-in returns to the page asked for (?next) and ignores off-site next values', async ({ browser, playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'next' })
  const ctx = await browser.newContext()
  const page = await ctx.newPage()
  await page.goto('/records/workspace/returns')
  await page.waitForURL(/\/records\/sign-in\?next=%2Frecords%2Fworkspace%2Freturns/)
  await page.getByLabel('Email', { exact: true }).fill(o.email)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/records\/workspace\/returns$/)
  await page.getByRole('button', { name: 'Sign out' }).click()
  await page.waitForURL(/\/records/)
  for (const bad of ['//evil.example/x', 'https://evil.example/', '/\\evil.example']) {
    await page.goto('/records/sign-in?next=' + encodeURIComponent(bad))
    await page.getByLabel('Email', { exact: true }).fill(o.email)
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await page.waitForURL(/\/myspace\/records/)
    expect(new URL(page.url()).host).toBe(new URL(test.info().project.use.baseURL).host)
    await page.getByRole('button', { name: 'Sign out' }).click()
    await page.waitForURL(/\/records/)
  }
  await ctx.close(); await req.dispose()
})

test('SC-008 session ended on the server mid-use: the next action sends you to sign-in, not a crash', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'revoked' })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/locations')
  await expect(page.getByRole('heading', { name: 'Locations', exact: true })).toBeVisible()
  // the session is ended elsewhere (logout through the API with the same cookie)
  expect((await o.api.post('/auth/logout')).status).toBe(204)
  await page.locator('nav[aria-label=Workspace] [data-nav="RET01"]').click()
  await page.waitForURL(/\/records\/sign-in\?next=/)
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await ctx.close()
})

test('SC-009 CSRF: a mutating request without the token is refused (403 csrf) and the page shows the error', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'csrf' })
  // API: no token / wrong token
  expect((await o.api.call('POST', '/locations', { data: { name: 'X', state: 'Goa', city: 'Panaji', establishment_types: ['shop'] }, noCsrf: true })).body.code).toBe('csrf')
  expect((await o.api.call('POST', '/locations', { data: { name: 'X', state: 'Goa', city: 'Panaji', establishment_types: ['shop'] }, headers: { 'X-CSRF-Token': 'forged' }, noCsrf: true })).status).toBe(403)
  // UI: strip the header in flight; the form shows the server's message and stays usable
  const page = await ctx.newPage()
  await page.route('**/api/v2/locations', async route => {
    if (route.request().method() !== 'POST') return route.continue()
    const h = { ...route.request().headers() }
    delete h['x-csrf-token']
    return route.continue({ headers: h })
  })
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  await page.goto('/records/workspace/locations')
  await page.getByRole('button', { name: 'Add location' }).click()
  const form = page.getByRole('form', { name: 'Add location' })
  await page.getByLabel('Location name *').fill('Panaji office')
  await page.getByLabel('State / UT *').selectOption('Goa')
  await page.getByLabel('City *').fill('Panaji')
  await page.getByRole('checkbox', { name: 'Shop' }).check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/v2/locations') && r.request().method() === 'POST'), form.getByRole('button', { name: 'Add location' }).click()])
  expect(res.status()).toBe(403)
  await expect(page.getByRole('alert')).toContainText('missing or invalid X-CSRF-Token')
  await expect(form.getByRole('button', { name: 'Add location' })).toBeEnabled()
  expect(errors).toEqual([])
  expect((await o.api.locations()).length).toBe(0)
  await ctx.close()
})

test('SC-010 a tampered session cookie is treated as signed out', async ({ browser, playwright }) => {
  const ctx = await browser.newContext()
  await newOrg(ctx.request, { who: 'tamper' })
  const [c] = (await ctx.cookies()).filter(x => x.name === 'records_session')
  await ctx.addCookies([{ ...c, value: c.value.slice(0, -4) + 'AAAA' }])
  const page = await ctx.newPage()
  await page.goto('/records/workspace')
  await page.waitForURL(/\/records\/sign-in\?next=/)
  await ctx.close()
})

test('SC-011 sign-in form validates empty fields without calling the API', async ({ page }) => {
  let posted = false
  page.on('request', r => { if (r.url().includes('/auth/login')) posted = true })
  await page.goto('/records/sign-in')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.locator('#li-email-e')).toHaveText('Enter your email.')
  await expect(page.locator('#li-pw-e')).toHaveText('Enter your password.')
  expect(posted).toBe(false)
})

test('SC-012 the server enforces the password policy, email format and allowed organisation kinds', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const api = new Api(req)
  const weak = await api.post('/auth/register', { name: 'W', email: email('weak'), password: 'short', org_name: 'W', org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
  expect(weak.status).toBe(400); expect(weak.body.code).toBe('weak_password')
  const bad = await api.post('/auth/register', { name: 'W', email: 'not-an-email', password: PASSWORD, org_name: 'W', org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
  expect(bad.status).toBe(400); expect(bad.body.code).toBe('invalid_email')
  // privileged tenant kinds cannot be self-registered
  for (const k of ['karma', 'platform', 'bogus']) {
    const kind = await api.post('/auth/register', { name: 'W', email: email('kind'), password: PASSWORD, org_name: 'W', org_kind: k, consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
    expect(kind.status, k).toBe(400); expect(kind.body.code).toBe('invalid_org_kind')
  }
  await req.dispose()
})
