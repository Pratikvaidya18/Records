<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Unread in-app notifications (CL-NTF-01). Polls gently; in-app only.
import {ref, onMounted, onUnmounted} from 'vue';
import RLink from '../RLink.vue';
import Icon from '../Icon.vue';
import {api, session} from '../../api.js';
const unread = ref(0);
let timer = null;
async function poll() {
  if (!session.user) return;
  try { unread.value = Number((await api('/notifications?unread=1'))?.unread?.all) || 0; } catch { /* keep the last count */ }
}
onMounted(() => { poll(); timer = setInterval(poll, 60000); window.addEventListener('records:notifications', poll); });
onUnmounted(() => { clearInterval(timer); window.removeEventListener('records:notifications', poll); });
</script>
<template>
  <RLink to="/records/workspace/notifications" class="r-btn r-ghost r-sm r-bell" :aria-label="unread ? `Notifications, ${unread} unread` : 'Notifications'" data-test="notification-bell">
    <Icon name="bell" :size="18" /><span v-if="unread" class="r-bell-n" aria-hidden="true">{{ unread > 99 ? '99+' : unread }}</span>
  </RLink>
</template>
<style>
.r-bell{position:relative;min-width:44px;min-height:40px}
.r-bell-n{position:absolute;top:2px;right:2px;min-width:18px;height:18px;border-radius:9px;background:#B8470F;color:#fff;font-size:11px;font-weight:700;display:grid;place-items:center;padding:0 4px}
</style>
