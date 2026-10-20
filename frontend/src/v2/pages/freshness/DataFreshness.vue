<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-FRESH-01 Data freshness (platform org): every statutory parameter
// family per state with as of, last verified, next expected revision and
// status; the minimum-wage revision calendar with close-out; this quarter's
// review items; conflicts between researched and owner values (the owner
// decides); sources and the official sites that could not be reached.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {can} from '../../nav.js';
import {FRESH_STATUS, CYCLE_STATUS, RESULT_LABEL, getAdminFreshness, getReviews, runQuarterly, closeReview, putReviewSettings, longDate} from '../../freshness.js';

const TABS = [['registry', 'Registry'], ['calendar', 'Minimum-wage calendar'], ['quarterly', 'Quarterly reviews'], ['conflicts', 'Conflicts for the owner'], ['sources', 'Sources']];
const tab = ref('registry');
const data = ref(null), rev = ref(null), error = ref(null), notice = ref('');
const family = ref(''), status = ref(''), q = ref('');
const canReview = computed(() => can('freshness.review'));

async function load() {
  error.value = null;
  try { [data.value, rev.value] = await Promise.all([getAdminFreshness(), getReviews()]); } catch (e) { error.value = e; }
}
onMounted(() => {
  const p = new URLSearchParams(window.location.search);
  if (p.get('tab')) tab.value = p.get('tab');
  if (p.get('id')) q.value = p.get('id').split('/').pop();
  load();
});

const families = computed(() => [...new Set((data.value?.items || []).map(i => i.freshness.family_label))].sort());
const rows = computed(() => (data.value?.items || []).filter(i => {
  const f = i.freshness;
  return (!family.value || f.family_label === family.value) && (!status.value || f.status === status.value) &&
    (!q.value || (f.jurisdiction + ' ' + f.family_label).toLowerCase().includes(q.value.toLowerCase()));
}));
const srcById = computed(() => Object.fromEntries((data.value?.sources || []).map(s => [s.id, s])));

// close-out
const closing = ref(null);
const form = ref({outcome: '', source_url: '', release_id: '', note: '', file: null});
function startClose(itemId, kind) {
  closing.value = {itemId, kind};
  form.value = {outcome: kind === 'mw' ? 'published' : 'confirmed_unchanged', source_url: '', release_id: '', note: '', file: null};
}
async function submitClose() {
  error.value = null;
  try {
    const r = await closeReview({item_id: closing.value.itemId, ...form.value});
    rev.value = r.view;
    notice.value = `Closed ${closing.value.itemId} as ${form.value.outcome.replace('_', ' ')}.`;
    closing.value = null;
  } catch (e) { error.value = e; }
}
async function runQ() {
  error.value = null;
  try { const r = await runQuarterly(); notice.value = r.created ? `${r.created} quarterly review items created.` : 'This quarter\'s items already exist.'; rev.value = await getReviews(); } catch (e) { error.value = e; }
}
const settings = ref(null);
function editSettings() { const s = rev.value.settings; settings.value = {upcoming_days: s.upcoming_days, overdue_days: s.overdue_days, quarters: s.quarter_start_months.join(', ')}; }
async function saveSettings() {
  error.value = null;
  try {
    const months = settings.value.quarters.split(',').map(x => Number(x.trim())).filter(Boolean);
    await putReviewSettings({upcoming_days: Number(settings.value.upcoming_days), overdue_days: Number(settings.value.overdue_days), quarter_start_months: months, cycles: rev.value.settings.cycles || {}});
    settings.value = null; rev.value = await getReviews(); notice.value = 'Review settings saved.';
  } catch (e) { error.value = e; }
}
const openQuarterly = computed(() => (rev.value?.quarterly || []).filter(r => r.status === 'open'));
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Platform</p><h1>Data freshness</h1>
      <p>How current each statutory parameter is, state by state. Researched values carry their source and are never a legal opinion; where they differ from an owner value both are kept and the owner decides.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok r-small" role="status">{{ notice }}</p>
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>

    <template v-if="data">
      <div class="r-sum-grid r-section" data-test="fresh-counts">
        <div v-for="(v, k) in FRESH_STATUS" :key="k" class="r-stat"><strong>{{ data.counts[k] || 0 }}</strong><span>{{ v.label }}</span></div>
        <div class="r-stat"><strong>{{ data.conflicts.length }}</strong><span>conflicts for the owner</span></div>
      </div>
      <p class="r-xs r-muted">Status on {{ longDate(data.as_of_day) }} · registry built {{ longDate(data.built) }} · {{ data.research_min_wage_rows }} researched minimum-wage rows, {{ data.research_parameter_rows }} other researched rows, {{ data.research_code_rule_rows }} Labour Code rule reports.</p>

      <div class="r-tabs" role="tablist" aria-label="Freshness views">
        <button v-for="[id, label] in TABS" :key="id" type="button" role="tab" :aria-selected="tab === id" :class="{'r-on': tab === id}" @click="tab = id">{{ label }}</button>
      </div>

      <section v-if="tab === 'registry'" aria-label="Registry">
        <form class="r-card v-f" role="search" @submit.prevent>
          <label>Family <select v-model="family" aria-label="Family"><option value="">All families</option><option v-for="f in families" :key="f">{{ f }}</option></select></label>
          <label>Status <select v-model="status" aria-label="Status"><option value="">Any status</option><option v-for="(v, k) in FRESH_STATUS" :key="k" :value="k">{{ v.label }}</option></select></label>
          <label>State or family <input v-model="q" type="search" placeholder="e.g. Karnataka" aria-label="Filter"></label>
          <span class="r-small r-muted" role="status">{{ rows.length }} entries</span>
        </form>
        <div class="r-table-wrap r-card r-flush" tabindex="0" role="region" aria-label="Freshness registry">
          <table class="r-table" data-test="fresh-table">
            <thead><tr><th scope="col">Family</th><th scope="col">Jurisdiction</th><th scope="col">As of</th><th scope="col">Verified</th><th scope="col">Next expected</th><th scope="col">Status</th><th scope="col">Research</th></tr></thead>
            <tbody>
              <tr v-for="i in rows" :key="i.freshness.id" :data-test="'fresh-' + i.freshness.id">
                <td>{{ i.freshness.family_label }}</td><td>{{ i.freshness.jurisdiction }}</td>
                <td>{{ longDate(i.freshness.as_of) || '—' }}<span v-if="i.freshness.covered_through" class="r-xs r-muted"><br>to {{ longDate(i.freshness.covered_through) }}</span></td>
                <td>{{ longDate(i.freshness.last_verified) || 'never' }}</td>
                <td>{{ longDate(i.freshness.next_expected_revision) || '—' }}<span class="r-xs r-muted"><br>{{ i.revision_cycle }}</span></td>
                <td><span class="r-badge" :class="FRESH_STATUS[i.freshness.status].cls">{{ FRESH_STATUS[i.freshness.status].label }}</span></td>
                <td class="r-small">{{ RESULT_LABEL[i.freshness.research_result] || i.freshness.research_result }}
                  <span v-if="i.freshness.conflicts?.length" class="r-badge r-err" :title="i.freshness.conflicts.join(', ')">{{ i.freshness.conflicts.length }} conflict(s)</span>
                  <span class="r-xs r-muted"><br>{{ i.owner_rows }} owner · {{ i.research_rows }} researched · {{ i.param_rows }} parameter rows</span>
                  <span v-if="i.note" class="r-xs"><br>{{ i.note }}</span>
                  <span v-if="i.sources?.length" class="r-xs"><br><a v-for="s in i.sources" :key="s" :href="srcById[s]?.url" target="_blank" rel="noopener noreferrer" class="v-src">{{ srcById[s]?.publisher || s }} {{ longDate(srcById[s]?.document_date) }}</a></span>
                </td>
              </tr>
              <tr v-if="!rows.length"><td colspan="7" class="r-empty">No entry matches.</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="tab === 'calendar' && rev" aria-label="Minimum-wage revision calendar">
        <div class="r-sum-grid r-section">
          <div v-for="(v, k) in CYCLE_STATUS" :key="k" class="r-stat"><strong>{{ rev.min_wage_counts[k] || 0 }}</strong><span>{{ v.label }}</span></div>
        </div>
        <p class="r-small r-muted">Upcoming within {{ rev.settings.upcoming_days }} days; overdue {{ rev.settings.overdue_days }} days after the expected date with no update. {{ rev.settings_note }}
          <button v-if="canReview && !settings" type="button" class="r-btn r-small" @click="editSettings">Change settings</button></p>
        <form v-if="settings" class="r-card v-f" @submit.prevent="saveSettings">
          <label>Upcoming (days) <input v-model="settings.upcoming_days" type="number" min="1" max="180"></label>
          <label>Overdue after (days) <input v-model="settings.overdue_days" type="number" min="1" max="365"></label>
          <label>Quarter start months <input v-model="settings.quarters" placeholder="1, 4, 7, 10"></label>
          <button type="submit" class="r-btn r-primary">Save</button><button type="button" class="r-btn" @click="settings = null">Cancel</button>
        </form>
        <div class="r-table-wrap r-card r-flush" tabindex="0" role="region" aria-label="Revision calendar">
          <table class="r-table" data-test="mw-calendar">
            <thead><tr><th scope="col">State / UT</th><th scope="col">Cycle</th><th scope="col">Last notification</th><th scope="col">Rates held as of</th><th scope="col">Expected</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
            <tbody>
              <tr v-for="m in rev.min_wage" :key="m.jurisdiction" :data-test="'mw-' + m.jurisdiction">
                <td>{{ m.jurisdiction }}</td>
                <td class="r-small">{{ m.cycle_label }}<span class="r-xs r-muted"><br>{{ m.cycle_basis }}</span></td>
                <td class="r-small"><template v-if="m.last_notification">{{ longDate(m.last_notification.date) }} · {{ m.last_notification.number }}
                  <a :href="m.last_notification.source_url" target="_blank" rel="noopener noreferrer" class="r-xs">source ({{ m.last_notification.source_kind }})</a></template><span v-else class="r-muted">owner matrix only</span></td>
                <td>{{ longDate(m.effective_as_of) || '—' }}</td>
                <td>{{ longDate(m.expected) }}</td>
                <td><span class="r-badge" :class="CYCLE_STATUS[m.status].cls">{{ CYCLE_STATUS[m.status].label }}</span></td>
                <td><button v-if="canReview && m.status !== 'current'" type="button" class="r-btn r-small" @click="startClose(m.item_id, 'mw')">Close cycle</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="tab === 'quarterly' && rev" aria-label="Quarterly reviews">
        <p class="r-small">{{ openQuarterly.length }} open of {{ rev.quarterly.length }} items. Items open on the first working day of each quarter, one per family and state; close each as updated or confirmed unchanged, with a source.
          <button v-if="canReview" type="button" class="r-btn r-small" @click="runQ">Create this quarter's items</button></p>
        <div class="r-table-wrap r-card r-flush" tabindex="0" role="region" aria-label="Quarterly review items">
          <table class="r-table" data-test="quarterly">
            <thead><tr><th scope="col">Quarter</th><th scope="col">Family</th><th scope="col">Jurisdiction</th><th scope="col">Held as of</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
            <tbody>
              <tr v-for="r in rev.quarterly.slice(0, 400)" :key="r.item.id">
                <td>{{ longDate(r.item.quarter) }}</td><td>{{ r.item.family_label }}</td><td>{{ r.item.jurisdiction }}</td><td>{{ longDate(r.item.as_of) || '—' }}</td>
                <td><span class="r-badge" :class="r.status === 'open' ? 'r-warn' : 'r-ok'">{{ r.status }}</span></td>
                <td><button v-if="canReview && r.status === 'open'" type="button" class="r-btn r-small" @click="startClose(r.item.id, 'q')">Close</button></td>
              </tr>
              <tr v-if="!rev.quarterly.length"><td colspan="6" class="r-empty">No quarterly items yet.</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="closing" class="r-card r-section" aria-labelledby="v-close" data-test="close-form">
        <h2 id="v-close">Close {{ closing.itemId }}</h2>
        <form class="v-f" @submit.prevent="submitClose">
          <label>Outcome <select v-model="form.outcome" aria-label="Outcome">
            <template v-if="closing.kind === 'mw'"><option value="published">Revised rates published (rule release)</option><option value="no_revision">No revision notified this cycle</option></template>
            <template v-else><option value="confirmed_unchanged">Confirmed unchanged</option><option value="updated">Updated</option></template>
          </select></label>
          <label>Source link <input v-model="form.source_url" type="url" required placeholder="https://…"></label>
          <label v-if="form.outcome === 'published' || form.outcome === 'updated'">Rule release id <input v-model="form.release_id" :required="form.outcome === 'published'" placeholder="rel_…"></label>
          <label>Notification file <input type="file" accept=".pdf,.png,.jpg,.jpeg,.xlsx,.xls,.csv,.html" @change="e => form.file = e.target.files[0] || null"></label>
          <label class="v-wide">Note <input v-model="form.note" maxlength="1000"></label>
          <button type="submit" class="r-btn r-primary">Close item</button><button type="button" class="r-btn" @click="closing = null">Cancel</button>
        </form>
        <p class="r-xs r-muted">Revised minimum wages are entered or imported as rules (Governance → Rules) and published through a rule release with maker, checker and publisher; give that release here. The state then returns to current with the new as-of date.</p>
      </section>

      <section v-if="tab === 'conflicts'" aria-label="Conflicts">
        <p class="r-small">Each row is a researched value that differs from an owner-supplied value for the same cycle. The owner value stays in use until the owner decides.</p>
        <div class="r-table-wrap r-card r-flush" tabindex="0" role="region" aria-label="Conflicts">
          <table class="r-table" data-test="conflicts">
            <thead><tr><th scope="col">Id</th><th scope="col">Family</th><th scope="col">Jurisdiction</th><th scope="col">Date</th><th scope="col">Subject</th><th scope="col">Owner value</th><th scope="col">Researched value</th></tr></thead>
            <tbody><tr v-for="c in data.conflicts" :key="c.id"><td>{{ c.id }}</td><td>{{ c.family }}</td><td>{{ c.jurisdiction }}</td><td>{{ longDate(c.date) }}</td><td class="r-small">{{ c.subject }}</td>
              <td class="r-small">{{ c.owner_value.join(' / ') }}<span class="r-xs r-muted"><br>{{ c.owner_source }}</span></td>
              <td class="r-small">{{ c.research_value }}<span class="r-xs"><br><a :href="c.research_source" target="_blank" rel="noopener noreferrer">source</a></span></td></tr></tbody>
          </table>
        </div>
      </section>

      <section v-if="tab === 'sources'" aria-label="Sources">
        <p class="r-small">{{ data.research_note }}</p>
        <p class="r-alert r-warn r-small" role="note">{{ data.owner_reference_access }}</p>
        <h2 class="r-h3">Official sites not reachable from the build environment</h2>
        <ul class="r-small"><li v-for="u in data.unreachable" :key="u.url">{{ u.url }} — {{ u.result }} ({{ longDate(u.tried) }})</li></ul>
        <h2 class="r-h3">Reachable</h2><p class="r-small">{{ data.reachable.join(' · ') }}</p>
        <h2 class="r-h3">Sources read</h2>
        <ul class="r-small v-srcs"><li v-for="s in data.sources" :key="s.id"><a :href="s.url" target="_blank" rel="noopener noreferrer">{{ s.title }}</a>
          <span class="r-xs r-muted"> · {{ s.publisher }} ({{ s.kind }}) · document {{ longDate(s.document_date) }} · retrieved {{ longDate(s.retrieved) }}<template v-if="s.sha256"> · sha256 {{ s.sha256.slice(0, 12) }}…</template></span></li></ul>
      </section>
    </template>
  </div>
</template>

<style scoped>
.v-f { display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-end; margin-bottom: 12px; }
.v-f label { display: flex; flex-direction: column; font-size: 0.85rem; gap: 4px; min-width: 0; }
.v-f select, .v-f input { max-width: 100%; }
.v-wide { flex: 1 1 280px; }
.v-src { margin-right: 8px; }
.v-srcs li { margin-bottom: 4px; overflow-wrap: anywhere; }
.r-tabs { display: flex; gap: 20px; border-bottom: 1px solid var(--r-rule); margin: 16px 0; flex-wrap: wrap; }
.r-tabs button { background: none; border: 0; border-bottom: 2px solid transparent; padding: 10px 2px; font-weight: 600; min-height: 44px; color: var(--r-text-2); }
.r-tabs button.r-on { border-bottom-color: var(--r-orange); color: var(--r-text); }
</style>
