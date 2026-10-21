<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Workstream K: shown on every signed-in screen while RECORDS_ENV=uat, with
// the settings whose UAT value differs from production.
import {onMounted, ref} from 'vue';
import RLink from './RLink.vue';
import {api} from '../api.js';
import {envSettings, loadEnvSettings} from '../settings.js';
const open = ref(false);
const mfa = ref(null); // two-factor prompt for required, unenrolled users
onMounted(() => { loadEnvSettings(); api('/auth/mfa').then(d => { mfa.value = d; }).catch(() => {}); });
const show = v => (v === null || v === undefined ? 'built-in' : typeof v === 'object' ? JSON.stringify(v) : String(v));
</script>
<template>
  <div v-if="mfa?.required && !mfa.enrolled" class="r-uat-banner r-mfa-prompt" role="status" data-test="mfa-prompt">
    <strong>Security</strong><span>Your organisation requires two-factor sign-in for your role.</span>
    <RLink to="/records/workspace/account/security" class="r-btn r-link r-xs">Set it up now</RLink>
  </div>
  <div v-if="envSettings.environment === 'uat' && envSettings.banner" class="r-uat-banner" role="status" data-test="uat-banner">
    <strong>UAT</strong>
    <span>{{ envSettings.banner.text }}</span>
    <button v-if="envSettings.banner.differs?.length" type="button" class="r-btn r-link r-xs" :aria-expanded="open ? 'true' : 'false'" @click="open = !open">
      {{ envSettings.banner.differs.length }} setting(s) differ from production
    </button>
    <ul v-if="open" class="r-uat-list r-xs">
      <li v-for="d in envSettings.banner.differs" :key="d.key"><span class="r-mono">{{ d.label }}</span>: UAT {{ show(d.value) }} · production {{ show(d.prod_value) }}</li>
    </ul>
  </div>
</template>
<style scoped>
.r-uat-banner{display:flex;flex-wrap:wrap;gap:8px 12px;align-items:center;padding:8px 16px;background:#fff4d6;color:#5a3d00;border-bottom:1px solid #e8c770;font-size:14px}
.r-uat-banner strong{background:#5a3d00;color:#fff;border-radius:4px;padding:1px 6px;font-size:12px;letter-spacing:.04em}
.r-uat-list{flex-basis:100%;margin:4px 0 0;padding-left:18px}
</style>
