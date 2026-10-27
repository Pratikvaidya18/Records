<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Public page for a delivery link (/records/shared/:token). The token is the
// only credential; the API answers 404 alike for unknown, expired and
// revoked links and shows nothing but this one artefact. Delivery is not a
// filing.
import {ref, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import '../components/review/review.css';
import {api, downloadFile} from '../api.js';
import {route} from '../router.js';
import {dateLabel} from '../constants.js';
import {SUBJECT_LABEL} from '../review.js';

const info = ref(null);
const error = ref(null);
const loading = ref(true);
const busy = ref(false);
const done = ref(false);
const token = () => encodeURIComponent(route.params.token || '');
onMounted(async () => {
  try { info.value = await api('/shared/' + token()); } catch (e) { error.value = e; } finally { loading.value = false; }
});
async function download() {
  busy.value = true; error.value = null;
  try { await downloadFile('/shared/' + token() + '/download', info.value.file_name); done.value = true; }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>

<template>
  <div class="r-shared">
    <div class="r-page-head"><div><p class="r-eyebrow">Records · secure delivery</p><h1>Shared file</h1></div></div>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Checking the link…</p>
    <section v-else-if="error && !info" class="r-card r-empty" role="alert" data-test="shared-error">
      <template v-if="error.status === 403"><strong>Sign in to open this link</strong>{{ error.message }} <RLink :to="'/records/sign-in?next=' + encodeURIComponent('/records/workspace')">Sign in</RLink></template>
      <template v-else-if="error.status === 429"><strong>Too many attempts</strong>Wait a minute and reload the page.</template>
      <template v-else-if="error.status === 410"><strong>This version was replaced</strong>Ask the sender for a new link.</template>
      <template v-else><strong>This link is not valid</strong>It may have expired or been revoked, or the address is incomplete. Ask the sender for a new link.</template>
    </section>
    <section v-else-if="info" class="r-card r-raised" aria-labelledby="sh-h" data-test="shared-info">
      <h2 id="sh-h">{{ info.title }}</h2>
      <dl class="rv-kv">
        <dt>From</dt><dd>{{ info.from }} · {{ info.from_org }}</dd>
        <dt>For</dt><dd>{{ info.recipient.name }}</dd>
        <dt>File</dt><dd>{{ SUBJECT_LABEL[info.subject_type] || info.subject_type }} · {{ info.file_name }}</dd>
        <dt>SHA-256</dt><dd class="r-mono r-xs">{{ info.artefact_sha256 }}</dd>
        <dt>Approved version</dt><dd class="r-mono r-xs">{{ info.version_hash }}</dd>
        <template v-if="info.signed_pack"><dt>Signatures</dt><dd data-test="shared-signed">Signed registers: each register is its signed copy (digital signature or the scan of the pages signed by hand), listed in SIGNATURES-MANIFEST.json with its hash. Approved ZIP SHA-256 <span class="r-mono r-xs">{{ info.approved_sha256 }}</span></dd></template>
        <dt>Link expires</dt><dd>{{ dateLabel(info.expires_at) }}</dd>
        <template v-if="info.message"><dt>Message</dt><dd>{{ info.message }}</dd></template>
      </dl>
      <p class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>{{ info.note }}</span></p>
      <ApiAlert :error="error" @dismiss="error = null" />
      <div class="r-row"><button type="button" class="r-btn r-primary r-lg" :disabled="busy" @click="download">{{ busy ? 'Downloading…' : 'Download file' }}</button>
        <span v-if="done" class="r-small" role="status">Downloaded. The download was recorded as a receipt for the sender.</span></div>
    </section>
  </div>
</template>
<style>.r-shared{max-width:820px;margin:0 auto;padding:24px 16px}</style>
