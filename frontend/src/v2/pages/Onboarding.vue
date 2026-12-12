<script setup>
import {ref, computed, onMounted, nextTick} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import LocationForm from '../components/LocationForm.vue';
import {api, session} from '../api.js';
import {route, navigate} from '../router.js';
import {store, refreshLocations, refreshDatasets} from '../store.js';
import {orgKindLabel, periodLabel, num, EST_TYPES} from '../constants.js';
import {P} from '../nav.js';

const steps = ['Organisation', 'Locations', 'What applies', 'Data', 'Done'];
const step = ref(0);
const scopeFile = ref(null), scopeNote = ref('');
const weeklyGrain = ref('company'), weeklyPattern = ref('6-day'), weeklyNote = ref('');
async function saveWeekly() {
  weeklyNote.value = '';
  try {
    await api('/weekly-off', {method: 'PUT', body: {grain: weeklyGrain.value, pattern: weeklyPattern.value}});
    weeklyNote.value = weeklyGrain.value === 'company' ? 'Company weekly off saved. It applies unless a location, department or category says otherwise.' : 'Saved. Download the template, fill Weekly Off for each place, and upload it.';
  } catch (e) { weeklyNote.value = (e && e.message) || 'Not saved.'; }
}
async function downloadLocTemplate() {
  const {downloadFile} = await import('../api.js');
  await downloadFile('/templates/locations.xlsx', 'records-locations-template.xlsx');
}
async function uploadScope(ev) {
  const file = ev.target.files && ev.target.files[0];
  ev.target.value = '';
  if (!file) return;
  scopeNote.value = '';
  try {
    const form = new FormData();
    form.append('file', file);
    await api('/organization/scope-file', {method: 'POST', form});
    scopeNote.value = 'Scope page saved. The fee pages are not read.';
  } catch (e) { scopeNote.value = (e && e.message) || 'The page was not saved.'; }
}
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
const loaded = computed(() => store.locations || []);
const untyped = computed(() => loaded.value.filter(l => !(l.establishment_types || []).length));
const ready = computed(() => locCount.value > 0 && loaded.value.length > 0 && untyped.value.length === 0 && loaded.value.length >= locCount.value && loaded.value.every(l => l.state && String(l.city || '').trim()));
const typeLabel = t => EST_TYPES.find(x => x.value === t)?.label || t;
const COURSE = {
  factory: {registers: 'Muster, wages and accident register', returns: 'Periodic factory return', display: 'Abstracts and notices that a factory must put up'},
  shop: {registers: 'Muster roll cum wage register', returns: 'Periodic shops return', display: 'Abstracts and notices that a shop must put up'},
  commercial: {registers: 'Muster roll cum wage register', returns: 'Periodic shops return', display: 'Abstracts and notices that a commercial establishment must put up'},
  contractor_site: {registers: 'Register of workmen and register of wages', returns: 'Contractor return, when that return is in this module', display: 'Abstracts and notices for the contractor site'},
  bocw_site: {registers: 'Register of building workers', returns: 'Construction-site return, when that return is in this module', display: 'Abstracts and notices for the construction site'},
};
const course = computed(() => {
  const seen = new Set();
  for (const l of loaded.value) for (const t of l.establishment_types || []) seen.add(t);
  return [...seen].map(t => ({type: t, label: typeLabel(t), ...(COURSE[t] || {registers: 'Not set', returns: 'Not set', display: 'Not set'})}));
});
const companyEdit = computed(() => '/records/workspace/organizations/' + encodeURIComponent(session.org?.id || 'current') + '/edit');
const path = [
  ['Organisation', 'The organisation you signed in to.'],
  ['Company details', 'The name and kind. Change them if sign-up was incomplete.'],
  ['Locations', 'Each factory, shop or site, with its state and type.'],
  ['Your file', 'The payroll file you already have, or the Records workbook.'],
  ['Mapping', 'Known headings are matched. You choose only the ones we are not sure about.'],
  ['Checks', 'The mandatory checks on that data.'],
  ['Produce', 'The registers for the month and the locations.'],
  ['Registers', 'Open them, or download the PDF.'],
];

const dataCount = computed(() => store.datasets?.length || 0);
const universe = ref(null);
const chase = ref(null);
const layman = {
  'emp.name': 'the employee\'s name', 'emp.code': 'an employee code', 'emp.uan': 'the UAN',
  'emp.esi': 'the ESI number', 'month.gross': 'gross wages for the month', 'month.net': 'net paid',
  'month.days_worked': 'days worked', 'month.basic': 'basic wages', 'att.present': 'attendance',
};
function plain(binding) { return layman[binding] || binding.replace(/[._]/g, ' '); }
async function loadUniverse() {
  if (!locCount.value) return;
  try {
    const r = await api('/applicability', {method: 'POST', body: {location_ids: loaded.value.map(l => l.id)}});
    const items = r.items || r || [];
    const applicable = items.filter(a => a.state === 'applicable').length;
    universe.value = {applicable, total: items.length};
  } catch { universe.value = null; }
}
async function loadChase() {
  if (!dataCount.value || !locCount.value) return;
  try {
    const r = await api('/applicability', {method: 'POST', body: {dataset_id: store.datasets[0]?.id, location_ids: loaded.value.map(l => l.id)}});
    const items = r.items || [];
    const applicable = items.filter(a => a.state === 'applicable');
    const ready = applicable.filter(a => !a.missing_count);
    const need = {};
    for (const a of applicable) for (const m of a.missing || []) need[m.binding || m.column] = (need[m.binding || m.column] || 0) + 1;
    chase.value = {applicable: applicable.length, ready: ready.length, waiting: applicable.length - ready.length,
      asks: Object.entries(need).slice(0, 8).map(([b, n]) => plain(b) + ' (' + n + ')')};
  } catch { chase.value = null; }
}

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
    go(4);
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
    <div class="r-page-head"><div><h1>Get started</h1><p>Do these in order. You do not have to guess the next screen.</p></div></div>

    <ol class="r-path" aria-label="The order of work">
      <li v-for="(p, i) in path" :key="p[0]"><span>{{ i + 1 }}</span><div><strong>{{ p[0] }}</strong><small>{{ p[1] }}</small></div></li>
    </ol>

    <nav aria-label="Setup progress"><ol class="r-steps-nav">
      <li v-for="(s, i) in steps" :key="s" :class="{done: i < step, cur: i === step}" :aria-current="i === step ? 'step' : null">
        <button type="button" @click="go(i)" :disabled="i > step && !(i === 2 && ready) && !(i === 3 && ready) && !(i === 4 && ready && dataCount)">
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
        <p class="r-small r-muted">You are in this organisation. Company details are the name and kind from sign-up. <RLink :to="companyEdit">Open company details</RLink> if the name is wrong, then add locations.</p>
        <label class="r-field r-section-sm"><span>Agreement scope page</span><input type="file" accept="application/pdf,image/png,image/jpeg,image/webp" @change="uploadScope" /><small>Optional. Mask the fees first. Upload only the section that states the scope. A PDF or a picture, up to 8 MB.</small></label>
        <p v-if="scopeNote" class="r-small">{{ scopeNote }}</p>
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
        <p class="r-small r-muted">Add each place before any wage file. A PIN code is the easier way: when its first digits identify one state, that state is used. Some prefixes cover two states, and then you still choose. If the contractor does not know the PIN, choose the state and type the city or district. There is no list of every town in India loaded here. Every location also needs at least one establishment type. That type, with the state, is what opens registers, returns and notices to display.</p>
        <ul v-if="loaded.length" class="r-onb-locs">
          <li v-for="l in loaded.slice(0, 20)" :key="l.id"><strong>{{ l.name }}</strong> <span class="r-muted r-small">{{ l.city }}, {{ l.state }}</span>
            <span v-if="(l.establishment_types || []).length"> · {{ (l.establishment_types || []).map(typeLabel).join(', ') }}</span>
            <span v-else class="r-field-error"> · establishment type missing</span></li>
          <li v-if="locCount > loaded.length" class="r-small r-muted">{{ (locCount - loaded.length).toLocaleString('en-IN') }} more are not on this screen. Open the full list and give each a type before continuing.</li>
        </ul>
        <div v-if="adding" class="r-soft"><LocationForm id-prefix="ob" @saved="locationSaved" @cancel="adding = false" /></div>
        <div class="r-soft r-section-sm">
          <h3>Weekly offs</h3>
          <p class="r-small r-muted">Say whether the whole company rests the same way, or it differs by location, department, or employee category. Officers can be a 5-day week while housekeeping is a 6-day week, and finance can take the second and fourth Saturday.</p>
          <div class="r-form-grid">
            <label class="r-field"><span>Weekly offs apply</span>
              <select v-model="weeklyGrain">
                <option value="company">Company-wide</option>
                <option value="location">By location</option>
                <option value="department">By department</option>
                <option value="category">By employee category</option>
              </select>
            </label>
            <label v-if="weeklyGrain === 'company'" class="r-field"><span>Company weekly off</span>
              <select v-model="weeklyPattern">
                <option value="6-day">6-day week, Sunday off</option>
                <option value="5-day">5-day week, Saturday and Sunday off</option>
                <option value="2nd-4th-sat">2nd and 4th Saturday off, plus Sunday</option>
                <option value="two-saturdays">Two Saturdays off, plus Sunday</option>
                <option value="half-saturday">Saturday is a half day</option>
                <option value="alternate">Alternate weekends</option>
                <option value="staggered">Staggered, one named day off</option>
              </select>
            </label>
          </div>
          <div class="r-form-actions">
            <button type="button" class="r-btn" @click="saveWeekly">Save weekly off choice</button>
            <button v-if="weeklyGrain !== 'company'" type="button" class="r-btn" @click="downloadLocTemplate">Download single-company Locations &amp; Weekly offs template</button>
          </div>
          <p v-if="weeklyNote" class="r-small">{{ weeklyNote }}</p>
          <p v-if="weeklyGrain !== 'company'" class="r-small r-muted">The Locations &amp; Weekly offs template (one company) has a Locations sheet, where Weekly Off accepts 5-day, 6-day or staggered, and a Weekly offs sheet for the richer patterns (2nd-4th-sat, two-saturdays, half-saturday, alternate) and for rules by department or employee category. Fill it in and upload it on Bulk upload locations, under "Single company".</p>
        </div>
        <div class="r-form-actions">
          <button v-if="!adding" type="button" class="r-btn" @click="adding = true">Add {{ locCount ? 'another' : 'a' }} location</button>
          <RLink :to="P.locations" class="r-btn">Open the location list</RLink>
          <button type="button" class="r-btn" data-test="onb-loc-template" @click="downloadLocTemplate">Download single-company Locations &amp; Weekly offs template</button>
          <RLink to="/records/workspace/organizations/current/locations/upload" class="r-btn r-primary">Bulk upload locations (Onboarding workbook or single company)</RLink>
        </div>
        <p class="r-small r-muted">Use this screen for a few locations. For many, use Bulk upload: the Onboarding workbook covers many companies, locations, contractors and registrations in one file; the Locations &amp; Weekly offs template covers one company's locations and weekly offs. A row with no recognised establishment type is rejected, and a file with any such row is not saved. The wage file comes after this, and it cannot create a location.</p>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-ghost" @click="go(0)">Back</button>
          <button type="button" class="r-btn r-primary" :disabled="!ready" @click="go(3)">Continue to data</button>
          <span v-if="!ready" class="r-small r-muted">Add at least one location to continue. Every location needs a state, a city or district, and an establishment type. A wage row cannot fill these in later.</span>
        </div>
      </template>

      <template v-else-if="step === 2">
        <h2 id="ob-step-h" tabindex="-1">What these locations open</h2>
        <p class="r-small r-muted">This is the course for the locations you added. The exact form still depends on the state and the wage month, including whether the older form or the Labour Codes form applies. It is not a legal opinion, and it does not create a register before the data is mapped.</p>
        <p v-if="universe" class="r-alert r-info r-small"><strong>{{ universe.applicable }}</strong> registers apply to these locations. Upload the wage file next. We will then say how many of these can be printed from that file, and what is still missing.</p>
        <button type="button" class="r-btn r-sm" @click="loadUniverse">Count what applies</button>
        <ul class="r-onb-locs">
          <li v-for="c in course" :key="c.type"><strong>{{ c.label }}</strong>
            <div class="r-small">Registers: {{ c.registers }}</div>
            <div class="r-small">Returns: {{ c.returns }}</div>
            <div class="r-small">Notices to display: {{ c.display }}</div>
          </li>
        </ul>
        <p v-if="!course.length" class="r-small r-muted">No establishment type is set yet.</p>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-ghost" @click="go(1)">Back</button>
          <button type="button" class="r-btn r-primary" :disabled="!ready" @click="go(3)">Continue to data</button>
        </div>
      </template>

      <template v-else-if="step === 3">
        <h2 id="ob-step-h" tabindex="-1">Bring your data</h2>
        <p class="r-small r-muted">Use the file you already have, or the Records workbook. You do not enter a client id. If the file has no wage month, you pick the month by name on the next screen.</p>
        <div class="r-onb-choice">
          <div class="r-soft">
            <h3>1. Download the input template</h3>
            <p class="r-small r-muted">One workbook with sheets for Locations, Employees, Monthly wages, Attendance and Events, with optional Accidents and Maternity sheets. Leave a cell blank when a fact is not known — blank is never treated as zero.</p>
            <a class="r-btn" href="/api/v2/templates/input.xlsx" download>Download template (.xlsx)</a>
          </div>
          <div class="r-soft">
            <h3>Your own payroll file</h3>
            <p class="r-small r-muted">Upload the export you already have. Known headings are matched. You only choose the ones we are not sure about.</p>
            <RLink :to="P.run('mapping')" class="r-btn r-primary">Upload your own file</RLink>
          </div>
          <div class="r-soft">
            <h3>Or explore with the demo</h3>
            <p class="r-small r-muted">Loads the synthetic dataset and its locations if missing.</p>
            <button type="button" class="r-btn" :disabled="demoBusy" @click="loadDemo">{{ demoBusy ? 'Loading demo…' : 'Load demo company' }}</button>
          </div>
        </div>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-ghost" @click="go(2)">Back</button>
          <button type="button" class="r-btn" :disabled="!dataCount" @click="go(4)">I already have data</button>
          <span v-if="!dataCount" class="r-small r-muted">No dataset yet.</span>
        </div>
      </template>

      <template v-else>
        <h2 id="ob-step-h" tabindex="-1">You are set up</h2>
        <p v-if="demoResult" class="r-alert r-ok" role="status">Loaded <strong>{{ demoResult.name || 'demo dataset' }}</strong>
          <span v-if="demoResult.employee_count"> · {{ num(demoResult.employee_count) }} employees</span>
          <span v-if="demoResult.periods?.length"> · periods {{ demoResult.periods.map(periodLabel).join(', ') }}</span>. All names and figures are synthetic.</p>
        <p>{{ locCount }} location{{ locCount === 1 ? '' : 's' }} · {{ dataCount }} dataset{{ dataCount === 1 ? '' : 's' }}</p>
        <div v-if="chase" class="r-soft r-section-sm">
          <h3>What this file can print</h3>
          <p><strong>{{ chase.ready }}</strong> of {{ chase.applicable }} applicable registers can be printed from the data you have uploaded.</p>
          <p v-if="chase.waiting" class="r-small">{{ chase.waiting }} are waiting on more data. Share: {{ chase.asks.join(', ') || 'the fields named in the advisory' }}.</p>
          <p class="r-small r-muted">You can print now and read the advisory, or correct the file and upload again. Each upload recounts what can be printed. A blank is never treated as zero.</p>
        </div>
        <button type="button" class="r-btn r-sm" @click="loadChase">Recount from the latest file</button>
        <div class="r-onb-choice">
          <div class="r-soft"><h3>Mapping</h3><p class="r-small r-muted">Upload the file you already have. Known headings are matched.</p><RLink :to="P.run('mapping')" class="r-btn r-primary">Upload your own file</RLink></div>
          <div class="r-soft"><h3>Checks</h3><p class="r-small r-muted">Run the mandatory checks on that data.</p><RLink :to="P.run('validation')" class="r-btn">Run the checks</RLink></div>
          <div class="r-soft"><h3>Registers</h3><p class="r-small r-muted">Produce them, then open or download the PDF.</p><RLink :to="P.run('documents')" class="r-btn">Produce the registers</RLink></div>
        </div>
        <div class="r-form-actions"><button type="button" class="r-btn r-ghost" @click="go(3)">Back</button><button type="button" class="r-btn" @click="navigate('/myspace/records')">Go to MySpace</button></div>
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
.r-path{list-style:none;display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:8px;margin:0 0 18px;padding:0}
.r-path li{display:flex;gap:8px;align-items:flex-start;padding:10px 12px;background:#fff;border:1px solid var(--r-rule);border-radius:12px}
.r-path span{width:22px;height:22px;border-radius:50%;display:grid;place-items:center;background:var(--r-orange-tint);color:var(--r-orange-deep);font-size:12px;font-weight:700;flex-shrink:0}
.r-path small{display:block;color:var(--r-text-2);font-size:12px}
.r-dl{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px;margin-bottom:12px}
.r-dl dt{font-size:12px;color:var(--r-text-2);font-weight:700;letter-spacing:.06em;text-transform:uppercase}
.r-dl dd{font-weight:600}
.r-onb-choice{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px;margin-top:14px}
.r-onb-choice h3{margin-bottom:6px}
.r-onb-locs{list-style:none;padding:0;margin:0 0 14px;display:flex;flex-direction:column;gap:6px}
.r-onb-locs li{padding:10px 14px;border:1px solid var(--r-rule);border-radius:12px;background:#fff}
</style>
