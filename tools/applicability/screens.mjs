// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream P evidence: private stack (API 8102, Vite 5202), synthetic demo org.
import { chromium } from '@playwright/test'
const BASE = process.env.RECORDS_E2E_BASE_URL || 'http://127.0.0.1:5202'
const OUT = process.env.RECORDS_SHOTS_OUT || 'shots'
const browser = await chromium.launch({ executablePath: process.env.RECORDS_E2E_CHROMIUM, args: ['--disable-dev-shm-usage'] })
async function session(vp) {
  const ctx = await browser.newContext({ viewport: vp })
  const p = await ctx.newPage()
  await p.goto(BASE + '/records/sign-in')
  await p.getByLabel('Email', { exact: true }).fill('admin.demo@records.example')
  await p.getByLabel('Password', { exact: true }).fill('demo-password-2026')
  await p.getByRole('button', { name: 'Sign in' }).click()
  await p.waitForURL(/\/(myspace|records\/workspace)/)
  return p
}
const setup = await session({ width: 1440, height: 900 })
const ids = await setup.evaluate(async () => {
  const me = await (await fetch('/api/v2/me')).json()
  const h = { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }
  const ents = await (await fetch('/api/v2/entities')).json()
  const ent = ents.items.find(e => e.id === ents.default_entity_id) || ents.items[0]
  const locs = (await (await fetch('/api/v2/entities/' + ent.id + '/locations')).json()).items
  const d = await (await fetch('/api/v2/entities/' + ent.id + '/applicability-defaults')).json()
  await fetch('/api/v2/entities/' + ent.id + '/applicability-defaults', { method: 'PUT', headers: h, body: JSON.stringify({ version: d.version, data: { industry: 'manufacturing', appropriate_government: 'derived', headcount: { direct: '180', contract: '40', women: '35' } } }) })
  const port = locs.find(l => (l.establishment_types || []).includes('contractor_site')) || locs[locs.length - 1]
  const s = await (await fetch('/api/v2/locations/' + port.id + '/applicability-settings')).json()
  await fetch('/api/v2/locations/' + port.id + '/applicability-settings', { method: 'PUT', headers: h, body: JSON.stringify({ version: s.version, data: { industry: 'major_ports', headcount: { direct: '12', contract: '30' },
    mw_scheduled_employment: 'Employment in major ports (synthetic)', engagements: [{ name: 'Synthetic Port Services', appropriate_government: 'central', basis: 'work of the major port (synthetic)', contract_headcount: '30' }] } }) })
  return { ent: ent.id, port: port.id }
})
await setup.context().close()
for (const [tag, vp] of [['desktop', { width: 1440, height: 900 }], ['mobile', { width: 390, height: 844 }]]) {
  const p = await session(vp)
  const O = '/records/workspace/organizations/' + ids.ent
  await p.goto(BASE + O + '/settings'); await p.locator('[data-test=applicability-defaults]').waitFor(); await p.locator('[data-test=applicability-defaults]').scrollIntoViewIfNeeded(); await p.waitForTimeout(800)
  await p.screenshot({ path: OUT + '/company-defaults-' + tag + '.png' })
  await p.goto(BASE + O + '/locations/' + ids.port); await p.locator('[data-test=effective-table]').waitFor(); await p.locator('[data-test=location-applicability]').scrollIntoViewIfNeeded(); await p.waitForTimeout(800)
  await p.screenshot({ path: OUT + '/location-effective-' + tag + '.png' })
  await p.locator('[data-test=act-governments] summary').click(); await p.locator('[data-test=act-governments]').scrollIntoViewIfNeeded(); await p.waitForTimeout(500)
  await p.screenshot({ path: OUT + '/location-per-act-' + tag + '.png' })
  await p.goto(BASE + O + '/applicability'); await p.locator('[data-test=layers-period]').waitFor()
  await p.locator('[data-test=layers-period]').fill('2025-10'); await p.getByRole('button', { name: 'Show' }).click(); await p.locator('[data-test=group-company]').waitFor({ timeout: 60000 }); await p.waitForTimeout(800)
  await p.screenshot({ path: OUT + '/layers-2025-10-' + tag + '.png' })
  await p.locator('[data-test=group-contractor]').first().scrollIntoViewIfNeeded(); await p.locator('[data-test=group-contractor]').first().getByRole('button', { name: 'Why' }).first().click(); await p.waitForTimeout(500)
  await p.screenshot({ path: OUT + '/layers-contractor-why-' + tag + '.png' })
  await p.locator('[data-test=layers-period]').fill('2026-09'); await p.getByRole('button', { name: 'Show' }).click(); await p.waitForTimeout(3000)
  await p.screenshot({ path: OUT + '/layers-2026-09-' + tag + '.png' })
  await p.context().close()
}
await browser.close()
console.log('done', JSON.stringify(ids))
