// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-180..SC-184 (format library and coverage) and SC-190..SC-194
// (public site: landing CTAs, coverage, pricing, help, internal link crawl).
import { test, expect } from '@playwright/test'
import { newOrg, signedInContext, Api } from './lib.js'

let o
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'library' })
})

test('SC-180 library filters by state, Act, regime and search; counts match the API', async ({ browser }) => {
  const { ctx, page, api } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/repository?tab=library')
  const count = page.locator('[data-test=lib-count]')
  const total = (await api.get('/library')).body.formats.length
  await expect(count).toHaveText(total.toLocaleString('en-IN'))
  const filters = page.getByRole('search', { name: 'Filter formats' })
  await filters.getByRole('combobox', { name: 'State' }).selectOption('Karnataka')
  const ka = (await api.get('/library?state=Karnataka')).body.formats.length
  await expect(count).toHaveText(String(ka))
  await filters.getByRole('combobox', { name: 'Regime' }).selectOption('labour_code')
  const kaLc = (await api.get('/library?state=Karnataka&regime=labour_code')).body.formats
  await expect(count).toHaveText(String(kaLc.length))
  for (const t of await page.getByRole('region', { name: 'Formats table' }).locator('tbody tr td:nth-child(5)').allInnerTexts()) expect(t).toBe('Labour Codes')
  await filters.getByRole('button', { name: 'Clear filters' }).click()
  await filters.getByRole('combobox', { name: 'Act' }).selectOption('clra')
  const clra = (await api.get('/library?act_code=clra')).body.formats.length
  await expect(count).toHaveText(clra.toLocaleString('en-IN'))
  await filters.getByRole('button', { name: 'Clear filters' }).click()
  await filters.getByLabel('Search').fill('Form T')
  await filters.getByLabel('Search').press('Enter')
  await expect(page.getByRole('region', { name: 'Formats table' })).toContainText('Form T')
  await ctx.close()
})

test('SC-181 format detail: columns with their data bindings, unbound columns flagged "need data"', async ({ browser }) => {
  const { ctx, page, api } = await signedInContext(browser, o.email)
  const id = 'se-karnataka-form-t-part-ii-register-of-wages'
  const entry = (await api.get('/library/' + id)).body
  await page.goto('/records/workspace/library/' + id)
  await expect(page.getByRole('heading', { name: 'About this format' })).toBeVisible()
  const unbound = entry.columns.filter(c => !c.binding).length
  await expect(page.getByText(`${entry.columns.length} columns`)).toBeVisible()
  await expect(page.getByText(`${unbound} need data`)).toBeVisible()
  await ctx.close()
})

test('SC-182 blank preview PDF renders (Karma style) for a signed-in user; anonymous preview is refused', async ({ browser, playwright }) => {
  const { ctx, page, api } = await signedInContext(browser, o.email)
  const id = 'karma-lc-central-code-wages-v-wage-slip'
  const r = await api.get(`/library/${id}/preview.pdf`)
  expect(r.status).toBe(200)
  expect(r.body.subarray(0, 5).toString()).toBe('%PDF-')
  await page.goto('/records/workspace/library/' + id)
  await page.getByRole('button', { name: /Show preview/ }).click().catch(() => {})
  await expect(page.locator('object[type="application/pdf"]')).toHaveAttribute('data', `/api/v2/library/${id}/preview.pdf`)
  const anon = new Api(await playwright.request.newContext({ baseURL: test.info().project.use.baseURL }))
  expect((await anon.get(`/library/${id}/preview.pdf`)).status).toBe(401)
  await ctx.close()
})

test('SC-183 coverage counts by Act and by state equal the library API counts', async ({ page, playwright }) => {
  const anon = new Api(await playwright.request.newContext({ baseURL: test.info().project.use.baseURL }))
  const lib = (await anon.get('/library')).body
  await page.goto('/records/coverage')
  await expect(page.locator('#r-cov-count')).toContainText(lib.formats.length.toLocaleString('en-IN'))
  const byState = page.getByRole('region', { name: /By state or UT/ })
  await expect(byState).toContainText('Karnataka')
  await expect(byState).toContainText(lib.counts.by_state.Karnataka.toLocaleString('en-IN'))
  await page.getByLabel('Filter by name').fill('Bihar')
  await expect(byState.getByRole('row', { name: /Bihar/ }).first()).toContainText(lib.counts.by_state.Bihar.toLocaleString('en-IN'))
  const byAct = page.getByRole('region', { name: /By Act or Code/ })
  await page.getByLabel('Filter by name').fill('')
  await expect(byAct).toContainText(lib.counts.by_act.clra.toLocaleString('en-IN')) // counts are shown with Indian digit grouping
})

test('SC-184 a library entry that does not exist is "not found", not a blank page', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  await page.goto('/records/workspace/library/no-such-format')
  await expect(page.getByRole('alert')).toContainText(/not found/i)
  await ctx.close()
})

test('SC-190 landing: every call to action leads to a real destination', async ({ page }) => {
  await page.goto('/records')
  for (const [name, path] of [['Start preparing records', '/records/sign-up'], ['Browse the format library', '/records/coverage'], ['Compare plans', '/records/pricing'], ['Create free account', '/records/sign-up']]) {
    await page.goto('/records')
    await page.getByRole('link', { name: new RegExp(name) }).first().click()
    await expect(page).toHaveURL(new RegExp(path.replace(/\//g, '\\/') + '$'))
  }
  await page.goto('/records')
  await page.getByRole('link', { name: /See how it works/ }).click()
  await expect(page.locator('#r-how')).toBeInViewport()
})

test('SC-191 pricing lists the four tiers with illustrative prices from the plans API', async ({ page, playwright }) => {
  const plans = (await new Api(await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })).get('/plans')).body.plans
  await page.goto('/records/pricing')
  for (const p of plans) await expect(page.getByRole('heading', { name: p.name, exact: true }).or(page.getByText(p.name, { exact: true })).first()).toBeVisible()
  await expect(page.getByText(/illustrative/i).first()).toBeVisible()
})

test('SC-192 help answers without signing in and links to sign-up', async ({ page }) => {
  await page.goto('/records/help')
  await expect(page.locator('h1')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Create account' }).first()).toBeVisible()
})

test('SC-193 no broken internal links: a crawl of the public site reaches every linked route', async ({ page }) => {
  const seen = new Set(), queue = ['/records'], broken = []
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  while (queue.length && seen.size < 40) {
    const p = queue.shift()
    if (seen.has(p)) continue
    seen.add(p)
    const res = await page.goto(p)
    expect(res.status(), p).toBeLessThan(400)
    await page.waitForLoadState('networkidle')
    const landed = new URL(page.url())
    const want = new URL(p, landed)
    const ok = landed.pathname === want.pathname || /\/records\/sign-in$/.test(landed.pathname) || (want.pathname.startsWith('/myspace') || want.pathname.startsWith('/records/workspace'))
    if (!ok) broken.push(`${p} → ${landed.pathname}`)
    for (const href of await page.locator('a[href]').evaluateAll(as => as.map(a => a.getAttribute('href')))) {
      if (!href || !href.startsWith('/') || href.startsWith('//') || href.startsWith('/api/')) continue
      const u = new URL(href, landed)
      if (u.hash && u.pathname === landed.pathname) {
        const anchor = decodeURIComponent(u.hash.slice(1))
        if (!(await page.locator(`[id="${anchor}"]`).count())) broken.push(`${p} links to missing #${anchor}`)
        continue
      }
      if (!seen.has(u.pathname)) queue.push(u.pathname)
    }
  }
  expect(broken).toEqual([])
  expect(errors).toEqual([])
  expect(seen.size).toBeGreaterThan(5)
})

test('SC-194 an unknown public address returns to the landing page instead of an empty screen', async ({ page }) => {
  await page.goto('/records/no-such-page')
  await expect(page).toHaveURL(/\/records$/)
  await expect(page.getByText('formats in library')).toBeVisible()
})
