// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Data-driven scenario matrices (SC-M1, SC-M2 in docs/project/SCENARIO_MATRIX.md).
// SC-M1: applicability for every state and union territory × establishment type ×
// wage period (old law, transition, Labour Codes): every applicable format belongs
// to the location's state or the Centre, fits its establishment type and the
// regime of the period, and carries a reason.
// SC-M2: every format in the catalogue files is served by the library API with the
// same identity, a known Act and state, a valid regime and a usable column list.
import { test, expect, request as pwRequest } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { Api, email, PASSWORD, repoRoot, runTag } from './lib.js'

const STATES = ['Andhra Pradesh', 'Arunachal Pradesh', 'Assam', 'Bihar', 'Chhattisgarh', 'Goa', 'Gujarat', 'Haryana', 'Himachal Pradesh',
  'Jharkhand', 'Karnataka', 'Kerala', 'Madhya Pradesh', 'Maharashtra', 'Manipur', 'Meghalaya', 'Mizoram', 'Nagaland', 'Odisha', 'Punjab',
  'Rajasthan', 'Sikkim', 'Tamil Nadu', 'Telangana', 'Tripura', 'Uttar Pradesh', 'Uttarakhand', 'West Bengal', 'Andaman and Nicobar Islands',
  'Chandigarh', 'Dadra and Nagar Haveli and Daman and Diu', 'New Delhi', 'Jammu and Kashmir', 'Ladakh', 'Lakshadweep', 'Puducherry']
const TYPES = ['shop', 'commercial', 'factory', 'contractor_site', 'bocw_site']
const PERIODS = ['2025-10', '2025-11', '2026-09']

const catalogue = ['catalogue.v2.json', 'catalogue.karma.v1.json']
  .flatMap(f => JSON.parse(fs.readFileSync(path.join(repoRoot, 'backend', 'library', f), 'utf8')).formats)

let api, lib, ds
const locs = new Map()
test.beforeAll(async () => {
  const req = await pwRequest.newContext({ baseURL: test.info().project.use.baseURL })
  api = new Api(req)
  const r = await api.post('/auth/register', { name: 'QA matrix (synthetic)', email: email('matrix'), password: PASSWORD, org_name: `QA matrix ${runTag}`, org_kind: 'company', consent: true, notice_version: 'records-privacy-notice-2026-12-v1' })
  expect(r.status).toBe(201)
  ds = (await api.post('/datasets/sample', { template: 'demo' })).body
  lib = Object.fromEntries((await api.get('/library')).body.formats.map(f => [f.id, f]))
})

async function locationFor(state, type) {
  const key = state + '|' + type
  if (!locs.has(key)) {
    const body = { name: `${state} ${type}`.slice(0, 110), state, city: 'Synthetic city', establishment_types: [type] }
    if (type === 'contractor_site') Object.assign(body, { principal_employer: 'Synthetic Principal Employer', contractor: 'Synthetic Contractor' })
    const r = await api.post('/locations', body)
    expect(r.status, JSON.stringify(r.body)).toBe(201)
    locs.set(key, r.body)
  }
  return locs.get(key)
}

test.describe('SC-M1 applicability matrix', () => {
  for (const state of STATES) for (const type of TYPES) for (const period of PERIODS) {
    test(`SC-M1 ${state} · ${type} · ${period}`, async () => {
      const loc = await locationFor(state, type)
      const r = await api.post('/applicability', { dataset_id: ds.id, period_from: period, period_to: period, location_ids: [loc.id] })
      expect(r.status).toBe(200)
      const items = r.body.items
      const applicable = items.filter(i => i.state === 'applicable')
      expect(applicable.length, 'at least one format applies').toBeGreaterThan(0)
      for (const i of items) {
        expect(i.location_id).toBe(loc.id)
        expect(i.period).toBe(period)
        expect(i.reason, `${i.format_id} has a reason`).toBeTruthy()
      }
      for (const i of applicable) {
        const f = lib[i.format_id]
        expect(f, `${i.format_id} is in the library`).toBeTruthy()
        expect(['Central', loc.state], `${i.format_id} state`).toContain(f.state)
        if (f.establishment_types?.length) expect(f.establishment_types, `${i.format_id} fits ${type}`).toContain(type)
        if (period === '2025-10') expect(f.regime, `${i.format_id} is old law in Oct 2025`).toBe('pre_code')
        if (period === '2025-11') {
          if (f.regime === 'pre_code') expect(i.reason).toContain('transition month')
        }
        if (period === '2026-09' && f.regime !== 'labour_code') expect(i.reason, `${i.format_id} after the Codes`).toContain('Continuing state Act')
      }
    })
  }
})

test.describe('SC-M2 catalogue integrity', () => {
  for (const c of catalogue) {
    test(`SC-M2 ${c.id}`, async () => {
      const r = await api.get('/library/' + encodeURIComponent(c.id))
      expect(r.status).toBe(200)
      const e = r.body
      expect(e.id).toBe(c.id)
      for (const k of ['state', 'act_code', 'regime', 'form_code']) expect(e[k] ?? '', k).toBe(c[k] ?? '')
      expect(e.title, 'title').toBeTruthy()
      expect(['pre_code', 'labour_code']).toContain(e.regime)
      expect(STATES.concat(['Central', 'Delhi'])).toContain(e.state)
      expect(Array.isArray(e.columns)).toBe(true)
      const keys = e.columns.map(x => x.key).filter(Boolean)
      expect(new Set(keys).size, 'column keys are unique').toBe(keys.length)
      for (const col of e.columns) if (col.binding) expect(col.binding, `${col.key} binding`).toMatch(/^[a-z_]+(\.[A-Za-z0-9_.:\[\]-]+)?$/)
      expect(lib[c.id], 'listed in /library').toBeTruthy()
    })
  }
})
