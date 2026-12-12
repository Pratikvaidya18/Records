// Access refusals read the same on every screen and say which of the four
// reasons applies (team report 8 Dec 2026: every upload 403 said "not
// allowed", even when the cause was the client choice or the assignment).
import {test, expect, afterEach, vi} from 'vitest';
import {readFileSync} from 'node:fs';
import {api, rightsMessage} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); });

function stubOnce(status, body) {
  vi.stubGlobal('fetch', vi.fn(async () => ({ok: false, status, json: async () => body})));
}

test('each refusal code has its own message', () => {
  expect(rightsMessage(403, {code: 'forbidden', capability: 'source.write', error: 'your role does not allow this action'})).toContain('the right to upload data');
  expect(rightsMessage(403, {code: 'forbidden', capability: 'billing.manage', error: 'x'})).toContain('(billing.manage)');
  expect(rightsMessage(403, {code: 'not_assigned', error: 'A consultant preparer works only on clients whose engagement names them'})).toContain('engagement names them');
  expect(rightsMessage(403, {code: 'out_of_scope', error: 'this action covers locations outside your access'})).toContain('outside your access');
  expect(rightsMessage(409, {code: 'client_required'})).toContain('Choose a client');
  expect(rightsMessage(422, {code: 'invalid'})).toBeNull();
});

test('api() errors carry the specific reason', async () => {
  stubOnce(403, {code: 'not_assigned', error: 'Ask an administrator to assign you to this client (Clients → Assign preparer).'});
  await expect(api('/datasets/upload', {method: 'POST'})).rejects.toMatchObject({status: 403, message: expect.stringContaining('Assign preparer')});
  stubOnce(403, {code: 'forbidden', capability: 'source.write', error: 'your role does not allow this action'});
  await expect(api('/datasets/upload', {method: 'POST'})).rejects.toMatchObject({message: expect.stringContaining('upload data')});
});

test('the upload screen no longer turns every 403 into one "not allowed" line', () => {
  const src = readFileSync('src/v2/components/DatasetUpload.vue', 'utf8');
  expect(src).not.toContain('This sign-in is not allowed to upload a dataset');
});
