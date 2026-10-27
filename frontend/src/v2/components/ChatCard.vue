<script setup>
import {formatLabel, loadFormatNames} from '../store.js';
loadFormatNames();
// MySpace conversation: one structured card in an assistant message. Cards
// hold references and summary numbers from the API; links go to the real
// screens ("Open full page"). Emits:
//   ask({text, intent?, entities?, ref?}) a follow-up turn (chips, tiles)
//   chip({pending, patch, label})         answer to a clarifying question
//   generate(card)                        explicit confirmation to generate
//   check({request, scopeLabel, dataset, text}) run-start → applicability
//   note(text)                            a recorded action, kept in the transcript
//   edit(text)                            put the original question back in the composer
import {ref} from 'vue';
import RLink from './RLink.vue';
import ProvBadge from './ProvBadge.vue';
import ChatProgress from './ChatProgress.vue';
import ChatReturns from './ChatReturns.vue';
import ChatRunStart from './ChatRunStart.vue';
import ChatService from './ChatService.vue'; // phase 2 C
import WagesRestructure from './WagesRestructure.vue'; // s.2(y) restructuring hand-off
import {downloadFile} from '../api.js';
import {P, can} from '../nav.js';
import {fmtValue, REGIME_LABEL} from '../chat.js';
import {dateText, periodText} from '../assistant.js';
import {APPLICABILITY, BUNDLE_STATUS, SEVERITY_LABEL, SEVERITY_CLASS, dateLabel, num} from '../constants.js';
import ChatReview from './ChatReview.vue'; // phase 2 B
import ChatAlerts from './alerts/ChatAlerts.vue'; // phase 2 N
import ChatModule from './integrations/ChatModule.vue'; // workstream I
import ChatAIAnswer from './ChatAIAnswer.vue'; // workstream AI: self-hosted model answers (D-026)
import ChatDocReview from './docreview/ChatDocReview.vue'; // workstream DR

const props = defineProps({card: {type: Object, required: true}, uid: {type: String, required: true}, confirmed: {type: String, default: ''}, busy: {type: Boolean, default: false}, stale: {type: Boolean, default: false}});
const emit = defineEmits(['ask', 'chip', 'generate', 'check', 'note', 'edit']);
const dlError = ref(null);
const showAll = ref(false);
const downloading = ref('');
async function zip(id) {
  downloading.value = id; dlError.value = null;
  try { await downloadFile(`/bundles/${encodeURIComponent(id)}/download.zip`, `records-bundle-${id}.zip`); }
  catch (e) { dlError.value = e; }
  finally { downloading.value = ''; }
}
async function template() {
  dlError.value = null;
  try { await downloadFile('/templates/input.xlsx', 'records-input-template.xlsx'); } catch (e) { dlError.value = e; }
}
const KEY_LABEL = {
  'epf.wage_ceiling': 'EPF wage ceiling', 'esi.wage_ceiling': 'ESI wage ceiling', 'epf.employee_rate': 'EPF employee rate', 'epf.employer_rate': 'EPF employer rate', 'epf.eps_rate': 'EPS share',
  'esi.employee_rate': 'ESI employee rate', 'esi.employer_rate': 'ESI employer rate', 'labour_codes.commencement': 'Labour Codes commencement', 'code_rules.final': 'Central Code rules notified',
  'code_wages.exclusion_cap': 'Code on Wages exclusion cap', 'ot.multiplier': 'Overtime multiplier', 'ot.hours_per_day': 'Normal hours per day',
};
const keyLabel = k => KEY_LABEL[k] || k.replace(/^(min_wage\.monthly|pt\.slabs)\[(.*)\]$/, (m, a, b) => (a === 'pt.slabs' ? 'PT slabs · ' : 'Minimum wage · ') + b.replace('/', ' · ').replace(/_/g, ' '));
const showValue = (k, v) => /^\[|^\{/.test(v) ? 'Slab table (see source)' : /^\d{4}-\d{2}-\d{2}$/.test(v) ? dateText(v) : fmtValue(k, v);
const tierOf = s => s === 'critical' || s === 'error' ? 'r-err' : s === 'warning' ? 'r-warn' : '';
</script>

<template>
  <div class="r-cc" :class="'r-cc-' + card.type">
    <!-- what was understood, with an edit affordance -->
    <div v-if="card.understood?.length" class="r-cc-understood">
      <span class="r-xs r-muted">Understood</span>
      <span class="r-cc-tags" data-test="chat-understood"><span v-for="u in card.understood" :key="u" class="r-cc-tag">{{ u }}</span></span>
      <button v-if="card.asked" type="button" class="r-link-btn r-xs" @click="emit('edit', card.asked)">Edit<span class="r-sr"> the question</span></button>
    </div>

    <!-- opening summary / workspace overview -->
    <div v-if="card.type === 'summary'" class="r-cc-tiles">
      <div v-if="card.returns" class="r-cc-tile" data-test="tile-returns">
        <span class="r-cc-tile-k">Returns</span>
        <strong v-if="card.returns.error" class="r-cc-tile-v r-small">Calendar unavailable</strong>
        <strong v-else class="r-cc-tile-v">{{ card.returns.open ? `${card.returns.open} open, due by ${dateText(card.returns.by).replace(/ \d{4}$/, '')}` : 'Nothing due soon' }}</strong>
        <span class="r-xs r-muted">{{ card.returns.error || (card.returns.overdue ? card.returns.overdue + ' overdue · ' : '') + 'next 30 days' }}</span>
        <button v-if="!card.returns.error" type="button" class="r-link-btn r-xs" @click="emit('ask', {text: 'What\'s due in the next 30 days?', intent: 'returns'})">Show them</button>
      </div>
      <div v-for="d in card.datasets.slice(0, 1)" :key="d.id" class="r-cc-tile" data-test="tile-data">
        <span class="r-cc-tile-k">Data</span>
        <strong class="r-cc-tile-v">{{ periodText(d.latest) }} data ready to prepare</strong>
        <span class="r-xs r-muted">{{ d.months }} wage month{{ d.months === 1 ? '' : 's' }} · {{ card.locations }} location{{ card.locations === 1 ? '' : 's' }}<template v-if="d.synthetic"> · synthetic demo</template></span>
        <button v-if="can('applicability.read')" type="button" class="r-link-btn r-xs" @click="emit('ask', {text: 'Prepare registers for ' + periodText(d.latest)})">Prepare registers</button>
      </div>
      <div v-if="!card.datasets.length" class="r-cc-tile" data-test="tile-data">
        <span class="r-cc-tile-k">Data</span>
        <strong class="r-cc-tile-v">No wage data yet</strong>
        <span class="r-xs r-muted">{{ card.locations }} location{{ card.locations === 1 ? '' : 's' }} set up</span>
        <button type="button" class="r-link-btn r-xs" @click="emit('ask', {text: 'Upload new data', intent: 'upload'})">Add data</button>
      </div>
      <div class="r-cc-tile" data-test="tile-bundle">
        <span class="r-cc-tile-k">Latest bundle</span>
        <template v-if="card.bundle">
          <strong class="r-cc-tile-v">{{ BUNDLE_STATUS[card.bundle.status]?.label || card.bundle.status }}<template v-if="card.bundle.missing"> · {{ num(card.bundle.missing) }} missing facts</template></strong>
          <span class="r-xs r-muted"><span class="r-mono">{{ card.bundle.id }}</span> · {{ card.bundle.done }} of {{ card.bundle.total }} registers</span>
          <button type="button" class="r-link-btn r-xs" @click="emit('ask', {text: 'What\'s missing?', intent: 'missing', ref: {bundleId: card.bundle.id}})">What's missing?</button>
        </template>
        <template v-else><strong class="r-cc-tile-v">None yet</strong><span class="r-xs r-muted">Missing facts are counted when registers are generated</span></template>
      </div>
    </div>

    <!-- returns (list or one rail item) with inline filing -->
    <ChatReturns v-else-if="card.type === 'returns'" :card="card" :uid="uid" @recorded="t => emit('note', t)" />

    <!-- validation summary -->
    <div v-else-if="card.type === 'validation'">
      <div class="r-cc-stats">
        <div><strong :class="{'r-cc-bad': (card.counts.critical || 0) + (card.counts.error || 0)}">{{ (card.counts.critical || 0) + (card.counts.error || 0) }}</strong><span>errors</span></div>
        <div><strong>{{ card.counts.warning || 0 }}</strong><span>warnings</span></div>
        <div><strong>{{ card.checks_passed }}/{{ card.checks_run }}</strong><span>checks passed</span></div>
        <div v-if="card.locked"><strong>{{ card.locked }}</strong><span>deeper checks on paid tiers</span></div>
      </div>
      <ul v-if="card.top.length" class="r-cc-list r-cc-findings">
        <li v-for="(f, n) in card.top" :key="n"><span class="r-badge" :class="tierOf(f.severity)">{{ SEVERITY_LABEL[f.severity] || f.severity }}</span> <code class="r-cc-code">{{ f.check }}</code> {{ f.message }}<span class="r-xs r-muted"> {{ [f.employee, f.location, f.period && periodText(f.period)].filter(Boolean).join(' · ') }}</span></li>
      </ul>
      <p v-if="card.notOnPlan?.length" class="r-xs r-m0" data-test="chat-plan-gap"><strong>Not included on your plan:</strong> {{ card.notOnPlan.map(g => `${g.label} (${g.rules})`).join(', ') }}. This is not a full check.</p>
      <p class="r-xs r-muted r-m0">{{ card.dataset.name }} · Free mandatory checks<template v-if="card.unchecked"> · {{ card.unchecked }} not checked (listed in full checks, never counted as passed)</template></p>
      <div class="r-cc-actions"><RLink :to="P.run('validation')" class="r-btn r-sm r-primary">Open full checks</RLink></div>
    </div>

    <!-- Code on Wages 50% rule: restructuring hand-off -->
    <div v-else-if="card.type === 'restructure'" data-test="chat-restructure">
      <WagesRestructure compact :dataset-id="card.datasetId" :period="card.period" />
      <div class="r-cc-actions"><RLink :to="card.href || P.run('validation')" class="r-btn r-sm">Open validation results</RLink></div>
    </div>

    <!-- applicability → confirm -->
    <div v-else-if="card.type === 'applicability'">
      <div class="r-cc-stats">
        <div><strong>{{ card.applicable }}</strong><span>apply</span></div>
        <div v-for="s in ['format_not_supplied', 'insufficient_evidence', 'not_applicable']" :key="s" v-show="card.counts[s]"><strong>{{ card.counts[s] || 0 }}</strong><span>{{ APPLICABILITY[s].label.toLowerCase() }}</span></div>
      </div>
      <p class="r-xs r-muted r-m0">{{ card.what }} · {{ card.scopeLabel }} · {{ card.periodLabel }} · {{ card.dataset?.name }}</p>
      <p v-if="card.regimeNote" class="r-cc-note r-xs"><strong>Regime:</strong> {{ card.regimeNote }}</p>
      <div v-if="card.rows.length" class="r-table-wrap r-cc-table" tabindex="0" role="region" aria-label="Registers and why they apply">
        <table class="r-table">
          <thead><tr><th scope="col">Register format and why</th><th scope="col">Location</th><th scope="col">Status</th></tr></thead>
          <tbody><tr v-for="r in card.rows" :key="r.format_id + r.location + r.period"><td class="r-cc-fmt"><strong class="r-small r-cc-name">{{ formatLabel(r.format_id) }}</strong><span class="r-mono r-xs r-muted r-cc-id">{{ r.format_id }}</span><span class="r-cc-why">{{ r.reason }}</span></td><td class="r-small">{{ r.location }} <span class="r-xs r-muted">· {{ periodText(r.period) }}</span></td><td><span class="r-badge" :class="APPLICABILITY[r.state]?.cls">{{ APPLICABILITY[r.state]?.label || r.state }}</span></td></tr></tbody>
        </table>
      </div>
      <p v-if="card.more" class="r-xs r-muted r-m0">{{ card.more }} more listed in the full page, each with its reason.</p>
      <div class="r-cc-actions">
        <template v-if="!confirmed && stale">
          <span class="r-xs r-muted">Proposed in an earlier session; data may have changed since.</span>
          <button type="button" class="r-btn r-sm" @click="emit('check', {request: card.request, scopeLabel: card.scopeLabel, dataset: card.dataset, text: 'Check again: ' + card.what + ' · ' + card.scopeLabel + ' · ' + card.periodLabel})">Check again</button>
        </template>
        <template v-else-if="!confirmed">
          <button v-if="card.canGenerate && can('output.create') && card.applicable" type="button" class="r-btn r-sm r-primary" :disabled="busy" @click="emit('generate', card)">Generate bundle ({{ card.applicable }} register{{ card.applicable === 1 ? '' : 's' }})</button>
          <span v-else-if="card.applicable && !can('output.create')" class="r-xs r-muted">Your role can check applicability but not generate registers (output.create).</span>
        </template>
        <span v-else class="r-badge r-ok r-cc-confirmed">Confirmed · bundle <span class="r-mono">{{ confirmed }}</span></span>
      </div>
    </div>

    <ChatProgress v-else-if="card.type === 'progress'" :id="card.bundleId" />

    <!-- missing facts by register and reason -->
    <div v-else-if="card.type === 'missing'">
      <ul v-if="card.groups.length" class="r-cc-list r-cc-missing">
        <li v-for="g in (showAll ? card.groups : card.groups.slice(0, 4))" :key="g.register + g.location + g.period">
          <div class="r-cc-row"><span class="r-mono r-xs">{{ g.register }}</span><span class="r-badge r-warn">{{ g.count }} missing</span></div>
          <p class="r-xs r-muted r-m0">{{ g.location }} · {{ periodText(g.period) }}</p>
          <p class="r-cc-reasons"><span v-for="r in g.reasons" :key="r.binding" class="r-cc-tag r-cc-tag-soft">{{ r.binding }} × {{ r.n }}</span></p>
        </li>
      </ul>
      <button v-if="!showAll && card.groups.length > 4" type="button" class="r-link-btn r-xs r-cc-more" @click="showAll = true">Show {{ card.groups.length - 4 }} more registers</button>
      <p v-if="card.more" class="r-xs r-muted r-m0">{{ card.more }} more registers with missing facts in the preview.</p>
      <div class="r-cc-actions"><RLink :to="P.bundle(card.bundleId)" class="r-btn r-sm r-primary">Open preview</RLink></div>
    </div>

    <!-- explainer from GET /parameters and GET /regime -->
    <div v-else-if="card.type === 'explain'">
      <ul v-if="card.rows.length" class="r-cc-list r-cc-params">
        <li v-for="r in card.rows" :key="r.key">
          <div class="r-cc-row"><strong>{{ keyLabel(r.key) }}</strong><ProvBadge v-if="r.status" :rule="{status: r.status, source: r.source, note: r.note}" /></div>
          <p v-if="r.previous" class="r-cc-change"><span><span class="r-cc-old">{{ showValue(r.key, r.previous.value) }}</span><span class="r-xs r-muted"> until {{ dateText(r.previous.until) }}</span></span><span aria-hidden="true">→</span><span><strong class="r-cc-val">{{ showValue(r.key, r.value) }}</strong><span class="r-xs r-muted"> from {{ dateText(r.effective_from) }}</span></span></p>
          <p v-else class="r-m0"><strong class="r-cc-val">{{ showValue(r.key, r.value) }}</strong><span v-if="r.effective_from" class="r-xs r-muted"> effective {{ dateText(r.effective_from) }}</span></p>
          <p class="r-xs r-muted r-m0">{{ r.source }}</p>
          <p v-if="r.note" class="r-xs r-m0 r-cc-note-txt">{{ r.note }}</p>
        </li>
      </ul>
      <div v-if="card.regime" class="r-cc-regime">
        <p class="r-m0"><strong>{{ periodText(card.regime.period) }}:</strong> {{ REGIME_LABEL[card.regime.regime] || card.regime.regime }} regime<ProvBadge v-if="card.regime.status" :rule="{status: card.regime.status, source: card.regime.source}" /></p>
        <p class="r-xs r-muted r-m0">Labour Codes commenced {{ dateText(card.regime.date) }} · {{ card.regime.source }}</p>
        <p v-if="card.regime.note" class="r-xs r-m0">{{ card.regime.note }}</p>
      </div>
      <p class="r-cc-legal r-xs">{{ card.legal }}</p>
    </div>

    <!-- upload -->
    <div v-else-if="card.type === 'upload'" class="r-cc-actions">
      <button v-if="card.canTemplate !== false && can('source.read')" type="button" class="r-btn r-sm" @click="template">Download input template</button>
      <RLink v-if="can('source.write')" :to="P.data" class="r-btn r-sm r-primary">Upload data</RLink>
    </div>

    <!-- recent bundles: jobs or repository -->
    <div v-else-if="card.type === 'bundles'">
      <ul v-if="card.items.length" class="r-cc-list r-cc-bundles">
        <li v-for="b in card.items" :key="b.id">
          <div class="r-cc-row"><span><span class="r-mono r-xs">{{ b.id }}</span> <span class="r-small">{{ b.period }}<template v-if="b.inspection"> · {{ b.inspection }}</template></span></span><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></div>
          <p class="r-xs r-muted r-m0">{{ b.done }} of {{ b.total }} registers<template v-if="b.created_at"> · {{ dateLabel(b.created_at) }}</template></p>
          <div class="r-cc-actions">
            <RLink :to="P.bundle(b.id)" class="r-btn r-sm">Open preview</RLink>
            <button v-if="b.status === 'done' || b.status === 'partial'" type="button" class="r-btn r-sm r-ghost" :disabled="downloading === b.id" @click="zip(b.id)">{{ downloading === b.id ? 'Preparing…' : b.signed_pack ? 'Download ZIP (unsigned working copy)' : 'Download ZIP' }}</button>
            <button v-else-if="b.status === 'queued' || b.status === 'running'" type="button" class="r-btn r-sm r-ghost" @click="emit('ask', {text: 'Processing job ' + b.id, intent: 'job', ref: {bundleId: b.id}})">Show progress</button>
          </div>
        </li>
      </ul>
    </div>

    <ChatRunStart v-else-if="card.type === 'runstart'" :card="card" :uid="uid" @check="x => emit('check', x)" />

    <!-- clarifying question / fallback -->
    <ChatService v-else-if="card.type === 'service'" :card="card" :uid="uid" @note="t => emit('note', t)" />
    <ChatReview v-else-if="['approvals', 'approve', 'unanswered', 'advisory'].includes(card.type)" :card="card" /><!-- phase 2 B -->
    <ChatAlerts v-else-if="['alerts_due', 'alerts_penalty'].includes(card.type)" :card="card" /><!-- phase 2 N -->
    <ChatModule v-else-if="card.type === 'module_prompt'" :card="card" /><!-- workstream I -->
    <ChatAIAnswer v-else-if="card.type === 'ai_answer'" :card="card" @ask="x => emit('ask', x)" /><!-- workstream AI -->
    <ChatDocReview v-else-if="card.type === 'doc_review'" :card="card" @note="t => emit('note', t)" /><!-- workstream DR -->
    <div v-else-if="card.type === 'clarify'" class="r-cc-chips" role="group" aria-label="Choose an answer">
      <button v-for="c in card.chips" :key="c.label" type="button" class="r-chip" @click="emit('chip', {pending: card.pending, patch: c.patch, label: c.label})">{{ c.label }}</button>
    </div>
    <div v-else-if="card.type === 'fallback'" class="r-cc-chips" role="group" aria-label="Things I can do">
      <button v-for="c in card.chips" :key="c" type="button" class="r-chip" @click="emit('ask', {text: c})">{{ c }}</button>
    </div>

    <div v-if="dlError" class="r-cc-error" role="alert"><span>{{ dlError.message }}<template v-if="dlError.status === 402"> <RLink :to="P.billing">See plans</RLink></template></span><button type="button" class="r-link-btn r-xs" @click="dlError = null">Dismiss</button></div>
    <p v-if="card.trimmed" class="r-xs r-muted r-m0">Shortened to fit the conversation; the full list is on the page.</p>
    <RLink v-if="card.href" :to="card.href" class="r-cc-full">Open full page <span aria-hidden="true">→</span></RLink>
  </div>
</template>

<style scoped>
.r-cc-name, .r-cc-id { display: block; }
.r-cc-id { overflow-wrap: anywhere; margin-bottom: 2px; }
</style>

