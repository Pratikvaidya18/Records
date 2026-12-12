<script setup>
import {ref, onMounted, onUnmounted} from 'vue';
import App from './App.vue';
// Local preview routes only. No query, fragment, storage or history state is
// interpreted as identity, tenant, role, entitlement or return destination.
const routes = new Set(['/records', '/myspace/records', '/records/workspace']);
const currentPath = () => routes.has(window.location.pathname) ? window.location.pathname : window.location.pathname === '/' ? '/records/workspace' : '/records';
const route = ref(currentPath());
const workspaceOpened = ref(route.value === '/records/workspace');
const signInNotice = ref(false);
const ignoredContext = ref(Boolean(window.location.search || window.location.hash));
const fromMySpace = ref(false);
function syncRoute() {
  route.value = currentPath();
  ignoredContext.value = Boolean(window.location.search || window.location.hash);
  signInNotice.value = false;
  if (route.value === '/records/workspace') workspaceOpened.value = true;
}
function navigate(path) {
  if (!routes.has(path)) return;
  window.history.pushState(null, '', path);
  syncRoute();
}
function enterWorkspace(source) {
  fromMySpace.value = source === 'myspace';
  navigate('/records/workspace');
}
onMounted(() => window.addEventListener('popstate', syncRoute));
onUnmounted(() => window.removeEventListener('popstate', syncRoute));
</script>

<template>
<div v-show="route !== '/records/workspace'" class="entry-page">
  <header class="entry-nav">
    <a href="/records" class="entry-brand" @click.prevent="navigate('/records')">Records<small>BY COMPLYMGMT</small></a>
    <nav aria-label="Records entry navigation">
      <a v-if="route === '/records'" href="#workflow">How it works</a>
      <a v-if="route === '/records'" href="#coverage">Supported coverage</a>
      <button class="entry-signin" @click="signInNotice = !signInNotice" :aria-expanded="signInNotice">Sign in</button>
    </nav>
  </header>
  <main class="entry-content">
    <div class="entry-safety"><strong>Development preview</strong><span>Draft specimen only. Not approved for statutory use. Use synthetic data only.</span></div>
    <div v-if="signInNotice" role="status" class="entry-notice">Sign-in is not configured. Production access and shared MySpace sign-in are unavailable. Use the explicitly labelled local preview to explore with synthetic data.</div>
    <div v-if="ignoredContext" role="status" class="entry-notice">URL context is ignored. URL parameters cannot verify identity or grant access. No supplied organisation, role or return destination has been accepted.</div>
    <template v-if="route === '/records'">
      <section class="entry-hero">
        <div>
          <p class="eyebrow">PROPOSED PRODUCT JOURNEY · COPY v2 / APPROVAL PENDING</p>
          <h1>From payroll files<br>to statutory registers.</h1>
          <p class="entry-subhead">Use supported files. Map fields and review issues.<br>Prepare supported forms once applicability<br>and required data have been reviewed.</p>
          <div class="entry-actions"><q-btn color="primary" unelevated label="Explore the preview" @click="enterWorkspace('direct')"/><a href="#workflow" class="entry-secondary">See how it works</a></div>
          <p class="entry-domain">records.complymgmt.ai</p>
          <p>Intended destination. Domain and sign-in are not configured.</p>
          <p class="entry-warning">Local preview only. Statutory generation is unavailable.</p>
        </div>
        <aside class="entry-preview" aria-label="Proposed Records workflow illustration">
          <span class="pill blue">SYNTHETIC EXAMPLE · SEPTEMBER 2026</span>
          <h2>One review, from source to output.</h2>
          <ol><li><strong>Bring your files</strong><p>CSV, XLSX and multiple workbook tabs</p></li><li><strong>Resolve what matters</strong><p>Trace findings to the original source rows</p></li><li><strong>Review the exact version</strong><p>Draft PDF and XLSX with a version manifest</p></li></ol>
          <p class="entry-preview-caption">Workflow illustration. Current outputs remain legally unqualified.</p>
        </aside>
      </section>
      <section class="entry-connected"><div><h2>Already using ComplyMgmt?</h2><p>Explore the proposed MySpace context handoff into the same local Records workspace.</p></div><q-btn outline label="Preview MySpace entry" @click="navigate('/myspace/records')"/></section>
      <section id="workflow" class="entry-section"><p class="eyebrow">HOW IT WORKS</p><h2>From source files to reviewed records.</h2><div class="entry-workflow"><article v-for="(item,index) in [['Bring your data','Import supported CSV or XLSX files. One table per source sheet is supported.'],['Confirm the mapping','Review fields, sample values and daily or monthly grain before checking.'],['Check the findings','Resolve blocking issues. Acknowledge eligible warnings after review.'],['Prepare a draft','Preview data-review exports or an unqualified draft specimen.'],['Review and retain','Download an exact version and revisit its source and review history.']]" :key="item[0]"><span>0{{index+1}}</span><h3>{{item[0]}}</h3><p>{{item[1]}}</p></article></div></section>
      <section id="coverage" class="entry-section entry-coverage"><div><p class="eyebrow">CURRENT PREVIEW COVERAGE</p><h2>Check the scope before you start.</h2><p>No form is currently approved for statutory generation in this development preview. A source-backed candidate is under review. The supplied legacy specimen is a separate draft example.</p></div><div><span class="pill amber">STATUTORY GENERATION UNAVAILABLE</span><p>Data-review exports support checking imported data. They are not statutory registers or returns. A download does not establish signature, filing or authority acceptance.</p></div></section>
    </template>
    <template v-else-if="route === '/myspace/records'">
      <section class="entry-handoff-heading"><p class="eyebrow">MYSPACE → RECORDS · LOCAL HANDOFF PREVIEW</p><h1>Continue your work in Records.</h1><p>Review the proposed context step before opening the same local workspace.</p></section>
      <section class="entry-handoff"><div><span class="pill amber">SYNTHETIC CONTEXT · NOT AUTHENTICATED</span><h2>Same context. A focused workspace.</h2><p>These fixed examples illustrate the proposed handoff. They do not establish identity, permissions or authorised scope.</p>
        <dl><div><dt>Organisation</dt><dd>Sample Workforce Services</dd></div><div><dt>Establishment</dt><dd>Bengaluru / Sample Site</dd></div><div><dt>Reviewer</dt><dd>Demo reviewer · self-entered local label</dd></div><div><dt>Example reporting period</dt><dd>September 2026</dd></div><div><dt>Local workspace</dt><dd>demo · shared with the direct preview</dd></div></dl>
        <div class="entry-actions"><q-btn color="primary" unelevated label="Continue to local Records preview" @click="enterWorkspace('myspace')"/><a href="/records" @click.prevent="navigate('/records')">Back to Records entry preview</a></div>
      </div><aside><h3>Live handoff is not configured.</h3><p>A production handoff requires server-verified identity and authorised organisation, establishment and period. Editable URLs cannot grant access.</p><p>No verified main MySpace destination is configured. Back links stay inside this local preview.</p><p>Entering here does not create a separate client or duplicate existing run history.</p></aside></section>
    </template>
    <footer>Records <span>Proposed entry journey · Copy approval pending</span><span>Local development only</span></footer>
  </main>
</div>
<div v-show="route === '/records/workspace'" class="entry-workspace">
  <div class="workspace-entry-links"><span>Local Records preview · synthetic data only</span><a href="/records" @click.prevent="navigate('/records')">Records landing preview</a><a href="/myspace/records" @click.prevent="navigate('/myspace/records')">{{fromMySpace ? 'Back to MySpace handoff preview' : 'MySpace handoff preview'}}</a></div>
  <!-- Kept alive across both entries: one API-backed workspace, no second client. -->
  <App v-if="workspaceOpened" />
</div>
</template>
