<script setup>
// Shown while a Karma user works in a client workspace under the client's
// support access grant (phase 2 C/E). Leaving drops the acting header.
import {session, setActingOrg, loadMe} from '../api.js';
import {navigate} from '../router.js';
import {when} from '../managed.js';

async function leave() {
  setActingOrg('');
  let caseId = '';
  try { caseId = sessionStorage.getItem('records.acting-case') || ''; sessionStorage.removeItem('records.acting-case'); } catch { /* ignore */ }
  session.actingEnded = '';
  await loadMe().catch(() => {});
  navigate(caseId ? '/records/workspace/service/' + encodeURIComponent(caseId) : '/records/workspace/service');
}
async function ack() { session.actingEnded = ''; await loadMe().catch(() => {}); }
</script>

<template>
  <div v-if="session.acting" class="r-acting" role="status" data-test="acting-banner">
    <span><strong>Support access:</strong> you are working in <strong>{{ session.acting.client_org_name }}</strong> on the client’s behalf
      ({{ session.acting.scope === 'prepare' ? 'prepare' : 'read-only' }} until {{ when(session.acting.expires_at) }}). Every action is recorded and shown to the client.</span>
    <button type="button" class="r-btn r-sm" @click="leave">Leave client workspace</button>
  </div>
  <div v-else-if="session.actingEnded" class="r-acting r-acting-ended" role="alert">
    <span>{{ session.actingEnded }}</span>
    <button type="button" class="r-btn r-sm" @click="ack">OK</button>
  </div>
</template>

<style>
.r-acting{display:flex;flex-wrap:wrap;gap:10px 16px;align-items:center;justify-content:space-between;padding:10px 16px;background:#FFF0E5;border:1px solid #F3C9A8;border-radius:10px;margin:0 0 16px;color:#5A2A08;font-size:14.5px}
.r-acting-ended{background:#FFF8ED;border-color:#F0DFC0}
</style>
