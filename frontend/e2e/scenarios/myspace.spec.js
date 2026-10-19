// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-240..SC-270: MySpace chat. Phrasings across every intent,
// including typos, Hinglish and the clarifying flows; rail and menu clicks
// answered inline; Ctrl-click still navigates; history kept after reload;
// clearing history.
import { test, expect } from '@playwright/test'
import { newOrg, signedInContext, makeBundle } from './lib.js'

test.setTimeout(240_000)

let o
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'myspace', demo: true, plan: 'basic' })
  const blr = (await o.api.locations()).find(l => l.name === 'Bengaluru HQ office').id
  await makeBundle(o.api, { dataset_id: o.dataset.id, period_from: '2026-09', period_to: '2026-09', location_ids: [blr], format_ids: ['karma-lc-central-code-wages-v-wage-slip'] })
})

async function open(browser) {
  const s = await signedInContext(browser, o.email)
  await s.page.goto('/myspace/records')
  await expect(s.page.locator('[data-test=ms-opening]')).toContainText('Here is where things stand', { timeout: 30_000 })
  return s
}
const last = page => page.locator('[data-test=msg-assistant]').last()
async function ask(page, text) {
  const n = await page.locator('[data-test=msg-assistant]').count()
  const box = page.getByLabel('Ask Records', { exact: true })
  await box.fill(text)
  await box.press('Enter')
  await expect(page.locator('[data-test=msg-assistant]')).toHaveCount(n + 1, { timeout: 30_000 })
  await expect(last(page).locator('.r-cc')).toBeVisible({ timeout: 30_000 })
  return last(page)
}

// [id, phrasing, card type, text the answer must contain (optional)]
const PHRASES = [
  ['SC-240', "What's due this month?", 'returns'],
  ['SC-241', 'show overdue returns', 'returns'],
  ['SC-242', 'pf challan kab hai', 'returns'],
  ['SC-243', 'Prepare labour inspection registers for Bengaluru for September 2026', 'applicability', 'Bengaluru'],
  ['SC-244', 'PF pack for Pune for Sep 2026', 'applicability', 'Pune'],
  ['SC-245', 'muster roll banao Chennai ke liye Aug 2026', 'applicability', 'Chennai'],
  ['SC-246', 'registers for blr in sept 2026', 'applicability', 'Bengaluru'],
  ['SC-247', 'check my data for August 2026', 'validation'],
  ['SC-248', 'valdiate my data for sept 2026', 'validation'],
  ['SC-249', 'galti dikhao Aug 2026', 'validation'],
  ['SC-250', "What's missing?", 'missing'],
  ['SC-251', 'kya missing hai', 'missing'],
  ['SC-252', 'What is the PF wage ceiling?', 'explain', '₹25,000'],
  ['SC-253', 'esi ceiling', 'explain'],
  ['SC-254', 'minimum wage', 'explain'],
  ['SC-255', 'what changed with the labour codes', 'explain'],
  ['SC-256', 'how do I upload new data', 'upload'],
  ['SC-257', 'excel template', 'upload'],
  ['SC-258', 'show the work queue', 'bundles'],
  ['SC-259', 'recent bundles', 'bundles'],
  ['SC-260', 'repositry', 'bundles'],
  ['SC-261', 'hello', 'summary'],
  ['SC-262', 'start a new run', 'runstart'],
  ['SC-263', 'sing me a song please', 'fallback'],
]

test('SC-240..263 phrasings across every intent map to the right answer card', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  const wrong = []
  for (const [id, text, type, must] of PHRASES) {
    const a = await ask(page, text)
    const cls = await a.locator('.r-cc').first().getAttribute('class')
    if (!cls.includes('r-cc-' + type)) wrong.push(`${id} "${text}" → ${cls}`)
    else if (must && !(await a.innerText()).includes(must)) wrong.push(`${id} "${text}" lacks "${must}"`)
  }
  expect(wrong).toEqual([])
  await ctx.close()
})

test('SC-264 clarify flow: "prepare registers" asks for what is missing (period, location); the chips finish the request', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  let a = await ask(page, 'prepare registers')
  const asked = []
  for (let i = 0; i < 3 && await a.locator('.r-cc.r-cc-clarify').count(); i++) {
    const text = await a.innerText()
    asked.push(/Which location/.test(text) ? 'location' : /Which period/.test(text) ? 'period' : 'other')
    const n = await page.locator('[data-test=msg-assistant]').count()
    const chips = a.getByRole('group', { name: 'Choose an answer' })
    if (asked.at(-1) === 'location') await chips.getByRole('button', { name: 'Pune plant' }).click()
    else await chips.getByRole('button', { name: 'Sep 2026' }).click()
    await expect(page.locator('[data-test=msg-assistant]')).toHaveCount(n + 1, { timeout: 30_000 })
    a = last(page)
    await expect(a.locator('.r-cc').first()).toBeVisible({ timeout: 30_000 })
  }
  expect(asked.sort()).toEqual(['location', 'period'])
  await expect(a.locator('.r-cc.r-cc-applicability')).toBeVisible()
  await expect(a.locator('[data-test=chat-understood]')).toContainText('Pune')
  await expect(a.locator('[data-test=chat-understood]')).toContainText('Sep 2026')
  await ctx.close()
})

test('SC-265 clarify by typing: "validate" asks for the period and "Aug 2026" answers it', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  const a = await ask(page, 'validate')
  await expect(a.locator('.r-cc').first()).toHaveClass(/r-cc-clarify/)
  const b = await ask(page, 'Aug 2026')
  await expect(b.locator('.r-cc').first()).toHaveClass(/r-cc-validation/)
  await expect(b.locator('[data-test=chat-understood]')).toContainText('Aug 2026')
  await expect(b).toContainText('checks passed')
  await ctx.close()
})

test('SC-266 a right-rail return opens inline in the conversation and can be marked filed there', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  const n = await page.locator('[data-test=msg-assistant]').count()
  await page.locator('aside.r-rail [data-test=rail-return]').first().click()
  await expect(page).toHaveURL(/\/myspace\/records$/)
  await expect(page.locator('[data-test=msg-assistant]')).toHaveCount(n + 1, { timeout: 30_000 })
  const a = last(page)
  await expect(a.locator('[data-test=chat-return]').first()).toBeVisible({ timeout: 30_000 })
  await a.getByRole('button', { name: 'Mark as filed', exact: true }).click()
  await a.getByLabel(/Reference number/).fill('SYN-CHAT-0001')
  await a.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText(/marked as filed, reference SYN-CHAT-0001/i)).toBeVisible()
  await ctx.close()
})

test('SC-267 a sidebar menu click on MySpace answers inline; the same item elsewhere navigates', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  await page.locator('nav[aria-label=Workspace] [data-nav="RET01"]').click()
  await expect(page).toHaveURL(/\/myspace\/records$/)
  await expect(last(page).locator('.r-cc.r-cc-returns')).toBeVisible({ timeout: 30_000 })
  await page.locator('nav[aria-label=Workspace] [data-nav="REP01"]').click()
  await expect(last(page).locator('.r-cc.r-cc-bundles')).toBeVisible({ timeout: 30_000 })
  await page.goto('/records/workspace/locations')
  await page.locator('nav[aria-label=Workspace] [data-nav="RET01"]').click()
  await expect(page).toHaveURL(/\/records\/workspace\/returns(\?|$)/)
  await ctx.close()
})

test('SC-268 Ctrl-click on a menu item on MySpace still opens the page (new tab), the conversation stays', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  const before = await page.locator('[data-test=msg-assistant]').count()
  const [tab] = await Promise.all([ctx.waitForEvent('page'), page.locator('nav[aria-label=Workspace] [data-nav="RET01"]').click({ modifiers: ['Control'] })])
  await tab.waitForLoadState()
  await expect(tab).toHaveURL(/\/records\/workspace\/returns(\?|$)/)
  await expect(page).toHaveURL(/\/myspace\/records$/)
  expect(await page.locator('[data-test=msg-assistant]').count()).toBe(before)
  await ctx.close()
})

test('SC-269 history is kept on the server: after a reload earlier messages are shown under "Earlier"', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  await ask(page, 'What is the PF wage ceiling?')
  await page.reload()
  await expect(page.locator('.r-ms-divider').first()).toContainText('Earlier')
  await expect(page.getByRole('log', { name: 'Conversation with Records' })).toContainText('What is the PF wage ceiling?')
  await ctx.close()
})

test('SC-270 clear history asks for confirmation, deletes only this user\'s transcript, and stays cleared after reload', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  await ask(page, 'hello')
  await page.reload()
  await page.getByRole('button', { name: 'Clear history' }).click()
  const confirm = page.getByRole('group', { name: 'Confirm clearing your conversation history' })
  await confirm.getByRole('button', { name: 'Keep' }).click()
  expect((await api.get('/myspace/conversation')).body.messages.length).toBeGreaterThan(0)
  await page.getByRole('button', { name: 'Clear history' }).click()
  await confirm.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('button', { name: 'Clear history' })).toHaveCount(0)
  expect((await api.get('/myspace/conversation')).body.messages).toHaveLength(0)
  await page.reload()
  await expect(page.locator('.r-ms-divider')).toHaveCount(0)
  await ctx.close()
})
