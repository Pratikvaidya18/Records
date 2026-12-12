<script setup>
// ORG02 Company profile and history: what the server holds about this
// organisation (from /me). Effective-dated employer facts and history are not built.
import {computed} from 'vue';
import RLink from '../components/RLink.vue';
import {session} from '../api.js';
import {route} from '../router.js';
import {currentTier} from '../store.js';
import {access, MENUS, P} from '../nav.js';
import {orgKindLabel, dateLabel, TIER_LABEL} from '../constants.js';

const other = computed(() => route.params.organizationId && session.org?.id && route.params.organizationId !== session.org.id && route.params.organizationId !== 'current');
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Organization</p><h1>Company profile and history</h1><p>The organisation this workspace belongs to.</p></div>
    </div>
    <div v-if="other" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not found.</strong> That organisation does not exist or you do not belong to it. Showing your own organisation.</div></div>
    <section class="r-card" aria-labelledby="op-h">
      <h2 id="op-h">{{ session.org?.name || '—' }}</h2>
      <dl class="r-facts">
        <div><dt>Kind</dt><dd>{{ orgKindLabel(session.org?.kind) }}</dd></div>
        <div><dt>Workspace</dt><dd>{{ MENUS[access.workspace]?.label }}</dd></div>
        <div><dt>Organisation id</dt><dd class="r-mono r-small">{{ session.org?.id || '—' }}</dd></div>
        <div><dt>Created</dt><dd>{{ dateLabel(session.org?.created_at) }}</dd></div>
        <div><dt>Plan</dt><dd>{{ TIER_LABEL[currentTier] }} · <RLink :to="P.billing">Billing</RLink></dd></div>
        <div><dt>Your role</dt><dd>{{ access.roleLabel || '—' }}</dd></div>
      </dl>
    </section>
    <section class="r-card r-section" aria-labelledby="op-un">
      <h2 id="op-un">Legal identifiers, effective-dated facts and history <span class="r-badge r-warn">Unavailable</span></h2>
      <p class="r-small">Not available in this build: registrations are recorded per location (<RLink :to="P.locations">Establishments and locations</RLink>), and the organisation name and kind are set at sign-up. Changes are not versioned yet, so there is no history to compare.</p>
    </section>
  </div>
</template>
