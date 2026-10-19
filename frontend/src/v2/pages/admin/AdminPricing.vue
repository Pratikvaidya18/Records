<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM02 / ADM-PRC-01..03 Pricing and entitlement configuration (workstream
// E): plans by validation tier, the trial allowance, credits plans, credit
// packs (SKUs) and credit consumption rules — one versioned configuration
// (GET/PUT/POST /admin/pricing…). Publishing applies to new checkouts only;
// payments stay in TEST MODE.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import AdminTabs from '../../components/admin/AdminTabs.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {PRICING_TABS} from '../../admin-nav.js';
import {TIERS, TIER_SHORT} from '../../constants.js';
import {fieldErrors, when, useLoader, credits, STATUS_CLASS} from '../../components/admin/adminUi.js';

const props = defineProps({section: {type: String, default: 'plans'}});
const st = useLoader(() => api('/admin/pricing'));
const impact = useLoader(() => api('/admin/pricing/impact'));
const cfg = ref(null);
const note = ref('');
const dirty = ref(false);
const err = ref(null);
const notice = ref('');
const busy = ref('');
const confirmRb = ref(null);
const writer = computed(() => st.data.value?.can_write ?? can('pricing.write'));
const revision = computed(() => st.data.value?.draft?.revision ?? 0);
const fe = computed(() => fieldErrors(err.value));
const clone = v => JSON.parse(JSON.stringify(v));

function fill() {
  const src = st.data.value?.draft?.data || st.data.value?.published?.data || st.data.value?.builtin;
  const c = clone(src || {});
  const b = st.data.value?.builtin || {};
  c.credit_plans = c.credit_plans?.length ? c.credit_plans : clone(b.credit_plans || []);
  c.skus = c.skus?.length ? c.skus : clone(b.skus || []);
  c.consumption = c.consumption?.base_per_register ? c.consumption : clone(b.consumption || {});
  c.consumption.act_multipliers ||= {}; c.consumption.format_weights ||= {};
  cfg.value = c;
  note.value = st.data.value?.draft?.note || '';
  dirty.value = false;
}
async function load() { await Promise.all([st.run(), impact.run()]); if (st.data.value) fill(); }
onMounted(load);
const touch = () => { dirty.value = true; };

// act multipliers / format weights as editable rows
const actRows = computed(() => Object.entries(cfg.value?.consumption?.act_multipliers || {}));
const fmtRows = computed(() => Object.entries(cfg.value?.consumption?.format_weights || {}));
const newAct = ref({code: '', mult: 1.5});
const newFmt = ref({id: '', weight: 2});
function addAct() { const c = newAct.value.code.trim().toLowerCase(); if (!c) return; cfg.value.consumption.act_multipliers[c] = Number(newAct.value.mult); newAct.value = {code: '', mult: 1.5}; touch(); }
function addFmt() { const id = newFmt.value.id.trim(); if (!id) return; cfg.value.consumption.format_weights[id] = Number(newFmt.value.weight); newFmt.value = {id: '', weight: 2}; touch(); }
function delKey(map, k) { delete cfg.value.consumption[map][k]; touch(); }
function addSku() { cfg.value.skus.push({id: '', name: '', credits: 100, price: '2500.00', gst_category: 'SAC 998314 · GST 18%'}); touch(); }
function addCreditPlan() { cfg.value.credit_plans.push({id: '', name: '', tier: 'basic', monthly_price: '1000.00', included_credits: 50, max_companies: 1, max_locations: 5, auto_generation: true, exports: true}); touch(); }

function payload() {
  const c = clone(cfg.value);
  for (const p of c.plans) p.includes = Array.isArray(p.includes) ? p.includes : String(p.includes || '').split('\n').map(s => s.trim()).filter(Boolean);
  c.trial_downloads = Number(c.trial_downloads);
  for (const p of c.credit_plans) for (const k of ['included_credits', 'max_companies', 'max_locations']) p[k] = Number(p[k]);
  for (const s of c.skus) s.credits = Number(s.credits);
  for (const k of ['base_per_register', 'labour_code_multiplier']) c.consumption[k] = Number(c.consumption[k]);
  c.consumption.return_per_instance = Number(c.consumption.return_per_instance);
  return c;
}
async function save() {
  err.value = null; notice.value = ''; busy.value = 'save';
  try { await api('/admin/pricing/draft', {method: 'PUT', body: {data: payload(), expected_revision: revision.value, note: note.value}}); notice.value = 'Draft saved. Checkout still uses the published version.'; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
async function publish() {
  err.value = null; notice.value = ''; busy.value = 'pub';
  try {
    if (dirty.value || !st.data.value?.draft) await api('/admin/pricing/draft', {method: 'PUT', body: {data: payload(), expected_revision: revision.value, note: note.value}});
    await st.run();
    const r = await api('/admin/pricing/publish', {method: 'POST', body: {expected_revision: st.data.value?.draft?.revision}});
    notice.value = `Pricing version ${r.version} published. It applies to new checkouts and new registrations only.`;
    await load();
  } catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
async function discard() {
  err.value = null; busy.value = 'd';
  try { await api('/admin/pricing/draft', {method: 'DELETE'}); notice.value = 'Draft discarded.'; await load(); } catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function rollback(v) {
  if (confirmRb.value !== v) { confirmRb.value = v; return; }
  err.value = null; busy.value = 'rb';
  try { const r = await api(`/admin/pricing/versions/${v}/rollback`, {method: 'POST'}); notice.value = `Pricing version ${r.version} published with ${v === 0 ? 'the built-in plans' : 'the prices of version ' + v}. Existing orders and entitlements are unchanged.`; confirmRb.value = null; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
const includesText = p => Array.isArray(p.includes) ? p.includes.join('\n') : p.includes;
const exampleCost = computed(() => {
  const c = cfg.value?.consumption; if (!c) return [];
  const one = (w, act, lc) => Math.ceil(w * (c.act_multipliers?.[act] ?? 1) * (lc ? c.labour_code_multiplier : 1) - 1e-9);
  return [['A shops register (pre-code)', one(c.base_per_register, 'se', false)], ['A factories register', one(c.base_per_register, 'factories', false)],
    ['A Labour Code wage register', one(c.base_per_register, 'code_wages', true)], ['A return file', c.return_per_instance]];
});
</script>

<template>
  <div class="r-adm">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Administration · Commercial</p><h1>{{ section === 'plans' ? 'Pricing and entitlement configuration' : section === 'credits' ? 'Credit packs and credits plans' : 'Credit consumption rules' }}</h1>
        <p>Plans, credits and consumption rules are one versioned configuration. Prices are illustrative and payments run in TEST MODE. Pricing never changes legal coverage.</p></div>
    </div>
    <AdminTabs :tabs="PRICING_TABS" label="Pricing areas" />
    <div class="r-alert r-warn" role="note" data-test="pricing-policy"><div><strong>Publishing applies to new checkouts only.</strong> {{ impact.data.value?.policy || 'Existing orders keep their price, existing entitlements keep their tier and end date, and existing trial allowances do not change.' }}
      <template v-if="impact.data.value"> Today: {{ impact.data.value.active_entitlements }} active entitlement(s) and {{ impact.data.value.orders }} order(s) stay as they are.</template></div></div>
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="err?.code === 'validation_failed'" class="r-alert r-err" role="alert">Fix the highlighted fields: {{ Object.values(fe).slice(0, 3).join(' ') }}</p>
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="st.loading.value && !st.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading pricing…</p>

    <template v-if="cfg">
      <div class="r-adm-status r-card">
        <span>Published: <strong>{{ st.data.value.published.version ? 'version ' + st.data.value.published.version : 'built-in plans' }}</strong></span>
        <span v-if="st.data.value.draft"><span class="r-badge r-warn">Draft</span> version {{ st.data.value.draft.version }} · revision {{ st.data.value.draft.revision }} · {{ st.data.value.draft.updated_by }}</span>
        <span v-if="dirty" class="r-badge r-teal">Unsaved changes</span>
        <span v-if="!writer" class="r-badge">Read only: your role cannot edit prices</span>
      </div>

      <!-- PLANS -->
      <section v-if="section === 'plans'" aria-labelledby="pl-h">
        <h2 id="pl-h" class="r-sr">Plans</h2>
        <div class="r-card r-section-b"><label class="r-field r-adm-narrow"><span>Trial downloads for new accounts</span><input id="pr-trial" v-model="cfg.trial_downloads" type="number" min="0" max="50" :readonly="!writer" @input="touch" /><span v-if="fe.trial_downloads" class="r-field-error">{{ fe.trial_downloads }}</span></label></div>
        <div class="r-adm-plans">
          <fieldset v-for="p in cfg.plans" :key="p.id" class="r-card r-adm-plan" :aria-label="'Plan ' + p.id">
            <legend class="r-mono r-xs">{{ p.id }}</legend>
            <label class="r-field"><span>Name</span><input :id="'pr-name-' + p.id" v-model="p.name" :readonly="!writer" @input="touch" /><span v-if="fe['plans.' + p.id + '.name']" class="r-field-error">{{ fe['plans.' + p.id + '.name'] }}</span></label>
            <label class="r-field"><span>Validation tier</span><select :id="'pr-tier-' + p.id" v-model="p.tier" :disabled="!writer" @change="touch"><option v-for="t in TIERS" :key="t" :value="t">{{ TIER_SHORT[t] }}</option></select><span v-if="fe['plans.' + p.id + '.tier']" class="r-field-error">{{ fe['plans.' + p.id + '.tier'] }}</span></label>
            <label class="r-field"><span>₹ per employee per month</span><input :id="'pr-price-' + p.id" v-model="p.price_inr_month" inputmode="decimal" :readonly="!writer" @input="touch" /><span v-if="fe['plans.' + p.id + '.price_inr_month']" class="r-field-error">{{ fe['plans.' + p.id + '.price_inr_month'] }}</span></label>
            <label class="r-field"><span>Includes (one line each)</span><textarea :id="'pr-inc-' + p.id" :value="includesText(p)" rows="4" :readonly="!writer" @input="p.includes = $event.target.value; touch()"></textarea><span v-if="fe['plans.' + p.id + '.includes']" class="r-field-error">{{ fe['plans.' + p.id + '.includes'] }}</span></label>
            <p class="r-xs r-muted r-m0">Entitlement: {{ TIER_SHORT[p.tier] }} checks and below; {{ p.tier === 'free' ? `${cfg.trial_downloads} trial download(s)` : 'unlimited bundle downloads while active' }} (enforced by the server).</p>
          </fieldset>
        </div>
      </section>

      <!-- CREDITS: plans and SKUs -->
      <section v-if="section === 'credits'" aria-labelledby="cr-h">
        <h2 id="cr-h" class="r-h3">Credits plans</h2>
        <p class="r-small r-muted">An organisation on a credits plan pays for register generation in credits: included credits each month of the term, plus credit packs. There is no automatic renewal.</p>
        <div class="r-table-wrap r-card r-flush r-section-b" tabindex="0" role="region" aria-label="Credits plans">
          <table class="r-table r-adm-edit">
            <thead><tr><th scope="col">Id</th><th scope="col">Name</th><th scope="col">Tier</th><th scope="col">₹ / month</th><th scope="col">Included credits</th><th scope="col">Companies</th><th scope="col">Locations</th><th scope="col">Features</th></tr></thead>
            <tbody><tr v-for="(p, i) in cfg.credit_plans" :key="i">
              <td><input v-model="p.id" :aria-label="'Plan id ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`credit_plans.${i}.id`]" class="r-field-error">{{ fe[`credit_plans.${i}.id`] }}</span></td>
              <td><input v-model="p.name" :aria-label="'Plan name ' + (i + 1)" :readonly="!writer" @input="touch" /></td>
              <td><select v-model="p.tier" :aria-label="'Plan tier ' + (i + 1)" :disabled="!writer" @change="touch"><option v-for="t in TIERS" :key="t" :value="t">{{ TIER_SHORT[t] }}</option></select></td>
              <td><input v-model="p.monthly_price" :aria-label="'Monthly price ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`credit_plans.${i}.monthly_price`]" class="r-field-error">{{ fe[`credit_plans.${i}.monthly_price`] }}</span></td>
              <td><input v-model="p.included_credits" type="number" :aria-label="'Included credits ' + (i + 1)" :readonly="!writer" @input="touch" /></td>
              <td><input v-model="p.max_companies" type="number" :aria-label="'Max companies ' + (i + 1)" :readonly="!writer" @input="touch" /></td>
              <td><input v-model="p.max_locations" type="number" :aria-label="'Max locations ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`credit_plans.${i}.limits`]" class="r-field-error">{{ fe[`credit_plans.${i}.limits`] }}</span></td>
              <td class="r-nowrap"><label class="r-check"><input v-model="p.auto_generation" type="checkbox" :disabled="!writer" @change="touch" /> Auto-generation</label><label class="r-check"><input v-model="p.exports" type="checkbox" :disabled="!writer" @change="touch" /> Exports</label></td>
            </tr></tbody>
          </table>
        </div>
        <button v-if="writer" type="button" class="r-btn r-sm r-section-b" @click="addCreditPlan">Add credits plan</button>
        <h2 class="r-h3">Credit packs (SKUs)</h2>
        <div class="r-table-wrap r-card r-flush r-section-b" tabindex="0" role="region" aria-label="Credit packs">
          <table class="r-table r-adm-edit">
            <thead><tr><th scope="col">SKU</th><th scope="col">Name</th><th scope="col">Credits</th><th scope="col">Price ₹ (excl. GST)</th><th scope="col">GST category</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
            <tbody><tr v-for="(s, i) in cfg.skus" :key="i">
              <td><input v-model="s.id" :aria-label="'SKU id ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`skus.${i}.id`]" class="r-field-error">{{ fe[`skus.${i}.id`] }}</span></td>
              <td><input v-model="s.name" :aria-label="'SKU name ' + (i + 1)" :readonly="!writer" @input="touch" /></td>
              <td><input v-model="s.credits" type="number" :aria-label="'SKU credits ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`skus.${i}.credits`]" class="r-field-error">{{ fe[`skus.${i}.credits`] }}</span></td>
              <td><input v-model="s.price" :aria-label="'SKU price ' + (i + 1)" :readonly="!writer" @input="touch" /><span v-if="fe[`skus.${i}.price`]" class="r-field-error">{{ fe[`skus.${i}.price`] }}</span></td>
              <td><input v-model="s.gst_category" :aria-label="'SKU GST category ' + (i + 1)" :readonly="!writer" @input="touch" /></td>
              <td><button v-if="writer && cfg.skus.length > 1" type="button" class="r-btn r-sm r-ghost" :aria-label="'Remove SKU ' + (s.id || i + 1)" @click="cfg.skus.splice(i, 1); touch()">Remove</button></td>
            </tr></tbody>
          </table>
        </div>
        <button v-if="writer" type="button" class="r-btn r-sm" @click="addSku">Add credit pack</button>
      </section>

      <!-- CONSUMPTION -->
      <section v-if="section === 'consumption'" aria-labelledby="cs-h">
        <h2 id="cs-h" class="r-sr">Consumption rules</h2>
        <div class="r-grid-2">
          <div class="r-card">
            <div class="r-form-grid">
              <label class="r-field"><span>Credits per register (per location and period)</span><input id="cs-base" v-model="cfg.consumption.base_per_register" type="number" step="0.1" min="0.1" :readonly="!writer" @input="touch" /><span v-if="fe['consumption.base_per_register']" class="r-field-error">{{ fe['consumption.base_per_register'] }}</span></label>
              <label class="r-field"><span>Labour Code register multiplier</span><input id="cs-lc" v-model="cfg.consumption.labour_code_multiplier" type="number" step="0.1" :readonly="!writer" @input="touch" /><span v-if="fe['consumption.labour_code_multiplier']" class="r-field-error">{{ fe['consumption.labour_code_multiplier'] }}</span></label>
              <label class="r-field"><span>Credits per return file</span><input id="cs-ret" v-model="cfg.consumption.return_per_instance" type="number" min="0" :readonly="!writer" @input="touch" /></label>
            </div>
            <p class="r-xs r-muted">Cost of one register = its format weight (or the base) × the Act multiplier × the Labour Code multiplier, rounded up. Charged only when it is generated.</p>
          </div>
          <div class="r-card"><h3>Examples with these rules</h3>
            <ul class="r-actions-list"><li v-for="[l, c] in exampleCost" :key="l"><span>{{ l }}</span><strong>{{ credits(c) }} credit{{ c === 1 ? '' : 's' }}</strong></li></ul></div>
        </div>
        <div class="r-grid-2 r-section">
          <div class="r-card r-flush"><div class="r-card-head"><h3>Act multipliers</h3></div>
            <ul class="r-actions-list"><li v-for="[k, v] in actRows" :key="k"><span class="r-mono">{{ k }}</span><span>× <input v-model.number="cfg.consumption.act_multipliers[k]" class="r-adm-num" type="number" step="0.1" :aria-label="'Multiplier for ' + k" :readonly="!writer" @input="touch" /> <button v-if="writer" type="button" class="r-link-btn r-xs" @click="delKey('act_multipliers', k)">Remove</button></span></li>
              <li v-if="!actRows.length" class="r-muted">None: every Act costs the base.</li></ul>
            <div v-if="writer" class="r-row r-card-body"><input v-model="newAct.code" placeholder="Act code, e.g. clra" aria-label="New Act code" /><input v-model="newAct.mult" class="r-adm-num" type="number" step="0.1" aria-label="New multiplier" /><button type="button" class="r-btn r-sm" @click="addAct">Add</button></div>
          </div>
          <div class="r-card r-flush"><div class="r-card-head"><h3>Per-register weights</h3></div>
            <ul class="r-actions-list"><li v-for="[k, v] in fmtRows" :key="k"><span class="r-mono r-xs">{{ k }}</span><span><input v-model.number="cfg.consumption.format_weights[k]" class="r-adm-num" type="number" step="0.5" :aria-label="'Weight for ' + k" :readonly="!writer" @input="touch" /> <button v-if="writer" type="button" class="r-link-btn r-xs" @click="delKey('format_weights', k)">Remove</button></span></li>
              <li v-if="!fmtRows.length" class="r-muted">None: every register costs the base.</li></ul>
            <div v-if="writer" class="r-row r-card-body"><input v-model="newFmt.id" placeholder="Format id from the library" aria-label="New format id" /><input v-model="newFmt.weight" class="r-adm-num" type="number" step="0.5" aria-label="New weight" /><button type="button" class="r-btn r-sm" @click="addFmt">Add</button></div>
          </div>
        </div>
      </section>

      <div v-if="writer" class="r-card r-adm-sticky r-section">
        <label class="r-field"><span>Change note</span><input id="pr-note" v-model="note" maxlength="200" placeholder="What changed and why" @input="touch" /></label>
        <div class="r-row">
          <button type="button" class="r-btn" :disabled="busy !== ''" @click="save">Save draft</button>
          <button type="button" class="r-btn r-primary" :disabled="busy !== ''" @click="publish">{{ busy === 'pub' ? 'Publishing…' : 'Publish to new checkouts' }}</button>
          <button v-if="st.data.value.draft" type="button" class="r-btn r-ghost" :disabled="busy !== ''" @click="discard">Discard draft</button>
        </div>
      </div>

      <section class="r-card r-flush r-section" aria-labelledby="pv-h">
        <div class="r-card-head"><h2 id="pv-h">Versions</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Pricing versions">
          <table class="r-table">
            <thead><tr><th scope="col">Version</th><th scope="col">Status</th><th scope="col">Note</th><th scope="col">By</th><th scope="col">When</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="v in st.data.value.versions" :key="v.version"><td>{{ v.version }}</td><td><span class="r-badge" :class="STATUS_CLASS[v.status]">{{ v.status }}</span></td><td class="r-small">{{ v.note || '—' }}</td><td class="r-small">{{ v.published_by || v.updated_by }}</td><td class="r-small r-nowrap">{{ when(v.published_at || v.updated_at) }}</td>
                <td><button v-if="writer && v.status === 'superseded'" type="button" class="r-btn r-sm" @click="rollback(v.version)">{{ confirmRb === v.version ? 'Confirm rollback' : 'Roll back to this' }}</button></td></tr>
              <tr><td>0</td><td><span class="r-badge">built-in</span></td><td class="r-small">The product's own plans</td><td></td><td></td><td><button v-if="writer && st.data.value.published.version" type="button" class="r-btn r-sm" @click="rollback(0)">{{ confirmRb === 0 ? 'Confirm rollback' : 'Restore built-in plans' }}</button></td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>

<style>
.r-adm-plans{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px}
.r-adm-plan{display:flex;flex-direction:column;gap:10px}
.r-adm-plan legend{padding:0 4px}
.r-adm-narrow{max-width:320px}
.r-adm-edit input,.r-adm-edit select{min-width:90px;width:100%}
.r-adm-num{width:80px;min-height:34px}
.r-h3{font-size:18px;margin:6px 0 8px}
</style>
