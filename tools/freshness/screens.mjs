// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream V evidence: private stack (API 8103, Vite 5203), synthetic demo data.
// Data freshness (platform admin), validation results with freshness badges, coverage page panel.
import { chromium } from '@playwright/test'
const BASE = process.env.RECORDS_E2E_BASE_URL || 'http://127.0.0.1:5203'
const OUT = process.env.RECORDS_SHOTS_OUT || 'shots'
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
for (const [tag, vp] of [['desktop', { width: 1440, height: 900 }], ['mobile', { width: 390, height: 844 }]]) {
  const a = await session(vp, 'platform_admin.demo@records.example')
  await a.goto(BASE + '/records/workspace/admin/freshness'); await a.locator('[data-test=fresh-table]').waitFor({ timeout: 60000 }); if (tag === 'mobile') await a.locator('[data-test=fresh-table]').scrollIntoViewIfNeeded()
  await shot(a, 'freshness-registry-' + tag)
  await a.getByRole('tab', { name: 'Minimum-wage calendar' }).click(); await a.locator('[data-test=mw-calendar]').waitFor(); if (tag === 'mobile') await a.locator('[data-test=mw-calendar]').scrollIntoViewIfNeeded()
  await shot(a, 'freshness-mw-calendar-' + tag)
  await a.locator('[data-test="mw-Delhi"] button').click(); await a.locator('[data-test=close-form]').scrollIntoViewIfNeeded()
  await shot(a, 'freshness-close-cycle-' + tag)
  await a.getByRole('tab', { name: 'Quarterly reviews' }).click(); await a.locator('[data-test=quarterly]').waitFor(); if (tag === 'mobile') await a.locator('[data-test=quarterly]').scrollIntoViewIfNeeded()
  await shot(a, 'freshness-quarterly-' + tag)
  await a.getByRole('tab', { name: 'Conflicts for the owner' }).click(); await a.locator('[data-test=conflicts]').waitFor(); if (tag === 'mobile') await a.locator('[data-test=conflicts]').scrollIntoViewIfNeeded()
  await shot(a, 'freshness-conflicts-' + tag)
  await a.getByRole('tab', { name: 'Sources' }).click()
  await shot(a, 'freshness-sources-' + tag)
  await a.context().close()
  const c = await session(vp, 'admin.demo@records.example')
  await c.goto(BASE + '/records/workspace/runs/new/validation')
  await c.getByRole('button', { name: 'Run validation' }).click()
  await c.locator('[data-test=freshness-badges]').waitFor({ timeout: 120000 }); await c.locator('[data-test=freshness-badges]').scrollIntoViewIfNeeded()
  await shot(c, 'validation-freshness-' + tag)
  await c.goto(BASE + '/records/coverage'); await c.locator('[data-test=coverage-freshness] table').waitFor({ timeout: 60000 }); await c.locator('[data-test=coverage-freshness]').scrollIntoViewIfNeeded()
  await shot(c, 'coverage-freshness-' + tag)
  await c.context().close()
}
await browser.close()
console.log('done')
