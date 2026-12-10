import {mount, flushPromises} from '@vue/test-utils';
import {test, expect, vi} from 'vitest';

vi.mock('../src/v2/api.js', () => {
  class ApiError extends Error { constructor(status, body, message) { super(message); this.status = status; this.body = body; this.code = body?.code || ''; } }
  return {ApiError, api: vi.fn(async () => { throw new ApiError(403, {code: 'out_of_scope', error: 'this action covers locations outside your access'}, 'this action covers locations outside your access'); }), session: {}};
});
vi.mock('../src/v2/store.js', () => ({refreshDatasets: vi.fn(async () => {}), refreshLocations: vi.fn(async () => {})}));
vi.mock('../src/v2/nav.js', async (orig) => ({...(await orig()), can: () => true}));

import DatasetUpload from '../src/v2/components/DatasetUpload.vue';

test('an out_of_scope upload shows the location reason, not "not allowed to upload"', async () => {
  const w = mount(DatasetUpload, {global: {stubs: {RLink: true}}});
  const input = w.find('input[type="file"]');
  const f = new File(['x'], 'w.xlsx');
  Object.defineProperty(input.element, 'files', {value: [f]});
  await input.trigger('change');
  // the privacy notice must be accepted before anything is sent (PrivacyConsent.vue)
  expect(w.text()).toContain('Grievance Officer: Mithun Dutta, mithun@karmamgmt.com'); // the notice names the officer
  await w.find('#r-up-consent').setValue(true);
  await w.find('form').trigger('submit');
  await flushPromises();
  expect(w.text()).toContain('outside the client you are working on');
  expect(w.text()).not.toContain('not allowed to upload');
});
