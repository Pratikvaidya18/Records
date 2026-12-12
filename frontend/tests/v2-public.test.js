import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {NOTICE_VERSION} from '../src/v2/privacyNotice.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('landing shows live library counts from GET /library labelled as formats in library', async () => {
  const {w, mock} = await mountAt('/', {authed: false, publicLibrary: true});
  expect(apiCalls(mock, 'GET', '/library')).toHaveLength(1);
  expect(w.find('[data-test=formats-total]').text()).toBe('3');       // formats listed
  expect(w.find('[data-test=acts-total]').text()).toBe('3');
  expect(w.find('[data-test=states-total]').text()).toBe('3');        // Central excluded
  expect(w.text()).toContain('formats in library');
  expect(w.text()).not.toMatch(/compliance coverage:/i);
  expect(w.text()).toContain('Outputs are prepared from your data; legal certification remains with your compliance reviewer');
  expect(w.find('.r-teaser table').exists()).toBe(true);              // HTML register teaser, not an image
  expect(w.text()).toContain('Upload → Map and validate → Generate registers → Download bundles');
  w.unmount();
});

test('landing never invents numbers when the library is unavailable', async () => {
  const {w} = await mountAt('/', {authed: false});           // /library needs a session on this mock
  expect(w.find('[data-test=formats-total]').exists()).toBe(false);
  expect(w.text()).toContain('Sign in to see live library counts.');
  w.unmount();
});

test('coverage lists counts by Act and state and filters by name', async () => {
  const {w, mock} = await mountAt('/coverage', {authed: false, publicLibrary: true});
  expect(w.text()).toContain('Contract Labour (R&A) Act');
  expect(w.text()).toContain('Karnataka');
  await w.find('input[type=search]').setValue('karna');
  expect(w.text()).toContain('Karnataka');
  expect(w.text()).not.toContain('Maharashtra');
  await w.findAll('select')[0].setValue('clra');
  await settle();
  expect(apiCalls(mock, 'GET', '/library').at(-1).url).toContain('act_code=clra');
  w.unmount();
});

test('pricing renders four tiers with a feature matrix and sends choices to signup', async () => {
  const {w} = await mountAt('/pricing', {authed: false});
  expect(w.findAll('.r-plan')).toHaveLength(4);
  expect(w.text()).toContain('Prices are illustrative');
  expect(w.text()).toContain('Code on Wages s.2(y) 50% rule');
  const rows = w.findAll('.r-matrix tbody tr');
  const platinumRow = rows.find(r => r.text().includes('50% rule'));
  expect(platinumRow.findAll('.r-yes')).toHaveLength(1);
  const freeRow = rows.find(r => r.text().includes('Identity and duplicates'));
  expect(freeRow.findAll('.r-yes')).toHaveLength(4);
  await w.findAll('.r-plan')[2].find('button').trigger('click');
  await settle();
  expect(window.location.pathname).toBe('/records/sign-up');
  expect(window.location.search).toBe('?plan=premium');
  w.unmount();
});

test('signup validates locally, shows server errors, then lands on onboarding', async () => {
  const {w, mock} = await mountAt('/signup', {authed: false});
  await w.find('form').trigger('submit');
  await settle();
  expect(w.text()).toContain('Enter your name.');
  expect(w.text()).toContain('Password must be at least 10 characters.');
  expect(apiCalls(mock, 'POST', '/auth/register')).toHaveLength(0);

  await w.find('#su-name').setValue('Priya Rao');
  await w.find('#su-email').setValue('taken@example.test');
  await w.find('#su-password').setValue('long-enough-pw');
  await w.find('#su-confirm').setValue('long-enough-pw');
  await w.find('#su-org_name').setValue('Rao Textiles');
  await w.find('input[value=contractor]').setValue(true);
  await w.find('form').trigger('submit');
  await settle();
  // the privacy notice must be accepted before anything is sent
  expect(w.text()).toContain('Tick the box to accept the privacy notice.');
  expect(w.text()).toContain('Grievance Officer');
  expect(w.text()).toContain('Grievance Officer: Mithun Dutta, mithun@karmamgmt.com');
  expect(w.text()).not.toContain('placeholder');
  expect(apiCalls(mock, 'POST', '/auth/register')).toHaveLength(0);
  await w.find('#su-consent').setValue(true);
  await w.find('form').trigger('submit');
  await settle();
  expect(w.text()).toContain('An account with this email already exists.');
  expect(window.location.pathname).toBe('/records/sign-up');
  const body = JSON.parse(apiCalls(mock, 'POST', '/auth/register')[0].body);
  expect(body).toEqual({name: 'Priya Rao', email: 'taken@example.test', password: 'long-enough-pw', org_name: 'Rao Textiles', org_kind: 'contractor', consent: true, notice_version: NOTICE_VERSION});

  await w.find('#su-email').setValue('new@example.test');
  await w.find('form').trigger('submit');
  await settle();
  expect(window.location.pathname).toBe('/records/onboarding');
  expect(w.text()).toContain('Rao Textiles');
  // the CSRF token from register is used by the next mutating call
  await btn(w, 'Load demo company').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/datasets/sample')[0].headers['X-CSRF-Token']).toBe('csrf-new');
  w.unmount();
});

test('signup surfaces a server password rule rejection on the password field', async () => {
  const {w} = await mountAt('/signup', {authed: false, routes: {'POST /auth/register': () => ({status: 400, body: {error: 'Password is too common', code: 'weak_password'}})}});
  await w.find('#su-name').setValue('A'); await w.find('#su-email').setValue('a@b.co');
  await w.find('#su-password').setValue('password123'); await w.find('#su-confirm').setValue('password123');
  await w.find('#su-org_name').setValue('Org');
  await w.find('#su-consent').setValue(true);
  await w.find('form').trigger('submit'); await settle();
  expect(w.find('#su-password-e').text()).toContain('Password is too common');
  w.unmount();
});
