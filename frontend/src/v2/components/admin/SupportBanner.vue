<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Shown while a support user works in a client workspace under a support
// access grant (X-Records-Acting-Org). Every request is recorded in the
// client's audit log with this user's name and the grant.
import {computed} from 'vue';
import {session, setActing, loadMe} from '../../api.js';
import {resetStore} from '../../store.js';
import {navigate} from '../../router.js';
import {when} from './adminUi.js';
const info = computed(() => session.actingInfo);
async function leave() {
  setActing(null); session.actingEnded = false;
  resetStore();
  try { await loadMe(); } catch { /* the shell shows the error */ }
  navigate(supportHome());
}
async function dismissEnded() { session.actingEnded = false; resetStore(); try { await loadMe(); } catch { /* */ } navigate(supportHome()); }
// Karma users return to their service queue; platform support to the support access tab.
const supportHome = () => session.access?.workspace === 'karma' ? '/records/workspace/service' : '/records/workspace/admin/security?tab=support';
</script>
<template>
  <div v-if="session.acting" class="r-acting" role="status" data-test="support-banner">
    <strong>Support access{{ info?.scope === 'prepare' ? ' (prepare)' : ' (read-only)' }}</strong>
    <span>You are in <b>{{ info?.client_org_name || session.acting.org_name || 'a client workspace' }}</b> under grant <span class="r-mono">{{ info?.grant_id || '…' }}</span><template v-if="info?.expires_at"> until {{ when(info.expires_at) }}</template>. Every request is recorded in their audit log with your name.</span>
    <button type="button" class="r-btn r-sm" @click="leave">Leave support access</button>
  </div>
  <div v-else-if="session.actingEnded" class="r-acting r-acting-end" role="alert">
    <strong>Support access ended.</strong><span>The grant expired or was revoked; you are back in your own organisation.</span>
    <button type="button" class="r-btn r-sm" @click="dismissEnded">Back to support access</button>
  </div>
</template>
<style>
.r-acting{display:flex;gap:12px;align-items:center;flex-wrap:wrap;padding:10px 28px;background:#FFF4E5;border-bottom:1px solid #F0C98A;color:#5C3B00;font-size:14.5px}
.r-acting-end{background:#FDECEC;border-color:#F2B8B5;color:#7A1C17}
@media (max-width:760px){.r-acting{padding:10px 16px}}
</style>
