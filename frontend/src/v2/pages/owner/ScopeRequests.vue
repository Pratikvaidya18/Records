<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SCOPE-05 Scope change requests: the client's disputes and their review
// timeline. Karma decides them (OPS-SCOPE-01, workstream C) through the
// same API; a reviewer with scope.review can decide here too.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import {api, HP, fmtTime, session} from '../../ownerH.js';
import {can} from '../../nav.js';
const STATUS = {open: 'Open', under_review: 'Under review', accepted: 'Accepted', rejected: 'Rejected', withdrawn: 'Withdrawn'};
const data = ref(null), error = ref(null), loading = ref(true), deciding = ref(null), dec = ref('accepted'), note = ref(''), notice = ref('');
async function load() { loading.value = true; try { data.value = await api('/scope/requests'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
async function withdraw(c) { try { await api('/scope/requests/' + c.id + '/withdraw', {method: 'POST', body: {}}); notice.value = 'Request withdrawn.'; await load(); } catch (e) { error.value = e; } }
async function decide() {
  try { await api('/scope/requests/' + deciding.value.id + '/decision', {method: 'POST', body: {status: dec.value, note: note.value}}); notice.value = 'Decision recorded.'; deciding.value = null; note.value = ''; await load(); }
  catch (e) { error.value = e; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · Scope</p><h1>Scope change requests</h1><p>Dispute an obligation from the scope matrix; Karma reviews it. An accepted request changes the scope with a recorded override.</p></div>
      <RLink :to="HP.matrix" class="r-btn">Raise from the matrix</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!data.items.length" class="r-card r-empty"><strong>No requests</strong>Use “Dispute” on a row of the scope matrix.</div>
    <section v-for="c in data?.items || []" :key="c.id" class="r-card r-section" :aria-label="'Request ' + c.name">
      <div class="r-spread"><h2 class="r-m0">{{ c.name }}</h2><span class="r-badge" :class="{accepted: 'r-ok', rejected: 'r-err', open: 'r-accent', under_review: 'r-warn'}[c.status]">{{ STATUS[c.status] }}</span></div>
      <p class="r-small">{{ data.kinds[c.kind] }} — {{ c.message }}</p>
      <ol class="h-list r-small"><li v-for="(h, i) in c.history" :key="i">{{ fmtTime(h.at) }} · {{ h.by_name || h.by }} · {{ h.action }}<template v-if="h.note"> — {{ h.note }}</template></li></ol>
      <div class="h-row-actions">
        <button v-if="(c.status === 'open' || c.status === 'under_review') && (c.created_by === session.user?.id || can('scope.manage'))" type="button" class="r-btn r-sm r-ghost" @click="withdraw(c)">Withdraw</button>
        <button v-if="data.can_review && (c.status === 'open' || c.status === 'under_review')" type="button" class="r-btn r-sm" @click="deciding = c">Review</button>
      </div>
    </section>
    <HDrawer v-if="deciding" title="Review request" modal @close="deciding = null">
      <p>{{ deciding.name }}</p>
      <label class="r-field"><span>Decision</span><select v-model="dec" aria-label="Decision"><option value="under_review">Under review</option><option value="accepted">Accept</option><option value="rejected">Reject</option></select></label>
      <label class="r-field"><span>Note</span><textarea v-model="note" rows="3" aria-label="Decision note"></textarea></label>
      <template #actions><button type="button" class="r-btn r-ghost" @click="deciding = null">Cancel</button><button type="button" class="r-btn r-primary" @click="decide">Record decision</button></template>
    </HDrawer>
  </div>
</template>
