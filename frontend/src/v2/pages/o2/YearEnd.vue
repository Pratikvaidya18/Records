<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// O2-YE-01 Year-end consolidation: a financial (April to March) or calendar
// year per location, built from the twelve monthly runs. Completeness grid
// (data, lock, amendments per month), registers never generated, a
// year-on-year comparison with bar charts, the annual registers to build on
// a consolidated dataset and the year-end returns to open in the workbench
// in the period each form requires.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, fmtTime} from '../../ownerH.js';
import {route, setQuery, navigate} from '../../router.js';
const q = route.query;
const basis = ref(q.basis === 'cy' ? 'cy' : 'fy');
const year = ref(typeof q.year === 'string' ? q.year : '');
const preset = typeof q.preset === 'string' ? q.preset : '';
const data = ref(null), error = ref(null), loading = ref(true), busy = ref(''), msg = ref(null);
async function load() {
  loading.value = true; error.value = null;
  try {
    data.value = await api('/yearend/overview?basis=' + basis.value + (year.value ? '&year=' + encodeURIComponent(year.value) : ''));
    year.value = String(data.value.overview.year);
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
function change() { setQuery({basis: basis.value, year: year.value || undefined}); load(); }
const ov = computed(() => data.value?.overview);
const years = computed(() => { const y = new Date().getFullYear(); return Array.from({length: 6}, (_, i) => String(y - i)); });
const monthShort = p => new Date(p + '-01T00:00:00Z').toLocaleString('en-IN', {month: 'short', timeZone: 'UTC'});
function cell(m) {
  if (!m.rows) return {cls: 'o2-c-miss', text: 'No data', label: 'missing'};
  if (m.amendments) return {cls: 'o2-c-amd', text: 'Amended', label: 'amended'};
  if (m.pack === 'locked') return {cls: 'o2-c-lock', text: 'Locked', label: 'locked'};
  return {cls: 'o2-c-open', text: m.pack === 'generated' ? 'Not locked' : 'No pack', label: 'not locked'};
}
const METRICS = [['headcount', 'Headcount (distinct)'], ['average_headcount', 'Average monthly headcount'], ['wages', 'Wages (gross, INR)'], ['ot_hours', 'Overtime hours'], ['leave_days', 'Leave days'], ['findings', 'Validation findings']];
const num = v => Number(v) || 0;
const bars = computed(() => METRICS.map(([k, label]) => {
  const a = num(ov.value?.previous?.[k]), b = num(ov.value?.current?.[k]), max = Math.max(a, b, 1);
  return {k, label, prev: ov.value?.previous?.[k], cur: ov.value?.current?.[k], pw: Math.round(a / max * 100), cw: Math.round(b / max * 100), ch: ov.value?.changes?.[k]};
}));
async function build() {
  busy.value = 'build'; error.value = null; msg.value = null;
  try {
    const r = await api('/yearend/builds', {method: 'POST', body: {basis: basis.value, year: Number(year.value)}});
    msg.value = r.build; await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function openReturn(rt, loc) {
  busy.value = rt.form_id + rt.period + loc; error.value = null;
  try { const d = await api('/workbench/drafts', {method: 'POST', body: {form_id: rt.form_id, location_id: loc, period: rt.period}}); navigate('/records/workspace/returns/' + encodeURIComponent(d.id)); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
const retLoc = ref('');
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Year end</p><h1>Year-end consolidation</h1>
      <p>Annual registers and returns built from the twelve monthly runs. Each month uses the pack locked as final (or its approved amendment), otherwise the newest data for that month.</p></div></div>
    <p v-if="preset" class="r-alert r-accent" role="status">{{ preset === 'yearend_returns' ? 'Year-end returns: open each return below in the workbench.' : 'Annual registers: check completeness, then build the year-end pack.' }}</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div class="h-toolbar">
      <label class="r-field"><span>Year basis</span><select v-model="basis" aria-label="Year basis" @change="change"><option value="fy">Financial year (April to March)</option><option value="cy">Calendar year</option></select></label>
      <label class="r-field"><span>Year starting</span><select v-model="year" aria-label="Year" @change="change"><option v-for="y in years" :key="y" :value="y">{{ y }}</option></select></label>
    </div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="ov">
      <section class="r-card r-section" aria-labelledby="ye-c"><h2 id="ye-c">Completeness — {{ ov.label }}</h2>
        <p class="r-small" data-test="ye-summary">{{ ov.summary.missing_months || 0 }} month(s) without data · {{ ov.summary.unlocked_months || 0 }} not locked · {{ ov.summary.amended_months || 0 }} with amendments · {{ ov.summary.never_generated || 0 }} register(s) never generated
          <span v-if="ov.complete" class="r-badge r-ok">Complete</span></p>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Months by location"><table class="r-table o2-grid"><thead><tr><th scope="col">Location</th><th v-for="m in ov.months" :key="m" scope="col">{{ monthShort(m) }}<div class="r-xs r-muted">{{ m.slice(0, 4) }}</div></th></tr></thead>
          <tbody><tr v-for="l in ov.locations" :key="l.location_id"><th scope="row">{{ l.location_name }}</th>
            <td v-for="m in l.months" :key="m.period" :class="cell(m).cls" :title="m.period + ': ' + (m.rows ? m.rows + ' row(s) from ' + (m.dataset_name || m.dataset_id) + ' (' + m.source.replace('_', ' ') + ')' : 'no data')" :aria-label="l.location_name + ' ' + m.period + ' ' + cell(m).label">{{ cell(m).text }}</td></tr></tbody></table></div>
        <div v-for="l in ov.locations.filter(x => x.never_generated.length)" :key="'ng' + l.location_id" class="r-small"><strong>{{ l.location_name }}</strong> — never generated ({{ l.never_generated.length }}): {{ l.never_generated.slice(0, 8).join('; ') }}<template v-if="l.never_generated.length > 8"> and {{ l.never_generated.length - 8 }} more</template></div>
      </section>
      <section class="r-card r-section" aria-labelledby="ye-y"><h2 id="ye-y">Year on year: {{ ov.previous.label }} → {{ ov.current.label }}</h2>
        <div class="o2-yoy">
          <div v-for="b in bars" :key="b.k" class="o2-yoy-row" :data-test="'yoy-' + b.k">
            <div class="r-small"><strong>{{ b.label }}</strong> <span v-if="b.ch" class="r-xs r-muted">change {{ b.ch.change }}<template v-if="b.ch.percent"> ({{ b.ch.percent }}%)</template></span></div>
            <svg viewBox="0 0 100 14" preserveAspectRatio="none" role="img" :aria-label="b.label + ': ' + b.prev + ' then ' + b.cur" class="o2-bar">
              <rect x="0" y="0" :width="b.pw" height="6" class="o2-prev" /><rect x="0" y="8" :width="b.cw" height="6" class="o2-cur" />
            </svg>
            <div class="r-xs"><span class="o2-key o2-prev"></span>{{ b.prev }} <span class="o2-key o2-cur"></span>{{ b.cur }}</div>
          </div>
        </div>
      </section>
      <section class="r-card r-section" aria-labelledby="ye-a"><h2 id="ye-a">Annual registers ({{ ov.annual_registers.length }})</h2>
        <p v-if="!ov.annual_registers.length" class="r-empty">No annual register applies to these locations.</p>
        <ul v-else class="r-small"><li v-for="a in ov.annual_registers" :key="a.format_id + a.location_id">{{ a.form_code }} {{ a.title }} — {{ a.location_name }}</li></ul>
        <div class="r-form-actions"><button type="button" class="r-btn r-primary" :disabled="!data.can_build || busy === 'build'" @click="build">{{ busy === 'build' ? 'Building…' : 'Build year-end pack' }}</button>
          <span class="r-xs r-muted">Creates a consolidated data version and generates the annual registers for {{ ov.months[ov.months.length - 1] }}.</span></div>
        <p v-if="msg" class="r-alert r-ok" role="status">Consolidated data {{ msg.dataset_id }}<template v-if="msg.bundle_id"> · annual registers bundle {{ msg.bundle_id }}</template><template v-if="msg.bundle_error"> · registers not started: {{ msg.bundle_error }}</template><template v-if="msg.missing.length"> · {{ msg.missing.length }} location-month(s) without data</template></p>
        <ul v-if="data.builds?.length" class="r-xs r-muted"><li v-for="b in data.builds" :key="b.id">{{ fmtTime(b.created_at) }} by {{ b.created_name }}: data {{ b.dataset_id }}<template v-if="b.bundle_id">, bundle {{ b.bundle_id }}</template></li></ul>
      </section>
      <section class="r-card r-section" aria-labelledby="ye-r"><h2 id="ye-r">Year-end returns ({{ ov.year_end_returns.length }})</h2>
        <p v-if="!ov.year_end_returns.length" class="r-empty">No annual or half-yearly return form is available in the workbench.</p>
        <template v-else>
          <label class="r-field"><span>Location</span><select v-model="retLoc" aria-label="Return location"><option value="">Choose</option><option v-for="l in ov.locations" :key="l.location_id" :value="l.location_id">{{ l.location_name }}</option></select></label>
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Year-end returns"><table class="r-table"><thead><tr><th scope="col">Return</th><th scope="col">Period</th><th scope="col">Basis</th><th scope="col"></th></tr></thead>
            <tbody><tr v-for="rt in ov.year_end_returns" :key="rt.form_id + rt.period"><td><strong>{{ rt.form }}</strong> {{ rt.title }}<div class="r-xs r-muted">{{ rt.applicable }}</div></td><td class="r-small">{{ rt.period_label }}</td><td class="r-small">{{ rt.year_basis }}, {{ rt.frequency }}</td>
              <td><button type="button" class="r-btn r-sm" :disabled="!retLoc || Boolean(busy)" :aria-label="'Open in workbench ' + rt.form_id + ' ' + rt.period" @click="openReturn(rt, retLoc)">Open in workbench</button></td></tr></tbody></table></div>
        </template>
      </section>
      <p class="r-xs r-muted">{{ data.note }}</p>
    </template>
  </div>
</template>
<style>
.o2-grid td{font-size:.75rem;text-align:center;white-space:nowrap}.o2-c-miss{background:#fde2e1}.o2-c-lock{background:#dff3e4}.o2-c-amd{background:#fff1cc}.o2-c-open{background:#eef1f5}
.o2-yoy{display:grid;gap:12px;grid-template-columns:repeat(auto-fit,minmax(220px,1fr))}.o2-bar{width:100%;height:20px}.o2-prev{fill:#9aa5b1;background:#9aa5b1}.o2-cur{fill:#2f6fde;background:#2f6fde}
.o2-key{display:inline-block;width:10px;height:10px;margin:0 4px 0 8px;vertical-align:middle}
@media (prefers-color-scheme: dark){.o2-c-miss{background:#5a2523}.o2-c-lock{background:#1f4a2c}.o2-c-amd{background:#5a4a14}.o2-c-open{background:#2a3038}}
</style>
