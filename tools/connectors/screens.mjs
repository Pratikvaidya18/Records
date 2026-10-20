// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Integrations screens on a private synthetic stack (API 8109, Vite 5209).
// Usage: node screens.mjs <out-dir> <data-dir>
import { chromium } from '@playwright/test'
import { createHash } from 'node:crypto'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
const BASE = 'http://127.0.0.1:5209'
const [OUT, DATA] = process.argv.slice(2)
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'], executablePath: process.env.CHROME_PATH || undefined })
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
const shot = async (p, name) => { await p.waitForTimeout(900); await p.screenshot({ path: `${OUT}/${name}.png`, fullPage: false }) }
const desk = { width: 1440, height: 900 }

const adm = await session('admin.demo@records.example', desk)
const me = await adm.evaluate(async () => (await fetch('/api/v2/me')).json())
const org = me.org.id
const tag = createHash('sha256').update('records-connector-env:' + org).digest('hex').slice(0, 8).toUpperCase()
const drop = join(DATA, 'v2', 'connector-drop', tag, 'hr')
mkdirSync(drop, { recursive: true })
writeFileSync(join(drop, 'employees_2026-09.csv'), 'employee_code,name,location_name,gender,doj\nSYN901,Synthetic Employee One,Bengaluru HQ office,F,2024-04-01\nSYN902,Synthetic Employee Two,Bengaluru HQ office,M,2024-05-01\n')
writeFileSync(join(drop, 'employees_2026-09.csv.count'), '2')
writeFileSync(join(drop, 'payroll_2026-09.csv'), 'employee_code,location_name,period,earn_basic,gross,total_deductions,net_paid,days_worked\nSYN901,Bengaluru HQ office,2026-09,15000.00,20000.00,1800.00,18200.00,26\nSYN902,Bengaluru HQ office,2026-09,16000.00,21000.00,1900.00,19100.00,25\n')
await call(adm, 'PUT', '/connectors/drop_folder/config', { name: 'Synthetic payroll drop', settings: { folder: 'hr' }, scopes: ['employees', 'payroll'], schedule: 'daily' })
const pa = await session('platform_admin.demo@records.example', desk)
await call(pa, 'PUT', `/modules/platform_inspections/subscriptions/${org}`, { subscribed: true, plan: 'Synthetic experience plan' })
await call(pa, 'PUT', `/modules/wages_restructuring/subscriptions/${org}`, { subscribed: true, plan: 'Synthetic wages plan' })

await adm.goto(BASE + '/records/workspace/integrations')
await adm.locator('[data-test=int-item-drop_folder]').click()
await adm.locator('[data-test=int-sync]').click()
await adm.locator('[data-test=int-sync-result]').waitFor({ timeout: 30000 })
await shot(adm, 'i01-integrations-drop-folder-synced')
await adm.locator('[data-test=int-history]').scrollIntoViewIfNeeded()
await shot(adm, 'i02-sync-history')
await adm.locator('[data-test=int-item-keka]').click()
await adm.locator('[data-test=int-endpoints]').waitFor()
await shot(adm, 'i03-keka-shell-endpoints')
await adm.locator('[data-test=int-item-payroll_challans]').click()
await adm.locator('[data-test=module-prompt-challan]').waitFor()
await shot(adm, 'i04-challans-subscribe-prompt')
await adm.goto(BASE + '/records/workspace')
await adm.locator('[data-test=module-cards]').scrollIntoViewIfNeeded()
await adm.locator('[data-test=module-card-platform_inspections]').waitFor()
await shot(adm, 'i05-home-module-cards')
await adm.goto(BASE + '/records/workspace/returns')
await adm.locator('[data-test=module-prompt-challan]').waitFor()
await shot(adm, 'i06-returns-challan-prompt')
await adm.goto(BASE + '/records/workspace/inspection-packs/new')
await adm.locator('[data-test=module-prompt-inspection]').waitFor()
await shot(adm, 'i07-inspection-pack-open-module')
await adm.goto(BASE + '/myspace/records')
await adm.locator('#ms-ask').fill('file PF challan')
await adm.locator('#ms-ask').press('Enter')
await adm.locator('[data-test=chat-module-challan]').last().waitFor({ timeout: 20000 })
await adm.locator('[data-test=chat-module-challan]').last().evaluate(el => el.scrollIntoView({ block: 'center' }))
await shot(adm, 'i08-myspace-file-pf-challan')
// Wage restructuring: propose (admin), review against the 50% test, approve and apply (reviewer).
await adm.goto(BASE + '/records/workspace/integrations/wages')
await adm.locator('[data-test=wr-send]').click()
await adm.locator('[data-test=wr-test]').waitFor({ timeout: 30000 })
await shot(adm, 'i10-wages-proposal-received')
await adm.locator('[data-test=wr-test]').scrollIntoViewIfNeeded()
await shot(adm, 'i11-wages-50pct-test-pf-esi')
const rev = await session('reviewer.demo@records.example', desk)
await rev.goto(BASE + '/records/workspace/integrations/wages')
await rev.locator('[data-test^=wr-open-]').first().click()
await rev.locator('[data-test=wr-approve]').click()
await rev.locator('[data-test=wr-apply]').waitFor()
await rev.locator('[data-test=wr-apply]').click()
await rev.locator('[data-test=wr-dataset-link]').waitFor({ timeout: 30000 })
await rev.locator('[data-test=wr-detail]').scrollIntoViewIfNeeded()
await shot(rev, 'i12-wages-applied-new-version')
const phone = await session('admin.demo@records.example', { width: 390, height: 844 })
await phone.goto(BASE + '/records/workspace/integrations')
await phone.locator('[data-test=int-item-drop_folder]').waitFor()
await shot(phone, 'i09-integrations-phone')
await browser.close()
