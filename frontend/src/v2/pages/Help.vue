<script setup>
// PUB06 Help and product status: what works in this build, what does not and
// why (from the same registry the screens use), supported inputs and limits,
// and a safe diagnostic reference. Public.
import {computed, ref} from 'vue';
import RLink from '../components/RLink.vue';
import ManagedRequests from '../components/ManagedRequests.vue'; // phase 2 C
import {copy, loadCopy} from '../content.js'; // phase 2 E: CMS copy
import RichText from '../components/admin/RichText.vue';
import {session} from '../api.js';
import {route} from '../router.js';
import {SCREENS, MENUS, IMPLEMENTATION, UNAVAILABLE_REASON, statusOf, screenHref, access, P} from '../nav.js';
import TourList from '../tour/TourList.vue'; // guided tours
import IntakeFormats from '../components/IntakeFormats.vue'; // workstream U: supported upload formats

const STATUS = {live: {label: 'Available', cls: 'r-ok'}, partial: {label: 'Partly available', cls: 'r-teal'}, unavailable: {label: 'Unavailable', cls: 'r-warn'}};
loadCopy(); // phase 2 E
const filter = ref(session.user ? 'mine' : 'all');
const mine = computed(() => new Set([...MENUS.myspace.groups, ...(MENUS[access.value.workspace]?.groups || [])].flatMap(g => g.screenIds)));
const rows = computed(() => Object.values(SCREENS)
  .filter(s => filter.value === 'all' || (filter.value === 'mine' ? mine.value.has(s.id) : statusOf(s.id) === filter.value))
  .map(s => ({id: s.id, title: s.title, status: statusOf(s.id), reason: UNAVAILABLE_REASON[s.id] || '', to: IMPLEMENTATION[s.id] ? screenHref(s.id) : ''})));
const counts = computed(() => Object.values(SCREENS).reduce((m, s) => (m[statusOf(s.id)] = (m[statusOf(s.id)] || 0) + 1, m), {}));
const diag = computed(() => `records-v2 · ${route.path} · ${new Date().toISOString().slice(0, 16)}Z`);
</script>

<template>
  <div class="r-help">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Help</p><h1>Help and product status</h1><RichText :text="copy('help.intro')" /></div>
    </div>
    <RichText v-if="copy('help.notice')" class="r-alert r-warn" role="note" data-test="help-notice" :text="copy('help.notice')" />

    <section v-if="session.user" class="r-card r-section-b" aria-labelledby="h-tours" data-tour="help-tours">
      <h2 id="h-tours">Guided tours</h2>
      <p class="r-small r-muted">Short walk-throughs that open each screen and point at what to do. Use the arrow keys to move and Esc to close.</p>
      <TourList />
    </section>

    <ManagedRequests v-if="session.user && !session.acting && !['karma', 'platform'].includes(session.org?.kind)" />

    <div class="r-grid-2">
      <section class="r-card" aria-labelledby="h-start">
        <h2 id="h-start">Getting started</h2>
        <ol class="r-small r-help-steps">
          <li>Create an account and choose your organisation kind (<RLink :to="P.signUp">Create account</RLink>), or <RLink :to="P.signIn">sign in</RLink>.</li>
          <li>Add your establishments under Establishments and locations, or load the synthetic demo company.</li>
          <li>Upload your data in the Records input template (.xlsx or .csv, up to 10 MB). Blank cells stay “not supplied”.</li>
          <li>Run the mandatory checks (always free), choose registers, generate, preview and download the ZIP.</li>
          <li>Every check is listed, with its legal reference and source, in the <RLink to="/records/help/rules">rule catalogue</RLink>.</li>
          <li>Record what you file under Obligations, reminders and filing evidence. A downloaded file is not a filed return.</li>
        </ol>
      </section>
      <section class="r-card" aria-labelledby="h-sup">
        <h2 id="h-sup">Support and diagnostics</h2>
        <p class="r-small"><span class="r-badge r-warn">Unavailable</span> No support channel is configured in this build, and nothing is sent automatically.</p>
        <p class="r-small">If you report a problem, quote this reference. It contains no payroll, identity or credential data:</p>
        <p class="r-mono r-small r-diag" data-test="diag">{{ diag }}</p>
        <p class="r-xs r-muted">All demonstration data is synthetic. Checkout runs in test mode; no real payment is taken. Outputs are prepared from your data; legal certification remains with your compliance reviewer.</p>
      </section>
    </div>

    <section class="r-card r-flush r-section" aria-labelledby="h-status">
      <div class="r-card-head">
        <h2 id="h-status">Product status by screen</h2>
        <label class="r-field r-inline"><span class="r-sr">Show</span>
          <select v-model="filter" aria-label="Show screens">
            <option v-if="session.user" value="mine">In my menu</option>
            <option value="all">All {{ Object.keys(SCREENS).length }} screens</option>
            <option value="live">Available ({{ counts.live || 0 }})</option>
            <option value="partial">Partly available ({{ counts.partial || 0 }})</option>
            <option value="unavailable">Unavailable ({{ counts.unavailable || 0 }})</option>
          </select></label>
      </div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Product status">
        <table class="r-table">
          <thead><tr><th scope="col">Screen</th><th scope="col">Status</th><th scope="col">Why / notes</th></tr></thead>
          <tbody>
            <tr v-for="r in rows" :key="r.id" :data-screen="r.id">
              <td><span class="r-xs r-muted r-mono">{{ r.id }}</span><br><RLink v-if="r.to && session.user" :to="r.to">{{ r.title }}</RLink><span v-else>{{ r.title }}</span></td>
              <td><span class="r-badge" :class="STATUS[r.status].cls">{{ STATUS[r.status].label }}</span></td>
              <td class="r-small">{{ r.reason || (r.status === 'partial' ? 'Works with the parts the server supports; the screen states what is missing.' : '') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <IntakeFormats />
  </div>
</template>

<style>
.r-pub-main .r-help{max-width:1200px;margin:0 auto;padding:44px var(--r-gutter) 0}
@media (min-width:768px){.r-pub-main .r-help{padding:44px 40px 0}}
.r-help-steps{padding-left:1.2em;display:flex;flex-direction:column;gap:6px}
.r-help-steps li::marker{color:var(--r-orange-ink);font-weight:700}
.r-diag{background:var(--r-surface);border:1px solid var(--r-rule);border-radius:var(--r-radius-sm);padding:8px 10px;user-select:all;overflow-wrap:anywhere}
.r-inline{flex-direction:row;align-items:center;gap:8px}
</style>
