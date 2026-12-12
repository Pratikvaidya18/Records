// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-130..SC-139: notice data, notices packs for Maharashtra and
// Karnataka, language selection, the free (never charged) download and the
// fallback when no PDF engine is configured.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { newOrg, signedInContext, waitJob, readZip, outDir, here, requireApiBin, startApi, startVite, stop, freePort, Api, PASSWORD } from './lib.js'

test.setTimeout(300_000)

let o, L
test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'notices', demo: true })
  L = Object.fromEntries((await o.api.locations()).map(l => [l.name, l]))
})

async function noticeData(browser, locName) {
  const s = await signedInContext(browser, o.email, { acceptDownloads: true })
  await s.page.goto('/records/workspace/locations')
  await s.page.getByRole('link', { name: `Notice data for ${locName}` }).click()
  await expect(s.page.getByRole('heading', { name: 'Notices that apply' })).toBeVisible({ timeout: 30_000 })
  return s
}

async function generatePack(page, locNames, langs) {
  await page.goto('/records/workspace/inspection-packs/new')
  const form = page.getByRole('form', { name: 'Notices pack settings' })
  for (const n of locNames) await form.getByRole('checkbox', { name: `Notices for ${n}` }).check()
  if (langs) {
    await form.getByRole('radio', { name: 'Only selected languages' }).check()
    const g = form.getByRole('group', { name: 'Notice languages' })
    for (const b of await g.getByRole('checkbox').all()) await b.uncheck()
    for (const l of langs) await g.getByRole('checkbox', { name: l, exact: true }).check()
  }
  const [res] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/api/v2/notices/packs') && r.request().method() === 'POST'), form.getByRole('button', { name: 'Generate notices pack' }).click()])
  expect(res.status(), await res.text()).toBe(202)
  await expect(page.locator('[data-test=notices-status]')).toHaveText(/Done|Partial/, { timeout: 240_000 })
  return { id: (await res.json()).id, sent: res.request().postDataJSON() }
}

test('SC-130 notice data: edit and save; the server keeps exactly what was entered', async ({ browser }) => {
  const { ctx, page } = await noticeData(browser, 'Pune plant')
  await page.getByLabel('Date printed on notices').fill('2026-10-21')
  await page.getByLabel('District', { exact: true }).fill('Pune (synthetic)')
  await page.getByRole('button', { name: 'Save notice data' }).click()
  await expect(page.getByText('Notice data saved.')).toBeVisible()
  const nd = (await o.api.get(`/locations/${L['Pune plant'].id}/notice-data`)).body
  expect(nd.data.fields.notice_date).toBe('2026-10-21')
  expect(nd.data.fields.district).toBe('Pune (synthetic)')
  await page.reload()
  await expect(page.getByLabel('District', { exact: true })).toHaveValue('Pune (synthetic)')
  await ctx.close()
})

test('SC-131 notice data validation: over-long text and a negative count are refused (422) and named', async ({ browser }) => {
  const { ctx, page } = await noticeData(browser, 'Bengaluru HQ office')
  // a negative count is stopped by the browser's own number constraint (min 0) before anything is sent
  await page.getByLabel('No. of employees').fill('-3')
  expect(await page.getByLabel('No. of employees').evaluate(el => el.validity.valid)).toBe(false)
  await page.getByLabel('No. of employees').fill('')
  await page.getByLabel('District', { exact: true }).fill('x'.repeat(301))
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/notice-data') && r.request().method() === 'PUT'), page.getByRole('button', { name: 'Save notice data' }).click()])
  expect(res.status()).toBe(422)
  const alert = page.getByRole('alert')
  await expect(alert).toContainText('District (district): must be plain text of at most 300 characters')
  const before = (await o.api.get(`/locations/${L['Bengaluru HQ office'].id}/notice-data`)).body.data.fields.district
  expect(before ?? '').not.toHaveLength(301)
  const r = await o.api.put(`/locations/${L['Bengaluru HQ office'].id}/notice-data`, { fields: { bogus_key: 'x', notice_date: '2026-13-45', employees_count: '-3' }, lists: {} })
  expect(r.status).toBe(422)
  expect(r.body.errors).toEqual(expect.arrayContaining(['unknown field "bogus_key"', expect.stringContaining('notice_date'), expect.stringContaining('must be a whole number')]))
  await ctx.close()
})

test('SC-132 Maharashtra pack for Pune: Form M/N (ST-MH-SE-01/02) apply, are generated and listed with their text status', async ({ browser }) => {
  const { ctx, page } = await noticeData(browser, 'Pune plant')
  const app = page.getByRole('region', { name: 'Notices that apply to this location' })
  await expect(app).toContainText('ST-MH-SE-01')
  await expect(app).toContainText('ST-MH-SE-02')
  const { id } = await generatePack(page, ['Pune plant'])
  const region = page.getByRole('region', { name: 'Notices generated for Pune plant' })
  await expect(region).toContainText('ST-MH-SE-01')
  await expect(region).toContainText('ST-MH-SE-02')
  await expect(region).toContainText('Marathi')
  const pack = (await o.api.get(`/notices/packs/${id}`)).body
  expect(pack.files.filter(f => f.kind === 'pdf').length).toBeGreaterThan(0)
  await ctx.close()
})

test('SC-133 Karnataka pack for Bengaluru: English, Hindi and Kannada versions by default; ZIP verified independently', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email, { acceptDownloads: true })
  const { id, sent } = await generatePack(page, ['Bengaluru HQ office'])
  expect(sent.languages).toBeUndefined()
  const region = page.getByRole('region', { name: 'Notices generated for Bengaluru HQ office' })
  for (const l of ['English', 'Hindi', 'Kannada']) await expect(region).toContainText(l)
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download notices ZIP' }).click()])
  const f = path.join(outDir, 'SC-133-notices.zip')
  await dl.saveAs(f)
  const out = execFileSync('python3', ['-I', path.join(here, '..', '..', '..', 'qa', 'verify_notices.py'), f, '--min-pdfs', '1'], { encoding: 'utf-8' })
  expect(out).toContain('PASS')
  const z = readZip(fs.readFileSync(f))
  expect(z.has('MANIFEST.json')).toBe(true)
  expect(z.has('README.txt')).toBe(true)
  expect([...z.keys()].some(k => k.endsWith('/GENERATION_REPORT.csv'))).toBe(true)
  expect(id).toMatch(/^ntp_/)
  await ctx.close()
})

test('SC-134 language selection: "Only selected languages" with English alone generates only English notices', async ({ browser }) => {
  const { ctx, page } = await signedInContext(browser, o.email)
  const { id, sent } = await generatePack(page, ['Pune plant'], ['English'])
  expect(sent.languages).toEqual(['en'])
  const pack = (await o.api.get(`/notices/packs/${id}`)).body
  const generated = pack.locations[0].report.filter(r => r.status === 'generated' || r.status === 'docx_only')
  expect(generated.length).toBeGreaterThan(0)
  for (const r of generated) expect(r.lang).toBe('en')
  for (const fl of pack.files.filter(x => x.kind !== 'report')) expect(fl.lang).toBe('en')
  const bad = await o.api.post('/notices/packs', { location_ids: [L['Pune plant'].id], languages: ['xx'] })
  expect(bad.status).toBe(422)
  expect(bad.body.error).toContain('unknown language "xx"')
  await ctx.close()
})

test('SC-135 notices are never charged: a trial organisation downloads packs without using its allowance', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const t = await newOrg(req, { who: 'ntcfree', demo: true })
  const loc = (await t.api.locations()).find(l => l.name === 'Gurugram sales office')
  const before = (await t.api.me()).subscription.trial_bundles_left
  for (let i = 0; i < 4; i++) {
    const r = await t.api.post('/notices/packs', { location_ids: [loc.id], languages: ['en'] })
    expect(r.status).toBe(202)
    const p = await waitJob(t.api, '/notices/packs/' + r.body.id)
    expect(p.charged).toBe(false)
    const zip = await t.api.get(`/notices/packs/${r.body.id}/download.zip`)
    expect(zip.status).toBe(200)
    expect(zip.body.subarray(0, 2).toString()).toBe('PK')
  }
  expect((await t.api.me()).subscription.trial_bundles_left).toBe(before)
  await req.dispose()
})

test.describe('no PDF engine', () => {
  let api, vite, dir, port
  test.beforeAll(async () => {
    requireApiBin()
    dir = path.join(outDir, `stack-nopdf-${process.pid}`, 'data')
    const apiPort = await freePort()
    port = await freePort()
    // LibreOffice not configured: notices packs fall back to DOCX with a note
    api = await startApi({ dataDir: dir, port: apiPort, env: { RECORDS_SOFFICE_PATH: '', RECORDS_SOFFICE_SHA256: '' } })
    vite = await startVite({ port, apiPort })
  })
  test.afterAll(async () => { await stop(vite); await stop(api) })

  test('SC-136 without the pinned PDF engine the pack still holds DOCX files and says why there is no PDF', async ({ browser }) => {
    const base = `http://127.0.0.1:${port}`
    const ctx = await browser.newContext({ baseURL: base })
    const t = await newOrg(ctx.request, { who: 'nopdf', demo: true })
    const page = await ctx.newPage()
    await page.goto('/records/workspace/inspection-packs/new')
    const form = page.getByRole('form', { name: 'Notices pack settings' })
    await form.getByRole('checkbox', { name: 'Notices for Pune plant' }).check()
    await form.getByRole('button', { name: 'Generate notices pack' }).click()
    await expect(page.locator('[data-test=notices-status]')).toHaveText(/Done|Partial/, { timeout: 240_000 })
    const article = page.getByRole('article', { name: 'Notices for location Pune plant' })
    await expect(article.locator('.r-alert.r-warn')).toBeVisible()
    const packs = (await t.api.get('/notices/packs')).body.packs
    const pack = (await t.api.get('/notices/packs/' + packs[0].id)).body
    expect(pack.locations[0].pdf).toBe(false)
    expect(pack.locations[0].pdf_note).toBeTruthy()
    await expect(article).toContainText(pack.locations[0].pdf_note.slice(0, 30))
    expect(pack.files.filter(f => f.kind === 'pdf')).toHaveLength(0)
    expect(pack.files.filter(f => f.kind === 'docx').length).toBeGreaterThan(0)
    const nd = (await t.api.get(`/locations/${pack.locations[0].location_id}/notice-data`)).body
    expect(nd.generator.pdf).toBe(false)
    await ctx.close()
  })
})
