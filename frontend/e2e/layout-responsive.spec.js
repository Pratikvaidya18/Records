// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// LAYOUT-01: tablet and phone layout of the v2 shell and the main journey
// pages. At every size the document must not scroll sideways and no element
// may be wider than its container (buttons wrap or take the card's width,
// long labels wrap). Checks the shell too: the right rail sits below the
// content under 1281px, the left navigation is a drawer at 1024px and below.
// Signs in as the seeded demo company administrator (synthetic-only mode).
// Screens: docs/evidence/phase2/screens/TOUR/layout-after-<size>-<page>.png.
import { test, expect } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { findOverflow, LAYOUT_SIZES } from './layout.js'

test.setTimeout(900_000)
const here = path.dirname(fileURLToPath(import.meta.url))
const SHOTS = process.env.RECORDS_E2E_TOUR_SHOTS || path.join(here, '..', '..', 'docs', 'evidence', 'phase2', 'screens', 'TOUR')
const ADMIN = 'admin.demo@records.example'
const PASSWORD = 'demo-password-2026'

// [slug, path]: the journey from MySpace to the returns desk.
const PAGES = [
  ['myspace', '/myspace/records'],
  ['overview', '/records/workspace'],
  ['companies', '/records/workspace/organizations'],
  ['locations', '/records/workspace/locations'],
  ['run-context', '/records/workspace/runs/new/context'],
  ['run-applicability', '/records/workspace/runs/new/applicability'],
  ['run-sources', '/records/workspace/runs/new/sources'],
  ['run-source-review', '/records/workspace/runs/new/source-review'],
  ['run-mapping', '/records/workspace/runs/new/mapping'],
  ['run-validation', '/records/workspace/runs/new/validation'],
  ['run-documents', '/records/workspace/runs/new/documents'],
  ['run-approval', '/records/workspace/runs/new/approval'],
  ['run-preview', '/records/workspace/runs/new/preview'],
  ['run-delivery', '/records/workspace/runs/new/delivery'],
  ['queue', '/records/workspace/queue'],
  ['approvals', '/records/workspace/approvals'],
  ['repository', '/records/workspace/repository'],
  ['returns', '/records/workspace/returns'],
  ['returns-desk', '/records/workspace/returns/queue'],
  ['help', '/records/help'],
]
// Pages captured as evidence (all pages are checked).
const CAPTURE = new Set(['overview', 'run-sources', 'returns-desk', 'myspace'])

for (const size of LAYOUT_SIZES) {
  test(`LAYOUT-01 ${size.name} ${size.width}x${size.height}: no horizontal overflow on the journey pages`, async ({ browser, baseURL }) => {
    const ctx = await browser.newContext({ viewport: { width: size.width, height: size.height } })
    const r = await ctx.request.post(new URL('/api/v2/auth/login', baseURL).href, { data: { email: ADMIN, password: PASSWORD } })
    expect(r.status(), 'demo administrator sign-in (synthetic-only mode with demo personas)').toBe(200)
    const failures = []
    for (const [slug, p] of PAGES) {
      const page = await ctx.newPage()
      await page.goto(p)
      await page.locator('#r-main').waitFor()
      await page.waitForLoadState('networkidle').catch(() => {})
      const res = await page.evaluate(findOverflow)
      if (res.doc.scrollWidth > res.doc.clientWidth + 1) failures.push(`${p}: document scrolls sideways ${JSON.stringify(res.doc)}`)
      for (const o of res.problems) failures.push(`${p}: ${JSON.stringify(o)}`)
      // shell: drawer navigation at 1024px and below, rail below the content under 1281px
      const shell = await page.evaluate(() => {
        const side = document.querySelector('#r-side'), rail = document.querySelector('.r-rail'), main = document.querySelector('#r-main')
        const sr = side?.getBoundingClientRect(), mr = main?.getBoundingClientRect(), rr = rail?.getBoundingClientRect()
        return { sideVisible: Boolean(sr && sr.right > 0 && getComputedStyle(side).visibility !== 'hidden'), railBeside: Boolean(rr && mr && rr.left >= mr.right - 1 && rr.top < mr.bottom) }
      })
      if (size.width <= 1024 && shell.sideVisible) failures.push(`${p}: the navigation should be a closed drawer at ${size.width}px`)
      if (size.width < 1281 && shell.railBeside) failures.push(`${p}: the right rail should sit below the content at ${size.width}px`)
      if (CAPTURE.has(slug)) {
        fs.mkdirSync(SHOTS, { recursive: true })
        if (slug === 'run-sources') await page.locator('#r-classic-h').scrollIntoViewIfNeeded().catch(() => {})
        await page.screenshot({ path: path.join(SHOTS, `layout-after-${size.width}x${size.height}-${slug}.png`) })
      }
      await page.close()
    }
    await ctx.close()
    expect(failures, failures.join('\n')).toEqual([])
  })
}
