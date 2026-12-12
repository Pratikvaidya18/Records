<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// One next action, why it is the next action, and the in-app reminders.
// The words come from journey.js. This component does not send anything.
import {computed} from 'vue';
import RLink from './RLink.vue';
import {assess, useWorkspaceFacts} from '../journey.js';

const props = defineProps({
  screen: {type: String, default: ''},
  facts: {type: Object, default: null},
  overlay: {type: Object, default: null},
});

const live = useWorkspaceFacts(() => props.overlay || {});
const view = computed(() => assess(props.facts || live.value, props.screen));
</script>

<template>
  <section v-if="view" class="r-card r-journey-next" data-test="journey-next" aria-labelledby="journey-next-h">
    <p class="r-eyebrow">Next</p>
    <h2 id="journey-next-h">{{ view.action }}</h2>
    <p v-if="view.periodText && view.periodText !== 'no month chosen'" class="r-small" data-test="journey-month"><strong>Month: {{ view.periodText }}</strong></p>
    <p data-test="journey-why">{{ view.why }}</p>
    <p class="r-small r-muted" data-test="journey-where">{{ view.where }}</p>
    <p v-if="view.here" class="r-small">Do it on this page.</p>
    <RLink v-else :to="view.href" class="r-btn r-primary" data-test="journey-next-link">{{ view.action }}</RLink>
    <ul v-if="view.chasers.length" class="r-actions-list" data-test="journey-chasers">
      <li v-for="c in view.chasers" :key="c.id">
        <span>{{ c.text }}</span>
        <RLink v-if="!view.here || c.href !== view.href" :to="c.href" class="r-btn r-sm">{{ c.linkLabel }}</RLink>
      </li>
    </ul>
  </section>
</template>

<style>
.r-journey-next{margin:0 0 16px}
.r-journey-next h2{margin:0 0 6px;font-size:18px}
.r-journey-next .r-actions-list{margin-top:12px}
</style>
