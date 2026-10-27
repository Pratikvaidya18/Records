<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-SET-01 Settings and decisions (workstream K). One place for every
// business setting and decision: the effective value and the layer it comes
// from (organisation > environment > platform > built-in), change with a
// reason and a decision note, approval of sensitive keys by a second person,
// history with compare and rollback, and export/import between UAT and
// production. Legal data is listed read-only with the governed release that
// changes it. The server enforces every capability and scope.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, session} from '../../api.js';
import {when} from '../../components/admin/adminUi.js';
import {loadEnvSettings} from '../../settings.js';

const st = ref(null);
const err = ref(null);
const notice = ref('');
const q = ref('');
const area = ref('');
const busy = ref(false);
const editing = ref('');
const form = reactive({scope: '', env: 'uat', value: null, rows: [], reason: '', note: '', from: '', reset: false, provider: null, to: '', orgId: '', orgQ: ''});
const orgs = ref([]); // platform org picker (GET /settings/orgs)
const raise = reactive({key: '', notes: '', sent: ''}); // tenant: ask Karma for a higher limit
const testResult = ref(null);
const SECRET_REF = /^(env:[A-Z][A-Z0-9_]{1,80}|file:\/[A-Za-z0-9._/-]{1,200}|vault:[a-z0-9][a-z0-9/_.-]{1,120})$/;
const fieldErr = ref('');
const preview = ref(null);
const history = reactive({key: '', items: [], compare: []});
const decide = reactive({id: '', note: ''});
const io = reactive({exportScope: 'environment:uat', text: '', target: 'environment:prod', result: null, reason: '', note: ''});

const SOURCE_LABEL = {org: 'this organisation', environment: 'environment', platform: 'platform value', default: 'built-in default'};
const STATUS_LABEL = {applied: 'Applied', pending: 'Waiting for approval', rejected: 'Rejected', withdrawn: 'Withdrawn', stale: 'Not applied (stale)'};
const STATUS_CLASS = {applied: 'r-ok', pending: 'r-warn', rejected: 'r-err', withdrawn: '', stale: 'r-err'};

async function load() {
  err.value = null;
  try { st.value = await api('/settings'); } catch (e) { err.value = e; }
}
onMounted(load);

const items = computed(() => (st.value?.items || []).filter(it => {
  if (area.value && it.area !== area.value) return false;
  const s = q.value.trim().toLowerCase();
  if (!s) return true;
  return [it.key, it.label, it.description, it.decision?.id, it.decision?.title, it.area].filter(Boolean).join(' ').toLowerCase().includes(s);
}));
const groups = computed(() => {
  const out = [];
  for (const a of st.value?.areas || []) {
    const list = items.value.filter(it => it.area === a);
    if (list.length) out.push({area: a, list});
  }
  return out;
});
const canEditAny = it => Object.values(it.can_edit || {}).some(Boolean);
const show = v => (v === null || v === undefined ? '—' : typeof v === 'object' ? JSON.stringify(v) : String(v));
function showValue(it, v) {
  if (v === null || v === undefined) return 'inherited';
  if (it.schema?.unit === 'bytes' && typeof v === 'number') return `${Math.round(v / 1048576)} MB`;
  if (it.schema?.type === 'provider') return v.enabled ? `on · ${v.mode}` : 'off (or not stored: environment variables apply)';
  if (it.schema?.type === 'rule_overrides') { const n = Object.keys(v).length; return n ? `${n} rule override(s)` : 'catalogue as built (no overrides)'; }
  if (it.schema?.type === 'int_map') return (it.schema.keys || Object.keys(v)).filter(k => k in v).map(k => `${k} ${v[k]}`).join(', ');
  if (Array.isArray(v)) return v.join(', ');
  return String(v) + (it.schema?.unit && it.schema.unit !== 'bytes' ? ' ' + it.schema.unit : '');
}
function sourceText(eff) {
  if (!eff) return '';
  if (st.value && !st.value.platform) return eff.source === 'org' ? 'set by Karma for your organisation' : 'platform default'; // D-028 wording for tenants
  const base = SOURCE_LABEL[eff.source] || eff.source;
  return eff.source === 'environment' ? `${base} ${String(eff.scope_id).toUpperCase()}` : base;
}

// ---- editing ----
function startEdit(it) {
  editing.value = it.key; fieldErr.value = ''; preview.value = null; notice.value = '';
  const scopes = it.scopes.filter(s => it.can_edit[s]);
  Object.assign(form, {scope: scopes.includes('org') && !st.value.platform ? 'org' : scopes[0], env: st.value.environment || 'uat', reason: '', note: '', from: '', reset: false});
  const v = JSON.parse(JSON.stringify(it.effective?.value ?? it.default));
  form.value = it.schema.type === 'int_list' ? v.join(', ') : v;
  testResult.value = null;
  form.provider = it.schema.type === 'provider' ? {enabled: Boolean(v.enabled), mode: v.mode, fields: {...(v.fields || {})}} : null;
  form.rows = it.schema.type === 'rule_overrides' ? Object.entries(v || {}).map(([id, o]) => ({id, tier: o.tier || '', severity: o.severity || '', active: o.active === undefined ? '' : String(o.active)})) : [];
}
function buildValue(it) {
  const t = it.schema.type;
  if (t === 'int') return Number(form.value);
  if (t === 'int_list') return String(form.value).split(',').map(x => x.trim()).filter(Boolean).map(Number);
  if (t === 'int_map') return Object.fromEntries(Object.entries(form.value).map(([k, n]) => [k, Number(n)]));
  if (t === 'provider') {
    const fields = {};
    for (const f of providerFields(it)) { const x = String(form.provider.fields[f.name] || '').trim(); if (x) fields[f.name] = x; }
    return {enabled: form.provider.enabled, mode: form.provider.mode, fields};
  }
  if (t === 'rule_overrides') {
    const out = {};
    for (const r of form.rows) {
      if (!r.id.trim()) continue;
      const o = {};
      if (r.tier) o.tier = r.tier;
      if (r.severity) o.severity = r.severity;
      if (r.active !== '') o.active = r.active === 'true';
      out[r.id.trim()] = o;
    }
    return out;
  }
  return form.value;
}
/** Client-side range check; the server checks everything again. */
function localError(it, v) {
  const s = it.schema;
  const inRange = n => Number.isInteger(n) && n >= s.min && n <= s.max;
  if (s.type === 'int' && !inRange(v)) return `Enter a whole number from ${s.min} to ${s.max}.`;
  if (s.type === 'int_list' && (!v.length || v.length > 8 || !v.every(inRange))) return `Give 1 to 8 whole numbers from ${s.min} to ${s.max}, separated by commas.`;
  if (s.type === 'int_map' && !Object.values(v).every(inRange)) return `Each value must be a whole number from ${s.min} to ${s.max}.`;
  if (s.type === 'time' && !/^([01]\d|2[0-3]):[0-5]\d$/.test(v)) return 'Enter a time as HH:MM.';
  if (s.type === 'url' && !/^https:\/\//.test(v || '')) return 'Enter an https:// address.';
  if (s.type === 'provider') {
    for (const f of s.provider.fields.filter(f => !f.modes?.length || f.modes.includes(v.mode))) {
      const x = v.fields[f.name] || '';
      if ((f.kind === 'secret' || f.kind === 'secret_file') && x && !SECRET_REF.test(x)) return `${f.label}: give a reference (env:NAME, file:/path or vault:path), never the secret itself.`;
      if (v.enabled && f.required && !x) return `${f.label}: required when the provider is on.`;
    }
  }
  return '';
}
const scopeId = () => (form.scope === 'environment' ? form.env : form.scope === 'org' ? (st.value.platform ? form.orgId : st.value.org_id || '') : '');
async function findOrgs() {
  try { orgs.value = (await api('/settings/orgs?q=' + encodeURIComponent(form.orgQ.trim()))).items || []; } catch (e) { err.value = e; }
}
async function askHigher(it) {
  try {
    await api('/service/requests', {method: 'POST', body: {type: 'other', title: 'Higher limit: ' + it.label, notes: (raise.notes || 'Please raise this limit for our organisation.') + ' (setting ' + it.key + ', now ' + showValue(it, it.effective.value) + ')'}});
    raise.sent = it.key; raise.key = '';
  } catch (e) { err.value = e; }
}
async function runPreview(it) {
  fieldErr.value = ''; preview.value = null;
  const v = buildValue(it);
  const local = localError(it, v);
  if (local) { fieldErr.value = local; return; }
  try {
    const p = await api(`/settings/${encodeURIComponent(it.key)}/preview`, {method: 'POST', body: {value: v}});
    if (!p.valid) fieldErr.value = p.error; else preview.value = p.impact || {};
  } catch (e) { err.value = e; }
}
async function save(it) {
  fieldErr.value = ''; notice.value = '';
  const body = {scope: form.scope, scope_id: scopeId(), reason: form.reason, decision_note: form.note};
  if (form.from) body.effective_from = form.from;
  if (form.reset) body.reset = true;
  else {
    body.value = buildValue(it);
    const local = localError(it, body.value);
    if (local) { fieldErr.value = local; return; }
  }
  if (form.reason.trim().length < 3) { fieldErr.value = 'Say why (3 to 300 characters).'; return; }
  if (form.scope === 'org' && st.value.platform && !form.orgId) { fieldErr.value = 'Choose the organisation.'; return; }
  busy.value = true;
  try {
    const c = await api(`/settings/${encodeURIComponent(it.key)}`, {method: 'PUT', body});
    notice.value = c.status === 'pending'
      ? `${it.label}: change requested. It waits for approval by a second person before it takes effect.`
      : `${it.label}: change applied${body.effective_from ? ' from ' + body.effective_from : ''}.`;
    editing.value = '';
    await load(); loadEnvSettings(true);
  } catch (e) {
    if (e.status === 422) fieldErr.value = e.body?.fields?.value || e.body?.fields?.reason || e.message; else err.value = e;
  } finally { busy.value = false; }
}

// ---- providers ----
const providerFields = it => (it.schema.provider?.fields || []).filter(f => !f.modes?.length || f.modes.includes(form.provider?.mode));
async function testProvider(it) {
  testResult.value = null; fieldErr.value = '';
  const v = buildValue(it);
  const local = localError(it, v);
  if (local) { fieldErr.value = local; return; }
  try { testResult.value = await api(`/settings/providers/${encodeURIComponent(it.schema.provider.id)}/test`, {method: 'POST', body: {value: v, to: form.to}}); }
  catch (e) { if (e.status === 422) fieldErr.value = e.message; else err.value = e; }
}

// ---- approvals ----
async function decideChange(c, decision) {
  err.value = null; notice.value = '';
  try {
    await api(`/settings/changes/${encodeURIComponent(c.id)}/decision`, {method: 'POST', body: {decision, note: decide.id === c.id ? decide.note : ''}});
    notice.value = decision === 'approve' ? `Approved: ${c.key} is now in force.` : `Rejected: ${c.key} is unchanged.`;
    await load(); loadEnvSettings(true);
  } catch (e) { err.value = e; }
}
async function withdraw(c) {
  try { await api(`/settings/changes/${encodeURIComponent(c.id)}/withdraw`, {method: 'POST', body: {}}); await load(); } catch (e) { err.value = e; }
}

// ---- history, compare, rollback ----
async function openHistory(it) {
  if (history.key === it.key) { history.key = ''; return; }
  try { const h = await api(`/settings/${encodeURIComponent(it.key)}/history`); Object.assign(history, {key: it.key, items: h.items || [], compare: []}); } catch (e) { err.value = e; }
}
function toggleCompare(id) {
  const i = history.compare.indexOf(id);
  if (i >= 0) history.compare.splice(i, 1); else history.compare = [...history.compare.slice(-1), id];
}
const compared = computed(() => history.compare.map(id => history.items.find(c => c.id === id)).filter(Boolean));
async function rollback(it, c) {
  const reason = window.prompt?.(`Roll back ${it.label} to the value before this change? Say why:`) || '';
  if (reason.trim().length < 3) return;
  try {
    const r = await api(`/settings/changes/${encodeURIComponent(c.id)}/rollback`, {method: 'POST', body: {reason}});
    notice.value = r.status === 'pending' ? 'Rollback requested; it waits for approval.' : 'Rolled back: the earlier value is in force again.';
    history.key = ''; await load(); loadEnvSettings(true);
  } catch (e) { err.value = e; }
}

// ---- export / import ----
const splitScope = s => { const [scope, id] = s.split(':'); return {scope, scope_id: id || ''}; };
async function doExport() {
  try {
    const {scope, scope_id} = splitScope(io.exportScope);
    const d = await api(`/settings/export?scope=${scope}&scope_id=${scope_id}`);
    io.text = JSON.stringify(d, null, 2);
    try {
      const url = URL.createObjectURL(new Blob([io.text], {type: 'application/json'}));
      const a = document.createElement('a'); a.href = url; a.download = `records-settings-${io.exportScope.replace(':', '-')}.json`; a.click();
      URL.revokeObjectURL(url);
    } catch { /* jsdom or blocked: the JSON stays in the box below */ }
  } catch (e) { err.value = e; }
}
async function readFile(ev) { const f = ev.target.files?.[0]; if (f) io.text = await f.text(); }
async function doImport(apply) {
  err.value = null; io.result = null;
  let doc;
  try { doc = JSON.parse(io.text); } catch { err.value = 'The import is not valid JSON.'; return; }
  try {
    io.result = await api('/settings/import', {method: 'POST', body: {document: doc, ...splitScope(io.target), apply, reason: io.reason, decision_note: io.note}});
    if (apply) { notice.value = 'Imported. Sensitive settings wait for approval.'; await load(); loadEnvSettings(true); }
  } catch (e) { err.value = e; }
}
</script>

<template>
  <div class="r-adm r-settings">
    <div class="r-page-head" data-tour="settings"><div>
      <p class="r-eyebrow">{{ st?.platform ? 'Administration · Platform' : 'Organisation setup' }}</p>
      <h1>Settings and decisions</h1>
      <p>Every business setting and decision, with the value in force and where it comes from. Changes need a reason, are versioned and audited, and can be rolled back. Legal rates and dates are changed only through a reviewed rule release.</p>
    </div></div>
    <ApiAlert :error="err" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <div v-if="st" class="r-card r-adm-status r-set-env">
      <span>Environment: <strong data-test="env">{{ st.environment ? st.environment.toUpperCase() : 'not set (RECORDS_ENV)' }}</strong></span>
      <span class="r-small r-muted">Order: organisation value, then this environment's value, then the platform value, then the built-in default.</span>
    </div>

    <section v-if="st?.pending?.length" class="r-card r-section" aria-label="Waiting for approval" data-test="pending">
      <div class="r-card-head"><h2>Waiting for approval ({{ st.pending.length }})</h2></div>
      <ul class="r-actions-list">
        <li v-for="c in st.pending" :key="c.id">
          <span><strong class="r-mono">{{ c.key }}</strong> at {{ c.scope }}{{ c.scope_id ? ' ' + c.scope_id : '' }}: {{ c.old === null ? 'inherited' : show(c.old) }} → {{ show(c.new) }} · {{ c.requested_by }} · {{ c.reason }}<template v-if="c.decision_note"> · note: {{ c.decision_note }}</template></span>
          <span class="r-set-actions">
            <template v-if="st.can_approve">
              <input v-model="decide.note" :aria-label="'Review note for ' + c.key" placeholder="Review note" @focus="decide.id = c.id" />
              <button type="button" class="r-btn r-primary r-xs" @click="decideChange(c, 'approve')">Approve</button>
              <button type="button" class="r-btn r-xs" @click="decideChange(c, 'reject')">Reject</button>
            </template>
            <button v-if="c.requested_by === session.user?.email" type="button" class="r-btn r-xs" @click="withdraw(c)">Withdraw</button>
          </span>
        </li>
      </ul>
      <p class="r-xs r-muted">The person who requested a change cannot approve it. A request made against a value that has since changed is not applied.</p>
    </section>

    <div v-if="st" class="r-set-filters">
      <label class="r-field"><span>Search</span><input v-model="q" type="search" placeholder="Key, label or decision (e.g. D-020)" aria-label="Search settings" /></label>
      <label class="r-field"><span>Area</span><select v-model="area" aria-label="Area"><option value="">All areas</option><option v-for="a in st.areas" :key="a" :value="a">{{ a }}</option></select></label>
    </div>
    <p v-if="st && !groups.length" class="r-muted">No setting matches.</p>

    <section v-for="g in groups" :key="g.area" class="r-section">
      <h2>{{ g.area }}</h2>
      <article v-for="it in g.list" :key="it.key" class="r-card r-set-item" :data-key="it.key">
        <header class="r-set-head">
          <div>
            <h3>{{ it.label }}</h3>
            <p class="r-xs r-muted r-mono">{{ it.key }}</p>
          </div>
          <div class="r-set-badges">
            <span v-if="it.decision" class="r-badge r-teal" :title="it.decision.title" data-test="decision">{{ it.decision.id }} · {{ it.decision.title }}</span>
            <span v-if="it.sensitive" class="r-badge r-warn">Needs approval</span>
            <span v-if="it.kind === 'governed'" class="r-badge">Legal data · governed release</span>
            <span v-if="it.kind === 'external'" class="r-badge">Versioned on its own screen</span>
          </div>
        </header>
        <p class="r-small">{{ it.description }}</p>
        <details v-if="it.schema?.type === 'provider'" class="r-set-help r-xs" data-test="provider-help">
          <summary>How to set it up <span class="r-badge" :class="it.schema.provider.adapter === 'wired' ? 'r-ok' : 'r-warn'">{{ it.schema.provider.adapter === 'wired' ? 'Adapter in this build' : 'Configuration only: no adapter yet' }}</span></summary>
          <p><strong>Where to get the credentials:</strong> {{ it.schema.provider.where }}</p>
          <p><strong>Owner decision needed:</strong> {{ it.schema.provider.decision }}</p>
          <p><strong>Test connection:</strong> {{ it.schema.provider.test }}</p>
          <p><strong>Secrets:</strong> {{ it.schema.secret_reference_help }}</p>
        </details>

        <template v-if="it.kind === 'editable'">
          <p class="r-set-eff" data-test="effective">In force: <strong>{{ showValue(it, it.effective.value) }}</strong>
            <span class="r-badge" :class="it.effective.source === 'default' ? '' : 'r-teal'">{{ sourceText(it.effective) }}</span>
            <span v-if="it.effective.set_by" class="r-xs r-muted">set by {{ it.effective.set_by }} · {{ when(it.effective.set_at) }}</span></p>
          <details v-if="Object.keys(it.layers || {}).length" class="r-xs">
            <summary>Values per layer</summary>
            <ul class="r-set-layers">
              <li v-if="'org' in it.layers">Organisation: {{ it.layers.org ? showValue(it, it.layers.org.value) : 'not set' }}</li>
              <li v-for="(v, e) in (it.layers.environment || {})" :key="e">Environment {{ e.toUpperCase() }}: {{ v ? showValue(it, v.value) : 'not set' }}</li>
              <li v-if="'platform' in it.layers">Platform: {{ it.layers.platform ? showValue(it, it.layers.platform.value) : 'not set' }}</li>
              <li>Built-in default: {{ showValue(it, it.default) }}</li>
            </ul>
          </details>
          <p v-for="s in it.scheduled" :key="s.change_id" class="r-xs r-warn-text">Scheduled from {{ s.effective_from }} ({{ s.scope }} {{ s.scope_id }}): {{ showValue(it, s.value) }}</p>
          <p v-for="c in it.pending" :key="c.id" class="r-xs">Waiting for approval: {{ showValue(it, c.new) }} requested by {{ c.requested_by }}</p>
          <p class="r-xs r-muted">Read by: {{ it.read_by }}</p>
          <div v-if="!st.platform && !it.can_edit?.org && it.scopes.includes('org')" class="r-xs" data-test="request-higher">
            <p class="r-muted">Only Karma can change this for your organisation.</p>
            <p v-if="raise.sent === it.key" class="r-alert r-ok" role="status">Request sent to Karma. You can follow it under Managed service requests.</p>
            <template v-else-if="raise.key === it.key">
              <label class="r-field"><span>What do you need, and why?</span><textarea v-model="raise.notes" rows="2" maxlength="1000" aria-label="Why a higher limit"></textarea></label>
              <button type="button" class="r-btn r-xs r-primary" @click="askHigher(it)">Send to Karma</button>
            </template>
            <button v-else type="button" class="r-btn r-xs" @click="raise.key = it.key">Request a higher limit</button>
          </div>
          <div class="r-set-actions">
            <button v-if="canEditAny(it)" type="button" class="r-btn r-xs" @click="editing === it.key ? (editing = '') : startEdit(it)">{{ editing === it.key ? 'Cancel' : 'Change' }}</button>
            <button type="button" class="r-btn r-xs" @click="openHistory(it)">{{ history.key === it.key ? 'Hide history' : 'History' }}</button>
          </div>

          <form v-if="editing === it.key" class="r-set-form" :aria-label="'Change ' + it.label" novalidate @submit.prevent="save(it)">
            <div class="r-form-grid">
              <label class="r-field"><span>Where</span>
                <select v-model="form.scope" aria-label="Scope">
                  <option v-for="s in it.scopes.filter(x => it.can_edit[x])" :key="s" :value="s">{{ s === 'org' ? (st.platform ? 'One organisation (Karma sets it for them)' : 'This organisation') : s === 'environment' ? 'One environment' : 'Platform (all environments)' }}</option>
                </select></label>
              <template v-if="form.scope === 'org' && st.platform">
                <label class="r-field"><span>Find an organisation</span><input v-model="form.orgQ" aria-label="Find an organisation" placeholder="Name or id" @keyup.enter="findOrgs" @change="findOrgs" /></label>
                <label class="r-field"><span>Organisation</span><select v-model="form.orgId" aria-label="Organisation"><option value="">Choose…</option><option v-for="o in orgs" :key="o.id" :value="o.id">{{ o.name }} ({{ o.kind }})</option></select></label>
              </template>
              <label v-if="form.scope === 'environment'" class="r-field"><span>Environment</span>
                <select v-model="form.env" aria-label="Environment"><option v-for="e in st.environments" :key="e" :value="e">{{ e.toUpperCase() }}</option></select></label>
              <label class="r-field"><span>Effective from (optional)</span><input v-model="form.from" type="date" aria-label="Effective from" /></label>
            </div>
            <label class="r-field r-check"><input v-model="form.reset" type="checkbox" /> <span>Remove this layer's value (inherit)</span></label>
            <template v-if="!form.reset">
              <label v-if="it.schema.type === 'int'" class="r-field"><span>Value{{ it.schema.unit ? ' (' + it.schema.unit + ')' : '' }} — {{ it.schema.min }} to {{ it.schema.max }}</span>
                <input v-model.number="form.value" type="number" :min="it.schema.min" :max="it.schema.max" aria-label="Value" /></label>
              <div v-else-if="it.schema.type === 'provider'" class="r-set-provider" data-test="provider-form">
                <label class="r-field r-check"><input v-model="form.provider.enabled" type="checkbox" aria-label="Provider on" /> <span>On in this layer</span></label>
                <label class="r-field"><span>Mode</span><select v-model="form.provider.mode" aria-label="Mode"><option v-for="m in it.schema.provider.modes" :key="m" :value="m">{{ m }}</option></select></label>
                <div class="r-form-grid">
                  <label v-for="f in providerFields(it)" :key="f.name" class="r-field"><span>{{ f.label }}{{ f.required ? ' *' : '' }}</span>
                    <select v-if="f.kind === 'enum'" v-model="form.provider.fields[f.name]" :aria-label="f.label"><option value=""></option><option v-for="o in f.options" :key="o" :value="o">{{ o }}</option></select>
                    <textarea v-else-if="f.kind === 'dlt_templates'" v-model="form.provider.fields[f.name]" rows="3" class="r-mono" :aria-label="f.label"></textarea>
                    <input v-else v-model="form.provider.fields[f.name]" :aria-label="f.label" :placeholder="f.kind === 'secret' || f.kind === 'secret_file' ? 'env:' + (f.env || 'NAME') + ' or file:/path' : ''" autocomplete="off" />
                    <span class="r-xs r-muted">{{ f.help }}<template v-if="f.env"> Environment fallback: <span class="r-mono">{{ f.env }}</span>.</template></span></label>
                </div>
                <label v-if="it.schema.provider.id === 'whatsapp'" class="r-field"><span>Your number for the test (+91…)</span><input v-model="form.to" aria-label="Test number" /></label>
                <button type="button" class="r-btn r-xs" @click="testProvider(it)">Test connection</button>
                <ul v-if="testResult" class="r-set-checks r-xs" data-test="provider-test">
                  <li v-for="c in testResult.checks" :key="c.name"><span class="r-badge" :class="c.ok ? 'r-ok' : 'r-err'">{{ c.ok ? 'OK' : 'Check' }}</span> {{ c.name }}: {{ c.detail }}</li>
                  <li v-if="testResult.sent">A test message was sent.</li>
                </ul>
              </div>
              <label v-else-if="it.schema.type === 'enum'" class="r-field"><span>Value</span><select v-model="form.value" aria-label="Value"><option v-for="o in it.schema.options" :key="o" :value="o">{{ o }}</option></select></label>
              <label v-else-if="it.schema.type === 'bool'" class="r-field r-check"><input v-model="form.value" type="checkbox" aria-label="Value" /> <span>On</span></label>
              <label v-else-if="it.schema.type === 'int_list'" class="r-field"><span>Values (comma separated, {{ it.schema.min }} to {{ it.schema.max }})</span><input v-model="form.value" aria-label="Value" /></label>
              <div v-else-if="it.schema.type === 'int_map'" class="r-form-grid">
                <label v-for="k in it.schema.keys" :key="k" class="r-field"><span>{{ k }} ({{ it.schema.unit }})</span><input v-model.number="form.value[k]" type="number" :min="it.schema.min" :max="it.schema.max" :aria-label="k" /></label>
              </div>
              <div v-else-if="it.schema.type === 'rule_overrides'" class="r-set-rules">
                <table class="r-table r-xs"><thead><tr><th>Rule id</th><th>Plan tier</th><th>Severity</th><th>Runs</th><th></th></tr></thead>
                  <tbody><tr v-for="(r, i) in form.rows" :key="i">
                    <td><input v-model="r.id" :aria-label="'Rule id ' + (i + 1)" placeholder="e.g. MINI-077" /></td>
                    <td><select v-model="r.tier" :aria-label="'Tier ' + (i + 1)"><option value="">as catalogue</option><option v-for="t in it.schema.tiers" :key="t" :value="t">{{ t }}</option></select></td>
                    <td><select v-model="r.severity" :aria-label="'Severity ' + (i + 1)"><option value="">as catalogue</option><option v-for="t in it.schema.severities" :key="t" :value="t">{{ t }}</option></select></td>
                    <td><select v-model="r.active" :aria-label="'Runs ' + (i + 1)"><option value="">as catalogue</option><option value="true">on</option><option value="false">off</option></select></td>
                    <td><button type="button" class="r-btn r-xs" @click="form.rows.splice(i, 1)">Remove</button></td>
                  </tr></tbody></table>
                <button type="button" class="r-btn r-xs" @click="form.rows.push({id: '', tier: '', severity: '', active: ''})">Add rule</button>
                <RLink to="/records/help/rules" class="r-xs">Rule catalogue</RLink>
              </div>
              <label v-else class="r-field"><span>Value</span><input v-model="form.value" :type="it.schema.type === 'time' ? 'time' : 'text'" aria-label="Value" /></label>
            </template>
            <label class="r-field"><span>Reason (required)</span><input v-model="form.reason" maxlength="300" aria-label="Reason" /></label>
            <label class="r-field"><span>{{ it.decision ? `Decision note for ${it.decision.id} (added to this setting's history, not to the decision log)` : 'Note (optional)' }}</span>
              <textarea v-model="form.note" rows="2" maxlength="500" aria-label="Decision note"></textarea></label>
            <p v-if="fieldErr" class="r-field-error" role="alert" data-test="field-error">{{ fieldErr }}</p>
            <div v-if="preview" class="r-card r-set-preview" data-test="preview">
              <template v-if="preview.rules_per_plan_after">
                <table class="r-table r-xs"><thead><tr><th>Plan</th><th>Rules now</th><th>Rules after</th></tr></thead>
                  <tbody><tr v-for="t in it.schema.tiers" :key="t"><td>{{ t }}</td><td>{{ preview.rules_per_plan_before[t] }}</td><td>{{ preview.rules_per_plan_after[t] }}</td></tr></tbody></table>
                <p class="r-xs">{{ preview.changed_rules.length }} rule(s) change. {{ preview.note }}</p>
              </template>
              <p v-else-if="preview.due_if_created_today" class="r-xs">A task created today would be due: {{ Object.entries(preview.due_if_created_today).map(([k, d]) => k + ' ' + d).join(', ') }}. {{ preview.note }}</p>
              <p v-else-if="preview.current" class="r-xs">Now {{ preview.current }}; after the change {{ preview.proposed }}.</p>
              <ul v-if="preview.allows" class="r-xs" data-test="preview-allows"><li v-for="x in preview.allows" :key="x">{{ x }}</li></ul><!-- workstream U: what an upload cap allows -->
              <p v-else class="r-xs">The value is valid.</p>
            </div>
            <div class="r-form-actions">
              <button v-if="!form.reset" type="button" class="r-btn" @click="runPreview(it)">Check and preview</button>
              <button type="submit" class="r-btn r-primary" :disabled="busy">{{ it.sensitive ? 'Request change' : 'Save change' }}</button>
            </div>
            <p v-if="it.sensitive" class="r-xs r-muted">This setting needs a second person: the change takes effect when someone with approval rights accepts it.</p>
          </form>

          <div v-if="history.key === it.key" class="r-set-history" data-test="history">
            <p v-if="!history.items.length" class="r-xs r-muted">No changes yet: the built-in default applies.</p>
            <table v-else class="r-table r-xs"><thead><tr><th>Compare</th><th>When</th><th>Where</th><th>Change</th><th>By</th><th>Reason and note</th><th>Status</th><th></th></tr></thead>
              <tbody><tr v-for="c in history.items" :key="c.id">
                <td><input type="checkbox" :checked="history.compare.includes(c.id)" :aria-label="'Compare ' + c.id" @change="toggleCompare(c.id)" /></td>
                <td>{{ when(c.requested_at) }}</td>
                <td>{{ c.scope }} {{ c.scope_id }}</td>
                <td>{{ c.action }}: {{ showValue(it, c.old) }} → {{ showValue(it, c.new) }}<span v-if="c.effective_from"> from {{ c.effective_from }}</span></td>
                <td>{{ c.requested_by }}<span v-if="c.decided_by"> · checked by {{ c.decided_by }}</span></td>
                <td>{{ c.reason }}<span v-if="c.decision_note"> · {{ c.decision?.id || 'note' }}: {{ c.decision_note }}</span><span v-if="c.review_note"> · review: {{ c.review_note }}</span></td>
                <td><span class="r-badge" :class="STATUS_CLASS[c.status]">{{ STATUS_LABEL[c.status] || c.status }}</span></td>
                <td><button v-if="c.status === 'applied' && it.can_edit[c.scope]" type="button" class="r-btn r-xs" @click="rollback(it, c)">Roll back</button></td>
              </tr></tbody></table>
            <div v-if="compared.length === 2" class="r-set-compare" data-test="compare">
              <div v-for="c in compared" :key="c.id"><p class="r-xs r-muted">{{ when(c.requested_at) }} · {{ c.requested_by }}</p><pre class="r-mono r-xs">{{ JSON.stringify(c.new, null, 2) }}</pre></div>
            </div>
          </div>
        </template>

        <template v-else-if="it.kind === 'governed'">
          <table v-if="it.governed?.available" class="r-table r-xs"><thead><tr><th>Jurisdiction</th><th>Category</th><th>Value</th><th>From</th><th>To</th><th>State</th><th>Source</th></tr></thead>
            <tbody><tr v-for="(v, i) in it.governed.versions" :key="i"><td>{{ v.jurisdiction }}</td><td>{{ v.category || '—' }}</td><td class="r-mono">{{ v.value }}</td><td>{{ v.effective_from || '—' }}</td><td>{{ v.effective_to || '—' }}</td><td>{{ v.state }}</td><td>{{ v.provenance?.status }}</td></tr></tbody></table>
          <p class="r-xs r-muted">{{ it.governed?.how_to_change || it.governed?.reason }}</p>
          <RLink v-if="it.link" :to="it.link" class="r-btn r-xs">{{ it.link_label }}</RLink>
        </template>

        <template v-else>
          <RLink v-if="it.link" :to="it.link" class="r-btn r-xs">Open {{ it.link_label }}</RLink>
          <p v-if="it.schema_endpoint" class="r-xs r-muted">Keys and ranges: <span class="r-mono">/api/v2{{ it.schema_endpoint }}</span></p>
        </template>
      </article>
    </section>

    <section v-if="st?.platform" class="r-card r-section" aria-label="Export and import" data-test="io">
      <div class="r-card-head"><h2>Export and import</h2></div>
      <p class="r-small">Promote UAT decisions deliberately: export the UAT layer, import it into production, compare, then apply with a reason. Sensitive settings still wait for approval. Organisation values are tenant data and are never exported.</p>
      <div class="r-form-grid">
        <label class="r-field"><span>Export layer</span><select v-model="io.exportScope" aria-label="Export layer"><option value="environment:uat">Environment UAT</option><option value="environment:prod">Environment PROD</option><option value="platform">Platform</option></select></label>
        <div class="r-form-actions"><button type="button" class="r-btn" @click="doExport">Export JSON</button></div>
      </div>
      <label class="r-field"><span>Import document</span><input type="file" accept="application/json,.json" aria-label="Import file" @change="readFile" /></label>
      <label class="r-field"><span>Or paste it</span><textarea v-model="io.text" rows="5" class="r-mono" aria-label="Import JSON"></textarea></label>
      <div class="r-form-grid">
        <label class="r-field"><span>Import into</span><select v-model="io.target" aria-label="Import into"><option value="environment:prod">Environment PROD</option><option value="environment:uat">Environment UAT</option><option value="platform">Platform</option></select></label>
        <label class="r-field"><span>Reason (to apply)</span><input v-model="io.reason" aria-label="Import reason" /></label>
        <label class="r-field"><span>Decision note</span><input v-model="io.note" aria-label="Import note" /></label>
      </div>
      <div class="r-form-actions">
        <button type="button" class="r-btn" :disabled="!io.text" @click="doImport(false)">Compare</button>
        <button type="button" class="r-btn r-primary" :disabled="!io.text || !io.result || io.result.invalid > 0 || io.reason.trim().length < 3" @click="doImport(true)">Apply import</button>
      </div>
      <table v-if="io.result" class="r-table r-xs" data-test="import-result"><thead><tr><th>Key</th><th>Now</th><th>Incoming</th><th>Result</th></tr></thead>
        <tbody><tr v-for="x in io.result.items" :key="x.key"><td class="r-mono">{{ x.key }}</td><td>{{ show(x.current) }}</td><td>{{ show(x.incoming) }}</td><td>{{ x.status }}{{ x.sensitive ? ' (needs approval)' : '' }}{{ x.message ? ': ' + x.message : '' }}</td></tr></tbody></table>
    </section>
  </div>
</template>

<style scoped>
.r-set-filters{display:flex;flex-wrap:wrap;gap:12px;margin:12px 0}
.r-set-filters .r-field{min-width:220px;flex:1}
.r-set-item{margin:10px 0;padding:14px 16px}
.r-set-head{display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}
.r-set-head h3{margin:0;font-size:16px}
.r-set-badges{display:flex;gap:6px;flex-wrap:wrap;align-items:flex-start}
.r-set-eff{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.r-set-actions{display:flex;gap:6px;flex-wrap:wrap;align-items:center}
.r-set-form{margin-top:10px;border-top:1px solid var(--r-border,#e5e7eb);padding-top:10px}
.r-set-layers{margin:4px 0;padding-left:18px}
.r-set-preview{margin:8px 0;padding:8px 12px}
.r-set-history{margin-top:10px;overflow-x:auto}
.r-set-compare{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin-top:8px}
.r-set-compare pre{white-space:pre-wrap;word-break:break-all;margin:0}
.r-set-rules{overflow-x:auto}
.r-set-help p{margin:4px 0}
.r-set-checks{list-style:none;padding:0;margin:8px 0}
.r-set-checks li{margin:2px 0}
.r-warn-text{color:#8a5a00}
.r-table{width:100%;border-collapse:collapse}
.r-table th,.r-table td{text-align:left;padding:4px 6px;border-bottom:1px solid var(--r-border,#e5e7eb);vertical-align:top}
</style>
