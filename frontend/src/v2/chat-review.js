// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// MySpace answers for workstream B: "show my approvals", "approve <bundle>"
// (opens the review card; it never approves by itself) and "who hasn't
// answered missing info". Read-only; every decision happens on the screen.
import {can, P} from './nav.js';
import {listApprovals, listRequests, reviewSubject, REVIEW_STATE} from './review.js';
import {refreshBundles, store, byNewest} from './store.js';

const denied = (what, cap) => ({text: `Your role cannot ${what} (${cap}).`, card: null});

export async function approvalsAnswer() {
  if (!can('approval.read')) return denied('read approvals', 'approval.read');
  const box = can('approval.decide') ? 'for_me' : 'mine';
  const r = await listApprovals({box});
  const items = (r.approvals || []).slice(0, 8).map(a => ({id: a.id, title: a.title || a.subject_id, state: a.state, by: a.requested_by_name, href: a.subject_type === 'bundle' ? P.run('approval', a.subject_id) : '/records/workspace/approvals'}));
  const n = box === 'for_me' ? r.counts?.pending_for_me || 0 : r.counts?.requested_by_me || 0;
  const text = box === 'for_me' ? (n ? `${n} approval${n === 1 ? '' : 's'} wait${n === 1 ? 's' : ''} for your decision.` : 'Nothing waits for your decision.')
    : (n ? `You requested ${n} approval${n === 1 ? '' : 's'}.` : 'You have not requested any approval yet.');
  return {text, card: {type: 'approvals', box, items, href: '/records/workspace/approvals'}};
}

export async function approveAnswer(p) {
  if (!can('approval.read')) return denied('read approvals', 'approval.read');
  let id = (String(p.text || '').match(/bdl_[0-9a-f]{24}/) || [])[0] || p.ref?.bundleId;
  if (!id) { await refreshBundles().catch(() => {}); id = byNewest(store.bundles || []).find(b => b.status === 'done' || b.status === 'partial')?.id; }
  if (!id) return {text: 'There is no generated bundle to review yet.', card: null};
  let sub;
  try { sub = await reviewSubject('bundle', id); } catch (e) { return {text: e.status === 404 ? `Bundle ${id} was not found in your organisation.` : e.message, card: null}; }
  const st = REVIEW_STATE[sub.review_state] || REVIEW_STATE.preview;
  const text = `Bundle ${id} is ${st.label.toLowerCase()}. I do not approve anything myself: open the review to see the exact version and record your decision with a note.`;
  return {text, card: {type: 'approve', bundleId: id, state: sub.review_state, stateLabel: st.label, version: sub.version_hash, href: P.run('approval', id), canDecide: can('approval.decide')}};
}

export async function unansweredAnswer() {
  if (!can('collection.read')) return denied('read information requests', 'collection.read');
  const r = await listRequests({status: 'open'});
  const items = (r.requests || []).map(x => ({id: x.id, title: x.title, who: x.assignee_name, due: x.due_date, answered: x.answered_count, total: x.item_count, href: P.run('requests', x.bundle_id) + '?request=' + encodeURIComponent(x.id)}));
  const who = [...new Set(items.map(i => i.who))];
  const text = items.length ? `${items.length} missing-information request${items.length === 1 ? ' is' : 's are'} not answered yet, waiting on ${who.join(', ')}.` : 'Every missing-information request has been answered.';
  return {text, card: {type: 'unanswered', items: items.slice(0, 8)}};
}
