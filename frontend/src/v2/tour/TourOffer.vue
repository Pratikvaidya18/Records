<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// First sign-in offer of the end-to-end tour, shown once per user (kept on
// the server, any device) until it is taken or dismissed.
import {ref, computed, onMounted} from 'vue';
import {session} from '../api.js';
import {shouldOffer, dismissOffer, startTour, setTourUser, syncTourPrefs} from './engine.js';
import {loadTours, findTour, tourConfig} from './tours.js';

const uid = computed(() => session.user?.id || '');
const open = ref(false);
const def = computed(() => (tourConfig.loaded ? findTour('end-to-end') : null));
onMounted(async () => {
  setTourUser(uid.value);
  await syncTourPrefs(uid.value); // the server remembers the offer across devices
  if (!shouldOffer(uid.value)) return;
  await loadTours();
  open.value = Boolean(def.value && def.value.offer !== false);
});
function take() { dismissOffer(uid.value); open.value = false; startTour('end-to-end'); }
function later() { dismissOffer(uid.value); open.value = false; }
</script>

<template>
  <section v-if="open" class="r-tour-offer" role="region" aria-labelledby="r-tour-offer-h" data-test="tour-offer">
    <div class="r-tour-offer-txt">
      <h2 id="r-tour-offer-h">New here? Take the guided tour</h2>
      <p class="r-small r-muted">{{ def?.summary || 'From your data to signed registers, in a few steps.' }}</p>
    </div>
    <div class="r-tour-offer-act">
      <button type="button" class="r-btn r-primary r-sm" data-test="tour-offer-take" @click="take">Take the tour</button>
      <button type="button" class="r-btn r-ghost r-sm" data-test="tour-offer-later" @click="later">Not now</button>
    </div>
  </section>
</template>

<style>
.r-tour-offer{display:flex;align-items:center;justify-content:space-between;gap:12px 18px;flex-wrap:wrap;padding:14px 18px;margin:0 0 16px;border:1px solid var(--r-orange-line,#F3C7AA);background:var(--r-orange-tint,#FFF4EC);border-radius:var(--r-radius,14px)}
.r-tour-offer h2{font-size:16px;margin:0 0 2px}
.r-tour-offer p{margin:0}
.r-tour-offer-txt{flex:1 1 280px;min-width:0}
.r-tour-offer-act{display:flex;gap:8px;flex-wrap:wrap}
</style>
