<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SCOPE-04 Scope overrides: held and excluded obligations with reason and
// evidence. They are kept after revoking; held/excluded registers are not
// rendered in new bundles.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import {api, HP, fmtTime, saveBlob} from '../../ownerH.js';
import {can} from '../../nav.js';
import BulkUploadCard from '../../components/BulkUploadCard.vue'; // workstream U: bulk upload

const data = ref(null), error = ref(null), loading = ref(true), revoking = ref(null), note = ref(''), show = ref('active'), notice = ref('');
async function load() { loading.value = true; try { data.value = await api('/scope/overrides'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
const items = computed(() => (data.value?.items || []).filter(o => show.value === 'all' || o.status === show.value));
async function revoke() {
  try { await api('/scope/overrides/' + encodeURIComponent(revoking.value.id) + '/revoke', {method: 'POST', body: {note: note.value}}); notice.value = 'Override revoked; it stays in history.'; revoking.value = null; note.value = ''; await load(); }
  catch (e) { error.value = e; }
}
async function evidence(o) { try { await saveBlob('/evidence/' + encodeURIComponent(o.evidence_id) + '/download', 'override-evidence-' + o.id); } catch (e) { error.value = e; } }
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · Scope</p><h1>Scope overrides</h1><p>Obligations held or excluded, with the reason, notes and evidence. Held and excluded registers are skipped when bundles are generated, with the reason in the bundle.</p></div>
      <RLink :to="HP.matrix" class="r-btn">Scope matrix</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div class="r-tabs" role="tablist" aria-label="Override status">
      <button v-for="t in ['active', 'revoked', 'all']" :key="t" type="button" role="tab" :aria-selected="show === t" :class="{active: show === t}" @click="show = t">{{ t === 'all' ? 'All' : t === 'active' ? 'Active' : 'Revoked' }}</button>
    </div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!items.length" class="r-card r-empty"><strong>No overrides</strong>Hold or exclude an obligation from the <RLink :to="HP.matrix">scope matrix</RLink>.</div>
    <div v-else class="r-card r-flush r-table-wrap" tabindex="0" role="region" aria-label="Overrides">
      <table class="r-table"><thead><tr><th scope="col">Obligation</th><th scope="col">Action</th><th scope="col">Reason</th><th scope="col">Notes</th><th scope="col">Evidence</th><th scope="col">Recorded</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
        <tbody><tr v-for="o in items" :key="o.id">
          <td><strong>{{ o.name }}</strong></td><td><span class="r-badge" :class="o.action === 'exclude' ? 'r-err' : 'r-warn'">{{ o.action === 'exclude' ? 'Excluded' : 'Held' }}</span></td>
          <td class="r-small">{{ data.reasons[o.reason] || o.reason }}</td><td class="r-small">{{ o.notes }}</td>
          <td><button v-if="o.evidence_id" type="button" class="r-link-btn" @click="evidence(o)">Download</button><span v-else class="r-xs r-muted">None</span></td>
          <td class="r-small">{{ fmtTime(o.created_at) }}</td>
          <td class="r-small">{{ o.status === 'active' ? 'Active' : 'Revoked ' + fmtTime(o.revoked_at) }}</td>
          <td><button v-if="o.status === 'active' && can('scope.manage')" type="button" class="r-btn r-sm" :aria-label="'Revoke override ' + o.name" @click="revoking = o">Revoke</button></td>
        </tr></tbody></table>
    </div>
    <HDrawer v-if="revoking" title="Revoke override" modal @close="revoking = null">
      <p>{{ revoking.name }}</p>
      <label class="r-field"><span>Why is it revoked? *</span><textarea v-model="note" rows="3" aria-label="Why is it revoked"></textarea></label>
      <template #actions><button type="button" class="r-btn r-ghost" @click="revoking = null">Cancel</button><button type="button" class="r-btn r-primary" :disabled="!note.trim()" @click="revoke">Revoke override</button></template>
    </HDrawer>
    <BulkUploadCard kind="scope_overrides" />
  </div>
</template>
