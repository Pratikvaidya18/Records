<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Public rule catalogue: every validation rule with its source, provenance
// status and implementation status, and what each plan unlocks. Read from
// GET /validation/rules so the page and the engine cannot disagree.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import ProvBadge from '../components/ProvBadge.vue';
import {api, session} from '../api.js';
import {TIERS, TIER_SHORT, TIER_LABEL, SEVERITY_LABEL, SEVERITY_CLASS} from '../constants.js';

const PAGE = 50;
const cat = ref(null);
const error = ref(null);
const loading = ref(false);
const q = ref('');
const family = ref('');
const category = ref('');
const tier = ref('');
const origin = ref('');
const status = ref('');
const page = ref(0);

const STATUS_LABEL = {implemented: 'Implemented', not_checkable: 'Not checkable', not_applicable: 'Not applicable', payroll_engine: 'Payroll engine scope'};

async function load() {
  loading.value = true; error.value = null;
  try { cat.value = await api('/validation/rules'); } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);

const rules = computed(() => cat.value?.rules || []);
const families = computed(() => cat.value?.families || []);
const familyLabel = computed(() => Object.fromEntries(families.value.map(f => [f.id, f.label])));
const categories = computed(() => cat.value?.categories || []);
const categoryLabel = computed(() => Object.fromEntries(categories.value.map(c => [c.id, c.label])));
const filtered = computed(() => {
  const term = q.value.trim().toLowerCase();
  return rules.value.filter(r => (!family.value || r.family === family.value) && (!category.value || r.category === category.value) && (!tier.value || r.tier === tier.value) &&
    (!origin.value || r.origin === origin.value) && (!status.value || r.implementation_status === status.value) &&
    (!term || [r.id, r.title, r.legal_ref, r.exception_bucket, r.legacy_code, categoryLabel.value[r.category]].join(' ').toLowerCase().includes(term)));
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / PAGE)));
const shown = computed(() => filtered.value.slice(page.value * PAGE, page.value * PAGE + PAGE));
function resetPage() { page.value = 0; }
const counts = computed(() => cat.value?.counts || {});
</script>

<template>
  <div class="r-help r-rulecat">
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Help</p>
        <h1>Rule catalogue</h1>
        <p>Every validation rule Records runs, with its legal reference, where its values come from and how sure we are of them. Owner rules keep the owner's ids; Records' own rules are marked as extensions. A rule that cannot run is reported as not checked, never as passed.</p>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the catalogue…</p>

    <template v-if="cat">
      <section class="r-card r-section" aria-labelledby="rc-plans">
        <h2 id="rc-plans">What each plan runs</h2>
        <div class="r-sum-grid">
          <div v-for="t in TIERS" :key="t" class="r-stat" :data-tier="t">
            <strong>{{ counts.plan_cumulative?.[t] ?? '—' }}</strong>
            <span>rules on {{ TIER_SHORT[t] }} <span class="r-xs r-muted">({{ counts.by_tier?.[t] || 0 }} added)</span></span>
          </div>
        </div>
        <div v-if="categories.length" class="r-table-wrap" tabindex="0" role="region" aria-label="Rules per category and plan">
          <table class="r-table r-rulecat-cats">
            <thead><tr><th scope="col">Category</th><th v-for="t in TIERS" :key="t" scope="col" class="r-num">{{ TIER_SHORT[t] }}</th></tr></thead>
            <tbody><tr v-for="c in categories" :key="c.id" :data-category="c.id"><th scope="row">{{ c.label }}</th><td v-for="t in TIERS" :key="t" class="r-num">{{ c.plan_cumulative?.[t] ?? 0 }}</td></tr></tbody>
          </table>
        </div>
        <p class="r-small r-muted">{{ cat.total }} rules in all: {{ counts.by_origin?.owner || 0 }} owner rules and {{ counts.by_origin?.records_extension || 0 }} Records extensions. Mandatory integrity and arithmetic checks are free on every plan. <RLink to="/records/pricing">Compare plans</RLink>.</p>
        <p v-if="session.user" class="r-small">Organisation masters (component mapping, payment policy, minimum-wage rates, designation map): <a href="/api/v2/masters/template.xlsx">download the masters template</a>.</p>
      </section>

      <section class="r-card r-flush r-section" aria-labelledby="rc-list">
        <div class="r-card-head"><h2 id="rc-list">Rules</h2><span class="r-xs r-muted">{{ filtered.length }} shown of {{ rules.length }}</span></div>
        <form class="r-row r-rulecat-filters" role="search" aria-label="Filter rules" @submit.prevent>
          <label class="r-field"><span>Search</span><input v-model="q" type="search" placeholder="Id, title, Act…" @input="resetPage" /></label>
          <label class="r-field"><span>Category</span>
            <select v-model="category" @change="resetPage"><option value="">All categories</option><option v-for="c in categories" :key="c.id" :value="c.id">{{ c.label }} ({{ c.rules }})</option></select></label>
          <label class="r-field"><span>Family</span>
            <select v-model="family" @change="resetPage"><option value="">All families</option><option v-for="f in families" :key="f.id" :value="f.id">{{ f.label }} ({{ f.rules }})</option></select></label>
          <label class="r-field"><span>Plan</span>
            <select v-model="tier" @change="resetPage"><option value="">All tiers</option><option v-for="t in TIERS" :key="t" :value="t">{{ TIER_LABEL[t] }}</option></select></label>
          <label class="r-field"><span>Origin</span>
            <select v-model="origin" @change="resetPage"><option value="">Owner and Records</option><option value="owner">Owner rules</option><option value="records_extension">Records extensions</option></select></label>
          <label class="r-field"><span>Status</span>
            <select v-model="status" @change="resetPage"><option value="">Any status</option><option v-for="(l, k) in STATUS_LABEL" :key="k" :value="k">{{ l }}</option></select></label>
        </form>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Rule catalogue table">
          <table class="r-table r-rulecat-table">
            <thead><tr><th scope="col">Rule</th><th scope="col">Category · family · bucket</th><th scope="col">Plan</th><th scope="col">Severity</th><th scope="col">Legal reference</th><th scope="col">Source</th><th scope="col">Status</th></tr></thead>
            <tbody>
              <tr v-for="r in shown" :key="r.id" :data-rule="r.id">
                <td><span class="r-mono">{{ r.id }}</span><span v-if="r.legacy_code" class="r-xs r-muted"> ({{ r.legacy_code }})</span><br>{{ r.title }}
                  <br><span class="r-xs r-muted">{{ r.origin === 'owner' ? 'Owner rule' : 'Records extension' }}</span>
                  <span v-if="r.flags?.stop_run" class="r-badge r-err r-xs">Stops the run</span>
                  <span v-if="r.flags?.register_blocking" class="r-badge r-warn r-xs" :title="(r.flags.registers_blocked || []).join(', ')">Blocks registers</span></td>
                <td class="r-small"><strong>{{ categoryLabel[r.category] || r.category }}</strong><br>{{ familyLabel[r.family] || r.family }}<br><span class="r-muted">{{ r.exception_bucket }}</span></td>
                <td><span class="r-badge r-outline">{{ TIER_SHORT[r.tier] }}</span></td>
                <td><span class="r-badge" :class="SEVERITY_CLASS[r.severity]">{{ SEVERITY_LABEL[r.severity] || r.severity }}</span></td>
                <td class="r-small">{{ r.legal_ref }}<template v-if="r.effective_from || r.effective_to"><br><span class="r-muted">{{ r.effective_from || '…' }} to {{ r.effective_to || 'date' }}</span></template></td>
                <td><ProvBadge :rule="r.provenance" /></td>
                <td class="r-small">{{ STATUS_LABEL[r.implementation_status] || r.implementation_status }}<template v-if="r.status_reason"><br><span class="r-muted">{{ r.status_reason }}</span></template></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="r-row r-rulecat-pager">
          <button type="button" class="r-btn r-sm" :disabled="page === 0" @click="page--">Previous</button>
          <span class="r-small">Page {{ page + 1 }} of {{ pages }}</span>
          <button type="button" class="r-btn r-sm" :disabled="page + 1 >= pages" @click="page++">Next</button>
        </div>
      </section>
    </template>
  </div>
</template>

<style>
.r-rulecat-filters{padding:12px 16px;flex-wrap:wrap;gap:12px;align-items:flex-end}
.r-rulecat-table td{vertical-align:top}
.r-rulecat-table td:first-child{min-width:240px}
.r-rulecat-pager{padding:10px 16px;justify-content:flex-end;gap:12px;align-items:center}
.r-rulecat .r-sum-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin:8px 0 12px}
@media (max-width:560px){.r-rulecat .r-sum-grid{grid-template-columns:repeat(2,minmax(0,1fr))}}
</style>
