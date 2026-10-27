// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Scenarios SC-020..SC-034: onboarding, organisation kinds and locations.
import { test, expect } from '@playwright/test'
import { Api, newOrg, email, PASSWORD } from './lib.js'

const KINDS = [
  ['company', 'Company or group', 'company_admin', 'company'],
  ['consultant', 'Compliance consultant', 'consultant_admin', 'consultant'],
  ['contractor', 'Contractor', 'contractor_admin', 'contractor'],
]

for (const [kind, label, role, workspace] of KINDS) {
  test(`SC-02${KINDS.findIndex(k => k[0] === kind)} sign-up as "${label}": admin role, workspace menu and kind shown in onboarding`, async ({ page }) => {
    const addr = email(kind)
    await page.goto('/records/sign-up')
    await page.getByLabel('Your name').fill(`QA ${kind} admin`)
    await page.getByLabel('Work email').fill(addr)
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
    await page.getByLabel('Confirm password').fill(PASSWORD)
    await page.getByLabel('Organisation name').fill(`QA ${kind} org (synthetic)`)
    await page.getByRole('radio', { name: new RegExp('^' + label) }).check()
    await page.getByRole('button', { name: 'Create account' }).click()
    await page.waitForURL(/\/records\/onboarding/)
    await expect(page.locator('dd').getByText(label, { exact: true })).toBeVisible()
    const me = await new Api(page.context().request).me()
    expect(me.org_kind).toBe(kind)
    expect(me.role).toBe(role)
    expect(me.workspace).toBe(workspace)
    await expect(page.locator('nav[aria-label=Workspace]')).toHaveAttribute('data-workspace', workspace)
  })
}

test('SC-023 managed service is not offered at sign-up (phase 2); the three supported kinds are', async ({ page }) => {
  await page.goto('/records/sign-up')
  const radios = page.getByRole('radio')
  await expect(radios).toHaveCount(3)
  await expect(page.getByText('Managed service team')).toHaveCount(0)
})

const TYPES = [
  ['SC-024', 'shop', 'Shop', 'Karnataka', 'Mysuru'],
  ['SC-025', 'commercial', 'Commercial establishment', 'Kerala', 'Kochi'],
  ['SC-026', 'factory', 'Factory', 'Gujarat', 'Vadodara'],
  ['SC-027', 'contractor_site', 'Contractor site (CLRA)', 'Odisha', 'Bhubaneswar'],
  ['SC-028', 'bocw_site', 'Building / construction site (BOCW)', 'Rajasthan', 'Jaipur'],
]

test.describe('locations in each establishment type', () => {
  let o
  test.beforeAll(async ({ playwright }) => {
    const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
    o = await newOrg(req, { who: 'loctypes' })
  })

  for (const [id, type, label, state, city] of TYPES) {
    test(`${id} onboarding adds a ${type} location in ${state}`, async ({ browser }) => {
      const ctx = await browser.newContext()
      const api = new Api(ctx.request)
      await api.login(o.email)
      const page = await ctx.newPage()
      await page.goto('/records/onboarding')
      await page.getByRole('button', { name: 'Continue to locations' }).click()
      if (await page.getByRole('button', { name: /^Add (a|another) location$/ }).isVisible()) await page.getByRole('button', { name: /^Add (a|another) location$/ }).click()
      const form = page.getByRole('form', { name: 'Add location' })
      const name = `${city} ${type} (synthetic)`
      await form.getByLabel('Location name *').fill(name)
      await form.getByLabel('State / UT *').selectOption(state)
      await form.getByLabel('City *').fill(city)
      await form.getByLabel('Zone').fill('QA zone ' + type)
      await form.getByLabel('PIN code').fill('400001')
      await form.getByRole('checkbox', { name: label }).check()
      if (type === 'contractor_site') {
        // the contractor fields are required for a CLRA site
        await form.getByRole('button', { name: 'Add location' }).click()
        await expect(form.getByText('Contractor sites need the principal employer.')).toBeVisible()
        await expect(form.getByText('Contractor sites need the contractor name.')).toBeVisible()
        await form.getByLabel('Principal employer *').fill('Synthetic Principal Employer Ltd')
        await form.getByLabel('Contractor *').fill('Synthetic Contractor LLP')
        await form.getByLabel('Nature of work').fill('Housekeeping')
      }
      await form.getByRole('button', { name: 'Add location' }).click()
      await expect(page.locator('.r-onb-locs')).toContainText(name)
      const saved = (await api.locations()).find(l => l.name === name)
      expect(saved.establishment_types).toEqual([type])
      expect(saved.state).toBe(state)
      expect(saved.zone).toBe('QA zone ' + type)
      if (type === 'contractor_site') expect(saved.principal_employer).toBe('Synthetic Principal Employer Ltd')
      await ctx.close()
    })
  }
})

test('SC-029 invalid state, PIN and missing fields: the form names them; the API refuses an unknown state (422)', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'badstate' })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/locations')
  await page.getByRole('button', { name: 'Add location' }).click()
  const form = page.getByRole('form', { name: 'Add location' })
  await form.getByLabel('PIN code').fill('12AB')
  await form.getByText('Registrations, headcount and manager').click()
  await form.getByLabel('Headcount').fill('-4')
  await form.getByRole('button', { name: 'Add location' }).click()
  await expect(form.getByText('Enter a name for this location.')).toBeVisible()
  await expect(form.getByText('Choose the state or union territory.')).toBeVisible()
  await expect(form.getByText('Enter the city.')).toBeVisible()
  await expect(form.getByText('Choose at least one establishment type.')).toBeVisible()
  await expect(form.getByText('PIN code has 6 digits.')).toBeVisible()
  await expect(form.getByText('Headcount must be a whole number.')).toBeVisible()
  // the select only offers the 28 states and 8 union territories
  const options = await form.getByLabel('State / UT *').locator('option:not([value=""])').count()
  expect(options).toBe(36)
  for (const bad of ['Atlantis', 'Ceylon', 'Bombay Presidency']) {
    const r = await o.api.post('/locations', { name: 'Bad ' + bad, state: bad, city: 'X', establishment_types: ['shop'] })
    expect(r.status, bad + ' ' + JSON.stringify(r.body)).toBe(422)
    expect(JSON.stringify(r.body)).toMatch(/state/i)
  }
  const unknownType = await o.api.post('/locations', { name: 'Bad type', state: 'Goa', city: 'Panaji', establishment_types: ['spaceport'] })
  expect(unknownType.status).toBe(422)
  expect(unknownType.body.error).toContain('unknown establishment type')
  // state names are normalised (case and spaces), never guessed
  const norm = await o.api.post('/locations', { name: 'Case test', state: ' karnataka ', city: 'Hubballi', establishment_types: ['shop'] })
  expect(norm.status).toBe(201)
  expect(norm.body.state).toBe('Karnataka')
  expect((await o.api.locations()).map(l => l.name)).toEqual(['Case test'])
  await ctx.close()
})

test('SC-030 union territory: Delhi (NCT) is stored as the catalogue state "New Delhi"', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'ut' })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/locations')
  await page.getByRole('button', { name: 'Add location' }).click()
  const form = page.getByRole('form', { name: 'Add location' })
  await form.getByLabel('Location name *').fill('Connaught Place office')
  await form.getByLabel('State / UT *').selectOption({ label: 'Delhi (NCT)' })
  await form.getByLabel('City *').fill('New Delhi')
  await form.getByRole('checkbox', { name: 'Commercial establishment' }).check()
  await form.getByRole('button', { name: 'Add location' }).click()
  await expect(page.getByRole('cell', { name: 'Connaught Place office' }).or(page.getByText('Connaught Place office')).first()).toBeVisible()
  expect((await o.api.locations())[0].state).toBe('New Delhi')
  await ctx.close()
})

test('SC-031 zone: locations with a zone can be chosen "By zone"; without zones the option is disabled', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'zone' })
  await o.api.post('/datasets/sample', { template: 'demo' })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/runs/new/documents')
  await expect(page.getByRole('radio', { name: 'By zone' })).toBeEnabled()
  await page.getByRole('radio', { name: 'By zone' }).check()
  for (const z of ['South', 'West', 'North']) await expect(page.getByRole('checkbox', { name: z, exact: true })).toBeVisible()
  // another org with no zones
  const ctx2 = await browser.newContext()
  const o2 = await newOrg(ctx2.request, { who: 'nozone' })
  await o2.api.post('/locations', { name: 'No zone shop', state: 'Goa', city: 'Panaji', establishment_types: ['shop'] })
  const p2 = await ctx2.newPage()
  await p2.goto('/records/workspace/runs/new/documents')
  await expect(p2.getByRole('radio', { name: /By zone/ })).toBeDisabled()
  await expect(p2.getByText('(no zones set)')).toBeVisible()
  await ctx.close(); await ctx2.close()
})

test('SC-032 duplicate location name is refused (409) and shown; edit and delete a location', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'dupeloc' })
  await o.api.post('/locations', { name: 'Margao shop', state: 'Goa', city: 'Margao', establishment_types: ['shop'] })
  const page = await ctx.newPage()
  await page.goto('/records/workspace/locations')
  await page.getByRole('button', { name: 'Add location' }).click()
  const form = page.getByRole('form', { name: 'Add location' })
  await form.getByLabel('Location name *').fill('Margao shop')
  await form.getByLabel('State / UT *').selectOption('Goa')
  await form.getByLabel('City *').fill('Margao')
  await form.getByRole('checkbox', { name: 'Shop' }).check()
  await form.getByRole('button', { name: 'Add location' }).click()
  await expect(page.getByRole('alert')).toContainText('a location named "Margao shop" already exists')
  await form.getByRole('button', { name: 'Cancel' }).click()
  // edit
  await page.getByRole('button', { name: 'Edit Margao shop' }).click()
  const edit = page.getByRole('form', { name: 'Edit location' })
  await edit.getByLabel('Zone').fill('West coast')
  await edit.getByRole('button', { name: 'Save changes' }).click()
  await expect.poll(async () => (await o.api.locations())[0].zone).toBe('West coast')
  // delete needs a confirmation
  await page.getByRole('button', { name: 'Delete Margao shop' }).click()
  await page.getByRole('button', { name: 'Confirm delete Margao shop' }).click()
  await expect(page.getByText('No locations yet')).toBeVisible()
  expect(await o.api.locations()).toHaveLength(0)
  await ctx.close()
})

test('SC-033 onboarding: load the demo company from step 1 and finish set-up', async ({ browser }) => {
  const ctx = await browser.newContext()
  const o = await newOrg(ctx.request, { who: 'demo' })
  const page = await ctx.newPage()
  await page.goto('/records/onboarding')
  await page.getByRole('button', { name: 'Load demo company' }).first().click()
  await expect(page.getByRole('heading', { name: 'You are set up' })).toBeVisible({ timeout: 30_000 })
  // the MFA prompt (role=status) can also be on screen; check the load message itself
  await expect(page.getByRole('status').filter({ hasText: 'Loaded Karma Demo' })).toContainText('28 employees')
  await expect(page.getByText('4 locations · 1 dataset')).toBeVisible()
  const locs = await o.api.locations()
  expect(locs.map(l => l.state).sort()).toEqual(['Haryana', 'Karnataka', 'Maharashtra', 'Tamil Nadu'])
  await ctx.close()
})

test('SC-034 onboarding steps cannot be skipped: "Continue to data" needs a location', async ({ browser }) => {
  const ctx = await browser.newContext()
  await newOrg(ctx.request, { who: 'steps' })
  const page = await ctx.newPage()
  await page.goto('/records/onboarding')
  await page.getByRole('button', { name: 'Continue to locations' }).click()
  await expect(page.getByRole('button', { name: 'Continue to data' })).toBeDisabled()
  await expect(page.getByText('Add at least one location to continue.')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Setup progress' }).getByRole('button', { name: /Data/ })).toBeDisabled()
  await ctx.close()
})

test('SC-035 a location entered as "Delhi" is stored as the catalogue\'s "New Delhi" and gets the Delhi formats (PG-15, fixed)', async ({ playwright }) => {
  const req = await playwright.request.newContext({ baseURL: test.info().project.use.baseURL })
  const o = await newOrg(req, { who: 'delhi', demo: true })
  const r = await o.api.post('/locations', { name: 'Delhi branch', state: 'Delhi', city: 'Delhi', establishment_types: ['shop'] })
  expect(r.status).toBe(201)
  expect(r.body.state).toBe('New Delhi')
  const app = await o.api.post('/applicability', { dataset_id: o.dataset.id, period_from: '2025-10', period_to: '2025-10', location_ids: [r.body.id] })
  const delhi = app.body.items.filter(i => i.state === 'applicable' && /delhi/.test(i.format_id))
  expect(delhi.length).toBeGreaterThan(0)
  await req.dispose()
})
