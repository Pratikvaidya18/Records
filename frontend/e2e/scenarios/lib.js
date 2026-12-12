// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Shared helpers for the QA scenario suites (frontend/e2e/scenarios/*.spec.js).
// Each suite registers its own organisations with runTag emails, so suites are
// independent of each other and of product-journey.spec.js. The seeded demo
// personas (docs/project/PRODUCT_WALKTHROUGH.md) are only ever read.
// Scenario ids (SC-xxx) refer to docs/project/SCENARIO_MATRIX.md.
import { expect, test } from '@playwright/test'
import { execFileSync, spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import fs from 'node:fs'
import zlib from 'node:zlib'
import crypto from 'node:crypto'
import net from 'node:net'
import { runTag } from '../helpers.js'

export { runTag }
export const here = path.dirname(fileURLToPath(import.meta.url))
export const PASSWORD = 'demo-password-2026'
export const outDir = process.env.RECORDS_E2E_ARTIFACTS || path.join(here, '..', '..', 'test-results', 'scenarios')

let seq = 0
/** A unique synthetic email for this run. */
export function email(prefix) {
  seq += 1
  return `${prefix}.${runTag}.${process.pid.toString(36)}${seq}@example.test`
}

// ---------------------------------------------------------------------------
// API client over a Playwright APIRequestContext. context.request shares the
// cookie jar with the browser context, so signing in here signs the page in.
// ---------------------------------------------------------------------------
export class Api {
  constructor(req) { this.req = req; this.csrf = '' }

  async call(method, p, opts = {}) {
    const headers = { Accept: 'application/json', ...(opts.headers || {}) }
    if (method !== 'GET' && this.csrf && !opts.noCsrf) headers['X-CSRF-Token'] = this.csrf
    const res = await this.req.fetch('/api/v2' + p, { method, headers, data: opts.data, multipart: opts.multipart, failOnStatusCode: false, timeout: opts.timeout || 120_000 })
    const ct = res.headers()['content-type'] || ''
    let body = null
    if (res.status() !== 204) body = ct.includes('json') ? await res.json().catch(() => null) : await res.body()
    if (body && typeof body === 'object' && !Buffer.isBuffer(body) && body.csrf) this.csrf = body.csrf
    return { status: res.status(), body, headers: res.headers() }
  }
  get(p, o) { return this.call('GET', p, o) }
  post(p, data, o = {}) { return this.call('POST', p, { ...o, data }) }
  put(p, data, o = {}) { return this.call('PUT', p, { ...o, data }) }
  patch(p, data, o = {}) { return this.call('PATCH', p, { ...o, data }) }
  del(p, o) { return this.call('DELETE', p, o) }

  /** Call and assert the status; returns the body. */
  async ok(method, p, data, status) {
    const r = await this.call(method, p, { data })
    expect(r.status, `${method} ${p} → ${r.status} ${JSON.stringify(r.body)?.slice(0, 300)}`).toBe(status || (method === 'POST' ? r.status : 200))
    return r.body
  }

  async login(emailAddr, password = PASSWORD) {
    const r = await this.post('/auth/login', { email: emailAddr, password })
    expect(r.status, `login ${emailAddr}: ${JSON.stringify(r.body)}`).toBe(200)
    return r.body
  }
  async me() { const r = await this.get('/me'); return r.status === 200 ? r.body : null }
  async locations() { return (await this.get('/locations')).body.locations }
  async datasets() { return (await this.get('/datasets')).body.datasets }
}

/** Register a new organisation (and its admin) through the API. */
export async function newOrg(req, { kind = 'company', name = 'QA Scenario Org', who = 'admin', demo = false, plan = '' } = {}) {
  const api = new Api(req)
  const addr = email(who)
  const r = await api.post('/auth/register', { name: `QA ${who} (synthetic)`, email: addr, password: PASSWORD, org_name: `${name} ${runTag}`, org_kind: kind, consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  const out = { api, email: addr, org: r.body.org, user: r.body.user }
  if (demo) out.dataset = (await api.post('/datasets/sample', { template: 'demo' })).body
  if (plan) await buy(api, plan)
  return out
}

/** TEST MODE checkout for a plan. */
export async function buy(api, plan, months = 1) {
  const r = await api.post('/checkout', { plan_id: plan, tier: plan, months })
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  return r.body
}

/** Add a member of the caller's organisation (admin only). */
export async function addMember(api, role, { locationIds = [], who = role } = {}) {
  const addr = email(who.replace(/_/g, ''))
  const r = await api.post('/members', { email: addr, name: `QA ${role} (synthetic)`, role, location_ids: locationIds, initial_password: PASSWORD })
  expect(r.status, JSON.stringify(r.body)).toBe(201)
  return addr
}

/** A fresh browser context signed in as `addr` (cookies set through the API). */
export async function signedInContext(browser, addr, opts = {}) {
  const ctx = await browser.newContext(opts)
  const api = new Api(ctx.request)
  await api.login(addr)
  return { ctx, api, page: await ctx.newPage() }
}

/** Sign in through the real form. */
export async function uiSignIn(page, addr, password = PASSWORD) {
  await page.goto('/records/sign-in')
  await page.getByLabel('Email', { exact: true }).fill(addr)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/(myspace|records\/(workspace|onboarding))/)
}

export const TERMINAL = new Set(['done', 'partial', 'failed'])

/** Poll a bundle (or notices pack) until it reaches a terminal status. */
export async function waitJob(api, p, timeout = 300_000) {
  const t0 = Date.now()
  for (;;) {
    const r = await api.get(p)
    expect(r.status, JSON.stringify(r.body)?.slice(0, 200)).toBe(200)
    if (TERMINAL.has(r.body.status)) return r.body
    if (Date.now() - t0 > timeout) throw new Error(`timed out waiting for ${p} (status ${r.body.status})`)
    await new Promise(res => setTimeout(res, 750))
  }
}

/** Create a bundle through the API and wait for it. */
export async function makeBundle(api, request, timeout) {
  const r = await api.post('/bundles', request)
  expect(r.status, JSON.stringify(r.body)).toBe(202)
  return waitJob(api, '/bundles/' + r.body.id, timeout)
}

// ---------------------------------------------------------------------------
// ZIP reading (no dependency): central directory + inflateRaw.
// ---------------------------------------------------------------------------
export function readZip(buf) {
  let eocd = -1
  for (let i = buf.length - 22; i >= Math.max(0, buf.length - 65557); i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break }
  }
  if (eocd < 0) throw new Error('not a zip: no end of central directory')
  const count = buf.readUInt16LE(eocd + 10)
  let off = buf.readUInt32LE(eocd + 16)
  const files = new Map()
  for (let n = 0; n < count; n++) {
    if (buf.readUInt32LE(off) !== 0x02014b50) throw new Error('bad central directory entry')
    const method = buf.readUInt16LE(off + 10)
    const csize = buf.readUInt32LE(off + 20)
    const nameLen = buf.readUInt16LE(off + 28), extraLen = buf.readUInt16LE(off + 30), commentLen = buf.readUInt16LE(off + 32)
    const local = buf.readUInt32LE(off + 42)
    const name = buf.subarray(off + 46, off + 46 + nameLen).toString('utf8')
    const lNameLen = buf.readUInt16LE(local + 26), lExtraLen = buf.readUInt16LE(local + 28)
    const start = local + 30 + lNameLen + lExtraLen
    const raw = buf.subarray(start, start + csize)
    files.set(name, method === 0 ? Buffer.from(raw) : method === 8 ? zlib.inflateRawSync(raw) : null)
    off += 46 + nameLen + extraLen + commentLen
  }
  return files
}

/** Minimal CSV parser (quoted fields, commas, CRLF). */
export function parseCsv(text) {
  const rows = []
  let row = [], cell = '', q = false
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (q) {
      if (c === '"' && text[i + 1] === '"') { cell += '"'; i++ } else if (c === '"') q = false; else cell += c
    } else if (c === '"') q = true
    else if (c === ',') { row.push(cell); cell = '' } else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++
      row.push(cell); rows.push(row); row = []; cell = ''
    } else cell += c
  }
  if (cell || row.length) { row.push(cell); rows.push(row) }
  return rows.filter(r => r.length > 1 || r[0] !== '')
}

/** Independent XLSX check with openpyxl (python3 -I): sheet names and row counts. */
export function inspectXlsx(file) {
  const out = execFileSync('python3', ['-I', path.join(here, 'xlsx_tool.py'), 'inspect', file], { encoding: 'utf-8' })
  return JSON.parse(out)
}

// ---------------------------------------------------------------------------
// Workbooks in the Records input template, built with openpyxl from the
// template the API serves (GET /templates/input.xlsx).
// ---------------------------------------------------------------------------
let templateCache = null
export async function inputTemplate(api) {
  if (templateCache) return templateCache
  const r = await api.get('/templates/input.xlsx')
  expect(r.status).toBe(200)
  fs.mkdirSync(outDir, { recursive: true })
  templateCache = path.join(outDir, `input-template-${runTag}.xlsx`)
  fs.writeFileSync(templateCache, r.body)
  return templateCache
}

/**
 * Build a workbook. spec: {sheets:{Name:[{col:value}]}, drop_sheets, rename_sheets:{old:new},
 * drop_columns:{Sheet:[col]}, formulas:[{sheet,row,col,formula}], vba:bool, pad_bytes:n}
 * Rows are written by header name; data rows of every input sheet are cleared first.
 */
export async function buildWorkbook(api, name, spec) {
  const template = await inputTemplate(api)
  fs.mkdirSync(outDir, { recursive: true })
  const out = path.join(outDir, name)
  execFileSync('python3', ['-I', path.join(here, 'xlsx_tool.py'), 'build', template, out], { input: JSON.stringify(spec), encoding: 'utf-8', maxBuffer: 64 << 20 })
  return out
}

const daysIn = p => new Date(Number(p.slice(0, 4)), Number(p.slice(5, 7)), 0).getDate()
const money = n => (Math.round(n * 100) / 100).toFixed(2)

/**
 * Synthetic employees with reconciling figures for one location and one or
 * more periods: gross = Σ earnings, total deductions = Σ deductions,
 * net = gross − deductions, attendance codes add up to days worked.
 */
export function workforce({ location, periods, n = 3, prefix = 'QA', names = [], skill = 'skilled', basic = 16000, da = 4000, gender = 'F', doj = '2024-04-01' }) {
  const Employees = [], Monthly = [], Attendance = []
  for (let i = 0; i < n; i++) {
    const code = `${prefix}${String(i + 1).padStart(3, '0')}`
    Employees.push({
      employee_code: code, name: names[i] || `Synthetic Employee ${prefix} ${i + 1}`, location_name: location, father_or_spouse: 'Synthetic Parent',
      gender: i % 2 ? 'M' : gender, dob: '1994-05-1' + (i % 9), doj, designation: 'Associate', department: 'Operations', skill_category: skill,
      nature: 'permanent', engaged_via: 'direct', uan: String(100900000000 + i + 1 + prefix.length * 1000), esi_no: String(3100000000 + i + 1),
    })
    for (const period of periods) {
      const days = daysIn(period)
      const codes = []
      let wo = 0
      for (let d = 1; d <= days; d++) {
        const dow = new Date(Number(period.slice(0, 4)), Number(period.slice(5, 7)) - 1, d).getDay()
        if (dow === 0) { codes.push('WO'); wo++ } else codes.push('P')
      }
      const b = basic + i * 100, hra = Math.round(b * 0.4), conv = 1600
      const gross = b + da + hra + conv
      const pf = Math.round(Math.min(b + da, 15000) * 0.12)
      const pt = gross > 25000 ? 200 : 0
      const ded = pf + pt
      Monthly.push({
        employee_code: code, location_name: location, period, rate_of_wages: money(b + da), rate_basis: 'monthly', days_payable: String(days),
        days_worked: String(days - wo), weekly_offs: String(wo), holidays: '0', ot_hours: '0',
        earn_basic: money(b), earn_da: money(da), earn_hra: money(hra), earn_conveyance: money(conv),
        deduct_pf: money(pf), deduct_esi: '0.00', deduct_pt: money(pt),
        gross: money(gross), total_deductions: money(ded), net_paid: money(gross - ded),
        payment_date: nextMonthDay(period, 7), payment_mode: 'bank_transfer',
      })
      const att = { employee_code: code, location_name: location, period }
      codes.forEach((c, k) => { att['d' + (k + 1)] = c })
      Attendance.push(att)
    }
  }
  return { Employees, Monthly, Attendance }
}

function nextMonthDay(period, day) {
  let y = Number(period.slice(0, 4)), m = Number(period.slice(5, 7)) + 1
  if (m > 12) { m = 1; y++ }
  return `${y}-${String(m).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}

/** Merge several workforce() results and location rows into one sheets object. */
export function sheets(...parts) {
  const out = {}
  for (const p of parts) for (const [k, rows] of Object.entries(p)) (out[k] ||= []).push(...rows)
  return out
}

/** Upload a workbook through the API (multipart). */
export async function uploadFile(api, file) {
  return api.call('POST', '/datasets/upload', { multipart: { consent: 'true', notice_version: 'records-privacy-notice-2026-12-v1', file: { name: path.basename(file), mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: fs.readFileSync(file) } } })
}

// ---------------------------------------------------------------------------
// Layout and evidence
// ---------------------------------------------------------------------------
/** The page must not scroll horizontally (scrollWidth within the viewport). */
export async function expectNoHorizontalScroll(page, label = '') {
  const m = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth, bw: document.body.scrollWidth }))
  expect(Math.max(m.sw, m.bw), `horizontal overflow on ${label || page.url()}: ${JSON.stringify(m)}`).toBeLessThanOrEqual(m.cw + 1)
}

/** Append a JSON line to a results file under the scenario artifacts. */
export function record(file, obj) {
  fs.mkdirSync(outDir, { recursive: true })
  fs.appendFileSync(path.join(outDir, file), JSON.stringify({ at: new Date().toISOString(), runTag, ...obj }) + '\n')
}

// ---------------------------------------------------------------------------
// Private stacks for resilience scenarios: an API binary started with chosen
// environment and a Vite dev server proxying to it. Needs RECORDS_E2E_API_BIN
// (the built records API); suites skip with that reason when it is absent.
// ---------------------------------------------------------------------------
export const apiBin = process.env.RECORDS_E2E_API_BIN || ''
export const repoRoot = path.resolve(here, '..', '..', '..')

export function freePort() {
  return new Promise((resolve, reject) => {
    const s = net.createServer()
    s.listen(0, '127.0.0.1', () => { const { port } = s.address(); s.close(() => resolve(port)) })
    s.on('error', reject)
  })
}

async function waitHttp(url, timeout = 60_000) {
  const t0 = Date.now()
  for (;;) {
    try { const r = await fetch(url); if (r.status < 500) return } catch { /* not up yet */ }
    if (Date.now() - t0 > timeout) throw new Error('timed out waiting for ' + url)
    await new Promise(r => setTimeout(r, 300))
  }
}

/**
 * Start an API on its own port and DATA_DIR. env overrides the defaults;
 * set a key to '' to leave it unset (e.g. RECORDS_CHROMIUM_PATH: '').
 */
export async function startApi({ dataDir, port, env = {} }) {
  const chrome = process.env.RECORDS_E2E_CHROMIUM || ''
  const sha = f => f && fs.existsSync(f) ? execFileSync('sha256sum', [f], { encoding: 'utf-8' }).split(' ')[0] : ''
  const soffice = process.env.RECORDS_E2E_SOFFICE || '/usr/lib/libreoffice/program/soffice.bin'
  const base = {
    RECORDS_DEVELOPMENT_MODE: 'synthetic-only', DATA_DIR: dataDir, RECORDS_PDF_ENGINE: 'chromium',
    RECORDS_CHROMIUM_PATH: chrome, RECORDS_CHROMIUM_SHA256: sha(chrome),
    RECORDS_FORMATS_DIR: path.join(repoRoot, 'formats', 'source'), RECORDS_LISTEN: `127.0.0.1:${port}`,
    RECORDS_SOFFICE_PATH: fs.existsSync(soffice) ? soffice : '', RECORDS_SOFFICE_SHA256: fs.existsSync(soffice) ? sha(soffice) : '',
  }
  const merged = { ...process.env, ...base, ...env }
  for (const [k, v] of Object.entries(merged)) if (v === '') delete merged[k]
  fs.mkdirSync(dataDir, { recursive: true })
  const log = fs.openSync(path.join(dataDir, '..', `api-${port}.log`), 'a')
  const proc = spawn(apiBin, [], { env: merged, cwd: path.join(repoRoot, 'backend'), stdio: ['ignore', log, log] })
  await waitHttp(`http://127.0.0.1:${port}/api/v2/plans`)
  return proc
}

export async function startVite({ port, apiPort }) {
  // RECORDS_E2E_FRONTEND_DIR: serve a different checkout (e.g. a clean worktree); default this repository.
  const dir = process.env.RECORDS_E2E_FRONTEND_DIR || path.join(repoRoot, 'frontend')
  const proc = spawn(process.execPath, [path.join(dir, 'node_modules', 'vite', 'bin', 'vite.js'), '--host', '127.0.0.1', '--port', String(port), '--strictPort'],
    { cwd: dir, env: { ...process.env, RECORDS_API_PROXY: `http://127.0.0.1:${apiPort}` }, stdio: 'ignore' })
  await waitHttp(`http://127.0.0.1:${port}/records`)
  return proc
}

export function stop(proc) {
  return new Promise(resolve => {
    if (!proc || proc.exitCode !== null) return resolve()
    proc.once('exit', () => resolve())
    proc.kill('SIGTERM')
    setTimeout(() => { try { proc.kill('SIGKILL') } catch { /* gone */ } }, 5000)
  })
}

/** Skip the current suite when private stacks cannot be started. */
export function requireApiBin() {
  test.skip(!apiBin || !fs.existsSync(apiBin), 'RECORDS_E2E_API_BIN is not set to a built records API binary: private stacks for resilience scenarios cannot be started (see docs/project/RUNBOOK.md)')
}

/** Download a bundle ZIP through the API and check it: index.csv rows, README, hashes. */
export async function bundleZip(api, id) {
  const r = await api.get(`/bundles/${id}/download.zip`)
  expect(r.status, `download ${id}: ${r.status} ${Buffer.isBuffer(r.body) ? '' : JSON.stringify(r.body)}`).toBe(200)
  return checkBundleZip(r.body)
}

export function checkBundleZip(buf) {
  const files = readZip(buf)
  expect(files.has('README.txt'), 'README.txt in ZIP').toBe(true)
  expect(files.has('index.csv'), 'index.csv in ZIP').toBe(true)
  const [head, ...rows] = parseCsv(files.get('index.csv').toString('utf8'))
  const index = rows.map(r => Object.fromEntries(head.map((h, i) => [h, r[i]])))
  for (const row of index.filter(x => x.status === 'done')) {
    for (const k of ['pdf', 'xlsx']) {
      const f = files.get(row[k + '_path'])
      expect(f, `${row[k + '_path']} listed in index.csv is in the ZIP`).toBeTruthy()
      expect(sha256(f), `${row[k + '_path']} hash`).toBe(row[k + '_sha256'])
    }
    expect(files.get(row.pdf_path).subarray(0, 5).toString()).toBe('%PDF-')
    expect(files.get(row.xlsx_path).subarray(0, 2).toString()).toBe('PK')
  }
  return { files, index, readme: files.get('README.txt').toString('utf8'), buf }
}

export function sha256(buf) {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

/** Text of a PDF (poppler pdftotext), for content checks. */
export function pdfText(buf, name = 'x.pdf') {
  fs.mkdirSync(outDir, { recursive: true })
  const f = path.join(outDir, `pdftext-${process.pid}-${name.replace(/[^A-Za-z0-9.]+/g, '_')}`)
  fs.writeFileSync(f, buf)
  return execFileSync('pdftotext', ['-layout', f, '-'], { encoding: 'utf-8' })
}

/** Write a plain workbook from row arrays: {SheetName: [[header...], [row...]]}. */
export function tableWorkbook(name, sheetsRows) {
  fs.mkdirSync(outDir, { recursive: true })
  const out = path.join(outDir, name)
  execFileSync('python3', ['-I', path.join(here, 'xlsx_tool.py'), 'table', out], { input: JSON.stringify({ sheets: sheetsRows }), encoding: 'utf-8', maxBuffer: 256 << 20 })
  return out
}
