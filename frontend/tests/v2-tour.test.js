// Guided tours: the engine (navigation between routes, waiting for a step's
// anchor, a missing anchor, progress kept per user), the overlay's keyboard
// and focus handling, tour definitions (checks, merge with the published
// configuration, chat commands), and the MySpace entry points.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mount} from '@vue/test-utils';
import {nextTick} from 'vue';
import {tour, configureTour, startTour, next, back, skip, finish, goTo, resolveRoute, selectorFor, tourProgress, shouldOffer, dismissOffer, setTourUser, syncTourPrefs} from '../src/v2/tour/engine.js';
import {DEFAULT_TOURS, validateTours, mergeTours, tourCommand, tourConfig} from '../src/v2/tour/tours.js';
import TourOverlay from '../src/v2/tour/TourOverlay.vue';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';

function memoryStorage() {
  const m = new Map();
  return {getItem: k => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: k => m.delete(k), m};
}
let path, nav, dom, storage, server;
/** A fake /me/preferences: grow-only like the API; down = unreachable. */
function fakeServer() {
  const srv = {tour: {offered: false, tours: {}}, down: false, puts: []};
  srv.fetch = async () => { if (srv.down) throw new Error('offline'); return {tour: JSON.parse(JSON.stringify(srv.tour))}; };
  srv.save = async t => {
    if (srv.down) throw new Error('offline');
    srv.puts.push(t);
    srv.tour.offered = srv.tour.offered || Boolean(t.offered);
    for (const [k, v] of Object.entries(t.tours || {})) if (srv.tour.tours[k] !== 'done') srv.tour.tours[k] = v;
    return {tour: JSON.parse(JSON.stringify(srv.tour))};
  };
  return srv;
}
const def = {id: 'demo', title: 'Demo tour', steps: [
  {id: 'one', title: 'One', text: 'First.', route: '/myspace/records', target: 'a'},
  {id: 'two', title: 'Two', text: 'Second.', route: '/records/workspace/locations', target: 'b'},
  {id: 'three', title: 'Three', text: 'Third.', route: '/records/workspace/runs/{bundle}/delivery', target: 'gone', fallback: 'Generate a bundle first.'},
]};
const el = () => { const d = document.createElement('div'); document.body.appendChild(d); return d; };

beforeEach(() => {
  path = '/myspace/records'; nav = []; storage = memoryStorage(); server = fakeServer();
  dom = {'[data-tour="a"]': el(), '[data-tour="b"]': el()};
  configureTour({navigate: to => { nav.push(to); path = to.split('?')[0]; }, currentPath: () => path, query: s => dom[s] || null,
    timeout: 60, interval: 5, sleep: ms => new Promise(r => setTimeout(r, ms)), latestBundle: () => 'bdl_1', storage: () => storage, fetchPrefs: () => server.fetch(), savePrefs: t => server.save(t)});
  setTourUser('usr_1');
});
afterEach(() => { skip(); configureTour(null); document.body.innerHTML = ''; vi.unstubAllGlobals(); window.history.replaceState(null, '', '/'); });

test('a step navigates to its route only when needed, waits for its anchor and is announced', async () => {
  expect(await startTour(def)).toBe(true);
  expect(nav).toEqual([]); // already on MySpace
  expect(tour.phase).toBe('shown');
  expect(tour.target).toBe(dom['[data-tour="a"]']);
  expect(tour.announce).toBe('Step 1 of 3: One');
  await next();
  expect(nav).toEqual(['/records/workspace/locations']);
  expect(tour.index).toBe(1);
  expect(tour.target).toBe(dom['[data-tour="b"]']);
  await back();
  expect(nav.at(-1)).toBe('/myspace/records');
  expect(tour.index).toBe(0);
  await back(); // nothing before the first step
  expect(tour.index).toBe(0);
});

test('an anchor that appears late is waited for', async () => {
  delete dom['[data-tour="b"]'];
  await startTour(def);
  setTimeout(() => { dom['[data-tour="b"]'] = el(); }, 20);
  await next();
  expect(tour.phase).toBe('shown');
});

test('a missing anchor does not break the tour: the step says what to do instead', async () => {
  await startTour(def);
  await goTo(2);
  expect(nav.at(-1)).toBe('/records/workspace/runs/bdl_1/delivery'); // {bundle} is the latest generated bundle
  expect(tour.phase).toBe('missing');
  expect(tour.target).toBe(null);
  expect(tour.announce).toBe('Step 3 of 3: Three');
  await next(); // Finish
  expect(tour.active).toBe(false);
  expect(tour.announce).toBe('Tour finished.');
});

test('{bundle} falls back to a draft run; anchors become attribute selectors only', () => {
  configureTour({latestBundle: () => null});
  expect(resolveRoute('/records/workspace/runs/{bundle}/preview')).toBe('/records/workspace/runs/new/preview');
  expect(selectorFor('run-sources')).toBe('[data-tour="run-sources"]');
  expect(selectorFor('x"]')).toBe('[data-tour="x]"]');
  expect(selectorFor('')).toBe(null);
});

test('moving on before a slow step settles cancels the older wait', async () => {
  delete dom['[data-tour="b"]'];
  await startTour(def);
  const slow = goTo(1);
  await goTo(0);
  await slow;
  expect(tour.index).toBe(0);
  expect(tour.phase).toBe('shown');
});

test('progress per user: finished, skipped, and the first-sign-in offer shown once', async () => {
  expect(shouldOffer('usr_1')).toBe(true);
  await startTour(def);
  finish();
  expect(tourProgress('usr_1').tours.demo).toBe('done');
  expect(shouldOffer('usr_1')).toBe(false);
  expect(shouldOffer('usr_2')).toBe(true);
  dismissOffer('usr_2');
  expect(shouldOffer('usr_2')).toBe(false);
  await startTour({...def, id: 'other'});
  skip();
  expect(tourProgress('usr_1').tours.other).toBe('skipped');
  await startTour(def);
  skip(); // a tour once done stays done
  expect(tourProgress('usr_1').tours.demo).toBe('done');
  expect(shouldOffer('')).toBe(false); // no user, no offer
});

test('progress is kept on the server: the offer does not come back on another device', async () => {
  dismissOffer('usr_1');
  await vi.waitFor(() => expect(server.tour.offered).toBe(true));
  await startTour(def);
  finish();
  await vi.waitFor(() => expect(server.tour.tours.demo).toBe('done'));
  // a second device: empty browser storage, same user
  storage = memoryStorage();
  setTourUser('usr_3'); setTourUser('usr_1'); // forget the synced copy
  expect(shouldOffer('usr_1')).toBe(true); // before the sync only this (empty) browser is known
  await syncTourPrefs('usr_1');
  expect(shouldOffer('usr_1')).toBe(false);
  expect(tourProgress('usr_1').tours.demo).toBe('done');
  // and the server's copy is now in this browser too, for offline use
  server.down = true;
  setTourUser('usr_3'); setTourUser('usr_1');
  expect(shouldOffer('usr_1')).toBe(false);
});

test('offline: progress is kept in this browser and sent up at the next sync; done is never undone', async () => {
  server.down = true;
  await syncTourPrefs('usr_1'); // unreachable: no throw
  dismissOffer('usr_1');
  await startTour(def);
  skip();
  expect(shouldOffer('usr_1')).toBe(false);
  expect(server.tour.offered).toBe(false);
  server.down = false;
  server.tour.tours.demo = 'done'; // finished on another device meanwhile
  await syncTourPrefs('usr_1');
  expect(server.tour.offered).toBe(true);
  expect(server.tour.tours.demo).toBe('done');
  expect(tourProgress('usr_1').tours.demo).toBe('done');
  expect(server.puts.at(-1)).toEqual({offered: true, tours: {}}); // the skip was not sent over the done
});

test('blocked storage never breaks the tour', async () => {
  configureTour({storage: () => { throw new Error('denied'); }});
  expect(tourProgress('usr_1')).toEqual({offered: false, tours: {}});
  expect(() => dismissOffer('usr_1')).not.toThrow();
  await startTour(def);
  expect(() => finish()).not.toThrow();
});

test('a preview does not record progress', async () => {
  await startTour(def, {preview: true});
  expect(tour.preview).toBe(true);
  finish();
  expect(tourProgress('usr_1').tours).toEqual({});
  expect(server.puts).toEqual([]);
});

test('overlay: dialog with step x of y; arrows move, Esc ends; Tab stays in the dialog; focus returns', async () => {
  const opener = document.createElement('button'); opener.textContent = 'opener'; document.body.appendChild(opener); opener.focus();
  const w = mount(TourOverlay, {attachTo: document.body});
  await startTour(def);
  await nextTick(); await nextTick();
  const pop = w.find('[data-test=tour-pop]');
  expect(pop.attributes('role')).toBe('dialog');
  expect(pop.attributes('aria-modal')).toBe('true');
  expect(w.find('[data-test=tour-count]').text()).toBe('Step 1 of 3');
  expect(w.find('[data-test=tour-live]').text()).toBe('Step 1 of 3: One');
  expect(w.find('[data-tour-back]').attributes('disabled')).toBeDefined();
  window.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowRight'}));
  await vi.waitFor(() => expect(tour.index).toBe(1));
  window.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowLeft'}));
  await vi.waitFor(() => expect(tour.index).toBe(0));
  await nextTick();
  // Tab from the last control wraps to the first one inside the dialog
  const btns = w.findAll('[data-test=tour-pop] button:not([disabled])');
  btns.at(-1).element.focus();
  window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Tab', bubbles: true}));
  expect(w.find('[data-test=tour-pop]').element.contains(document.activeElement)).toBe(true);
  window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape'}));
  await nextTick();
  expect(tour.active).toBe(false);
  expect(w.find('[data-test=tour]').exists()).toBe(false);
  expect(w.find('[data-test=tour-live]').text()).toBe('Tour closed.');
  expect(document.activeElement).toBe(opener);
  w.unmount();
});

test('overlay: a missing anchor shows the fallback and the persona note', async () => {
  const w = mount(TourOverlay, {attachTo: document.body});
  await startTour({id: 'p', title: 'P', steps: [{id: 'x', title: 'X', text: 'Approve here.', target: 'nowhere', persona: 'Sign in as the reviewer.', fallback: 'Ask a reviewer.'}]});
  await nextTick();
  expect(w.find('[data-test=tour-missing]').text()).toContain('Ask a reviewer.');
  expect(w.find('[data-test=tour-persona]').text()).toContain('Sign in as the reviewer.');
  expect(w.find('[data-tour-next]').text()).toBe('Finish');
  w.unmount();
});

test('built-in tours pass the same checks as the server; the end-to-end tour follows the journey', () => {
  expect(validateTours({tours: DEFAULT_TOURS})).toEqual({});
  const ids = DEFAULT_TOURS.map(t => t.id);
  expect(ids).toEqual(expect.arrayContaining(['end-to-end', 'returns-desk', 'register-builder', 'admin-settings']));
  const e2e = DEFAULT_TOURS.find(t => t.id === 'end-to-end').steps.map(s => s.id);
  expect(e2e).toEqual(['welcome', 'companies', 'locations', 'context', 'applicability', 'data', 'classic', 'source-review', 'mapping', 'validation', 'generate', 'approve', 'sign', 'lock', 'deliver', 'returns']);
  expect(DEFAULT_TOURS.find(t => t.id === 'end-to-end').steps.find(s => s.id === 'approve').persona).toContain('reviewer.demo@records.example');
});

test('definition checks: anchors, routes and text', () => {
  const one = s => validateTours({tours: [{id: 't', title: 'T', steps: [{id: 's', title: 'S', text: 'x', ...s}]}]});
  expect(one({target: 'div > .x'})).toHaveProperty(['tours[0].steps[0].target']);
  expect(one({route: 'https://evil.example'})).toHaveProperty(['tours[0].steps[0].route']);
  expect(one({route: '//evil.example'})).toHaveProperty(['tours[0].steps[0].route']);
  expect(one({text: '<b>x</b>'})).toHaveProperty(['tours[0].steps[0].text']);
  expect(one({title: ''})).toHaveProperty(['tours[0].steps[0].title']);
  expect(one({route: '/records/workspace/runs/{bundle}/delivery', target: 'delivery'})).toEqual({});
  expect(validateTours({tours: [{id: 't', title: 'T', steps: []}]})).toHaveProperty(['tours[0].steps']);
  expect(validateTours({})).toHaveProperty('data');
});

test('published tours override the built-in ones by id; disabled tours and steps drop out', () => {
  const merged = mergeTours([
    {id: 'returns-desk', title: 'Returns (edited)', steps: [{id: 'a', title: 'A', text: 'x'}, {id: 'b', title: 'B', text: 'y', enabled: false}]},
    {id: 'admin-settings', title: 'Off', enabled: false, steps: [{id: 'a', title: 'A', text: 'x'}]},
    {id: 'custom', title: 'Custom', steps: [{id: 'a', title: 'A', text: 'x'}]},
  ]);
  const by = Object.fromEntries(merged.map(t => [t.id, t]));
  expect(by['returns-desk'].title).toBe('Returns (edited)');
  expect(by['returns-desk'].steps.map(s => s.id)).toEqual(['a']);
  expect(by['admin-settings'].enabled).toBe(false);
  expect(by.custom).toBeTruthy();
  expect(by['end-to-end'].steps.length).toBe(16);
});

test('chat commands that start a tour', () => {
  expect(tourCommand('start tour')).toBe('end-to-end');
  expect(tourCommand('Show me how')).toBe('end-to-end');
  expect(tourCommand('take the tour please')).toBe('end-to-end');
  expect(tourCommand('tour of the returns desk')).toBe('returns-desk');
  expect(tourCommand('show me how the register builder works')).toBe('register-builder');
  expect(tourCommand('admin settings tour')).toBe('admin-settings');
  expect(tourCommand("what's due this month")).toBe(null);
  expect(tourCommand('show overdue returns')).toBe(null);
});

// ---- MySpace entry points (mock API) ----
const READ = ['workspace.read', 'run.read', 'source.read', 'output.read', 'repository.read', 'return.read', 'location.read', 'organization.read', 'approval.read', 'billing.read'];
const me = {me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: [...READ, 'source.write', 'output.create'], location_ids: []}};

test('MySpace: the first-sign-in offer, "Take the tour" and the "start tour" chat command', async () => {
  configureTour(null);
  vi.stubGlobal('localStorage', memoryStorage());
  tourConfig.loaded = false;
  const {w, mock} = await mountAt('/myspace/records', me);
  await settle(20);
  expect(w.find('[data-test=tour-offer]').exists()).toBe(true);
  expect(apiCalls(mock, 'GET', '/tours')).toHaveLength(1);
  await w.find('[data-test=tour-offer-later]').trigger('click');
  expect(w.find('[data-test=tour-offer]').exists()).toBe(false);
  expect(w.find('[data-test=ms-take-tour]').text()).toContain('Take the tour');
  // the chat command starts the tour and says so
  const ta = w.find('textarea#ms-ask');
  await ta.setValue('start tour');
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
  expect(w.findAll('[data-test=msg-assistant]').at(-1).text()).toContain('Starting the guided tour');
  await vi.waitFor(() => expect(tour.active).toBe(true));
  expect(tour.def.id).toBe('end-to-end');
  skip();
  w.unmount();
});
const mountAt = (...a) => mountRaw(...a);
