<script setup>
// Client workspaces (consultants). In this build each client is a separate
// organisation account; this page explains that honestly and lists nothing
// that does not exist.
import RLink from '../components/RLink.vue';
import {session} from '../api.js';
import {orgKindLabel} from '../constants.js';
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Client workspaces <span class="r-badge r-warn">Limited</span></p><h1>Every client, a separate workspace</h1><p>Client files, mappings, runs, bundles and returns are never pooled across clients.</p></div>
    </div>

    <p class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><span><strong>Limited in this build.</strong> Each client is a separate organisation account today. There is no consultant portfolio, client switcher or assignment list yet, so none is shown here.</span></p>

    <div class="r-grid-2 r-section">
      <section class="r-card" aria-labelledby="r-cl-now">
        <h2 id="r-cl-now">This workspace</h2>
        <dl class="r-facts">
          <div><dt>Organisation</dt><dd>{{ session.org?.name || '—' }}</dd></div>
          <div><dt>Kind</dt><dd>{{ orgKindLabel(session.org?.kind) }}</dd></div>
          <div><dt>Signed in as</dt><dd>{{ session.user?.email || '—' }}</dd></div>
        </dl>
        <p class="r-small r-muted">Everything you see in Records belongs to this one organisation. Data from another client is not visible here, and links to it answer “not found”.</p>
      </section>
      <section class="r-card" aria-labelledby="r-cl-new">
        <h2 id="r-cl-new">Add a client workspace</h2>
        <ol class="r-small r-cl-steps">
          <li>Sign out of this workspace (or use a private browser window).</li>
          <li>Create an account with the client’s organisation name and the kind “Company or group”.</li>
          <li>Add the client’s locations and data there, and run Records inside that workspace.</li>
        </ol>
        <div class="r-row"><a href="/records/sign-up" class="r-btn r-primary" target="_blank" rel="noopener">Sign up a client workspace</a></div>
        <p class="r-xs r-muted">Opens in a new tab. Your current session is not changed until you sign in elsewhere in this browser.</p>
      </section>
    </div>

    <section class="r-card r-section" aria-labelledby="r-cl-list">
      <h2 id="r-cl-list">Your clients</h2>
      <div class="r-empty" data-test="clients-empty"><strong>No client list is available</strong>Records does not yet link organisation accounts to a consultant, so it cannot list your clients. Keep your own register of client workspaces until this is built.</div>
      <p class="r-xs r-muted">A future portfolio view would need the server to verify your assignment to every client for every file, run and download; a client name you select could never grant access by itself.</p>
    </section>
    <p class="r-small"><RLink to="/myspace/records">Back to MySpace</RLink></p>
  </div>
</template>

<style>
.r-cl-steps{padding-left:1.2em}
.r-facts{display:grid;grid-template-columns:1fr 1fr;gap:10px 16px;margin-bottom:12px}
.r-facts dt{font-size:var(--r-fs-xs);color:var(--r-text-2);font-weight:600}
</style>
