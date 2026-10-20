// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// MySpace answers for workstream I: "file PF challan", "renew CLRA licence",
// "inspection notice received". These needs belong to sister ComplyMgmt.ai
// modules; the answer opens the module when the organisation is subscribed,
// otherwise it shows the subscribe prompt (GET /modules/prompts).
import {can} from './nav.js';
import {getPrompt} from './connectors.js';

const WHAT = {challan: 'Statutory payments and challans', licence: 'Licence and registration renewals', inspection: 'Inspection notices'};

export async function moduleAnswer(need) {
  if (!can('module.read')) return {text: 'Your role cannot see the ComplyMgmt.ai modules (module.read).', card: null};
  const r = await getPrompt(need);
  const m = r.module;
  const text = m.state === 'subscribed'
    ? `${WHAT[need]} are handled in ${m.product}. Open it from here: Records passes your organisation, company and period, never personal data.`
    : `${WHAT[need]} are handled in ${m.product}, which your organisation is not subscribed to yet. Here is what it does and how to subscribe.`;
  return {text, card: {type: 'module_prompt', need, module: m.id, state: m.state}};
}
