// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// MySpace answers for workstream N: "what's due this week", "what's overdue"
// and "penalty for late PF". Read-only: the numbers come from
// /alerts/summary and /alerts/penalties; penalty answers are reference
// material with sources and never an amount for the organisation.
import {can} from './nav.js';
import {AP, CAL_KIND, getSummary, getPenalties, FAMILY_OF, VERIFY} from './alerts.js';

const denied = (what, cap) => ({text: `Your role cannot ${what} (${cap}).`, card: null});
const row = i => ({id: i.id, title: String(i.title || '').slice(0, 110), kind: CAL_KIND[i.kind] || i.kind, location: i.location_name || '', due: i.due_date, days: i.days_until, href: i.link, exposure: i.exposure || ''});

export async function dueWeekAnswer() {
  if (!can('alerts.read')) return denied('read the compliance calendar', 'alerts.read');
  const r = await getSummary(7);
  const n = r.due.length;
  const text = n ? `${n} item${n === 1 ? ' is' : 's are'} due in the next 7 days (to ${r.until})${r.overdue.length ? `, and ${r.overdue.length} ${r.overdue.length === 1 ? 'is' : 'are'} already overdue` : ''}.` : `Nothing is due in the next 7 days${r.overdue.length ? `, but ${r.overdue.length} item${r.overdue.length === 1 ? ' is' : 's are'} overdue` : ''}.`;
  return {text, card: {type: 'alerts_due', mode: 'due', items: r.due.slice(0, 8).map(row), href: AP.calendar}};
}

export async function overdueAnswer() {
  if (!can('alerts.read')) return denied('read the compliance calendar', 'alerts.read');
  const r = await getSummary(7);
  const n = r.overdue.length;
  const text = n ? `${n} item${n === 1 ? ' is' : 's are'} overdue. Overdue items show the possible exposure from the penalty reference. ${VERIFY}` : 'Nothing is overdue.';
  return {text, card: {type: 'alerts_due', mode: 'overdue', items: r.overdue.slice(0, 8).map(row), href: AP.calendar}};
}

export async function penaltyAnswer(p, e = {}) {
  const family = FAMILY_OF[e.inspection] || '';
  const words = String(p?.text || '').toLowerCase();
  const fam = family || (/regist/.test(words) ? 'register_not_maintained' : /licen/.test(words) ? 'licence_lapsed' : /notice|display/.test(words) ? 'notice_not_displayed' : /return/.test(words) ? 'return_not_filed' : '');
  const r = await getPenalties(fam ? {family: fam} : {});
  const items = (r.items || []).slice(0, fam ? 6 : 4).map(x => ({id: x.id, obligation: x.obligation, provision: [x.provision_old, x.act_old].filter(Boolean).join(', '), code: [x.provision_code, x.act_code].filter(Boolean).join(', '),
    summary: x.penalty_summary, unsourced: Boolean(x.unsourced), source: x.sources?.[0]?.url || ''}));
  const label = fam ? (r.families || []).find(f => f.id === fam)?.label : '';
  const text = items.length ? `Here is what the reference library holds${label ? ' for “' + label.toLowerCase() + '”' : ''}. It is reference material from public sources, not a calculation for your organisation. ${VERIFY}` : 'The penalty reference has no entry for that yet.';
  return {text, card: {type: 'alerts_penalty', items, href: AP.penalties + (fam ? '?family=' + fam : ''), verify: VERIFY}};
}

