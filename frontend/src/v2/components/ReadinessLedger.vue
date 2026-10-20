<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Register readiness ledger (workstream T): what applies as per onboarding,
// what the data given makes possible (with Generate), and what is pending,
// grouped by the missing input with a one-click fix path. `refresh` posts
// (after an upload or an answer: the server keeps the snapshot and announces
// outputs that became possible); otherwise the ledger is only read.
import ModulePrompt from './integrations/ModulePrompt.vue'; // workstream I
import {ref, reactive, computed, watch} from 'vue';
import ApiAlert from './ApiAlert.vue';
import RLink from './RLink.vue';
import {api} from '../api.js';
import {can, P} from '../nav.js';
import {wctx} from '../workContext.js';
import {navigate} from '../router.js';

const props = defineProps({
  datasetId: {type: String, default: ''},
  periods: {type: Array, default: () => []},
  refresh: {type: Boolean, default: false},
  compact: {type: Boolean, default: false},
});
const emit = defineEmits(['updated']);

const led = ref(null);
const error = ref(null);
const busy = ref('');
const notice = ref('');
const members = ref(null);
const req = reactive({group: '', assignee: '', due: ''});
const uid = 'rl' + Math.random().toString(36).slice(2, 8);

function scope() {
  const b = {};
  if (props.datasetId) b.dataset_id = props.datasetId;
  const ps = [...props.periods].sort();
  if (ps.length) { b.period_from = ps[0]; b.period_to = ps.at(-1); }
  if (wctx.context?.entity_id) b.entity_id = wctx.context.entity_id;
  if (wctx.context?.location_ids?.length) b.location_ids = [...wctx.context.location_ids];
  return b;
}
function query(b) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(b)) q.set(k, Array.isArray(v) ? v.join(',') : v);
  return q.toString();
}

async function load() {
  error.value = null;
  if (!can('source.read')) return;
  try {
    led.value = props.refresh && can('source.write')
      ? await api('/readiness/refresh', {method: 'POST', body: scope()})
      : await api('/readiness/ledger?' + query(scope()));
    emit('updated', led.value);
  } catch (e) { if (e.status !== 422) error.value = e; led.value = null; }
}
watch(() => props.datasetId + '|' + props.periods.join(','), load, {immediate: true});

const regs = list => list.filter(o => o.kind !== 'return').length;
const rets = list => list.filter(o => o.kind === 'return').length;
const possible = computed(() => led.value?.possible || []);
const pending = computed(() => led.value?.pending || []);

async function generate(o) {
  busy.value = 'gen:' + o.format_id; error.value = null;
  try {
    const b = await api('/bundles', {method: 'POST', body: {dataset_id: led.value.dataset_id, period_from: led.value.scope.period_from, period_to: led.value.scope.period_to,
      location_ids: o.location_ids, format_ids: [o.format_id]}});
    navigate(P.processing(b.id));
  } catch (e) { error.value = e; }
  finally { busy.value = ''; }
}

async function declareNone(g) {
  busy.value = 'dcl:' + g.id; error.value = null; notice.value = '';
  try {
    const r = await api('/readiness/declarations', {method: 'POST', body: {...scope(), dataset_id: led.value.dataset_id, group_id: g.id}});
    led.value = r.ledger; notice.value = r.message; emit('updated', led.value);
  } catch (e) { error.value = e; }
  finally { busy.value = ''; }
}

async function openRequest(g) {
  req.group = req.group === g.id ? '' : g.id; req.assignee = ''; req.due = '';
  if (req.group && !members.value) {
    try { members.value = (await api('/members')).items || []; } catch (e) { error.value = e; members.value = []; }
  }
}
async function sendRequest(g) {
  busy.value = 'req:' + g.id; error.value = null; notice.value = '';
  try {
    const r = await api('/readiness/requests', {method: 'POST', body: {...scope(), dataset_id: led.value.dataset_id, group_id: g.id, assignee_id: req.assignee, due_date: req.due || undefined}});
    notice.value = `Request ${r.id} sent in-app. Reminders follow your reminder settings.`; req.group = '';
  } catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
const chatLink = () => '/myspace/records?complete=' + encodeURIComponent(led.value?.dataset_id || '');
</script>

<template>
  <section class="r-card r-rl" :aria-labelledby="uid + '-h'" data-test="readiness-ledger">
    <h2 :id="uid + '-h'">Register readiness</h2>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!led && !error" class="r-small r-muted" role="status">Checking what your data makes possible…</p>
    <template v-if="led">
      <p v-if="led.newly_possible.length" class="r-alert r-ok r-small" role="status" data-test="rl-unlock">
        {{ led.newly_possible.length }} more {{ led.newly_possible.length === 1 ? 'register is' : 'registers are' }} now possible: {{ led.newly_possible.map(o => o.label).join(', ') }}.
      </p>
      <p v-if="notice" class="r-alert r-ok r-small" role="status">{{ notice }}</p>
      <ul class="r-rl-tally">
        <li data-test="rl-applicable"><span class="r-label">Applicable as per onboarding</span><strong>{{ led.applicable.registers }} registers, {{ led.applicable.returns }} returns</strong></li>
        <li data-test="rl-possible"><span class="r-label">Possible with the data you gave</span><strong>{{ regs(possible) }} registers, {{ rets(possible) }} returns</strong></li>
        <li data-test="rl-pending"><span class="r-label">Pending</span><strong>{{ pending.length }}</strong></li>
      </ul>
      <p class="r-xs r-muted">Dataset: {{ led.dataset_name }}<template v-if="led.provenance"> · {{ led.provenance }}</template> · {{ led.scope.period_from }}<template v-if="led.scope.period_to !== led.scope.period_from"> to {{ led.scope.period_to }}</template></p>

      <details class="r-rl-details" :open="!compact" data-test="rl-possible-list">
        <summary>Possible now ({{ possible.length }})</summary>
        <ul class="r-rl-list">
          <li v-for="o in possible" :key="o.format_id"><span>{{ o.label }} <span class="r-muted r-xs">{{ o.title }}</span></span>
            <button v-if="can('output.create')" type="button" class="r-btn r-sm" :disabled="busy === 'gen:' + o.format_id" :data-test="'rl-gen-' + o.format_id" @click="generate(o)">Generate</button></li>
        </ul>
      </details>

      <div v-if="led.groups.length" class="r-rl-groups" data-test="rl-groups">
        <h3 class="r-label">Pending: what is missing</h3>
        <div v-for="g in led.groups" :key="g.id" class="r-rl-group" :data-test="'rl-group-' + g.id">
          <p><strong>{{ g.title }}</strong> → {{ g.forms.slice(0, 4).join(', ') }}<template v-if="g.forms.length > 4"> and {{ g.forms.length - 4 }} more</template></p>
          <p v-if="g.kind === 'no_event_data'" class="r-xs r-muted">Fill only if it happened, or mark “none this period” (kept as evidence).</p>
          <div class="r-row r-rl-fixes">
            <template v-for="f in g.fixes" :key="f.action">
              <button v-if="f.action === 'declare_none' && can('source.write')" type="button" class="r-btn r-sm r-primary" :disabled="busy === 'dcl:' + g.id" :data-test="'rl-none-' + g.id" @click="declareNone(g)">None this period</button>
              <RLink v-else-if="f.action === 'chat'" :to="chatLink()" class="r-btn r-sm r-primary">{{ f.label }}</RLink>
              <button v-else-if="f.action === 'request' && can('collection.write')" type="button" class="r-btn r-sm" :aria-expanded="req.group === g.id" :data-test="'rl-req-' + g.id" @click="openRequest(g)">{{ f.label }}</button>
              <RLink v-else-if="f.link && f.action !== 'request' && f.action !== 'declare_none'" :to="f.link" class="r-btn r-sm r-ghost">{{ f.label }}</RLink>
            </template>
          </div>
          <form v-if="req.group === g.id" class="r-rl-req" @submit.prevent="sendRequest(g)">
            <label class="r-field"><span>Ask</span>
              <select v-model="req.assignee" required :data-test="'rl-req-who-' + g.id"><option value="" disabled>Choose a member</option><option v-for="m in members || []" :key="m.id" :value="m.id">{{ m.name }} ({{ m.role_label || m.role }})</option></select>
            </label>
            <label class="r-field"><span>Due</span><input v-model="req.due" type="date" /></label>
            <button type="submit" class="r-btn r-sm r-primary" :disabled="!req.assignee || busy === 'req:' + g.id">Send request</button>
            <p class="r-xs r-muted">In-app request. Email and WhatsApp copies wait in the outbox until a provider is approved.</p>
          </form>
        </div>
      </div>
      <p v-else class="r-small r-muted">Nothing is pending: every applicable output can be produced from this data.</p>
    </template>
    <ModulePrompt need="licence" compact /><!-- workstream I: licences live in the experience platform -->
  </section>
</template>

<style>
.r-rl-tally{list-style:none;padding:0;margin:8px 0;display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:10px}
.r-rl-tally li{display:flex;flex-direction:column;gap:2px;padding:10px 12px;border:1px solid var(--r-line,#E6E1D8);border-radius:10px}
.r-rl-details summary{cursor:pointer;font-weight:600}
.r-rl-list{list-style:none;padding:0;margin:6px 0;display:grid;gap:6px;max-height:360px;overflow:auto}
.r-rl-list li{display:flex;justify-content:space-between;gap:8px;align-items:center;flex-wrap:wrap}
.r-rl-group{border-top:1px solid var(--r-line,#E6E1D8);padding:8px 0}
.r-rl-group p{margin:2px 0}
.r-rl-fixes{flex-wrap:wrap;gap:6px;margin-top:4px}
.r-rl-req{display:flex;flex-wrap:wrap;gap:8px;align-items:flex-end;margin-top:6px}
</style>
