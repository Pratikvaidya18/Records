<script setup>
import {ref, computed, onMounted, nextTick} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import LocationForm from '../components/LocationForm.vue';
import {api, session} from '../api.js';
import {route, navigate} from '../router.js';
import {store, refreshLocations, refreshDatasets} from '../store.js';
import {orgKindLabel, periodLabel, num} from '../constants.js';

const steps = ['Organisation', 'Locations', 'Data', 'Done'];
const step = ref(0);
const adding = ref(false);
const demoBusy = ref(false);
const demoResult = ref(null);
const error = ref(null);
const plan = typeof route.query.plan === 'string' ? route.query.plan : '';

onMounted(async () => {
  try { await Promise.all([refreshLocations(), refreshDatasets()]); } catch (e) { error.value = e; }
  if (!store.locations?.length) adding.value = true;
});

const locCount = computed(() => store.locationsTotal || store.locations?.length || 0);
const dataCount = computed(() => store.datasets?.length || 0);

async function go(i) {
  step.value = i; error.value = null;
  await nextTick();
  document.getElementById('ob-step-h')?.focus();
}
async function loadDemo() {
  demoBusy.value = true; error.value = null;
  try {
    demoResult.value = await api('/datasets/sample', {method: 'POST', body: {template: 'demo'}});
    await Promise.all([refreshLocations(), refreshDatasets()]);
    adding.value = false;
    go(3);
  } catch (e) { error.value = e; }
  finally { demoBusy.value = false; }
}
async function locationSaved() {
  adding.value = false;
  try { await refreshLocations(); } catch (e) { error.value = e; }
}
</script>

<template>
  <div class="r-onb">
    <div class="r-page-head"><div><h1>Get started</h1><p>Set up your organisation in a few minutes, or load the synthetic demo company to explore.</p></div></div>

    <nav aria-label="Setup progress"><ol class="r-steps-nav">
      <li v-for="(s, i) in steps" :key="s" :class="{done: i < step, cur: i === step}" :aria-current="i === step ? 'step' : null">
        <button type="button" @click="go(i)" :disabled="i > step && !(i === 2 && locCount) && !(i === 3 && (locCount && dataCount))">
          <span class="r-sn" aria-hidden="true">{{ i < step ? '✓' : i + 1 }}</span>{{ s }}<span v-if="i < step" class="r-sr"> (completed)</span>
        </button>
      </li>
    </ol></nav>

    <ApiAlert :error="error" @dismiss="error = null" />

    <section class="r-card r-raised" aria-labelledby="ob-step-h">
      <template v-if="step === 0">
        <h2 id="ob-step-h" tabindex="-1">Your organisation</h2>
        <dl class="r-dl">
          <div><dt>Name</dt><dd>{{ session.org?.name || '—' }}</dd></div>
          <div><dt>Organisation kind</dt><dd>{{ orgKindLabel(session.org?.kind) }}</dd></div>
          <div><dt>Signed in as</dt><dd>{{ session.user?.email }}</dd></div>
        </dl>
        <p class="r-small r-muted">The organisation kind was chosen at sign-up. It shapes the defaults you see; it does not decide which laws apply — locations do.</p>
        <div class="r-onb-choice">
          <div class="r-soft">
            <h3>Set up my real organisation</h3>
            <p class="r-small r-muted">Add your establishments, then upload your data in the Records template.</p>
            <button type="button" class="r-btn r-primary" @click="go(1)">Continue to locations</button>
          </div>
          <div class="r-soft">
            <h3>Load demo company <span class="r-demo-chip">Synthetic</span></h3>
            <p class="r-small r-muted">Karma Demo Manufacturing Pvt Ltd (fictitious): 4 locations in Karnataka, Maharashtra, Tamil Nadu and Haryana, 28 invented employees, periods before and after the Labour Codes, and planted issues to find.</p>
            <button type="button" class="r-btn" :disabled="demoBusy" @click="loadDemo">{{ demoBusy ? 'Loading demo…' : 'Load demo company' }}</button>
          </div>
        </div>
      </template>

      <template v-else-if="step === 1">
        <h2 id="ob-step-h" tabindex="-1">Locations</h2>
        <p class="r-small r-muted">Add each establishment. For contractor sites, name the principal employer and the contractor.</p>
        <ul v-if="locCount" class="r-onb-locs">
          <li v-for="l in (store.locations || []).slice(0, 20)" :key="l.id"><strong>{{ l.name }}</strong> <span class="r-muted r-small">{{ l.city }}, {{ l.state }}</span></li>
          <li v-if="locCount > 20" class="r-small r-muted">and {{ (locCount - 20).toLocaleString('en-IN') }} more. <RLink to="/records/workspace/locations">See all locations</RLink></li>
        </ul>
        <div v-if="adding" class="r-soft"><LocationForm id-prefix="ob" @saved="locationSaved" @cancel="adding = false" /></div>
        <button v-else type="button" class="r-btn" @click="adding = true">Add {{ locCount ? 'another' : 'a' }} location</button>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-ghost" @click="go(0)">Back</button>
          <button type="button" class="r-btn r-primary" :disabled="!locCount" @click="go(2)">Continue to data</button>
          <span v-if="!locCount" class="r-small r-muted">Add at least one location to continue.</span>
        </div>
      </template>

      <template v-else-if="step === 2">
        <h2 id="ob-step-h" tabindex="-1">Bring your data</h2>
        <div class="r-onb-choice">
          <div class="r-soft">
            <h3>1. Download the input template</h3>
            <p class="r-small r-muted">One workbook with sheets for Locations, Employees, Monthly wages, Attendance and Events, with optional Accidents and Maternity sheets. Leave a cell blank when a fact is not known — blank is never treated as zero.</p>
            <a class="r-btn" href="/api/v2/templates/input.xlsx" download>Download template (.xlsx)</a>
          </div>
          <div class="r-soft">
            <h3>2. Upload it</h3>
            <p class="r-small r-muted">Upload on the Data page. Row-level errors are listed so you can fix them in the file.</p>
            <RLink to="/records/workspace/data" class="r-btn r-primary">Go to upload</RLink>
          </div>
          <div class="r-soft">
            <h3>Or explore with the demo</h3>
            <p class="r-small r-muted">Loads the synthetic dataset and its locations if missing.</p>
            <button type="button" class="r-btn" :disabled="demoBusy" @click="loadDemo">{{ demoBusy ? 'Loading demo…' : 'Load demo company' }}</button>
          </div>
        </div>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-ghost" @click="go(1)">Back</button>
          <button type="button" class="r-btn" :disabled="!dataCount" @click="go(3)">I already have data</button>
          <span v-if="!dataCount" class="r-small r-muted">No dataset yet.</span>
        </div>
      </template>

      <template v-else>
        <h2 id="ob-step-h" tabindex="-1">You are set up</h2>
        <p v-if="demoResult" class="r-alert r-ok" role="status">Loaded <strong>{{ demoResult.name || 'demo dataset' }}</strong>
          <span v-if="demoResult.employee_count"> · {{ num(demoResult.employee_count) }} employees</span>
          <span v-if="demoResult.periods?.length"> · periods {{ demoResult.periods.map(periodLabel).join(', ') }}</span>. All names and figures are synthetic.</p>
        <p>{{ locCount }} location{{ locCount === 1 ? '' : 's' }} · {{ dataCount }} dataset{{ dataCount === 1 ? '' : 's' }}</p>
        <div class="r-onb-choice">
          <div class="r-soft"><h3>Validate</h3><p class="r-small r-muted">Run the mandatory checks first; they are free.</p><RLink to="/records/workspace/runs/new/validation" class="r-btn r-primary">Run validation</RLink></div>
          <div class="r-soft"><h3>Generate registers</h3><p class="r-small r-muted">Choose locations, period and inspection type.</p><RLink to="/records/workspace/runs/new/documents" class="r-btn">Build a bundle</RLink></div>
          <div class="r-soft"><h3>Plan</h3><p class="r-small r-muted">{{ plan ? `You picked “${plan}” at sign-up.` : 'You are on the Free plan.' }}</p><RLink :to="plan ? '/records/workspace/billing?plan=' + encodeURIComponent(plan) : '/records/workspace/billing'" class="r-btn">{{ plan ? 'Confirm plan' : 'See plans' }}</RLink></div>
        </div>
        <div class="r-form-actions"><button type="button" class="r-btn r-ghost" @click="go(2)">Back</button><button type="button" class="r-btn" @click="navigate('/myspace/records')">Go to MySpace</button></div>
      </template>
    </section>
  </div>
</template>

<style>
.r-steps-nav{list-style:none;display:flex;margin:0 0 20px;padding:18px 8px 12px;background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:var(--r-shadow-2)}
.r-steps-nav li{flex:1 1 0;min-width:0;position:relative}
.r-steps-nav li::before{content:"";position:absolute;top:17px;left:calc(-50% + 22px);right:calc(50% + 22px);height:2px;border-radius:2px;background:var(--r-rule)}
.r-steps-nav li:first-child::before{display:none}
.r-steps-nav li.done::before,.r-steps-nav li.cur::before{background:#E9A08C}
.r-steps-nav button{width:100%;display:flex;flex-direction:column;align-items:center;gap:8px;background:none;border:0;padding:0 4px 4px;font-weight:600;font-size:13px;color:var(--r-text-2);min-height:44px;text-align:center;border-radius:12px}
.r-steps-nav button:disabled{opacity:.6;cursor:not-allowed}
.r-steps-nav .cur button{color:var(--r-head)}
.r-steps-nav .done button{color:var(--r-head)}
.r-steps-nav .r-sn{width:36px;height:36px;border-radius:50%;display:grid;place-items:center;background:#fff;border:1.5px solid #D5DCE4;font-family:var(--r-font-heading);font-size:13.5px;font-weight:700;flex-shrink:0}
.r-steps-nav .cur .r-sn{background:var(--r-orange-btn);border-color:var(--r-orange-btn);color:#fff;box-shadow:0 0 0 5px var(--r-orange-tint)}
.r-steps-nav .done .r-sn{background:var(--r-orange-tint);border-color:#F0BBAC;color:var(--r-orange-deep)}
.r-onb h2[tabindex]{outline:none}
.r-dl{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px;margin-bottom:12px}
.r-dl dt{font-size:12px;color:var(--r-text-2);font-weight:700;letter-spacing:.06em;text-transform:uppercase}
.r-dl dd{font-weight:600}
.r-onb-choice{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px;margin-top:14px}
.r-onb-choice h3{margin-bottom:6px}
.r-onb-locs{list-style:none;padding:0;margin:0 0 14px;display:flex;flex-direction:column;gap:6px}
.r-onb-locs li{padding:10px 14px;border:1px solid var(--r-rule);border-radius:12px;background:#fff}
</style>
