// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream O2 evidence: private stack (API 8108, Vite 5208), synthetic demo data.
// Amend a locked pack and its version history, notice display proof (site
// user upload, administrator review), year-end consolidation.
import { chromium } from '@playwright/test'
import zlib from 'node:zlib'
const BASE = process.env.RECORDS_E2E_BASE_URL || 'http://127.0.0.1:5208'
const OUT = process.argv[2] || 'shots'
const browser = await chromium.launch({ executablePath: process.env.RECORDS_E2E_CHROMIUM, args: ['--disable-dev-shm-usage'] })
async function session(vp, email) {
  const p = await (await browser.newContext({ viewport: vp })).newPage()
  await p.goto(BASE + '/records/sign-in')
  await p.getByLabel('Email', { exact: true }).fill(email)
  await p.getByLabel('Password', { exact: true }).fill('demo-password-2026')
  await p.getByRole('button', { name: 'Sign in' }).click()
  await p.waitForURL(/\/(myspace|records\/workspace)/)
  return p
}
const shot = async (p, name) => { await p.waitForTimeout(700); await p.screenshot({ path: OUT + '/' + name + '.png' }) }
// A small synthetic "photo": a PNG gradient built in memory.
function png(w, h) {
  const crc = b => { let c, t = []; for (let n = 0; n < 256; n++) { c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; t[n] = c >>> 0 } let x = 0xffffffff; for (const v of b) x = t[(x ^ v) & 0xff] ^ (x >>> 8); return (x ^ 0xffffffff) >>> 0 }
  const chunk = (type, data) => { const l = Buffer.alloc(4); l.writeUInt32BE(data.length); const td = Buffer.concat([Buffer.from(type), data]); const c = Buffer.alloc(4); c.writeUInt32BE(crc(td)); return Buffer.concat([l, td, c]) }
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 2
  const raw = Buffer.alloc((w * 3 + 1) * h); for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) { const i = y * (w * 3 + 1) + 1 + x * 3; raw[i] = 240; raw[i + 1] = 230 - (y % 40); raw[i + 2] = 200 + (x % 50) }
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', ihdr), chunk('IDAT', zlib.deflateSync(raw)), chunk('IEND', Buffer.alloc(0))])
}
async function api(p, method, path, body) {
  return p.evaluate(async ([m, u, b]) => {
    const me = await (await fetch('/api/v2/me')).json()
    const r = await fetch('/api/v2' + u, { method: m, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }, body: b ? JSON.stringify(b) : undefined })
    return r.json()
  }, [method, path, body])
}
// setup: a locked August pack
{
  const a = await session({ width: 1440, height: 900 }, 'admin.demo@records.example')
  const ds = (await api(a, 'GET', '/datasets')).datasets?.[0]?.id || (await api(a, 'GET', '/datasets'))[0]?.id
  const b = await api(a, 'POST', '/bundles', { dataset_id: ds, period_from: '2026-08', period_to: '2026-08', act_codes: ['se'] })
  for (let i = 0; i < 120; i++) { const s = await api(a, 'GET', '/bundles/' + b.id); if (['done', 'partial', 'failed'].includes(s.status)) break; await a.waitForTimeout(500) }
  const lk = await api(a, 'POST', '/bundles/' + b.id + '/lock', { confirm: true, comment: 'Final for August 2026' })
  console.log('setup', ds, b.id || JSON.stringify(b), lk.bundle_id || JSON.stringify(lk))
  await api(a, 'POST', '/datasets/sample', { template: 'demo' })
  await a.context().close()
}
for (const [tag, vp] of [['desktop', { width: 1440, height: 900 }], ['mobile', { width: 390, height: 844 }]]) {
  const a = await session(vp, 'admin.demo@records.example')
  await a.goto(BASE + '/records/workspace/repository'); await a.locator('button[aria-label^="Amend locked pack"]').first().waitFor({ timeout: 60000 })
  await a.locator('button[aria-label^="Amend locked pack"]').first().click()
  await a.getByLabel('Amendment reason').fill('Arrears of dearness allowance for August paid in October')
  await a.getByLabel('Amendment ground').selectOption('arrears')
  await a.getByLabel('Amendment reference').fill('HR circular 14/2026')
  await shot(a, 'amend-dialog-' + tag)
  await a.getByRole('button', { name: 'Cancel' }).click()
  await a.locator('button[aria-label^="Version history"]').first().click(); await a.getByText('Deliver:').waitFor()
  await shot(a, 'amend-versions-' + tag)
  await a.context().close()

  const site = await session(vp, 'location.demo@records.example')
  await site.goto(BASE + '/records/workspace/notices/proof'); await site.locator('h1').waitFor()
  await site.locator('button[aria-label^="Upload photograph"]').first().waitFor({ timeout: 60000 })
  await shot(site, 'notice-proof-coverage-' + tag)
  await site.locator('button[aria-label^="Upload photograph"]').first().click()
  await site.getByLabel('Photograph', { exact: true }).setInputFiles({ name: 'notice.png', mimeType: 'image/png', buffer: png(640, 420) })
  await site.locator('form[aria-label="Upload display photograph"]').scrollIntoViewIfNeeded()
  await shot(site, 'notice-proof-upload-' + tag)
  await site.getByRole('button', { name: 'Upload', exact: true }).click(); await site.getByText('It now waits for review.').waitFor()
  await site.context().close()

  const r = await session(vp, 'admin.demo@records.example')
  await r.goto(BASE + '/records/workspace/notices/proof'); await r.getByText('Awaiting review (').waitFor({ timeout: 60000 })
  await shot(r, 'notice-proof-review-' + tag)
  await r.locator('button[aria-label^="Accept "]').first().click(); await r.waitForTimeout(800)
  await shot(r, 'notice-proof-accepted-' + tag)
  await r.goto(BASE + '/records/workspace/year-end?basis=fy&year=2025'); await r.locator('[data-test=ye-summary]').waitFor({ timeout: 60000 })
  await shot(r, 'yearend-completeness-' + tag)
  await r.locator('#ye-y').scrollIntoViewIfNeeded()
  await shot(r, 'yearend-yoy-' + tag)
  await r.locator('#ye-a').scrollIntoViewIfNeeded()
  await shot(r, 'yearend-outputs-' + tag)
  await r.context().close()
}
await browser.close()
console.log('done')
