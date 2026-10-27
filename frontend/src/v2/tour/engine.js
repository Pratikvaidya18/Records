// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Guided tour engine: which tour and step is shown, navigation between
// routes, waiting for a step's anchor (data-tour="…") to appear, and what a
// step says when its anchor never appears. The overlay (TourOverlay.vue)
// only draws this state. Progress per user ("offered", tours finished) is
// kept in this browser: there is no per-user preference store on the server.
import {reactive} from 'vue';
import {navigate, route} from '../router.js';
import {store} from '../store.js';
import {loadTours, findTour, tourConfig} from './tours.js';

export const tour = reactive({
  active: false, def: null, index: 0,
  phase: 'idle', // navigating | waiting | shown | missing
  target: null, // the anchored element, when shown
  announce: '', preview: false,
});

const defaults = () => ({
  navigate,
  currentPath: () => route.path || window.location.pathname,
  query: sel => document.querySelector(sel),
  timeout: 6000,
  interval: 100,
  sleep: ms => new Promise(r => setTimeout(r, ms)),
  latestBundle: () => {
    const done = (store.bundles || []).filter(b => ['done', 'partial'].includes(b.status));
    return done.sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || '')))[0]?.id || null;
  },
  storage: () => window.localStorage,
});
let deps = defaults();
/** Tests replace navigation, the DOM query, timing and storage. */
export function configureTour(d) { deps = d ? {...deps, ...d} : defaults(); }

export const selectorFor = target => target ? `[data-tour="${String(target).replace(/["\\]/g, '')}"]` : null;
export function resolveRoute(r) {
  if (!r) return '';
  if (!r.includes('{bundle}')) return r;
  return r.replaceAll('{bundle}', encodeURIComponent(deps.latestBundle() || 'new'));
}
const pathOf = r => r.split('?')[0].replace(/\/+$/, '') || '/';

function visible(el) {
  if (!el || !el.isConnected) return false;
  if (typeof el.getClientRects !== 'function') return true;
  // jsdom has no layout: an element counts as visible when it is in the document
  if (/jsdom/i.test(navigator.userAgent || '')) return true;
  const r = el.getBoundingClientRect();
  return r.width > 0 && r.height > 0;
}

/** Poll for the element until it appears or the timeout; null when it never does. */
export async function waitForTarget(sel, token) {
  if (!sel) return null;
  const end = Date.now() + deps.timeout;
  for (;;) {
    if (token !== seq) return null;
    const el = deps.query(sel);
    if (visible(el)) return el;
    if (Date.now() >= end) return null;
    await deps.sleep(deps.interval);
  }
}

let seq = 0;
const total = () => tour.def?.steps?.length || 0;
export const currentStep = () => tour.def?.steps?.[tour.index] || null;

/** Show step i: navigate to its route, wait for its anchor, then show it (or its fallback). */
export async function goTo(i) {
  if (!tour.def) return;
  const n = total();
  if (i < 0 || i >= n) return;
  const token = ++seq;
  tour.index = i;
  tour.target = null;
  const step = tour.def.steps[i];
  const to = resolveRoute(step.route);
  if (to && pathOf(to) !== pathOf(deps.currentPath())) {
    tour.phase = 'navigating';
    deps.navigate(to);
  }
  tour.phase = 'waiting';
  tour.announce = `Step ${i + 1} of ${n}: ${step.title}. Loading…`;
  const el = step.target ? await waitForTarget(selectorFor(step.target), token) : null;
  if (token !== seq || !tour.active) return;
  if (step.target && !el) {
    tour.phase = 'missing';
  } else {
    tour.phase = 'shown';
    tour.target = el;
  }
  tour.announce = `Step ${i + 1} of ${n}: ${step.title}`;
}

/** Start a tour by id (or a definition, for the admin preview). */
export async function startTour(idOrDef, {preview = false} = {}) {
  let def = typeof idOrDef === 'object' ? idOrDef : null;
  if (!def) {
    if (!tourConfig.loaded) await loadTours();
    def = findTour(idOrDef);
  }
  if (!def || !def.steps?.length) return false;
  tour.def = def;
  tour.preview = preview;
  tour.active = true;
  await goTo(0);
  return true;
}

export function next() {
  if (!tour.active) return;
  if (tour.index >= total() - 1) return finish();
  return goTo(tour.index + 1);
}
export function back() {
  if (!tour.active || tour.index === 0) return;
  return goTo(tour.index - 1);
}
function end(done) {
  if (!tour.active) return;
  if (!tour.preview && tour.def) markTour(tour.def.id, done ? 'done' : 'skipped');
  seq++;
  Object.assign(tour, {active: false, def: null, index: 0, phase: 'idle', target: null, preview: false,
    announce: done ? 'Tour finished.' : 'Tour closed.'});
}
export const finish = () => end(true);
export const skip = () => end(false);

// ---- progress per user (this browser) ----
const KEY = userId => 'records.tour.v1.' + (userId || 'anon');
export function tourProgress(userId) {
  try { const v = JSON.parse(deps.storage().getItem(KEY(userId)) || '{}'); return v && typeof v === 'object' ? v : {}; }
  catch { return {}; }
}
function saveProgress(userId, v) {
  try { deps.storage().setItem(KEY(userId), JSON.stringify(v)); } catch { /* storage unavailable: the offer may show again */ }
}
let currentUser = '';
export function setTourUser(id) { currentUser = id || ''; }
export function markTour(tourId, state) {
  const p = tourProgress(currentUser);
  p.tours = {...(p.tours || {}), [tourId]: state};
  p.offered = true;
  saveProgress(currentUser, p);
}
/** The first-sign-in offer: shown until the user takes or dismisses it. */
export const shouldOffer = userId => Boolean(userId) && !tourProgress(userId).offered;
export function dismissOffer(userId) { const p = tourProgress(userId); p.offered = true; saveProgress(userId, p); }
