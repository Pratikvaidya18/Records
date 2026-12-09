// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Shared helpers for workstream A's organisation screens.
import {api, asList, session} from '../api.js';
import {wctx} from '../workContext.js';
import {STATES, UNION_TERRITORIES} from '../constants.js';

export const ALL_STATES = [...STATES, ...UNION_TERRITORIES.map(u => u.value)];

export const LEGAL_FORM_LABEL = {
  private_limited: 'Private limited company', public_limited: 'Public limited company', llp: 'Limited liability partnership', partnership: 'Partnership firm',
  proprietorship: 'Proprietorship', trust: 'Trust', society: 'Society', government: 'Government body', other: 'Other',
};
export const REG_LABEL = {
  pf_code: 'PF establishment code', esi_code: 'ESIC employer code', factory_licence: 'Factory licence number', se: 'Shops & Establishments registration',
  clra_licence: 'CLRA contractor licence', clra_pe_registration: 'CLRA principal employer registration', bocw_registration: 'BOCW registration',
  bocw_cess: 'BOCW cess details', pt_registration: 'Professional tax registration', lwf_registration: 'Labour welfare fund registration',
  clra_rc: 'CLRA registration certificate (principal employer)', ismw_licence: 'ISMW licence', pf_subcode: 'PF sub-code', esi_subcode: 'ESIC sub-code', pe_site_code: 'Principal employer site code',
  lin: 'Labour Identification Number (LIN)',
};
// The order CL-COMP-02 lists the compliance ids in.
export const COMPANY_REG_KEYS = ['pf_code', 'esi_code', 'factory_licence', 'se', 'clra_pe_registration', 'bocw_registration', 'bocw_cess', 'pt_registration', 'lwf_registration'];
// Item 1 (9 Dec 2026): the right is tenant.create, held by company, group,
// consultant and contractor administrators and the Karma vertical head; a
// custom role gets it through the "Create a new group" tick (grp.create).
export const CREATE_GROUP_DENIED = 'Your role does not include the right to create a group. Ask an administrator to add it under Access.';
export const GROUP_NAME_HINT = 'Up to 160 characters. You cannot reuse the name of another group you belong to.';
export const GROUP_SWITCH_NOTE = 'You will be switched into the new group and join it as group administrator.';
// Item 8 (D7): the company signatory prints under the employer's signature line.
export const SIGNATORY_HINT = 'Printed under the signature line on registers. Leave blank to sign by hand.';
// Item 9 (D8): LIN is plain text, trimmed, up to 80 characters; its format is not checked.
export const LIN_HINT = 'Labour Identification Number (LIN, Shram Suvidha). Printed as the registration number on the Labour Code registers that ask for the LIN.';
export const LIN_PLACEHOLDER = 'As on your Shram Suvidha registration';
export const KIND_LABEL = {company: 'Company', client: 'Client', employer: 'Contractor employer'};
export const companyPath = (id, tail = '') => `/records/workspace/organizations/${encodeURIComponent(id)}${tail}`;
// Unknown keys still read as words (e.g. "state_registration" → "State registration"), never as a raw key.
export const regLabel = k => REG_LABEL[k] || String(k || '').replace(/_/g, ' ').replace(/^./, c => c.toUpperCase());
export const label = s => String(s || '').replace(/_/g, ' ').replace(/^./, c => c.toUpperCase());

/** The ApiError's per-field messages (422 errors[]), else its message. */
export function errorList(e) {
  if (!e) return [];
  const xs = e.body?.errors;
  return Array.isArray(xs) && xs.length ? xs : [e.message];
}

/**
 * Resolve a route's :organizationId to an entity id: an entity id is used
 * as is; the org id, "current" or "select" mean the active entity, else the
 * organisation's own (default) entity.
 */
export async function resolveEntityId(param) {
  const list = await api('/entities');
  const items = asList(list, 'items');
  if (items.some(e => e.id === param)) return {id: param, items, list};
  const id = wctx.context.entity_id && items.some(e => e.id === wctx.context.entity_id) ? wctx.context.entity_id : list.default_entity_id || items[0]?.id || '';
  return {id, items, list, fallback: Boolean(param && param !== 'current' && param !== 'select' && param !== session.org?.id)};
}

// Fallback wording for the location hints; the server's own copy
// (location_code_hint, se_hint from GET /entities/{id}/locations, built in
// backend/platform/location_hints.go and establishment_alias.go) wins when it is loaded.
export const LOCATION_HINTS = {
  code: '2 to 20 characters: letters, digits, - and _, no spaces (e.g. PNQ01). Stored in capitals',
  se: 'S&E (Shops and Establishments) is not a separate type: use shop and/or commercial (bulk upload: se). S&E, Shops & Establishments, Shop and Commercial are all accepted and mean the same.',
};
