<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-ACT-01 Activity log (workstream E): GET /activity — the audit trail in
// plain words. Administrators and auditors see the organisation; other roles
// see their own actions.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {when, useLoader} from '../../components/admin/adminUi.js';
const mine = ref(false);
const q = ref('');
const from = ref('');
const to = ref('');
const act = useLoader(() => api('/activity?' + new URLSearchParams(Object.fromEntries([['mine', mine.value ? '1' : ''], ['q', q.value], ['from', from.value], ['to', to.value]].filter(x => x[1])))));
onMounted(() => act.run());
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">MySpace</p><h1>Activity log</h1><p>Who did what in this workspace, from the tamper-evident audit trail.<template v-if="act.data.value && !act.data.value.can_see_all"> Your role shows your own actions.</template></p></div>
      <RLink v-if="can('audit.read')" to="/records/workspace/admin/security?tab=audit" class="r-btn r-ghost">Full audit log</RLink></div>
    <form class="r-row r-section-b r-adm-actfilter" aria-label="Activity filters" @submit.prevent="act.run()">
      <label v-if="act.data.value?.can_see_all" class="r-check"><input v-model="mine" type="checkbox" /> Only my actions</label>
      <label class="r-field"><span>Search</span><input v-model="q" placeholder="route, id or person" /></label>
      <label class="r-field"><span>From</span><input v-model="from" type="date" /></label>
      <label class="r-field"><span>To</span><input v-model="to" type="date" /></label>
      <button type="submit" class="r-btn">Apply</button>
    </form>
    <ApiAlert :error="act.error.value" @dismiss="act.error.value = null" />
    <section class="r-card r-flush">
      <p v-if="act.loading.value && !act.data.value" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Activity">
        <table class="r-table">
          <thead><tr><th scope="col">When</th><th scope="col">Who</th><th scope="col">What</th><th scope="col">Reference</th></tr></thead>
          <tbody>
            <tr v-for="(x, i) in act.data.value?.items || []" :key="i"><td class="r-small r-nowrap">{{ when(x.time) }}</td><td class="r-small">{{ x.actor || 'system' }}<br><span class="r-xs r-muted">{{ x.actor_role }}</span></td><td>{{ x.summary }}</td><td class="r-mono r-xs">{{ x.subject_id || '—' }}</td></tr>
            <tr v-if="!(act.data.value?.items || []).length"><td colspan="4" class="r-empty">No activity matches.</td></tr>
          </tbody>
        </table>
      </div>
      <p v-if="act.data.value?.more" class="r-xs r-muted r-card-body">Showing the newest 200; narrow the dates to see more.</p>
    </section>
  </div>
</template>
<style>.r-adm-actfilter{align-items:flex-end;flex-wrap:wrap;gap:10px}.r-section-b{margin-bottom:16px}</style>
