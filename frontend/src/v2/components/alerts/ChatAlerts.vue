<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// MySpace cards for the compliance calendar and the penalty reference
// (chat-alerts.js). Links only; nothing is recorded from the chat.
import RLink from '../RLink.vue';
import {daysText} from '../../alerts.js';
defineProps({card: {type: Object, required: true}});
</script>
<template>
  <div v-if="card.type === 'alerts_due'" :data-test="'chat-alerts-' + card.mode">
    <ul v-if="card.items.length" class="r-cc-list"><li v-for="i in card.items" :key="i.id"><div class="r-cc-row"><RLink :to="i.href">{{ i.title }}</RLink><span class="r-badge" :class="i.days < 0 ? 'r-err' : 'r-warn'">{{ daysText(i.days) }}</span></div>
      <p class="r-xs r-muted r-m0">{{ i.kind }}<template v-if="i.location"> · {{ i.location }}</template> · due {{ i.due }}</p><p v-if="i.exposure" class="r-xs r-m0">{{ i.exposure }}</p></li></ul>
    <div class="r-cc-actions"><RLink :to="card.href" class="r-btn r-sm r-primary">Open the compliance calendar</RLink></div>
  </div>
  <div v-else-if="card.type === 'alerts_penalty'" data-test="chat-alerts-penalty">
    <ul class="r-cc-list"><li v-for="i in card.items" :key="i.id"><div class="r-cc-row"><strong>{{ i.obligation }}</strong></div>
      <p class="r-xs r-m0">{{ i.provision }}<template v-if="i.code"> · Labour Code: {{ i.code }}</template></p>
      <p class="r-xs r-m0">{{ i.unsourced ? 'No figure shown (not sourced).' : i.summary }}</p>
      <p v-if="i.source" class="r-xs r-m0"><a :href="i.source" target="_blank" rel="noopener noreferrer">Source</a></p></li></ul>
    <p class="r-xs r-muted r-m0">{{ card.verify }}</p>
    <div class="r-cc-actions"><RLink :to="card.href" class="r-btn r-sm r-primary">Open the penalty reference</RLink></div>
  </div>
</template>
