// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Settings and decisions screens on a private synthetic stack (API 8105, Vite 5205).
import { chromium } from '@playwright/test'
const BASE = 'http://127.0.0.1:5205'
const OUT = process.argv[2]
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] })
async function session(email, vp) {
  const ctx = await browser.newContext({ viewport: vp })
  const p = await ctx.newPage()
  await p.goto(BASE + '/records/sign-in')
  await p.getByLabel('Email', { exact: true }).fill(email)
  await p.getByLabel('Password', { exact: true }).fill('demo-password-2026')
  await p.getByRole('button', { name: 'Sign in' }).click()
  await p.waitForURL(/\/(myspace|records\/workspace)/)
  return p
}
const call = (p, method, path, body) => p.evaluate(async ([m, u, b]) => {
  const me = await (await fetch('/api/v2/me')).json()
  const r = await fetch('/api/v2' + u, { method: m, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }, body: b ? JSON.stringify(b) : undefined })
  return r.json()
}, [method, path, body])
const shot = async (p, name) => { await p.waitForTimeout(800); await p.screenshot({ path: `${OUT}/${name}.png`, fullPage: false }) }
const desk = { width: 1440, height: 900 }

const adm = await session('platform_admin.demo@records.example', desk)
const author = await session('author.demo@records.example', desk)
await call(adm, 'PUT', '/settings/tasks.due_soon_days', { scope: 'environment', scope_id: 'uat', value: 2, reason: 'UAT: earlier due-soon chaser' })
await call(adm, 'PUT', '/settings/tasks.sla_days', { scope: 'platform', value: { critical: 3, high: 5, medium: 10, low: 20 }, reason: 'Pilot feedback', decision_note: 'Owner review 20 Oct' })
await call(adm, 'PUT', '/settings/tasks.sla_days', { scope: 'platform', value: { critical: 4, high: 6, medium: 10, low: 20 }, reason: 'Second pilot round' })
await call(adm, 'PUT', '/settings/integrations.wages_url', { scope: 'environment', scope_id: 'uat', value: 'https://wages-uat.complymgmt.ai', reason: 'UAT points at the test site' })
await call(author, 'PUT', '/settings/validation.rule_overrides', { scope: 'environment', scope_id: 'uat', value: { 'MINI-077': { tier: 'free' } }, reason: 'UAT: show the minimum wage check on Free', decision_note: 'D-020 trial requested by the owner' })

await adm.goto(BASE + '/records/workspace/admin/settings')
await adm.getByText('Waiting for approval').first().waitFor({ timeout: 30000 })
await shot(adm, 'k01-settings-overview')
// tier change with impact preview
const rules = adm.locator('[data-key="validation.rule_overrides"]')
await rules.getByRole('button', { name: 'Change' }).click()
await rules.getByRole('button', { name: 'Add rule' }).click()
await rules.getByLabel('Rule id 1').fill('LABO-076')
await rules.getByLabel('Tier 1').selectOption('basic')
await rules.getByRole('button', { name: 'Check and preview' }).click()
await rules.locator('[data-test=preview]').waitFor()
await rules.scrollIntoViewIfNeeded()
await rules.locator('[data-test=preview]').scrollIntoViewIfNeeded()
await shot(adm, 'k02-tier-change-preview')
await rules.getByRole('button', { name: 'Cancel' }).click()
// history and compare
const sla = adm.locator('[data-key="tasks.sla_days"]')
await sla.getByRole('button', { name: 'History' }).click()
await sla.locator('[data-test=history]').waitFor()
const boxes = sla.locator('[data-test=history] input[type=checkbox]')
await boxes.nth(0).check(); await boxes.nth(1).check()
await sla.locator('[data-test=compare]').scrollIntoViewIfNeeded()
await shot(adm, 'k03-history-compare-rollback')
// governed legal data
await adm.getByLabel('Area').selectOption('Regime and legal data')
await shot(adm, 'k04-governed-legal-data')
await adm.getByLabel('Area').selectOption('')
// export / import promotion
const io = adm.locator('[data-test=io]')
await io.getByRole('button', { name: 'Export JSON' }).click()
await io.getByRole('button', { name: 'Compare' }).click()
await io.locator('[data-test=import-result]').waitFor()
await io.locator('[data-test=import-result]').scrollIntoViewIfNeeded()
await shot(adm, 'k05-export-import-compare')

// providers: inline help and test connection (secret given as a reference)
await adm.getByLabel('Area').selectOption('Providers')
const em = adm.locator('[data-key="providers.email"]')
await em.locator('[data-test=provider-help] summary').click()
await em.getByRole('button', { name: 'Change' }).click()
await em.getByLabel('Provider on').check()
await em.getByLabel('SMTP host').fill('smtp.records.example')
await em.getByLabel('SMTP port').fill('587')
await em.getByLabel('SMTP user').fill('records')
await em.getByLabel('SMTP password').fill('env:RECORDS_SMTP_PASSWORD')
await em.getByLabel('From address', { exact: true }).fill('records@records.example')
await em.getByRole('button', { name: 'Test connection' }).click()
await em.locator('[data-test=provider-test]').waitFor()
await shot(adm, 'k08-providers-email-test')
await adm.getByLabel('Area').selectOption('')

// tenant administrator with the UAT banner
const ten = await session('admin.demo@records.example', desk)
await ten.goto(BASE + '/records/workspace/admin/settings')
await ten.locator('[data-key="tasks.sla_days"]').waitFor({ timeout: 30000 })
await ten.locator('[data-test=uat-banner] button').click().catch(() => {})
await shot(ten, 'k06-tenant-settings-uat-banner')
const phone = await session('platform_admin.demo@records.example', { width: 390, height: 844 })
await phone.goto(BASE + '/records/workspace/admin/settings')
await phone.locator('[data-key="tasks.sla_days"]').waitFor({ timeout: 30000 })
await shot(phone, 'k07-settings-mobile')
await browser.close()
