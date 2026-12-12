// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-040..SC-058: input template, uploads, upload errors, datasets, Indic names.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { newOrg, signedInContext, buildWorkbook, workforce, sheets, inspectXlsx, uploadFile, outDir } from './lib.js'

let o
const LOC = 'Mysuru unit'
const locRow = { location_name: LOC, state: 'Karnataka', city: 'Mysuru', zone: 'South', pin: '570001', establishment_types: 'shop;commercial', headcount: '3' }

test.beforeAll(async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  o = await newOrg(req, { who: 'data' })
})

async function open(browser) {
  const s = await signedInContext(browser, o.email)
  await s.page.goto('/records/workspace/data')
  return s
}

/** Upload through the Data page; returns the API response. */
async function uiUpload(page, file) {
  await page.locator('input[type=file]').setInputFiles(file)
  await page.locator("#r-up-consent").check()
  const [res] = await Promise.all([page.waitForResponse(r => r.url().includes('/datasets/upload')), page.getByRole('button', { name: 'Upload and check' }).click()])
  return res
}

const good = (periods = ['2026-08', '2026-09'], extra = {}) => ({ sheets: sheets({ Locations: [locRow] }, workforce({ location: LOC, periods, n: 3, prefix: 'MY' }), extra) })

async function expectRejected(page, res, problems) {
  expect(res.status()).toBe(422)
  const errors = page.getByRole('region', { name: 'Upload errors' })
  await expect(page.getByRole('heading', { name: /The file was not accepted/ })).toBeVisible()
  await expect(page.getByText('Nothing was imported')).toBeVisible()
  for (const [sheet, row, column, message] of problems) {
    const r = errors.getByRole('row').filter({ hasText: message })
    await expect(r.first(), message).toBeVisible()
    if (sheet) await expect(r.first().getByRole('cell').nth(0)).toHaveText(sheet)
    if (row) await expect(r.first().getByRole('cell').nth(1)).toHaveText(String(row))
    if (column) await expect(r.first().getByRole('cell').nth(2)).toHaveText(column)
  }
}

test('SC-040 the input template downloads from the Data page and opens with every input sheet', async ({ browser }) => {
  const { ctx, page } = await open(browser)
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: 'Download the Records input template' }).click()])
  expect(dl.suggestedFilename()).toBe('records-input-template.xlsx')
  const f = path.join(outDir, 'downloaded-template.xlsx')
  fs.mkdirSync(outDir, { recursive: true })
  await dl.saveAs(f)
  const book = inspectXlsx(f)
  for (const s of ['Locations', 'Employees', 'Monthly', 'Attendance', 'Events', 'Accidents', 'Maternity', 'Bonus', 'Notices', 'README']) expect(Object.keys(book.sheets)).toContain(s)
  await ctx.close()
})

test('SC-041 upload happy path: accepted with counts, opens the dataset, source hash kept', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const file = await buildWorkbook(api, 'mysuru-2026-08-09.xlsx', good())
  const res = await uiUpload(page, file)
  expect(res.status()).toBe(201)
  await expect(page.getByRole('heading', { name: 'mysuru-2026-08-09' })).toBeVisible()
  await expect(page.getByRole('list', { name: 'Periods in this dataset' })).toContainText('3 records')
  await expect(page.getByRole('region', { name: 'Employees table' })).toContainText('Synthetic Employee MY 1')
  const body = await res.json()
  expect(body.employee_count).toBe(3)
  expect(body.periods).toEqual(['2026-08', '2026-09'])
  expect(body.source_hash).toMatch(/^sha256:[0-9a-f]{64}$/)
  const loc = (await api.locations()).find(l => l.name === LOC)
  expect(loc.state).toBe('Karnataka')
  await ctx.close()
})

const ERRORS = [
  ['SC-042', 'an impossible date (31 Sep)', s => { s.sheets.Monthly[1].payment_date = '2026-09-31' }, [['Monthly', 3, 'payment_date', 'date must be YYYY-MM-DD']]],
  ['SC-043', 'a formula cell', s => { s.formulas = [{ sheet: 'Monthly', row: 2, col: 'gross', formula: '=SUM(AO2:AR2)' }] }, [['Monthly', 2, 'gross', 'formulas are not accepted; paste values only']]],
  ['SC-044', 'wrong sheet names', s => { s.rename_sheets = { Employees: 'Staff' } }, [['Staff', null, null, 'unknown sheet'], ['Employees', null, null, 'sheet Employees is required']]],
  ['SC-045', 'a duplicate employee', s => { s.sheets.Employees.push({ ...s.sheets.Employees[0], name: 'Copy of first' }) }, [['Employees', 5, 'employee_code', 'duplicate employee code (also on row 2)']]],
  ['SC-046', 'a missing required column', s => { s.drop_columns = { Monthly: ['net_paid'] } }, [['Monthly', 1, 'net_paid', 'required column is missing']]],
  ['SC-047', 'an unknown state', s => { s.sheets.Locations[0].state = 'Atlantis' }, [['Locations', 2, 'state', 'unknown state or union territory']]],
  ['SC-048', 'an unmasked Aadhaar number', s => { s.sheets.Employees[0].aadhaar_masked = '234567890123' }, [['Employees', 2, 'aadhaar_masked', 'mask']]],
]

for (const [id, what, mutate, problems] of ERRORS) {
  test(`${id} upload with ${what} is rejected with sheet, row and column; nothing is saved`, async ({ browser }) => {
    const { ctx, page, api } = await open(browser)
    const before = (await api.datasets()).length
    const spec = good(['2026-09'])
    mutate(spec)
    const file = await buildWorkbook(api, `${id}.xlsx`, spec)
    const res = await uiUpload(page, file)
    await expectRejected(page, res, problems)
    expect((await api.datasets()).length).toBe(before)
    await ctx.close()
  })
}

test('SC-049 a macro-enabled workbook is refused (vbaProject part, and .xlsm by name)', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const spec = good(['2026-09'])
  spec.vba = true
  const file = await buildWorkbook(api, 'SC-049-macro.xlsx', spec)
  const res = await uiUpload(page, file)
  await expectRejected(page, res, [[null, null, null, 'macro-enabled workbooks are not accepted']])
  // the page does not even offer .xlsm; the API refuses it by extension too
  const xlsm = path.join(outDir, 'SC-049.xlsm')
  fs.copyFileSync(await buildWorkbook(api, 'SC-049-plain.xlsx', good(['2026-09'])), xlsm)
  await page.locator('input[type=file]').setInputFiles(xlsm)
  await expect(page.getByText('Choose an .xlsx or .csv file.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Upload and check' })).toBeDisabled()
  const r = await uploadFile(api, xlsm)
  expect(r.status).toBe(422)
  expect(JSON.stringify(r.body)).toContain('macro-enabled workbooks are not accepted')
  await ctx.close()
})

test('SC-050 an oversized file (> 10 MB) is stopped in the page with the real limit; the API answers 413', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const spec = good(['2026-09'])
  spec.pad_bytes = 11 * 1024 * 1024
  const file = await buildWorkbook(api, 'SC-050-big.xlsx', spec)
  await page.locator('input[type=file]').setInputFiles(file)
  await expect(page.getByText('This file is larger than 10 MB, the upload limit.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Upload and check' })).toBeDisabled()
  const r = await uploadFile(api, file)
  expect(r.status).toBe(413)
  expect(r.body.code).toBe('too_large')
  await ctx.close()
})

test('SC-051 an unsupported file type is refused in the page and by the API (415)', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const f = path.join(outDir, 'payroll.pdf')
  fs.writeFileSync(f, '%PDF-1.4 synthetic')
  await page.locator('input[type=file]').setInputFiles(f)
  await expect(page.getByText('Choose an .xlsx or .csv file.')).toBeVisible()
  const r = await api.call('POST', '/datasets/upload', { multipart: { consent: 'true', notice_version: 'records-privacy-notice-2026-12-v1', file: { name: 'payroll.pdf', mimeType: 'application/pdf', buffer: fs.readFileSync(f) } } })
  expect(r.status).toBe(415)
  await ctx.close()
})

test('SC-052 corrected re-upload after an error is accepted', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const bad = good(['2026-09'])
  bad.sheets.Monthly[0].payment_date = '2026-02-30'
  bad.sheets.Locations[0].location_name = 'Hassan unit'
  for (const k of ['Employees', 'Monthly', 'Attendance']) for (const r of bad.sheets[k]) r.location_name = 'Hassan unit'
  let res = await uiUpload(page, await buildWorkbook(api, 'hassan-2026-09-with-error.xlsx', bad))
  await expectRejected(page, res, [['Monthly', 2, 'payment_date', 'date must be YYYY-MM-DD']])
  bad.sheets.Monthly[0].payment_date = '2026-10-07'
  res = await uiUpload(page, await buildWorkbook(api, 'hassan-2026-09.xlsx', bad))
  expect(res.status()).toBe(201)
  await expect(page.getByRole('heading', { name: 'hassan-2026-09' })).toBeVisible()
  await expect(page.getByRole('heading', { name: /The file was not accepted/ })).toHaveCount(0)
  await ctx.close()
})

test('SC-053 optional sheets: Accidents, Maternity, Bonus and Notices are imported', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const spec = good(['2026-09'])
  const loc2 = 'Mandya unit'
  spec.sheets.Locations.push({ ...locRow, location_name: loc2, city: 'Mandya' })
  Object.assign(spec.sheets, sheets(spec.sheets, workforce({ location: loc2, periods: ['2026-09'], n: 1, prefix: 'MD' })))
  spec.sheets.Accidents = [{ employee_code: 'MD001', location_name: loc2, period: '2026-09', date: '2026-09-12', time: '10:45', place: 'Store room', cause: 'Slipped on a wet floor (synthetic)', nature: 'Sprain' }]
  spec.sheets.Maternity = [{ employee_code: 'MD001', location_name: loc2, period: '2026-09', notice_date: '2026-09-10' }]
  spec.sheets.Bonus = [{ employee_code: 'MD001', location_name: loc2, period: '2026-09', accounting_year: '2025-26', percentage: '8.33', amount: '12000.00' }]
  spec.sheets.Notices = [{ location_name: loc2, hours_of_work: '09:00 to 18:00', weekly_holiday: 'Sunday', sphere: 'State' }]
  const res = await uiUpload(page, await buildWorkbook(api, 'mandya-optional-sheets.xlsx', spec))
  expect(res.status(), await res.text()).toBe(201)
  const ds = (await api.get('/datasets/' + (await res.json()).id)).body
  const m = ds.months.find(x => x.employee_code === 'MD001')
  expect(JSON.stringify(m)).toContain('Slipped on a wet floor')
  expect(m.bonus?.accounting_year).toBe('2025-26')
  expect(JSON.stringify(m)).toContain('2026-09-10')
  const mandya = (await api.locations()).find(l => l.name === loc2)
  const nd = (await api.get(`/locations/${mandya.id}/notice-data`)).body
  expect(nd.data.fields.hours_of_work).toBe('09:00 to 18:00')
  await ctx.close()
})

test('SC-054 dataset list and detail: table, tabs, search, location filter and period counts', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  await api.post('/datasets/sample', { template: 'demo' })
  await page.reload()
  const table = page.getByRole('region', { name: 'Datasets table' })
  const demoRow = table.getByRole('row', { name: /Karma Demo Manufacturing/ })
  await expect(demoRow).toContainText('Synthetic demo data')
  await expect(demoRow).toContainText('28')
  await demoRow.getByRole('link', { name: 'Open' }).click()
  await expect(page).toHaveURL(/\?dataset=ds_/)
  await expect(page.getByRole('list', { name: 'Periods in this dataset' }).getByRole('listitem')).toHaveCount(4)
  await page.getByLabel('Search employees').fill('KD013')
  await expect(page.getByRole('status').filter({ hasText: /employees match/ })).toHaveText(/^1 employees match/)
  await page.getByLabel('Search employees').fill('')
  await page.getByLabel('Filter by location').selectOption({ label: 'Pune plant' })
  const rows = page.getByRole('region', { name: 'Employees table' }).locator('tbody tr')
  for (const t of await rows.allInnerTexts()) expect(t).toContain('Pune plant')
  await page.getByRole('tab', { name: 'Months by period' }).click()
  await page.getByLabel('Wage period').selectOption({ label: 'Aug 2026' })
  await expect(page.getByRole('region', { name: 'Month records table' })).toContainText('Pune plant')
  await ctx.close()
})

test('SC-055 Kannada, Tamil, Hindi, Bengali and Telugu names are kept exactly and searchable', async ({ browser }) => {
  const { ctx, page, api } = await open(browser)
  const names = ['ರವಿ ಕುಮಾರ್', 'முருகன் செல்வம்', 'सीता देवी', 'অনিতা দাস', 'లక్ష్మి రెడ్డి']
  const loc3 = 'Hosur unit'
  const spec = { sheets: sheets({ Locations: [{ ...locRow, location_name: loc3, state: 'Tamil Nadu', city: 'Hosur' }] }, workforce({ location: loc3, periods: ['2026-09'], n: 5, prefix: 'IN', names })) }
  const res = await uiUpload(page, await buildWorkbook(api, 'hosur-indic-names.xlsx', spec))
  expect(res.status()).toBe(201)
  const t = page.getByRole('region', { name: 'Employees table' })
  for (const n of names) await expect(t.getByText(n, { exact: true })).toBeVisible()
  await page.getByLabel('Search employees').fill('सीता')
  await expect(t.locator('tbody tr')).toHaveCount(1)
  const ds = (await api.get('/datasets/' + (await res.json()).id)).body
  expect(ds.employees.map(e => e.name)).toEqual(names)
  await ctx.close()
})

test('SC-056 blank is not zero: an omitted earning stays absent, never 0.00', async ({ browser }) => {
  const { ctx, api } = await open(browser)
  const spec = good(['2026-09'])
  for (const r of spec.sheets.Monthly) { delete r.earn_conveyance; r.gross = (Number(r.gross) - 1600).toFixed(2); r.net_paid = (Number(r.net_paid) - 1600).toFixed(2) }
  spec.sheets.Locations[0].location_name = 'Udupi unit'
  for (const k of ['Employees', 'Monthly', 'Attendance']) for (const r of spec.sheets[k]) r.location_name = 'Udupi unit'
  const r = await uploadFile(api, await buildWorkbook(api, 'udupi-blank.xlsx', spec))
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  const ds = (await api.get('/datasets/' + r.body.id)).body
  for (const m of ds.months) {
    expect(m.earnings.conveyance).toBeUndefined()
    expect(m.earnings.basic).toMatch(/^\d+\.\d\d$/)
  }
  await ctx.close()
})

test('SC-057 a CSV in the Monthly layout is accepted for existing employees and locations', async ({ browser }) => {
  const { ctx, api } = await open(browser)
  const first = await uploadFile(api, await buildWorkbook(api, 'coorg-base.xlsx', (() => { const s = good(['2026-08']); s.sheets.Locations[0].location_name = 'Coorg unit'; for (const k of ['Employees', 'Monthly', 'Attendance']) for (const r of s.sheets[k]) r.location_name = 'Coorg unit'; return s })()))
  expect(first.status, JSON.stringify(first.body)).toBe(201)
  const w = workforce({ location: 'Coorg unit', periods: ['2026-09'], n: 3, prefix: 'MY' }).Monthly
  const cols = ['employee_code', 'location_name', 'period', 'earn_basic', 'earn_da', 'earn_hra', 'earn_conveyance', 'deduct_pf', 'deduct_pt', 'gross', 'total_deductions', 'net_paid']
  const csv = [cols.join(','), ...w.map(r => cols.map(c => r[c] ?? '').join(','))].join('\n')
  const r = await api.call('POST', '/datasets/upload', { multipart: { consent: 'true', notice_version: 'records-privacy-notice-2026-12-v1', file: { name: 'coorg-2026-09.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) } } })
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  expect(r.body.periods).toEqual(['2026-09'])
  expect(r.body.employee_count).toBe(3)
  // an unknown location in the CSV is refused with its row
  const bad = csv.replaceAll('Coorg unit', 'Nowhere unit')
  const r2 = await api.call('POST', '/datasets/upload', { multipart: { consent: 'true', notice_version: 'records-privacy-notice-2026-12-v1', file: { name: 'nowhere.csv', mimeType: 'text/csv', buffer: Buffer.from(bad) } } })
  expect(r2.status).toBe(422)
  expect(r2.body.errors[0]).toMatchObject({ sheet: 'Monthly', row: 2, column: 'location_name' })
  await ctx.close()
})
