// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-170..SC-176: TEST MODE billing — a purchase for each plan,
// idempotent retries, the server-side headcount, and the 402 → upgrade flow.
// Expected amounts are worked by hand: unit price × billable headcount ×
// months, plus GST 18% (illustrative).
import { test, expect } from '@playwright/test'
import { newOrg, signedInContext } from './lib.js'

const PRICE = { basic: 20, premium: 40, platinum: 60 }
const amount = (plan, hc, months) => (PRICE[plan] * hc * months * 1.18).toFixed(2)

for (const [id, plan, name, months] of [['SC-170', 'basic', 'Basic', 1], ['SC-171', 'premium', 'Premium', 3], ['SC-172', 'platinum', 'Platinum', 12]]) {
  test(`${id} TEST MODE purchase of ${name} for ${months} month(s): order, invoice number, entitlement and the hand-worked amount`, async ({ browser }) => {
    const ctx = await browser.newContext()
    const o = await newOrg(ctx.request, { who: 'buy' + plan, demo: true })
    const page = await ctx.newPage()
    await page.goto('/records/workspace/billing')
    await expect(page.getByText('Test mode – no real payment.')).toBeVisible()
    await page.getByRole('radio', { name: new RegExp('^' + name) }).check()
    await page.getByLabel('Months').selectOption(String(months))
    const [res] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/v2/checkout')), page.getByRole('button', { name: 'Confirm test-mode purchase' }).click()])
    expect(res.status()).toBe(201)
    expect(res.request().headers()['idempotency-key']).toBeTruthy()
    const body = await res.json()
    // 28 synthetic employees in the demo dataset is the billable headcount
    expect(body.order.headcount).toBe(28)
    expect(body.amount).toBe(amount(plan, 28, months))
    expect(body.invoice_number).toMatch(/^TEST-INV-\d{6}-\d{6}$/)
    expect(body.status).toBe('paid_test')
    expect(body.entitlement.tier).toBe(plan)
    await expect(page.getByRole('status').filter({ hasText: 'No money was charged.' })).toContainText(body.id)
    await expect(page.getByRole('region', { name: 'Orders', exact: true })).toContainText(body.id)
    const me = await o.api.me()
    expect(me.subscription.tier).toBe(plan)
    await ctx.close()
  })
}

test('SC-173 idempotency: the same key returns the same order (replayed); a different request with that key is refused (409)', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'idem', demo: true })
  const h = { 'Idempotency-Key': 'qa-idem-' + Date.now() }
  const first = await o.api.post('/checkout', { plan_id: 'basic', tier: 'basic', months: 1 }, { headers: h })
  const again = await o.api.post('/checkout', { plan_id: 'basic', tier: 'basic', months: 1 }, { headers: h })
  expect(first.status).toBe(201)
  expect(again.status).toBe(200)
  expect(again.headers['idempotent-replayed']).toBe('true')
  expect(again.body.id).toBe(first.body.id)
  expect((await o.api.get('/orders')).body.orders?.length ?? (await o.api.get('/orders')).body.length).toBe(1)
  const other = await o.api.post('/checkout', { plan_id: 'premium', tier: 'premium', months: 1 }, { headers: h })
  expect(other.status).toBe(409)
  expect(other.body.code).toBe('idempotency_key_reused')
  expect((await o.api.post('/checkout', { plan_id: 'basic', months: 1 }, { headers: { 'Idempotency-Key': 'bad key with spaces' } })).status).toBe(400)
  await req.dispose()
})

test('SC-174 headcount is computed by the server: a lower client value is ignored, a higher one is accepted', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'headcount', demo: true })
  const low = await o.api.post('/checkout', { plan_id: 'basic', tier: 'basic', months: 1, headcount: 1 })
  expect(low.body.order.headcount).toBe(28)
  expect(low.body.amount).toBe(amount('basic', 28, 1))
  const high = await o.api.post('/checkout', { plan_id: 'basic', tier: 'basic', months: 1, headcount: 100 })
  expect(high.body.order.headcount).toBe(100)
  expect(high.body.amount).toBe(amount('basic', 100, 1))
  for (const [b, code] of [[{ plan_id: 'starter', months: 1 }, 'invalid_plan'], [{ plan_id: 'basic', months: 0 }, 'invalid_months'], [{ plan_id: 'basic', tier: 'platinum', months: 1 }, 'invalid_tier'], [{ plan_id: 'basic', months: 1, headcount: -1 }, 'invalid_headcount']]) {
    const r = await o.api.post('/checkout', b)
    expect(r.status, code).toBe(422)
    expect(r.body.code).toBe(code)
  }
  await req.dispose()
})

test('SC-175 402 → upgrade: Premium checks refused on the trial, "Compare plans" leads to Billing, after purchase they run', async ({ browser }) => {
  const ctx = await browser.newContext()
  await newOrg(ctx.request, { who: 'upgrade', demo: true })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/runs/new/validation')
  await page.getByRole('radio', { name: /^Premium/ }).check()
  await page.getByRole('button', { name: 'Run validation' }).click()
  await expect(page.getByRole('heading', { name: 'Premium checks need an upgrade' })).toBeVisible()
  await page.getByRole('link', { name: 'Compare plans' }).first().click() // the Platinum restructuring card has its own link further down
  await page.waitForURL(/\/records\/workspace\/billing/)
  await page.getByRole('radio', { name: /^Premium/ }).check()
  await page.getByRole('button', { name: 'Confirm test-mode purchase' }).click()
  await expect(page.getByText('No money was charged.')).toBeVisible()
  await page.goto('/records/workspace/runs/new/validation')
  await page.getByRole('radio', { name: /^Premium/ }).check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/api/v2/validations')), page.getByRole('button', { name: 'Run validation' }).click()])
  expect(res.status()).toBe(200)
  expect((await res.json()).tier).toBe('premium')
  await ctx.close()
})

test('SC-176 the total shown before a test purchase matches the order the server records (PG-19)', async ({ browser }) => {
  test.fail(true, 'PG-19: the Billing page shows unit price × months (e.g. ₹60.00) while the server charges per employee × months plus GST (₹1,982.40 for 28 employees)')
  const ctx = await browser.newContext()
  await newOrg(ctx.request, { who: 'total', demo: true })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/billing')
  await page.getByRole('radio', { name: /^Platinum/ }).check()
  const shown = await page.locator('.r-total strong').innerText()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/v2/checkout')), page.getByRole('button', { name: 'Confirm test-mode purchase' }).click()])
  const body = await res.json()
  expect(shown.replace(/[^\d.]/g, '')).toBe(Number(body.order.subtotal ?? body.amount).toFixed(2))
  await ctx.close()
})
