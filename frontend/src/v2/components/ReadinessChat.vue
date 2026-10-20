<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Conversational completion (workstream T): the assistant asks for the
// remaining inputs one small group at a time (GET /readiness/question).
// A column is answered in an inline table (pick from the list or type); an
// event question is Yes/No ("No" is stored as "none this period" with
// evidence). Answers become a new dataset version supplied in chat by the
// user; what became possible is said in the conversation.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from './ApiAlert.vue';
import RLink from './RLink.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {wctx} from '../workContext.js';

const props = defineProps({datasetId: {type: String, default: ''}});
const emit = defineEmits(['said']);

const dsId = ref(props.datasetId);
const q = ref(null);
const counts = ref(null);
const loading = ref(false);
const error = ref(null);
const busy = ref(false);
const values = reactive({});
const skip = ref([]);
const said = ref([]);
const members = ref(null);
const reqTo = ref('');
const uid = 'rc' + Math.random().toString(36).slice(2, 8);

function scope() {
  const b = {};
  if (dsId.value) b.dataset_id = dsId.value;
  if (wctx.context?.entity_id) b.entity_id = wctx.context.entity_id;
  if (wctx.context?.location_ids?.length) b.location_ids = [...wctx.context.location_ids];
  return b;
}
const key = it => it.employee_code + '|' + it.location_id + '|' + (it.period || '');
const listId = computed(() => uid + '-opts');
const options = computed(() => [...new Set([...(q.value?.enum || []), ...(q.value?.suggestions || [])])]);
// Columns where one value often fits a whole group (offered as quick picks).
const CATEGORICAL = new Set(['designation', 'department', 'skill_category', 'nature', 'engaged_via', 'contractor', 'nature_of_work', 'gender', 'nationality', 'wage_period_kind', 'payment_mode', 'rate_basis']);
const quick = computed(() => (q.value?.enum?.length || CATEGORICAL.has(q.value?.column)) ? options.value.slice(0, 8) : []);
const formsText = computed(() => { const f = q.value?.forms || []; return f.length > 4 ? f.slice(0, 4).join(', ') + ` and ${f.length - 4} more` : f.join(', '); });
const filled = computed(() => (q.value?.items || []).filter(it => (values[key(it)] || '').trim()).length);

function say(text) { said.value.push(text); emit('said', text); }

async function next() {
  loading.value = true; error.value = null;
  try {
    const p = new URLSearchParams(scope());
    if (skip.value.length) p.set('skip', skip.value.join(','));
    const r = await api('/readiness/question?' + p.toString());
    dsId.value = r.dataset_id; q.value = r.question; counts.value = r.counts;
    for (const k of Object.keys(values)) delete values[k];
    if (q.value?.kind === 'fill') for (const it of q.value.items) values[key(it)] = '';
  } catch (e) { error.value = e; q.value = null; }
  finally { loading.value = false; }
}

function fillAll(v) { for (const it of q.value.items) if (!values[key(it)]) values[key(it)] = v; }

async function submitFill() {
  busy.value = true; error.value = null;
  try {
    const answers = q.value.items.map(it => ({employee_code: it.employee_code, location_id: it.location_id, period: it.period || '', value: values[key(it)] || ''})).filter(a => a.value.trim());
    const r = await api('/readiness/answers', {method: 'POST', body: {...scope(), dataset_id: dsId.value, group_id: q.value.group_id, answers}});
    dsId.value = r.dataset_id;
    say(`${answers.length} value(s) saved as a new dataset version (${r.provenance}). ${r.message}`);
    await next();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}

async function answerYesNo(yes) {
  if (yes) { say(`Then fill the ${q.value.sheet} sheet for ${q.value.location} and upload it (Download my template has it).`); skip.value.push(q.value.group_id); await next(); return; }
  busy.value = true; error.value = null;
  try {
    const it = q.value.items[0];
    const r = await api('/readiness/declarations', {method: 'POST', body: {...scope(), dataset_id: dsId.value, group_id: q.value.group_id, items: [{location_id: it.location_id, period: it.period}]}});
    say(`Recorded “none this period” for ${q.value.location}, ${it.period} (kept as evidence). ${r.message}`);
    await next();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}

async function later() { skip.value.push(q.value.group_id); await next(); }

async function askSomeone() {
  if (!members.value) { try { members.value = (await api('/members')).items || []; } catch (e) { error.value = e; members.value = []; } }
}
async function sendRequest() {
  busy.value = true; error.value = null;
  try {
    const r = await api('/readiness/requests', {method: 'POST', body: {...scope(), dataset_id: dsId.value, group_id: q.value.group_id, assignee_id: reqTo.value}});
    say(`Request ${r.id} sent to ${(members.value || []).find(m => m.id === reqTo.value)?.name || 'the member'} in-app.`);
    reqTo.value = ''; skip.value.push(q.value.group_id); await next();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}

onMounted(next);
</script>

<template>
  <section class="r-card r-rc" :aria-labelledby="uid + '-h'" data-test="readiness-chat">
    <h2 :id="uid + '-h'">Complete my data</h2>
    <ApiAlert :error="error" @dismiss="error = null" />
    <ul v-if="said.length" class="r-rc-said r-small" aria-live="polite"><li v-for="(t, i) in said" :key="i" data-test="rc-said">{{ t }}</li></ul>
    <p v-if="loading && !q" class="r-small r-muted" role="status">Looking for what is still missing…</p>
    <p v-else-if="!q && counts" class="r-small" data-test="rc-done">Nothing more I can ask here: {{ counts.possible }} of {{ counts.applicable }} outputs are possible.<template v-if="counts.pending"> The rest need an upload, a location record or Karma's layout work (see the readiness ledger).</template></p>

    <div v-if="q" class="r-rc-q" data-test="rc-question">
      <p class="r-rc-prompt"><strong>{{ q.prompt }}</strong></p>
      <p class="r-xs r-muted">Needed for {{ formsText }}<template v-if="q.remaining_groups > 1"> · {{ q.remaining_groups }} things still to ask</template></p>

      <template v-if="q.kind === 'yes_no'">
        <div class="r-row">
          <button type="button" class="r-btn r-sm" :disabled="busy" data-test="rc-yes" @click="answerYesNo(true)">Yes</button>
          <button type="button" class="r-btn r-sm r-primary" :disabled="busy || !can('source.write')" data-test="rc-no" @click="answerYesNo(false)">No, none this period</button>
          <button type="button" class="r-btn r-sm r-ghost" @click="later">Later</button>
        </div>
      </template>

      <form v-else @submit.prevent="submitFill">
        <datalist :id="listId"><option v-for="o in options" :key="o" :value="o" /></datalist>
        <div v-if="quick.length" class="r-row r-xs r-rc-quick"><span class="r-muted">Same for everyone:</span>
          <button v-for="o in quick" :key="o" type="button" class="r-chip" @click="fillAll(o)">{{ o }}</button></div>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="q.label + ' answers'">
          <table class="r-table r-rc-table">
            <thead><tr><th scope="col">Employee</th><th v-if="q.items.some(i => i.period)" scope="col">Month</th><th scope="col">{{ q.label }}</th></tr></thead>
            <tbody>
              <tr v-for="it in q.items" :key="key(it)">
                <td>{{ it.employee_code }} <span class="r-muted r-xs">{{ it.employee_name }}</span></td>
                <td v-if="q.items.some(i => i.period)">{{ it.period }}</td>
                <td>
                  <select v-if="q.enum?.length" v-model="values[key(it)]" :aria-label="q.label + ' for ' + it.employee_code"><option value="">—</option><option v-for="o in q.enum" :key="o" :value="o">{{ o }}</option></select>
                  <input v-else v-model="values[key(it)]" :list="listId" :type="q.input_kind === 'date' ? 'date' : 'text'" :aria-label="q.label + ' for ' + it.employee_code" />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="r-row r-rc-actions">
          <button type="submit" class="r-btn r-sm r-primary" :disabled="busy || !filled || !can('source.write')" data-test="rc-save">Save {{ filled }} answer{{ filled === 1 ? '' : 's' }}</button>
          <button type="button" class="r-btn r-sm r-ghost" @click="later">Later</button>
          <button v-if="can('collection.write')" type="button" class="r-btn r-sm" data-test="rc-ask" @click="askSomeone">Send a request to someone</button>
        </div>
        <div v-if="members" class="r-row r-rc-req">
          <select v-model="reqTo" aria-label="Member to ask" data-test="rc-req-who"><option value="" disabled>Choose a member</option><option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }}</option></select>
          <button type="button" class="r-btn r-sm" :disabled="!reqTo || busy" data-test="rc-req-send" @click="sendRequest">Send</button>
        </div>
      </form>
    </div>
    <p class="r-xs r-muted">Answers are saved as a new dataset version; the original upload is never changed. <RLink to="/records/workspace/data">Data</RLink></p>
  </section>
</template>

<style>
.r-rc-said{padding-left:1.1em;margin:6px 0}
.r-rc-prompt{margin:6px 0 2px}
.r-rc-quick{flex-wrap:wrap;gap:6px;margin:6px 0}
.r-rc-table input,.r-rc-table select{width:100%;min-width:120px}
.r-rc-actions,.r-rc-req{flex-wrap:wrap;gap:8px;margin-top:8px}
</style>
