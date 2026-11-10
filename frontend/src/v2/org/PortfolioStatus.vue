<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CON01 "Month status": one row per client × establishment × period across
// every client the caller may see (GET /portfolio/status aggregates it on
// the server, scoped by tenant and engagement). Filters and sort run on the
// server. "Open" switches the work context to that client and site and goes
// to the next step for the row.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {navigate} from '../router.js';
import {saveContext, hasUnsaved} from '../workContext.js';
import {num, dateLabel, periodLabel} from '../constants.js';
import {PORTFOLIO_STAGE, portfolioStatus} from '../review.js';

const d = ref(null), loading = ref(true), error = ref(null), busy = ref('');
const f = reactive({client_id: '', stage: '', period: '', overdue_only: false, missing_only: false, no_upload: false, q: '', sort: 'next_due', order: 'asc'});
let timer = null;
async function load() {
  loading.value = !d.value; error.value = null;
  try {
    d.value = await portfolioStatus({client_id: f.client_id, stage: f.stage, period: f.period, overdue_only: f.overdue_only ? 1 : '', missing_only: f.missing_only ? 1 : '', no_upload: f.no_upload ? 1 : '', q: f.q.trim(), sort: f.sort, order: f.order});
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
watch(() => [f.client_id, f.stage, f.period, f.overdue_only, f.missing_only, f.no_upload, f.sort, f.order], load);
watch(() => f.q, () => { clearTimeout(timer); timer = setTimeout(load, 250); });

const COLS = [['client', 'Client'], ['location', 'Establishment'], ['period', 'Period'], ['stage', 'Stage'], ['missing', 'Missing'], ['overdue', 'Overdue'], ['last_chased', 'Last chased'], ['next_due', 'Next due']];
function sortBy(k) {
  if (k === 'location') k = 'client';
  if (f.sort === k) f.order = f.order === 'asc' ? 'desc' : 'asc';
  else { f.sort = k; f.order = ['missing', 'overdue', 'last_chased'].includes(k) ? 'desc' : 'asc'; }
}
const ariaSort = k => f.sort === k ? (f.order === 'asc' ? 'ascending' : 'descending') : 'none';
const t = computed(() => d.value?.totals || {});

async function open(r) {
  if (hasUnsaved.value && !window.confirm('You have unsaved changes. Discard them and switch client?')) return;
  busy.value = r.client_id + r.location_id + r.period; error.value = null;
  try {
    await saveContext({entity_id: r.client_id, location_ids: [r.location_id], period: r.period});
    navigate(r.link);
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
</script>

<template>
  <div data-test="portfolio-status">
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Reading every client's month…</p>
    <template v-else-if="d">
      <div class="r-row r-section-b" style="gap:8px;flex-wrap:wrap" data-test="ps-totals">
        <span class="r-badge">{{ num(d.total) }} row(s) · {{ num(t.clients || 0) }} client(s)</span>
        <span v-if="t.rows_overdue" class="r-badge r-err">{{ num(t.rows_overdue) }} overdue</span>
        <span v-if="t.no_upload" class="r-badge r-err" data-test="ps-no-upload-total">{{ num(t.no_upload) }} with no upload<template v-if="t.gap_months"> ({{ num(t.gap_months) }} gap month(s))</template></span>
        <span v-if="t.missing" class="r-badge r-warn">{{ num(t.missing) }} missing value(s)</span>
        <span v-for="(lbl, k) in d.stages" :key="k" v-show="t[k]" class="r-badge" :class="PORTFOLIO_STAGE[k]?.cls">{{ lbl }}: {{ t[k] }}</span>
      </div>
      <div class="r-row r-section-b" style="gap:12px;flex-wrap:wrap;align-items:flex-end" role="group" aria-label="Filters">
        <label class="r-field"><span>Client</span><select v-model="f.client_id" data-test="ps-client"><option value="">All clients</option><option v-for="c in d.clients" :key="c.id" :value="c.id">{{ c.name }}</option></select></label>
        <label class="r-field"><span>Period</span><select v-model="f.period" data-test="ps-period"><option value="">Last {{ d.periods.length }} months</option><option v-for="p in d.periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <label class="r-field"><span>Stage</span><select v-model="f.stage" data-test="ps-stage"><option value="">Any stage</option><option v-for="(lbl, k) in d.stages" :key="k" :value="k">{{ lbl }}</option></select></label>
        <label class="r-field" style="min-width:200px"><span>Search</span><input v-model="f.q" type="search" placeholder="Client, site or state" data-test="ps-q" /></label>
        <label class="o-chip" :class="{on: f.overdue_only}"><input type="checkbox" v-model="f.overdue_only" data-test="ps-overdue" /> Overdue only</label>
        <label class="o-chip" :class="{on: f.missing_only}"><input type="checkbox" v-model="f.missing_only" data-test="ps-missing" /> Missing only</label>
        <label class="o-chip" :class="{on: f.no_upload}"><input type="checkbox" v-model="f.no_upload" data-test="ps-no-upload" /> No upload only</label>
      </div>
      <div v-if="!d.items.length" class="r-card r-empty"><strong>Nothing matches.</strong> Clear a filter to see more rows.</div>
      <section v-else class="r-card r-flush"><div class="r-table-wrap" tabindex="0" role="region" aria-label="Month status across clients"><table class="r-table" data-test="ps-table">
        <thead><tr>
          <th v-for="[k, lbl] in COLS" :key="k" scope="col" :aria-sort="ariaSort(k === 'location' ? 'client' : k)"><button type="button" class="r-btn r-sm r-ghost" :data-sort="k" @click="sortBy(k)">{{ lbl }}<span v-if="f.sort === (k === 'location' ? 'client' : k)" aria-hidden="true"> {{ f.order === 'asc' ? '▲' : '▼' }}</span></button></th>
          <th scope="col">Next step</th>
        </tr></thead>
        <tbody>
          <tr v-for="r in d.items" :key="r.client_id + r.location_id + r.period" :data-row="r.client_id + '|' + r.period">
            <td><strong>{{ r.client_name }}</strong><span class="o-sub">{{ r.preparer_name || 'Unassigned' }}<template v-if="r.engagement_status && r.engagement_status !== 'active'"> · engagement {{ r.engagement_status }}</template></span></td>
            <td>{{ r.location_name }}<span v-if="r.state" class="o-sub">{{ r.state }}</span></td>
            <td>{{ periodLabel(r.period) }}<span v-if="r.gap_month" class="o-sub"><span class="r-badge r-err r-xs" data-test="ps-gap">Gap: no upload</span></span><span v-else-if="r.no_upload" class="o-sub"><span class="r-badge r-warn r-xs" data-test="ps-none">No upload</span></span></td>
            <td><span class="r-badge" :class="PORTFOLIO_STAGE[r.stage]?.cls">{{ r.stage_label }}</span><span v-if="r.data_newer" class="o-sub">newer data since the run</span></td>
            <td class="o-num">{{ r.missing_count || '—' }}<span v-if="r.open_requests" class="o-sub">{{ r.open_requests }} open request(s)</span></td>
            <td class="o-num"><span v-if="r.overdue_count" class="r-badge r-err" :title="r.overdue.join('; ')">{{ r.overdue_count }}</span><span v-else>—</span><span v-if="r.overdue_count" class="o-sub">{{ r.overdue[0] }}</span></td>
            <td class="r-small">{{ r.last_chased_at ? dateLabel(r.last_chased_at) : 'never' }}<span v-if="r.chase_count > 1" class="o-sub">{{ r.chase_count }} chases</span></td>
            <td class="r-small">{{ r.next_due ? dateLabel(r.next_due) : '—' }}<span v-if="r.next_due_what" class="o-sub">{{ r.next_due_what }}</span></td>
            <td class="r-small">{{ r.next_step }}<br><button type="button" class="r-btn r-sm" :disabled="Boolean(busy)" @click="open(r)">Open</button></td>
          </tr>
        </tbody>
      </table></div></section>
      <p v-if="d.next_offset" class="r-xs r-muted r-section">Showing the first {{ d.items.length }} of {{ d.total }} rows. Narrow the filters to see the rest.</p>
      <p class="r-xs r-muted r-section">{{ d.note }}</p>
    </template>
  </div>
</template>
