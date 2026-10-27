// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// TOUR-01..04: the guided tours on the synthetic demo company. TOUR-01 runs
// the whole "End-to-end: from data to signed registers" tour at 1440×900 and
// 1024×768, from the first-sign-in offer to Finish, capturing every step:
// each step opens its screen, the spotlight sits on its anchor or the step
// says what to do instead; keyboard (arrows, Esc) and the "offered once"
// memory are checked. TOUR-02 starts the returns desk tour from Help at
// phone width; TOUR-03 starts a tour from the MySpace chat ("show me how");
// TOUR-01 runs as a newly registered synthetic demo organisation (a real
// first sign-in) and checks the offer stays dismissed on a second device
// (progress is kept on the server, /me/preferences). TOUR-04 opens the tour editor as the platform administrator and previews a
// tour. Needs the seeded demo personas (synthetic-only mode).
// Screens: docs/evidence/phase2/screens/TOUR/tour-*.png.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { findOverflow } from './layout.js'

test.describe.configure({ mode: 'serial' })
test.setTimeout(600_000)
const here = path.dirname(fileURLToPath(import.meta.url))
const SHOTS = process.env.RECORDS_E2E_TOUR_SHOTS || path.join(here, '..', '..', 'docs', 'evidence', 'phase2', 'screens', 'TOUR')
const PASSWORD = 'demo-password-2026'
const persona = role => `${role}.demo@records.example`

async function signedIn(browser, baseURL, email, viewport) {
  const ctx = await browser.newContext({ viewport })
  const r = await ctx.request.post(new URL('/api/v2/auth/login', baseURL).href, { data: { email, password: PASSWORD } })
  expect(r.status(), `sign-in ${email} (synthetic-only mode with demo personas)`).toBe(200)
  return { ctx, page: await ctx.newPage(), csrf: (await r.json()).csrf }
}
const shot = async (page, name) => { fs.mkdirSync(SHOTS, { recursive: true }); await page.screenshot({ path: path.join(SHOTS, name + '.png') }) }
// the built-in end-to-end tour (frontend/src/v2/tour/tours.js), in order
const STEPS = ['welcome', 'companies', 'locations', 'context', 'applicability', 'data', 'classic', 'source-review', 'mapping', 'validation', 'generate', 'approve', 'sign', 'lock', 'deliver', 'returns']
const pop = page => page.locator('[data-test=tour-pop]')

/** Wait until the step is shown (anchored) or reports its anchor missing; returns the phase. */
async function settled(page, stepId) {
  await expect(pop(page)).toHaveAttribute('data-step', stepId, { timeout: 30_000 })
  await expect(pop(page)).toHaveAttribute('data-phase', /^(shown|missing)$/, { timeout: 30_000 })
  // smooth scroll done: the dialog is inside the viewport and stays put
  const vp = page.viewportSize()
  let prev = ''
  await expect.poll(async () => {
    const b = await pop(page).boundingBox()
    const s = (await page.locator('.r-tour-spot').count()) ? await page.locator('.r-tour-spot').boundingBox() : null
    const key = JSON.stringify([b, s])
    const ok = b && b.y >= 0 && b.y + b.height <= vp.height + 1 && key === prev
    prev = key
    return ok
  }, { timeout: 15_000, intervals: [250] }).toBe(true)
  return pop(page).getAttribute('data-phase')
}

/**
 * A signed-in synthetic demo user with one generated bundle, so the sign,
 * lock and delivery steps have something to point at. Without an email a new
 * organisation is registered with the built-in demo dataset: a first sign-in
 * whose tour progress (kept on the server) is empty.
 */
async function demoUserWithBundle(playwright, baseURL, email) {
  const req = await playwright.request.newContext({ baseURL })
  let r
  if (email) r = await req.post('/api/v2/auth/login', { data: { email, password: PASSWORD } })
  else {
    email = `tour.${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}@example.test`
    r = await req.post('/api/v2/auth/register', { data: { name: 'Tour Tester (synthetic)', email, password: PASSWORD, org_name: 'Tour Demo Org (synthetic) ' + email.split('@')[0], org_kind: 'company' } })
  }
  expect(r.status(), await r.text()).toBeLessThan(300)
  const csrf = (await r.json()).csrf
  const H = { 'X-CSRF-Token': csrf }
  let datasets = (await (await req.get('/api/v2/datasets')).json()).datasets || []
  if (!datasets.some(d => d.origin === 'sample')) {
    const s = await req.post('/api/v2/datasets/sample', { headers: H, data: { template: 'demo' } })
    expect(s.status(), await s.text()).toBeLessThan(300)
    datasets = (await (await req.get('/api/v2/datasets')).json()).datasets
  }
  const bundles = (await (await req.get('/api/v2/bundles')).json()).bundles || []
  if (!bundles.some(b => ['done', 'partial'].includes(b.status))) {
    const ds = datasets.find(d => d.origin === 'sample')
    const loc = (await (await req.get('/api/v2/locations')).json()).locations.find(l => l.name === 'Bengaluru HQ office')
    const b = await req.post('/api/v2/bundles', { headers: H, data: { dataset_id: ds.id, period_from: '2026-09', period_to: '2026-09', location_ids: [loc.id], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] } })
    expect(b.status(), await b.text()).toBe(202)
    const id = (await b.json()).id
    for (let i = 0; i < 240; i++) {
      const x = await (await req.get('/api/v2/bundles/' + id)).json()
      if (['done', 'partial', 'failed', 'blocked'].includes(x.status)) break
      await new Promise(res => setTimeout(res, 1000))
    }
  }
  await req.dispose()
  return email
}

for (const vp of [{ width: 1440, height: 900 }, { width: 1024, height: 768 }]) {
  test(`TOUR-01 ${vp.width}x${vp.height}: end-to-end tour from the first-sign-in offer to Finish`, async ({ browser, baseURL, playwright }) => {
    const user = await demoUserWithBundle(playwright, baseURL)
    const { ctx, page } = await signedIn(browser, baseURL, user, vp)
    const tag = `tour-e2e-${vp.width}x${vp.height}`
    await page.goto('/myspace/records')
    // offered once on first sign-in
    await expect(page.locator('[data-test=tour-offer]')).toBeVisible({ timeout: 30_000 })
    await shot(page, `${tag}-00-offer`)
    await page.locator('[data-test=tour-offer-take]').click()
    await expect(page.locator('[data-test=tour-offer]')).toHaveCount(0)

    const seen = []
    const phases = {}
    for (let i = 0; ; i++) {
      const id = await pop(page).getAttribute('data-step')
      const phase = await settled(page, id)
      seen.push(id); phases[id] = phase
      const count = await page.locator('[data-test=tour-count]').textContent()
      const [, at, of] = count.match(/Step (\d+) of (\d+)/)
      expect(Number(at)).toBe(i + 1)
      if (phase === 'shown') {
        // the spotlight surrounds the anchor
        const spot = await page.locator('.r-tour-spot').boundingBox()
        expect(spot, `spotlight on ${id}`).not.toBeNull()
        // the dialog is inside the viewport
        const pb = await pop(page).boundingBox()
        expect(pb.x).toBeGreaterThanOrEqual(0)
        expect(pb.x + pb.width).toBeLessThanOrEqual(vp.width + 1)
        expect(pb.y + pb.height).toBeLessThanOrEqual(vp.height + 1)
      } else {
        await expect(page.locator('[data-test=tour-missing]')).toBeVisible()
      }
      // the page under the tour has no horizontal overflow
      const o = await page.evaluate(findOverflow)
      expect(o.doc.scrollWidth, `${id}: document scrolls sideways`).toBeLessThanOrEqual(o.doc.clientWidth + 1)
      // the step is announced
      await expect(page.locator('[data-test=tour-live]')).toContainText(`Step ${i + 1} of ${of}`)
      await shot(page, `${tag}-${String(i + 1).padStart(2, '0')}-${id}`)
      if (Number(at) === Number(of)) break
      if (i === 2) { // keyboard: right arrow forward, left arrow back, right arrow forward again
        await page.keyboard.press('ArrowRight')
        await expect(pop(page)).not.toHaveAttribute('data-step', id, { timeout: 30_000 })
        await page.keyboard.press('ArrowLeft')
        await expect(pop(page)).toHaveAttribute('data-step', id, { timeout: 30_000 })
        await settled(page, id)
        await page.keyboard.press('ArrowRight')
      } else {
        await page.locator('[data-tour-next]').click()
      }
      await expect(pop(page)).not.toHaveAttribute('data-step', id, { timeout: 30_000 })
    }
    // focus stays in the dialog
    await page.keyboard.press('Tab'); await page.keyboard.press('Tab'); await page.keyboard.press('Tab'); await page.keyboard.press('Tab')
    expect(await page.evaluate(() => Boolean(document.activeElement?.closest('[data-test=tour-pop]')))).toBe(true)
    await page.locator('[data-tour-next]').click() // Finish
    await expect(page.locator('[data-test=tour]')).toHaveCount(0)
    expect(seen[0]).toBe('welcome')
    expect(seen.at(-1)).toBe('returns')
    expect(seen).toEqual(STEPS)
    // the anchors of the main journey screens exist for the company administrator
    for (const id of ['welcome', 'companies', 'locations', 'context', 'applicability', 'data', 'classic', 'validation', 'generate', 'sign', 'lock', 'deliver', 'returns']) {
      expect(phases[id], `step ${id}`).toBe('shown')
    }
    fs.writeFileSync(path.join(SHOTS, `${tag}-phases.json`), JSON.stringify(phases, null, 1) + '\n')
    // remembered: no offer on the next visit
    await page.goto('/myspace/records')
    await expect(page.locator('[data-test=ms-take-tour]')).toBeVisible({ timeout: 30_000 })
    await page.waitForTimeout(600)
    await expect(page.locator('[data-test=tour-offer]')).toHaveCount(0)
    await ctx.close()
    // another device (empty browser storage): the server remembers, no offer
    const other = await signedIn(browser, baseURL, user, vp)
    await other.page.goto('/myspace/records')
    await expect(other.page.locator('[data-test=ms-take-tour]')).toBeVisible({ timeout: 30_000 })
    await other.page.waitForTimeout(800)
    await expect(other.page.locator('[data-test=tour-offer]')).toHaveCount(0)
    const prefs = await (await other.ctx.request.get(new URL('/api/v2/me/preferences', baseURL).href)).json()
    expect(prefs.tour).toEqual({ offered: true, tours: { 'end-to-end': 'done' } })
    await other.ctx.close()
  })
}

test('TOUR-02 phone 390x844: returns desk tour from Help; Esc closes it', async ({ browser, baseURL, playwright }) => {
  await demoUserWithBundle(playwright, baseURL, persona('admin'))
  const { ctx, page } = await signedIn(browser, baseURL, persona('admin'), { width: 390, height: 844 })
  await page.goto('/records/help')
  await page.locator('[data-test=tour-start-returns-desk]').click()
  let id = await pop(page).getAttribute('data-step')
  expect(await settled(page, 'overview')).toBe('shown')
  const pb = await pop(page).boundingBox()
  expect(pb.x).toBeGreaterThanOrEqual(15); expect(pb.x + pb.width).toBeLessThanOrEqual(390 - 15)
  await shot(page, 'tour-returns-390x844-01-overview')
  await page.locator('[data-tour-next]').click()
  expect(await settled(page, 'queue')).toBe('shown')
  await shot(page, 'tour-returns-390x844-02-queue')
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-test=tour]')).toHaveCount(0)
  await expect(page.locator('[data-test=tour-live]')).toHaveText('Tour closed.')
  expect(id).toBe('overview')
  await ctx.close()
})

test('TOUR-03 MySpace chat: "show me how" starts the end-to-end tour; register builder tour tells the admin which persona to use', async ({ browser, baseURL }) => {
  const { ctx, page } = await signedIn(browser, baseURL, persona('admin'), { width: 1440, height: 900 })
  await page.goto('/myspace/records')
  const box = page.getByLabel('Ask Records', { exact: true })
  await box.fill('show me how'); await box.press('Enter')
  expect(await settled(page, 'welcome')).toBe('shown')
  await shot(page, 'tour-chat-1440x900-show-me-how')
  await page.keyboard.press('Escape')
  await box.fill('start tour of the register builder'); await box.press('Enter')
  expect(await settled(page, 'builder')).toBe('missing') // the company administrator cannot open the builder
  await expect(page.locator('[data-test=tour-persona]')).toContainText('author.demo@records.example')
  await shot(page, 'tour-builder-1440x900-missing-target')
  await page.keyboard.press('Escape')
  await ctx.close()
})

test('TOUR-04 tour editor: the platform administrator edits a step and previews it; nothing is published', async ({ browser, baseURL }) => {
  const { ctx, page } = await signedIn(browser, baseURL, persona('platform_admin'), { width: 1440, height: 900 })
  await page.goto('/records/workspace/admin/tours')
  await expect(page.getByRole('heading', { name: 'Guided tours', level: 1 })).toBeVisible({ timeout: 30_000 })
  await page.locator('[data-test=adm-tour-admin-settings]').click()
  const title = page.getByLabel('Title').nth(1) // first step's title
  await title.fill('Settings and decisions (edited in preview)')
  await shot(page, 'tour-editor-1440x900')
  await page.locator('[data-test=adm-tour-preview]').click()
  await expect(pop(page)).toContainText('Preview')
  await expect(pop(page)).toContainText('Settings and decisions (edited in preview)')
  await settled(page, 'settings')
  await shot(page, 'tour-editor-1440x900-preview')
  await page.keyboard.press('Escape')
  const published = await (await ctx.request.get(new URL('/api/v2/tours', baseURL).href)).json()
  expect(published.version).toBe(0)
  await ctx.close()
})
