<script setup>
// The spec's Unavailable state: the screen's title and goal from MENU_CONFIG,
// "Not available in this build" and the reason. Never fake data.
import {computed} from 'vue';
import RLink from './RLink.vue';
import {SCREENS, UNAVAILABLE_REASON, P} from '../nav.js';

const props = defineProps({
  screenId: {type: String, required: true},
  reason: {type: String, default: ''},
  heading: {type: String, default: 'h1'},   // h1 as a page, h2 inside the run stepper
  forbidden: {type: Boolean, default: false},
});
const s = computed(() => SCREENS[props.screenId] || {title: props.screenId, goal: ''});
const why = computed(() => props.forbidden ? 'Your role does not include access to this screen. Ask an administrator of your organisation if you need it.'
  : props.reason || UNAVAILABLE_REASON[props.screenId] || 'This screen has no backend in this build yet.');
</script>

<template>
  <section class="r-card r-unavail" :aria-labelledby="'ua-' + screenId" :data-unavailable="screenId">
    <p class="r-eyebrow">{{ screenId }}</p>
    <component :is="heading" :id="'ua-' + screenId" class="r-unavail-title">{{ s.title }}</component>
    <p v-if="s.goal" class="r-unavail-goal">{{ s.goal }}</p>
    <p class="r-unavail-state"><span class="r-badge" :class="forbidden ? 'r-err' : 'r-warn'">{{ forbidden ? 'No access' : 'Unavailable' }}</span> <strong>{{ forbidden ? 'You do not have access to this screen.' : 'Not available in this build.' }}</strong></p>
    <p class="r-small" data-test="unavailable-reason">{{ why }}</p>
    <slot />
    <p class="r-small r-unavail-links"><RLink :to="P.overview">Workspace overview</RLink> · <RLink :to="P.help">Help and product status</RLink></p>
  </section>
</template>

<style>
.r-unavail{max-width:760px;border-style:dashed}
.r-unavail-title{margin:4px 0 8px}
.r-unavail-goal{font-size:var(--r-fs-base);color:var(--r-text-2)}
.r-unavail-state{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin:14px 0 6px}
.r-unavail-links{margin-top:16px}
</style>
