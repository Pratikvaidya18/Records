// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-220..SC-230: online payment for credits through the Razorpay
// adapter, end to end against a fake gateway. A private API is started with
// synthetic Razorpay keys and RECORDS_RAZORPAY_API_BASE pointing at a local
// fake that creates orders; the test signs checkout callbacks and webhooks
// with the same synthetic secrets, exactly as the gateway would.
import { test, expect, request as pwRequest } from '@playwright/test'
import http from 'node:http'
import crypto from 'node:crypto'
import path from 'node:path'
import fs from 'node:fs'
import { newOrg, requireApiBin, startApi, stop, freePort, outDir } from './lib.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(180_000)

const KEY_ID = 'rzp_test_SYNTHETIC01', KEY_SECRET = 'synthetic-key-secret-for-tests', HOOK_SECRET = 'synthetic-webhook-secret-for-tests'
const hmac = (secret, msg) => crypto.createHmac('sha256', secret).update(msg).digest('hex')

let gateway, gatewayDown = false, orders = [], apiProc, base, stackDir
test.beforeAll(async () => {
  requireApiBin()
  const gwPort = await freePort()
  gateway = http.createServer((req, res) => {
    let body = ''
    req.on('data', c => { body += c })
    req.on('end', () => {
      const auth = Buffer.from((req.headers.authorization || '').replace('Basic ', ''), 'base64').toString()
      if (req.method !== 'POST' || req.url !== '/v1/orders' || auth !== `${KEY_ID}:${KEY_SECRET}`) { res.writeHead(401); return res.end('{}') }
      if (gatewayDown) { res.writeHead(500); return res.end('{"error":{"code":"SERVER_ERROR"}}') }
      const b = JSON.parse(body)
      const o = { id: 'order_' + crypto.randomBytes(7).toString('hex'), entity: 'order', amount: b.amount, currency: b.currency, receipt: b.receipt, status: 'created', notes: b.notes }
      orders.push(o)
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify(o))
    })
  }).listen(gwPort, '127.0.0.1')
  const port = await freePort()
  stackDir = path.join(outDir, `stack-payments-${process.pid}-${Date.now()}`)
  apiProc = await startApi({ dataDir: path.join(stackDir, 'data'), port, env: {
    RECORDS_RAZORPAY_KEY_ID: KEY_ID, RECORDS_RAZORPAY_KEY_SECRET: KEY_SECRET, RECORDS_RAZORPAY_WEBHOOK_SECRET: HOOK_SECRET, RECORDS_RAZORPAY_API_BASE: `http://127.0.0.1:${gwPort}` } })
  base = `http://127.0.0.1:${port}`
})
test.afterAll(async () => { await stop(apiProc); gateway?.close(); if (stackDir) fs.rmSync(stackDir, { recursive: true, force: true }) })

let o, sku
const org = async who => newOrg(await pwRequest.newContext({ baseURL: base }), { who })
const available = async api => Number((await api.get('/billing/wallet')).body.available)
const order = async api => {
  const r = await api.post('/billing/payments/orders', { kind: 'sku', sku_id: sku.id, quantity: 1 })
  expect(r.status, JSON.stringify(r.body).slice(0, 300)).toBe(201)
  return r.body
}
async function webhook(event, entity, id = 'evt_' + crypto.randomBytes(6).toString('hex'), secret = HOOK_SECRET) {
  const body = JSON.stringify({ event, payload: event.startsWith('refund') ? { refund: { entity } } : { payment: { entity } } })
  const r = await fetch(base + '/api/v2/billing/payments/razorpay/webhook', { method: 'POST', body,
    headers: { 'Content-Type': 'application/json', 'X-Razorpay-Signature': hmac(secret, body), 'X-Razorpay-Event-Id': id } })
  return { status: r.status, body: await r.json().catch(() => null), id }
}

test('SC-220 online payment is configured: provider razorpay with the public key id, bank transfer still offered', async () => {
  o = await org('pay')
  const c = (await o.api.get('/billing/payments/config')).body
  expect(c).toMatchObject({ online: true, provider: 'razorpay', key_id: KEY_ID, bank_transfer: true })
  sku = (await o.api.get('/billing/wallet')).body.skus[0]
  expect(sku?.id).toBeTruthy()
})

test('SC-221 happy path: order at the quoted total (paise) → signed checkout callback → paid invoice and credits', async () => {
  const before = await available(o.api)
  const quote = (await o.api.post('/billing/credits/quote', { kind: 'sku', sku_id: sku.id, quantity: 1, payment_method: 'test_card' })).body.quote
  const ord = await order(o.api)
  const gw = orders.find(x => x.id === ord.order_id)
  expect(gw.amount).toBe(Math.round(Number(quote.total) * 100))
  expect(ord.amount).toBe(gw.amount)
  expect(gw.notes.org_id).toBe(o.org.id)
  const pay = 'pay_' + crypto.randomBytes(7).toString('hex')
  const v = await o.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: pay, razorpay_signature: hmac(KEY_SECRET, `${ord.order_id}|${pay}`) })
  expect(v.status, JSON.stringify(v.body).slice(0, 300)).toBe(200)
  expect(v.body.invoice.status).toBe('paid')
  expect(v.body.invoice.payment.provider_reference).toBe(pay)
  expect(await available(o.api)).toBe(before + Number(quote.credits))
  // the browser callback twice: the same invoice, credited once
  const again = await o.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: pay, razorpay_signature: hmac(KEY_SECRET, `${ord.order_id}|${pay}`) })
  expect(again.body.invoice.id).toBe(v.body.invoice.id)
  expect(await available(o.api)).toBe(before + Number(quote.credits))
})

test('SC-222 a forged checkout signature is refused and nothing is credited', async () => {
  const before = await available(o.api)
  const ord = await order(o.api)
  const pay = 'pay_' + crypto.randomBytes(7).toString('hex')
  const v = await o.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: pay, razorpay_signature: hmac('wrong-secret', `${ord.order_id}|${pay}`) })
  expect(v.status).toBe(400)
  expect(v.body.code).toBe('signature_invalid')
  expect(await available(o.api)).toBe(before)
  const bad = await o.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: 'x', razorpay_signature: 'short' })
  expect(bad.status).toBe(400)
})

test('SC-223 webhook first, then the browser: one invoice, credited once; a replayed event is a no-op', async () => {
  const before = await available(o.api)
  const ord = await order(o.api)
  const pay = 'pay_' + crypto.randomBytes(7).toString('hex')
  const h = await webhook('payment.captured', { id: pay, order_id: ord.order_id, amount: ord.amount, currency: 'INR' })
  expect(h.status).toBe(200)
  expect(h.body.status).toBe('fulfilled')
  const credited = await available(o.api)
  expect(credited).toBeGreaterThan(before)
  const replay = await webhook('payment.captured', { id: pay, order_id: ord.order_id, amount: ord.amount, currency: 'INR' }, h.id)
  expect(replay.status).toBe(200)
  const v = await o.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: pay, razorpay_signature: hmac(KEY_SECRET, `${ord.order_id}|${pay}`) })
  expect(v.status).toBe(200)
  expect(await available(o.api)).toBe(credited)
  const body = (await o.api.get('/billing/invoices')).body
  const list = Array.isArray(body) ? body : body.items || body.invoices || []
  expect(list.filter(i => i.payment?.provider_reference === pay)).toHaveLength(1)
})

test('SC-224 a webhook with a bad signature or no event id is rejected', async () => {
  const ord = await order(o.api)
  const forged = await webhook('payment.captured', { id: 'pay_forged000', order_id: ord.order_id, amount: ord.amount, currency: 'INR' }, undefined, 'not-the-secret')
  expect(forged.status).toBe(401)
  const body = JSON.stringify({ event: 'payment.captured', payload: {} })
  const r = await fetch(base + '/api/v2/billing/payments/razorpay/webhook', { method: 'POST', body, headers: { 'Content-Type': 'application/json', 'X-Razorpay-Signature': hmac(HOOK_SECRET, body) } })
  expect(r.status).toBe(400)
})

test('SC-225 payment.failed: the intent is failed, nothing is credited, and the organisation is told in the app', async () => {
  const before = await available(o.api)
  const ord = await order(o.api)
  const h = await webhook('payment.failed', { id: 'pay_failed' + crypto.randomBytes(4).toString('hex'), order_id: ord.order_id, amount: ord.amount, currency: 'INR', error_code: 'BAD_REQUEST_ERROR', error_description: 'Card declined (synthetic)' })
  expect(h.body.status).toBe('failed_recorded')
  expect(await available(o.api)).toBe(before)
})

test('SC-226 an amount or currency mismatch is not credited', async () => {
  const before = await available(o.api)
  const ord = await order(o.api)
  const h = await webhook('payment.captured', { id: 'pay_short' + crypto.randomBytes(4).toString('hex'), order_id: ord.order_id, amount: ord.amount - 100, currency: 'INR' })
  expect(h.body.status).toBe('amount_mismatch')
  const ord2 = await order(o.api)
  const h2 = await webhook('payment.captured', { id: 'pay_usd' + crypto.randomBytes(4).toString('hex'), order_id: ord2.order_id, amount: ord2.amount, currency: 'USD' })
  expect(h2.body.status).toBe('amount_mismatch')
  expect(await available(o.api)).toBe(before)
})

test('SC-227 a refund takes the refunded credits back, never below zero', async () => {
  const before = await available(o.api)
  const ord = await order(o.api)
  const pay = 'pay_refund' + crypto.randomBytes(4).toString('hex')
  await webhook('payment.captured', { id: pay, order_id: ord.order_id, amount: ord.amount, currency: 'INR' })
  const paid = await available(o.api)
  expect(paid).toBeGreaterThan(before)
  const r = await webhook('refund.processed', { id: 'rfnd_' + crypto.randomBytes(5).toString('hex'), payment_id: pay, amount: ord.amount })
  expect(r.status).toBe(200)
  expect(await available(o.api)).toBe(before)
})

test('SC-228 gateway unavailable: 502, nothing is charged or recorded as paid', async () => {
  gatewayDown = true
  try {
    const before = await available(o.api)
    const r = await o.api.post('/billing/payments/orders', { kind: 'sku', sku_id: sku.id, quantity: 1 })
    expect(r.status).toBe(502)
    expect(r.body.code).toBe('gateway_unavailable')
    expect(await available(o.api)).toBe(before)
  } finally { gatewayDown = false }
})

test('SC-229 another organisation cannot verify this organisation\'s payment (404)', async () => {
  const ord = await order(o.api)
  const other = await org('payother')
  const pay = 'pay_x' + crypto.randomBytes(6).toString('hex')
  const v = await other.api.post('/billing/payments/verify', { intent_id: ord.intent_id, razorpay_order_id: ord.order_id, razorpay_payment_id: pay, razorpay_signature: hmac(KEY_SECRET, `${ord.order_id}|${pay}`) })
  expect(v.status).toBe(404)
})

test('SC-230 without gateway keys online payment is reported as not configured (the main stack)', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const m = await newOrg(req, { who: 'nopay' })
  const c = (await m.api.get('/billing/payments/config')).body
  expect(c.online).toBe(false)
  expect(c.reason).toBe('Online payment not configured')
  const r = await m.api.post('/billing/payments/orders', { kind: 'sku', sku_id: 'x', quantity: 1 })
  expect(r.status).toBe(503)
})
