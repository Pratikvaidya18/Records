<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Governed promotion of learned synonyms to the shared Records header
// dictionary: a label-to-field pair learned by enough organisations is a
// candidate; a reviewer approves or rejects it. Only the label, the field
// and the number of organisations are shown, never values or names.
import {ref, onMounted} from 'vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';

const data = ref(null);
const msg = ref('');
const failed = ref('');
async function load() {
  try { data.value = await api('/admin/header-dictionary/candidates'); failed.value = ''; } catch (e) { failed.value = e?.message || 'The promotion queue could not be loaded.'; }
}
async function decide(c, approve) {
  try {
    const r = await api(`/admin/header-dictionary/candidates/${c.id}/${approve ? 'approve' : 'reject'}`, {method: 'POST'});
    msg.value = approve ? `“${r.label}” → ${r.target} added to the shared dictionary (${r.provenance}).` : `“${r.label}” → ${r.target} rejected.`;
    load();
  } catch (e) { failed.value = e?.message || 'The decision was not saved.'; }
}
onMounted(load);
</script>

<template>
  <section class="r-card r-flush" aria-labelledby="hpq-h" data-test="promotion-queue">
    <div class="r-card-head"><h2 id="hpq-h">Header dictionary promotion queue ({{ data?.candidates?.length ?? 0 }})</h2></div>
    <div class="r-card-body r-stack">
      <p class="r-small r-muted">{{ data?.note }} Threshold: {{ data?.settings?.promotion_min_orgs }} organisations.</p>
      <p v-if="failed" class="r-small r-err" role="alert">{{ failed }}</p>
      <p v-if="msg" class="r-small" role="status">{{ msg }}</p>
    </div>
    <div class="r-table-wrap" tabindex="0" role="region" aria-label="Promotion candidates">
      <table class="r-table">
        <thead><tr><th scope="col">Header label</th><th scope="col">Records field</th><th scope="col">Organisations</th><th scope="col"></th></tr></thead>
        <tbody>
          <tr v-if="data && !data.candidates.length"><td colspan="4" class="r-muted r-small">No candidates.</td></tr>
          <tr v-for="c in data?.candidates || []" :key="c.id" data-test="promotion-row">
            <td>{{ c.label }}</td><td class="r-mono r-xs">{{ c.target }}</td>
            <td>{{ c.org_count }} <span v-if="!c.eligible" class="r-badge r-warn">below threshold</span></td>
            <td class="r-nowrap"><template v-if="can('release.review')"><button type="button" class="r-btn r-sm r-primary" :disabled="!c.eligible" @click="decide(c, true)">Approve</button> <button type="button" class="r-btn r-sm" @click="decide(c, false)">Reject</button></template></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
