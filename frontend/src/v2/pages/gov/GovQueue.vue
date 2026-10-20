<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// OPS-TPL-01 Template resolver queue: obligations whose template is
// NOT_FOUND, LOW or REVIEW, with the top library matches and what companies
// chose for themselves. Assigning a template creates a draft library change.
import {onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import HeaderPromotionQueue from '../../components/mapping/HeaderPromotionQueue.vue';
import {navigate} from '../../router.js';
import {can} from '../../nav.js';
import {g, STATUS_TONE, TEMPLATE_TEXT} from '../../gov.js';

const data = ref(null);
const error = ref(null);
const notice = ref('');
const f = reactive({status: '', state: ''});
const states = ref([]);
async function load() { try { data.value = await g('/rr/queue?' + new URLSearchParams(Object.entries(f).filter(([, v]) => v))); } catch (e) { error.value = e; } }
onMounted(async () => { load(); try { states.value = (await g('/rr/summary')).states; } catch { /* filters only */ } });
async function assign(row, formatID) {
  error.value = null;
  try { await g('/rr/changes', {method: 'POST', body: {kind: 'obligation_edit', payload: {register_key: row.obligation.key, template_format_id: formatID}, note: 'Resolved from the template queue'}}); notice.value = 'Draft template assignment saved for ' + row.obligation.name + '. Publish it through a release.'; load(); }
  catch (e) { error.value = e; }
}
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Templates · OPS-TPL-01</p><h1>Template resolver queue</h1><p>Registers and returns without a confident template. Included items whose template stays NOT_FOUND block preview and generation for that register.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="data" class="ol-stats"><button v-for="s in ['NOT_FOUND', 'LOW', 'REVIEW']" :key="s" type="button" class="r-card ol-stat" @click="f.status = f.status === s ? '' : s; load()"><span class="r-badge" :class="STATUS_TONE[s]">{{ TEMPLATE_TEXT[s] }}</span><strong>{{ data.counts[s] || 0 }}</strong></button></div>
    <section class="r-card ol-filters"><label class="r-field"><span>State</span><select v-model="f.state" aria-label="Queue state" @change="load"><option value="">All</option><option v-for="s in states" :key="s">{{ s }}</option></select></label><span class="r-small">Showing up to {{ data?.shown_max }} items{{ f.status ? ' with status ' + f.status : '' }}.</span></section>
    <section class="r-card r-flush" aria-label="Queue">
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Queue table"><table class="r-table"><thead><tr><th scope="col">Register</th><th scope="col">Status</th><th scope="col">Top matches</th><th scope="col">Companies' choices</th></tr></thead><tbody>
        <tr v-for="row in data?.items || []" :key="row.obligation.key">
          <td><button type="button" class="r-link-btn" @click="navigate('/records/workspace/governance/library/obligation?key=' + encodeURIComponent(row.obligation.key))"><strong>{{ row.obligation.name }}</strong></button><br><span class="r-xs r-muted">{{ row.obligation.form_id }} · {{ row.obligation.state }} · {{ row.obligation.act }}</span></td>
          <td><span class="r-badge" :class="STATUS_TONE[row.obligation.template_status]">{{ TEMPLATE_TEXT[row.obligation.template_status] }}</span><br><span class="r-xs r-muted">score {{ row.obligation.match_score }}</span><span v-if="row.obligation.pending_drafts" class="r-badge r-info">draft pending</span></td>
          <td><ul class="r-small qq-top"><li v-for="c in (row.top || []).slice(0, 3)" :key="c.format_id">{{ c.form_code }} {{ c.title }} · {{ c.state }} ({{ c.score }}) <button v-if="can('layout.write')" type="button" class="r-link-btn r-xs" @click="assign(row, c.format_id)">Assign</button></li><li v-if="!row.top?.length" class="r-muted">No candidate</li></ul></td>
          <td class="r-small"><span v-for="(c, k) in row.company_choices || []" :key="k">{{ c.company }}: {{ c.format_id }}{{ c.approved ? ' (approved)' : '' }}; </span><span v-if="!row.company_choices?.length" class="r-muted">—</span></td>
        </tr>
        <tr v-if="data && !data.items.length"><td colspan="4" class="r-empty">Nothing in the queue for these filters.</td></tr>
      </tbody></table></div>
    </section>
    <HeaderPromotionQueue v-if="can('configuration.read')" />
  </div>
</template>
<style>.qq-top{list-style:none;padding:0;margin:0;display:grid;gap:4px}</style>
