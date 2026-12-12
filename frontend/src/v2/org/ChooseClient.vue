<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The spec gate for consultants: scoped work needs a client. Shown instead
// of a scoped screen until a client is chosen; choosing one switches the
// work context and the screen then loads that client's data only.
import {ref} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import {route} from '../router.js';
import {SCREENS, can} from '../nav.js';
import {wctx, saveContext} from '../workContext.js';

const busy = ref(''), error = ref(null);
async function choose(e) {
  busy.value = e.id; error.value = null;
  try { await saveContext({entity_id: e.id, location_ids: [], period: wctx.context.period}); }
  catch (err) { error.value = err; } finally { busy.value = ''; }
}
</script>
<template>
  <section class="r-card r-unavail" data-test="choose-client-gate" aria-labelledby="cc-h" style="max-width:860px">
    <div class="r-unavail-top"><span class="r-unavail-ico" aria-hidden="true"><Icon name="briefcase" :size="22" /></span><p class="r-eyebrow r-m0">{{ SCREENS[route.name]?.title || 'Client work' }}</p></div>
    <h1 id="cc-h" class="r-unavail-title">Choose a client</h1>
    <p class="r-unavail-goal">Work for a client always happens inside that one client. Pick the client first. Their locations, runs and registers stay separate from every other client.</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="wctx.entities.length" class="o-card-grid r-section-sm">
      <div v-for="e in wctx.entities" :key="e.id" class="r-card o-card">
        <h2>{{ e.name }}</h2>
        <p class="r-xs r-muted r-m0">{{ e.location_ids.length }} location{{ e.location_ids.length === 1 ? '' : 's' }}</p>
        <div class="o-foot"><button type="button" class="r-btn r-primary r-sm" :disabled="Boolean(busy)" :data-test="'choose-' + e.id" @click="choose(e)">{{ busy === e.id ? 'Switching…' : 'Work on this client' }}</button></div>
      </div>
    </div>
    <p v-else-if="can('client.manage')" class="r-small">No clients yet. Add each client from the portfolio, then choose one here to onboard its locations and run its registers.</p>
    <p v-else class="r-small">No clients are assigned to you yet. Ask your administrator to name you as preparer or reviewer on a client engagement.</p>
    <p class="r-small r-unavail-links"><RLink to="/records/workspace/clients">Consultant client portfolio</RLink></p>
  </section>
</template>
