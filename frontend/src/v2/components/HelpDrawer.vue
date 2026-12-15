<script setup>
// The ? on a signed-in page: what this menu is, and what to do on it.
import {computed, onMounted, onUnmounted} from 'vue';
import RLink from './RLink.vue';
import {route, navigate} from '../router.js';
import {SCREENS, P} from '../nav.js';
import {journeyForScreen, screenFallback} from '../help/library.js';
import {MENU_HELP} from '../help/menus.js';
import {HOWTO} from '../help/howto.js';

const emit = defineEmits(['close']);
const screen = computed(() => SCREENS[route.name]);
const journey = computed(() => journeyForScreen(route.name));
const fallback = computed(() => journey.value ? null : screenFallback(screen.value));
const guide = computed(() => MENU_HELP[route.name] || null);
const title = computed(() => guide.value?.title || screen.value?.title || journey.value?.title || 'This page');

function onKey(e) { if (e.key === 'Escape') emit('close'); }
onMounted(() => window.addEventListener('keydown', onKey));
onUnmounted(() => window.removeEventListener('keydown', onKey));
function openGuide() {
  emit('close');
  navigate(P.help + (journey.value ? '?journey=' + encodeURIComponent(journey.value.id) : ''));
}
</script>

<template>
  <div class="r-scrim r-help-scrim" @click="emit('close')"></div>
  <aside class="r-help-drawer" role="dialog" aria-modal="true" aria-labelledby="r-help-title">
    <div class="r-card-head">
      <p class="r-eyebrow">Help</p>
      <button type="button" class="r-btn r-sm r-ghost" @click="emit('close')">Close</button>
    </div>
    <h2 id="r-help-title">{{ title }}</h2>
    <template v-if="guide">
      <p><strong>What this is.</strong> {{ guide.what }}</p>
      <p><strong>What it does.</strong> {{ guide.does }}</p>
      <p class="r-small"><strong>How to use it.</strong></p>
      <ol class="r-help-steps"><li v-for="(s, i) in guide.steps" :key="i">{{ s }}</li></ol>
    </template>
    <template v-else-if="journey">
      <p class="r-xs r-muted">{{ journey.menu }}</p>
      <p>{{ journey.what }}</p>
      <ol class="r-help-steps"><li v-for="(s, i) in journey.steps" :key="i"><strong>{{ s.screen }}.</strong> {{ s.do }}</li></ol>
    </template>
    <template v-else-if="fallback">
      <p>{{ fallback.what }}</p>
      <p>{{ fallback.steps[0].do }}</p>
    </template>
    <p v-else>This page has no separate lesson. The guided journeys on Help cover the work from locations to the download.</p>
    <section class="r-help-howto" aria-labelledby="r-help-howto">
      <p id="r-help-howto" class="r-small"><strong>How-to topics</strong></p>
      <ul class="r-help-steps"><li v-for="t in HOWTO" :key="t.id"><RLink :to="P.help + '?howto=' + t.id" @click="emit('close')">{{ t.title }}</RLink></li></ul>
    </section>
    <div class="r-form-actions">
      <button type="button" class="r-btn r-primary" @click="openGuide">Open the guided lesson</button>
      <RLink class="r-btn" :to="P.help">All journeys and your manual</RLink>
    </div>
  </aside>
</template>

<style>
.r-help-scrim{z-index:60}
.r-help-drawer{position:fixed;top:0;right:0;z-index:70;height:100%;width:min(440px,100%);background:var(--r-page);border-left:1px solid var(--r-rule);padding:20px 22px 32px;overflow:auto;box-shadow:-8px 0 24px rgba(18,36,58,.06)}
.r-help-drawer h2{margin:8px 0}
.r-help-drawer .r-help-howto{margin-top:14px;padding-top:10px;border-top:1px solid var(--r-rule)}
.r-help-drawer .r-help-steps{padding-left:1.2em;display:flex;flex-direction:column;gap:8px}
</style>
