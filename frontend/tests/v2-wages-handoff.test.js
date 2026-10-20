// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const runValidation = async (w, tier) => {
  if (tier) await w.find(`input[type=radio][value=${tier}]`).setValue(true);
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
};

test('Platinum: the 50% finding carries the three-step hand-off, download and bring-back', async () => {
  const {w, mock} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09', {tier: 'platinum'});
  await runValidation(w, 'platinum');
  const group = w.findAll('.r-check-group').find(g => g.text().includes('PLAT_WAGE_DEFINITION'));
  expect(group).toBeTruthy();
  const cta = group.find('[data-test="wages-cta"]');
  expect(cta.text()).toContain('Restructure on wages.complymgmt.ai — 3 steps');
  expect(cta.text()).toContain('Download the restructuring workbook');
  expect(cta.text()).toContain('Open wages.complymgmt.ai and upload it');
  expect(cta.text()).toContain('Bring the restructured structure back');
  expect(cta.text()).toContain('Nothing is sent to wages.complymgmt.ai automatically');
  expect(cta.find('[data-test="wages-gate"]').exists()).toBe(false);
  const link = cta.find('[data-test="wages-link"]');
  expect(link.attributes('href')).toBe('https://wages.complymgmt.ai');
  expect(link.attributes('rel')).toContain('noopener');
  // no Platinum plan gap is stated on Platinum
  expect(w.find('[data-test="plan-gap"]').exists()).toBe(false);
  // step 1: the workbook is downloaded for the run's dataset and period
  const saved = [URL.createObjectURL, URL.revokeObjectURL];
  URL.createObjectURL = () => 'blob:x'; URL.revokeObjectURL = () => {};
  await cta.find('[data-test="wages-download"]').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/restructure/workbook.xlsx')[0].url).toContain('dataset_id=ds-demo&period=2026-09');
  [URL.createObjectURL, URL.revokeObjectURL] = saved;
  // step 3: the returned structure is uploaded and the run is re-validated
  const before = apiCalls(mock, 'POST', '/validations').length;
  const input = cta.find('[data-test="wages-import"]');
  Object.defineProperty(input.element, 'files', {value: [new File(['x'], 'returned.xlsx')]});
  await input.trigger('change');
  await settle();
  expect(apiCalls(mock, 'POST', '/restructure/import')).toHaveLength(1);
  expect(w.find('[data-test="wages-revalidated"]').text()).toContain('1 component decision recorded');
  expect(apiCalls(mock, 'POST', '/validations').length).toBe(before + 1);
  w.unmount();
});

test('Free: the result says what the plan does not include, and the hand-off shows the Platinum gate with the link', async () => {
  const {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  await runValidation(w);
  const gap = w.find('[data-test="plan-gap"]');
  expect(gap.text()).toContain('Not a full check on your plan');
  expect(gap.text()).toContain('Provident fund (EPF) — 21 rules not included');
  expect(gap.text()).toContain('This is not a full check.');
  const locked = w.find('[aria-labelledby="r-locked"]');
  const cta = locked.find('[data-test="wages-cta"]');
  expect(cta.find('[data-test="wages-gate"]').text()).toContain('available on Platinum');
  expect(cta.find('[data-test="wages-download"]').attributes('disabled')).toBeDefined();
  expect(cta.find('[data-test="wages-link"]').attributes('href')).toBe('https://wages.complymgmt.ai');
  w.unmount();
});

test('restructure panel shows the hand-off; MySpace understands "restructure my wages"', async () => {
  const {w} = await mountAt('/app/validate', {tier: 'platinum'});
  expect(w.find('.r-restr [data-test="wages-cta"]').exists()).toBe(true);
  w.unmount();
  expect(parse('restructure my wages').intent).toBe('restructure');
  expect(parse('wage restructuring for September').intent).toBe('restructure');
  expect(parse('validate my data').intent).toBe('validate');
});
