// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Contractor compliance screens on a private synthetic stack (API 8106, Vite 5206):
// the principal employer's dashboard and drill-down, and the invited contractor
// user's portal. Every name, number and file is synthetic.
import { chromium } from '@playwright/test'
const BASE = 'http://127.0.0.1:5206'
const OUT = process.argv[2]
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'], executablePath: process.env.RECORDS_E2E_CHROMIUM || undefined })
async function session(email, vp, password = 'demo-password-2026') {
  const ctx = await browser.newContext({ viewport: vp })
  const p = await ctx.newPage()
  await p.goto(BASE + '/records/sign-in')
  await p.getByLabel('Email', { exact: true }).fill(email)
  await p.getByLabel('Password', { exact: true }).fill(password)
  await p.getByRole('button', { name: 'Sign in' }).click()
  await p.waitForURL(/\/(myspace|records\/workspace)/)
  return p
}
const call = (p, method, path, body) => p.evaluate(async ([m, u, b]) => {
  const me = await (await fetch('/api/v2/me')).json()
  const r = await fetch('/api/v2' + u, { method: m, headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': me.csrf }, body: b ? JSON.stringify(b) : undefined })
  return r.json()
}, [method, path, body])
const upload = (p, contract, fields) => p.evaluate(async ([c, f]) => {
  const me = await (await fetch('/api/v2/me')).json()
  const fd = new FormData()
  fd.append('file', new Blob(['%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n'], { type: 'application/pdf' }), f.item_key + '-synthetic.pdf')
  for (const [k, v] of Object.entries(f)) fd.append(k, v)
  const r = await fetch('/api/v2/cc/contracts/' + c + '/documents', { method: 'POST', headers: { 'X-CSRF-Token': me.csrf }, body: fd })
  return r.status
}, [contract, fields])
const shot = async (p, name) => { await p.waitForTimeout(900); await p.screenshot({ path: `${OUT}/${name}.png`, fullPage: false }) }
const desk = { width: 1440, height: 900 }
const phone = { width: 390, height: 844 }

const adm = await session('contractor.demo@records.example', desk)
const cs = (await call(adm, 'GET', '/contracts?period=2026-09')).items
const chakan = cs.find(c => c.location_name === 'Chakan client site').id
const other = cs.find(c => c.id !== chakan).id
await call(adm, 'POST', '/cc/contracts/' + chakan + '/invite', { name: 'Sunil Sub-contract Accounts (synthetic)', email: 'sub.accounts@records.example', initial_password: 'demo-password-2026' })
await upload(adm, chakan, { period: '2026-09', item_key: 'clra_licence', valid_from: '2026-04-01', valid_to: '2026-11-10', headcount: '40', reference: 'SYN-MH-CLRA-1101' })
await upload(adm, chakan, { period: '2026-09', item_key: 'insurance_policy', valid_from: '2026-04-01', valid_to: '2027-03-31', reference: 'SYN-EC-POL-77' })
await upload(adm, other, { period: '2026-09', item_key: 'clra_licence', valid_from: '2025-10-01', valid_to: '2026-09-20', reference: 'SYN-TN-CLRA-2202' })
await upload(adm, other, { period: '2026-09', item_key: 'wage_proof', amount: '64000.00', paid_on: '2026-10-09', reference: 'SYN-UTR-2' })

const cu = await session('sub.accounts@records.example', desk)
await upload(cu, chakan, { period: '2026-09', item_key: 'wage_proof', amount: '90000.00', paid_on: '2026-10-06', reference: 'SYN-UTR-1' })

const pe = await session('pe.demo@records.example', desk)
await pe.goto(BASE + '/records/workspace/contractor-compliance?period=2026-09')
await pe.locator('[data-test=cc-contracts]').waitFor({ timeout: 30000 })
await shot(pe, 'y01-pe-dashboard')
await pe.goto(BASE + '/records/workspace/contractor-compliance/' + chakan + '?period=2026-09')
await pe.locator('[data-test=cd-items]').waitFor({ timeout: 30000 })
await shot(pe, 'y02-pe-contract-drilldown')
await pe.locator('[data-test=cd-docs]').scrollIntoViewIfNeeded()
await shot(pe, 'y03-pe-documents-review')

await adm.goto(BASE + '/records/workspace/contractor-compliance?period=2026-09')
await adm.locator('[data-test=cc-contracts]').waitFor({ timeout: 30000 })
await shot(adm, 'y04-contractor-admin-all-sites')

await cu.goto(BASE + '/records/workspace/contractor-portal')
await cu.locator('[data-test=cp-form]').waitFor({ timeout: 30000 })
await shot(cu, 'y05-invited-user-portal')
const cuPhone = await session('sub.accounts@records.example', phone)
await cuPhone.goto(BASE + '/records/workspace/contractor-portal')
await cuPhone.locator('[data-test=cp-form]').waitFor({ timeout: 30000 })
await shot(cuPhone, 'y06-portal-phone')
// one principal-employer account across contractor tenants: link code, consent, view
const co = await session('admin.demo@records.example', desk)
const code = (await call(co, 'POST', '/cc/pe/link-codes')).code
await call(adm, 'POST', '/cc/links', { code, contract_ids: [chakan, other] })
await co.goto(BASE + '/records/workspace/contractors-linked')
await co.locator('[data-test=pe-contractors]').waitFor({ timeout: 30000 })
await shot(co, 'y07-pe-across-tenants')
await adm.goto(BASE + '/records/workspace/contractor-portal')
await adm.locator('[data-test=cp-form]').waitFor({ timeout: 30000 })
await adm.getByLabel('Item').selectOption('pf_challan')
await adm.locator('[data-test=cp-stat-note]').scrollIntoViewIfNeeded()
await shot(adm, 'y08-portal-pf-from-ecr-and-sharing')
await browser.close()
