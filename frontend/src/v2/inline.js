// "Inline on MySpace": while the user is on MySpace Records, a plain left
// click on a sidebar or right-rail item opens that work as a card in the
// conversation instead of leaving the page. This is the ONE place that
// decides it: RLink consults inlineClick(), AppShell asks inlineFor(screenId),
// RightRail passes its own item payloads. Links keep their real href, so
// Ctrl/Cmd/Shift/middle click and "open in new tab" still navigate, and every
// other page navigates exactly as before.
import {reactive} from 'vue';
import {route} from './router.js';

/** Sidebar screen id → the chat turn it starts on MySpace. */
export const INLINE_ON_MYSPACE = {
  HOME02: {intent: 'summary', text: 'Workspace overview'},
  HOME03: {intent: 'jobs', text: 'Work queue and history'},
  RUN01: {intent: 'runstart', text: 'Run details and scope', ref: {mode: 'run'}},
  RUN03: {intent: 'runstart', text: 'Upload or connect source', ref: {mode: 'run'}},
  RET01: {intent: 'returns', text: 'Returns overview'},
  RET03: {intent: 'returns', text: 'Obligations, reminders and filing evidence'},
  REP01: {intent: 'repository', text: 'Documents and evidence repository'},
  REP02: {intent: 'inspections', text: 'Inspection pack builder'},
};

/** The inline payload for a sidebar item, or null (unavailable items always navigate). */
export function inlineFor(screenId, status = 'live') {
  const m = INLINE_ON_MYSPACE[screenId];
  if (!m || status === 'unavailable') return null;
  return {...m, source: 'menu', screenId};
}

/** Requests waiting for MySpace to answer. MySpace consumes them in order. */
export const chatBus = reactive({queue: [], seq: 0});

export const onMySpace = () => route.name === 'HOME01';

/** A plain left click (no modifier, primary button, not already handled). */
export const plainClick = e => !(e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey);

/**
 * Handle a link click inline when on MySpace. Returns true when the click
 * became a chat turn (the caller must not navigate), false otherwise.
 */
export function inlineClick(e, payload) {
  if (!payload || !onMySpace() || !plainClick(e)) return false;
  e.preventDefault();
  chatBus.queue.push({...payload, source: payload.source || 'menu'});
  chatBus.seq++;
  return true;
}
