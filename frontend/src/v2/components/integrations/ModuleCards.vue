<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Home: the ComplyMgmt.ai modules, with read-only summary counts pulled back
// from the subscribed ones and a subscribe link for the others.
import {onMounted, ref} from 'vue';
import RLink from '../RLink.vue';
import {can} from '../../nav.js';
import {INT_ROUTE, STATE_CLASS, getModules, openModule} from '../../connectors.js';

const items = ref(null), failed = ref(false), note = ref('');
onMounted(async () => {
  if (!can('module.read')) return;
  try { items.value = (await getModules()).items || []; } catch { failed.value = true; }
});
async function open(m) {
  note.value = '';
  try { await openModule(m.id); } catch (e) { note.value = e.message; }
}
</script>

<template>
  <section v-if="can('module.read')" class="r-card r-flush" aria-labelledby="i-mc-h" data-test="module-cards">
    <div class="r-card-head"><h2 id="i-mc-h">ComplyMgmt.ai modules</h2><RLink :to="INT_ROUTE" class="r-small">Integrations</RLink></div>
    <p v-if="failed" class="r-empty r-small">Modules could not be loaded.</p>
    <p v-else-if="!items" class="r-empty r-small" role="status">Loading…</p>
    <ul v-else class="i-mc-list">
      <li v-for="m in items" :key="m.id" :data-test="'module-card-' + m.id">
        <div class="i-mc-head"><strong>{{ m.title }}</strong><span class="r-badge" :class="STATE_CLASS[m.state]">{{ m.state === 'subscribed' ? 'Subscribed' : m.state === 'unknown' ? 'Not checked' : 'Not subscribed' }}</span></div>
        <p class="r-xs r-muted">{{ m.product }}</p>
        <template v-if="m.state === 'subscribed'">
          <p v-if="m.cards?.items?.length" class="i-mc-counts"><span v-for="c in m.cards.items" :key="c.id" class="r-badge" :class="{warn: 'r-warn', err: 'r-err', ok: 'r-ok'}[c.status] || ''">{{ c.value }} {{ c.label }}</span></p>
          <p v-else class="r-xs r-muted">{{ m.cards?.error || m.cards?.note || 'No summary yet.' }}</p>
          <button v-if="m.open?.available && can('module.open')" type="button" class="r-btn r-sm" @click="open(m)">Open</button>
        </template>
        <a v-else-if="m.prompt" class="r-btn r-sm" :href="m.prompt.subscribe_url" target="_blank" rel="noopener noreferrer">Subscribe</a>
      </li>
    </ul>
    <p v-if="note" class="r-xs" role="status">{{ note }}</p>
  </section>
</template>

<style scoped>
.i-mc-list { list-style: none; margin: 0; padding: 0 16px 12px; display: grid; gap: 10px; }
.i-mc-head { display: flex; justify-content: space-between; gap: 8px; }
.i-mc-counts { display: flex; gap: 6px; flex-wrap: wrap; margin: 4px 0; }
</style>
