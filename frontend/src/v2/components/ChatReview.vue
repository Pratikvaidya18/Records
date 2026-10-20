<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// MySpace cards for approvals, one bundle's review, unanswered requests and
// the advisory report versions
// (chat-review.js). Links only: decisions are taken on the review screen.
import RLink from './RLink.vue';
import {APPROVAL_STATE} from '../review.js';
defineProps({card: {type: Object, required: true}});
</script>
<template>
  <div v-if="card.type === 'approvals'" data-test="chat-approvals">
    <ul v-if="card.items.length" class="r-cc-list"><li v-for="a in card.items" :key="a.id"><div class="r-cc-row"><RLink :to="a.href">{{ a.title }}</RLink><span class="r-badge" :class="APPROVAL_STATE[a.state]?.cls">{{ APPROVAL_STATE[a.state]?.label || a.state }}</span></div><p class="r-xs r-muted r-m0">requested by {{ a.by }}</p></li></ul>
    <div class="r-cc-actions"><RLink :to="card.href" class="r-btn r-sm r-primary">Open My approvals</RLink></div>
  </div>
  <div v-else-if="card.type === 'approve'" data-test="chat-approve">
    <p class="r-small r-m0">Bundle <span class="r-mono">{{ card.bundleId }}</span> · <strong>{{ card.stateLabel }}</strong> · version <span class="r-mono r-xs">{{ (card.version || '').slice(0, 12) }}…</span></p>
    <div class="r-cc-actions"><RLink :to="card.href" class="r-btn r-sm r-primary">{{ card.canDecide ? 'Open review to decide' : 'Open review' }}</RLink></div>
  </div>
  <div v-else-if="card.type === 'advisory'" data-test="chat-advisory">
    <p class="r-small r-m0"><strong>{{ card.label }}</strong> version · advisory, not legal advice</p>
    <div class="r-cc-actions"><RLink :to="card.href" class="r-btn r-sm r-primary">Open the {{ card.label.toLowerCase() }} report</RLink>
      <RLink v-for="v in card.versions.filter(x => x.id !== card.audience)" :key="v.id" :to="v.href" class="r-btn r-sm r-ghost">{{ v.label }}</RLink></div>
  </div>
  <div v-else-if="card.type === 'unanswered'" data-test="chat-unanswered">
    <ul v-if="card.items.length" class="r-cc-list"><li v-for="r in card.items" :key="r.id"><div class="r-cc-row"><RLink :to="r.href">{{ r.title }}</RLink><span class="r-badge r-info">{{ r.who }}</span></div><p class="r-xs r-muted r-m0">{{ r.answered }}/{{ r.total }} answered<template v-if="r.due"> · due {{ r.due }}</template></p></li></ul>
  </div>
</template>
