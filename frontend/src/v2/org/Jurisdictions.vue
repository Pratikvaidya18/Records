<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-04 Jurisdiction mapping: every location in the work context with
// its suggested labour office / circle and confidence; accept one, accept
// all suggestions shown, or open a location to override.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {companyPath, errorList} from './ui.js';

const d = ref(null), loading = ref(true), error = ref(null), errs = ref([]), busy = ref(''), filter = ref('open'), notice = ref('');
async function load() { loading.value = true; error.value = null; try { d.value = await api('/jurisdictions'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
const OPEN = new Set(['unmapped', 'deferred']);
const rows = computed(() => (d.value?.items || []).filter(r => filter.value === 'all' || (filter.value === 'open' ? OPEN.has(r.profile.jurisdiction.status) : !OPEN.has(r.profile.jurisdiction.status))));
const acceptable = computed(() => rows.value.filter(r => OPEN.has(r.profile.jurisdiction.status) && r.jurisdiction_suggestion.suggested_office));
const conf = c => c >= 70 ? ['High', 'r-ok'] : c >= 40 ? ['Medium', 'r-warn'] : ['Low', 'r-err'];
const ST = {accepted: ['Accepted', 'r-ok'], overridden: ['Overridden', 'r-ok'], deferred: ['Deferred', 'r-warn'], unmapped: ['Unmapped', 'r-outline']};
async function accept(rs) {
  errs.value = []; notice.value = '';
  let n = 0;
  for (const r of rs) {
    busy.value = r.id;
    try { await api(`/locations/${encodeURIComponent(r.id)}/jurisdiction`, {method: 'POST', body: {action: 'accept'}}); n++; }
    catch (e) { errs.value.push(r.name + ': ' + errorList(e).join('; ')); }
  }
  busy.value = ''; notice.value = n ? `${n} suggestion${n === 1 ? '' : 's'} accepted.` : ''; await load();
}
</script>
<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Locations</p><h1>Jurisdiction mapping</h1><p>Accept or override the labour office and circle for each location. Jurisdiction improves due date accuracy and correct authority mapping.</p></div>
      <button v-if="can('location.manage')" type="button" class="r-btn r-primary" :disabled="!acceptable.length || Boolean(busy)" :title="acceptable.length ? '' : 'No open suggestions to accept'" data-test="accept-all" @click="accept(acceptable)">Accept {{ acceptable.length }} suggestion{{ acceptable.length === 1 ? '' : 's' }}</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="d">
      <p class="r-alert r-info" role="note">{{ d.note }}</p>
      <div class="o-statline" role="group" aria-label="Show">
        <label v-for="[k, t] in [['open', 'To map'], ['done', 'Mapped'], ['all', 'All']]" :key="k" class="o-chip" :class="{on: filter === k}"><input type="radio" :value="k" v-model="filter" name="jf" /> {{ t }}</label>
        <span class="r-small r-muted">{{ d.counts.accepted || 0 }} accepted · {{ d.counts.overridden || 0 }} overridden · {{ d.counts.deferred || 0 }} deferred · {{ d.counts.unmapped || 0 }} unmapped</span>
      </div>
      <section class="r-card r-flush" aria-label="Jurisdiction mapping">
        <div v-if="!d.items.length" class="r-empty"><strong>No locations yet.</strong> Add locations to a company first.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Jurisdiction table"><table class="r-table" data-test="jur-table">
          <thead><tr><th scope="col">Location</th><th scope="col">Company</th><th scope="col">Suggested office / circle</th><th scope="col">Confidence</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="r in rows" :key="r.id">
              <td><strong>{{ r.name }}</strong><span class="o-sub"><span class="r-mono">{{ r.profile.code || 'no code' }}</span> · {{ r.profile.district || r.city }}, {{ r.state }}</span></td>
              <td class="r-small">{{ r.entity_name }}</td>
              <td><template v-if="r.profile.jurisdiction.office">{{ r.profile.jurisdiction.office }}<span class="o-sub">{{ r.profile.jurisdiction.circle }}</span></template>
                <template v-else>{{ r.jurisdiction_suggestion.suggested_office || '—' }}<span class="o-sub">{{ r.jurisdiction_suggestion.suggested_circle }}</span></template></td>
              <td><span v-if="r.jurisdiction_suggestion.suggested_office" class="r-badge" :class="conf(r.jurisdiction_suggestion.confidence)[1]">{{ conf(r.jurisdiction_suggestion.confidence)[0] }} · {{ r.jurisdiction_suggestion.confidence }}%</span><span v-else class="r-muted">—</span></td>
              <td><span class="r-badge" :class="ST[r.profile.jurisdiction.status]?.[1]">{{ ST[r.profile.jurisdiction.status]?.[0] }}</span></td>
              <td class="o-actions">
                <button v-if="can('location.manage') && OPEN.has(r.profile.jurisdiction.status) && r.jurisdiction_suggestion.suggested_office" type="button" class="r-btn r-sm" :disabled="busy === r.id" @click="accept([r])">Accept</button>
                <RLink :to="companyPath(r.entity_id || 'current', '/locations/' + encodeURIComponent(r.id))" class="r-btn r-sm">{{ can('location.manage') ? 'Override' : 'Open' }}</RLink>
              </td>
            </tr>
            <tr v-if="!rows.length"><td colspan="6" class="r-empty">Nothing in this view.</td></tr>
          </tbody>
        </table></div>
      </section>
    </template>
  </div>
</template>
