// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// AI screens (D-026) on a private synthetic stack (API 8107, Vite 5207) with real model servers.
import { chromium } from '@playwright/test'
import { writeFileSync, mkdtempSync } from 'node:fs'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
const BASE = 'http://127.0.0.1:5207'
const OUT = process.argv[2]
const SCAN = process.argv[3]
const LONG = 600000
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] })
async function session(email, vp = { width: 1440, height: 900 }) {
  const ctx = await browser.newContext({ viewport: vp })
  const p = await ctx.newPage()
  p.setDefaultTimeout(LONG)
  await p.goto(BASE + '/records/sign-in')
  await p.getByLabel('Email', { exact: true }).fill(email)
  await p.getByLabel('Password', { exact: true }).fill('demo-password-2026')
  await p.getByRole('button', { name: 'Sign in' }).click()
  await p.waitForURL(/\/(myspace|records\/workspace)/)
  return p
}
const shot = async (p, name) => { await p.waitForTimeout(800); await p.screenshot({ path: `${OUT}/${name}.png`, fullPage: false }) }
const step = async (name, fn) => { try { await fn() } catch (e) { console.error(name + ': ' + e.message) } }

const adm = await session('admin.demo@records.example')

await step('assistant', async () => {
  await adm.goto(BASE + '/myspace/records')
  await adm.locator('textarea#ms-ask').fill('What happens when a stop-run rule fails?')
  await adm.locator('textarea#ms-ask').press('Enter')
  await adm.locator('[data-test=ai-answer]').last().waitFor()
  await adm.locator('[data-test=ai-answer]').last().scrollIntoViewIfNeeded()
  await shot(adm, 'ai01-myspace-answer-cited')
  await adm.locator('textarea#ms-ask').fill('Write a poem about the monsoon.')
  await adm.locator('textarea#ms-ask').press('Enter')
  await adm.locator('[data-test=ai-answer]').nth(1).waitFor()
  await adm.locator('[data-test=ai-answer]').nth(1).scrollIntoViewIfNeeded()
  await shot(adm, 'ai02-myspace-out-of-scope-refused')
})

await step('mapping', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'ai-shot-'))
  const csv = join(dir, 'client-payroll.csv')
  writeFileSync(csv, 'Emp No,Employee Name,Branch,Salary Month,Mool Vetan Rs,Makan Bhada Bhatta,Take Home Pay\nE001,Asha Rao,Bengaluru HQ,2026-08,12000,4800,15960\nE002,Ravi K,Bengaluru HQ,2026-08,13300,5320,17630\n')
  await adm.goto(BASE + '/records/workspace/runs/new/mapping')
  await adm.locator('input[type=file]').first().setInputFiles(csv)
  await adm.locator('[data-test=ai-suggestion]').first().waitFor()
  await adm.locator('[data-test=ai-suggestion]').first().scrollIntoViewIfNeeded()
  await shot(adm, 'ai03-mapping-ai-suggestion')
})

await step('classification', async () => {
  await adm.goto(BASE + '/records/workspace/runs/new/facts?tab=classification')
  const row = adm.locator('tr[data-key="other_allowance"]')
  await row.getByRole('button', { name: /Decide|Change/ }).click()
  await adm.getByLabel('Component name in your payroll').fill('Makan Bhada Bhatta')
  await adm.locator('[data-test=ai-classify-btn]').click()
  await adm.locator('[data-test=ai-classify-result]').waitFor()
  await adm.locator('[data-test=ai-classify-result]').scrollIntoViewIfNeeded()
  await shot(adm, 'ai04-allowance-classification-suggestion')
})

await step('scan', async () => {
  await adm.goto(BASE + '/records/workspace/data')
  await adm.locator('[data-test=ai-scan] input[type=file]').setInputFiles(SCAN)
  await adm.locator('[data-test=ai-scan-label]').waitFor()
  await adm.locator('[data-test=ai-scan]').scrollIntoViewIfNeeded()
  await shot(adm, 'ai05-scan-read-needs-confirmation')
})

await step('providers', async () => {
  const pa = await session('platform_admin.demo@records.example')
  await pa.goto(BASE + '/records/workspace/admin/settings')
  await pa.getByLabel('Area').selectOption('Providers')
  const ai = pa.locator('[data-key="providers.ai"]')
  await ai.scrollIntoViewIfNeeded()
  await ai.getByRole('button', { name: 'Change' }).click()
  await shot(pa, 'ai06-provider-ai-settings-help')
  await pa.getByLabel('Area').selectOption('AI assistance')
  await shot(pa, 'ai07-ai-settings-rate-limits-org-switch')
})
await browser.close()
