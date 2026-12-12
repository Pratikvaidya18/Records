import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {matchPath, safeNext} from '../src/v2/router.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('route table: MENU_CONFIG proposed routes, params, extras and unknown paths', () => {
  expect(matchPath('/records')).toMatchObject({name: 'PUB01', auth: false});
  expect(matchPath('/records/pricing').name).toBe('PUB02');
  expect(matchPath('/myspace/records')).toMatchObject({name: 'HOME01', auth: true});
  expect(matchPath('/records/workspace')).toMatchObject({name: 'HOME02', auth: true});
  expect(matchPath('/records/workspace/runs/new/validation')).toMatchObject({name: 'RUN08', params: {runId: 'new'}});
  expect(matchPath('/records/workspace/returns/reminders').name).toBe('RET03');      // static beats :returnId
  expect(matchPath('/records/workspace/returns/r-1')).toMatchObject({name: 'RET02', params: {returnId: 'r-1'}});
  expect(matchPath('/records/workspace/library/clra-ka-xiii')).toMatchObject({name: 'library-detail', params: {id: 'clra-ka-xiii'}});
  expect(matchPath('/records/workspace/runs/b-1/preview/')).toMatchObject({name: 'RUN14', params: {runId: 'b-1'}});
  expect(matchPath('/nope/x')).toMatchObject({name: 'PUB01', unknown: true});
  expect(safeNext('https://evil.example')).toBe('/myspace/records');
  expect(safeNext('//evil.example/app')).toBe('/myspace/records');
  expect(safeNext('/records/pricing')).toBe('/myspace/records');
  expect(safeNext('/records/workspace/runs/new/validation?dataset=x')).toBe('/records/workspace/runs/new/validation?dataset=x');
});

test('unknown path renders the landing page at /records', async () => {
  const {w} = await mountAt('/does-not-exist', {authed: false});
  expect(window.location.pathname).toBe('/records');
  expect(w.text()).toContain('Statutory registers and returns');
  w.unmount();
});

test('auth guard: /app without a session goes to /login?next=, login returns to the page', async () => {
  const {w, mock} = await mountAt('/app/locations', {authed: false});
  expect(window.location.pathname).toBe('/records/sign-in');
  expect(new URLSearchParams(window.location.search).get('next')).toBe('/records/workspace/locations');
  expect(apiCalls(mock, 'GET', '/me')).toHaveLength(1);
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0); // nothing org-scoped before sign-in
  await w.find('#li-email').setValue('priya@example.test');
  await w.find('#li-password').setValue('wrong-password');
  await w.find('form').trigger('submit');
  await settle();
  expect(w.text()).toContain('Email or password is incorrect.');
  expect(window.location.pathname).toBe('/records/sign-in');
  await w.find('#li-password').setValue('correct-horse');
  await w.find('form').trigger('submit');
  await settle();
  expect(window.location.pathname).toBe('/records/workspace/locations');
  expect(w.text()).toContain('Pune plant');
  w.unmount();
});

test('every request is same-origin; mutating requests carry X-CSRF-Token from /me', async () => {
  const {w, mock} = await mountAt('/app/locations');
  await btn(w, 'Add location').trigger('click');
  await settle();
  await w.find('#lf-name').setValue('Kochi depot');
  await w.find('#lf-state').setValue('Kerala');
  await w.find('#lf-city').setValue('Kochi');
  await w.find('input[type=checkbox][value=shop]').setValue(true);
  await w.find('#lf-weekly_off').setValue('6-day'); // required since 28d71b8
  await w.find('form[aria-label="Add location"]').trigger('submit');
  await settle();
  const post = apiCalls(mock, 'POST', '/locations');
  expect(post).toHaveLength(1);
  expect(post[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(JSON.parse(post[0].body)).toMatchObject({name: 'Kochi depot', state: 'Kerala', establishment_types: ['shop']});
  expect(mock.calls.every(c => c.credentials === 'same-origin')).toBe(true);
  expect(mock.calls.filter(c => c.method === 'GET').every(c => !c.headers['X-CSRF-Token'])).toBe(true);
  expect(w.text()).toContain('Added Kochi depot.');
  w.unmount();
});

test('location form validates required fields and contractor-site details before calling the API', async () => {
  const {w, mock} = await mountAt('/app/locations');
  await btn(w, 'Add location').trigger('click');
  await w.find('input[type=checkbox][value=contractor_site]').setValue(true);
  await w.find('form[aria-label="Add location"]').trigger('submit');
  await settle();
  expect(w.text()).toContain('Enter a name for this location.');
  expect(w.text()).toContain('Contractor sites need the principal employer.');
  expect(apiCalls(mock, 'POST', '/locations')).toHaveLength(0);
  w.unmount();
});

test('session expiry mid-use (401) sends the user to login with next', async () => {
  const {w, mock} = await mountAt('/app');
  mock.state.authed = false;
  await link(w, 'Establishments and locations').trigger('click', {button: 0});
  await settle();
  expect(window.location.pathname).toBe('/records/sign-in');
  expect(new URLSearchParams(window.location.search).get('next')).toBe('/records/workspace/locations');
  w.unmount();
});

test('sign out posts logout with CSRF and returns to landing', async () => {
  const {w, mock} = await mountAt('/app');
  await btn(w, 'Sign out').trigger('click');
  await settle();
  const out = apiCalls(mock, 'POST', '/auth/logout');
  expect(out).toHaveLength(1);
  expect(out[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(window.location.pathname).toBe('/records');
  w.unmount();
});
