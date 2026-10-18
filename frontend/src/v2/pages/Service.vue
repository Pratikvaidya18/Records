<script setup>
// Service queue (managed service teams): bundles and validations in this
// organisation that need someone to act. Built from real data only.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {store, refreshBundles, byNewest} from '../store.js';
import {BUNDLE_STATUS, periodLabel, dateLabel} from '../constants.js';

const error = ref(null);
const loading = ref(true);
onMounted(async () => { try { await refreshBundles(); } catch (e) { error.value = e; } finally { loading.value = false; } });

const ACTION = {
  failed: 'Generation failed: fix the data and generate again',
  partial: 'Some registers failed: review the failed items',
  running: 'Generating: check progress',
  queued: 'Queued: check progress',
};
const queue = computed(() => byNewest(store.bundles).filter(b => ACTION[b.status]));
const v = computed(() => store.lastValidation);
const periodText = b => !b.request?.period_from ? '—' : b.request.period_from === b.request.period_to ? periodLabel(b.request.period_from) : periodLabel(b.request.period_from) + ' → ' + periodLabel(b.request.period_to);
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Service queue</p><h1>Keep every handoff moving</h1><p>What needs action in this organisation: bundles that failed or are still running, and validation findings that block.</p></div>
    </div>
    <div class="r-row r-svc-filter">
      <label class="r-check" title="Work items are not assigned to people in this build."><input type="checkbox" disabled /> Assigned to me</label>
      <span class="r-xs r-muted">Assignment is not available in this build: there are no per-person work items yet, so the queue shows everything in this organisation.</span>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />

    <section class="r-card r-flush r-section" aria-labelledby="r-svc-b">
      <div class="r-card-head"><h2 id="r-svc-b">Bundles needing action</h2><span class="r-badge">{{ queue.length }}</span></div>
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else-if="!queue.length" class="r-empty"><strong>Nothing waiting</strong>No bundle is failed, partial, queued or running.</div>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Bundles needing action">
        <table class="r-table">
          <thead><tr><th scope="col">Bundle</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col">Action needed</th><th scope="col">Created</th></tr></thead>
          <tbody>
            <tr v-for="b in queue" :key="b.id">
              <td><RLink :to="'/records/workspace/runs/' + encodeURIComponent(b.id) + '/preview'" class="r-mono">{{ b.id }}</RLink></td>
              <td>{{ periodText(b) }}</td>
              <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
              <td class="r-small">{{ ACTION[b.status] }}</td>
              <td class="r-small">{{ dateLabel(b.created_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section class="r-card r-section" aria-labelledby="r-svc-v">
      <h2 id="r-svc-v">Validations needing action</h2>
      <p class="r-xs r-muted">Validation runs are not stored on the server in this build, so only the latest run in this browser session can be shown.</p>
      <p v-if="!v" class="r-empty"><strong>No validation run in this session</strong><RLink to="/records/workspace/runs/new/validation">Run a validation</RLink></p>
      <p v-else-if="v.blocking" class="r-small"><span class="r-badge r-err">{{ v.blocking }} blocking</span> of {{ v.findings }} findings · {{ v.periods.map(periodLabel).join(', ') }} · <RLink to="/records/workspace/runs/new/validation">Open Review</RLink></p>
      <p v-else class="r-small"><span class="r-badge r-ok">No blocking findings</span> {{ v.findings }} findings · {{ v.periods.map(periodLabel).join(', ') }}</p>
    </section>
  </div>
</template>

<style>
.r-svc-filter{align-items:center;gap:12px}
</style>
