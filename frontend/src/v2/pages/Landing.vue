<script setup>
import {ref, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import RegisterTeaser from '../components/RegisterTeaser.vue';
import {fetchLibrary, summarise} from '../library.js';
import {num} from '../constants.js';

const stats = ref(null);
const statsError = ref('');
const loading = ref(true);
onMounted(async () => {
  try { stats.value = summarise(await fetchLibrary()); }
  catch (e) { statsError.value = e.status === 401 ? 'Sign in to see live library counts.' : 'Live library counts are unavailable right now.'; }
  finally { loading.value = false; }
});

const steps = [
  ['Upload', 'Fill the Records input template or bring your payroll export. Employees, monthly wages, attendance and events in one workbook.'],
  ['Map and validate', 'We check identities, arithmetic, attendance and dates first. Higher tiers add PF/ESI, minimum wage and Wage Code checks, each with its rule source.'],
  ['Generate registers', 'Pick locations, period and inspection type. Records works out which formats apply and fills each one from your data.'],
  ['Download for inspection', 'Get a ZIP organised by location, Act and period: the printed-style PDF, an editable XLSX and an index.'],
];
const problems = [
  ['Every state prints it differently', 'The same wage register has a different form, rule number and column order in Karnataka, Maharashtra and Tamil Nadu, and the Labour Codes changed the set again from 21 Nov 2025.'],
  ['Your facts sit in payroll exports', 'Names, days worked, earnings and deductions already exist. Re-typing them into dozens of registers each month is slow and error-prone.'],
  ['Inspections ask for everything at once', 'A labour, PF or factory inspector wants the full set for a site and period, neatly filed. Missing facts must be visible, not quietly blank.'],
];
const tiers = [
  ['Free', 'Mandatory checks', 'Identity, duplicates, missing vs zero, gross/deduction/net arithmetic, attendance and dates. Never behind a paywall.'],
  ['Basic', 'Statutory completeness', 'Missing facts per applicable register, PF and ESI bases with effective-dated ceilings and rates.'],
  ['Premium', 'Deep checks', 'Minimum wage against sourced state tables, overtime at double rate, PT and LWF by state, leave reconciliation.'],
  ['Platinum', 'Restructuring', 'Code on Wages 50% rule: excluded components added back, PF/ESI/gratuity base impact and a proposed restructure per employee.'],
];
</script>

<template>
  <div class="r-landing">
    <section class="r-hero">
      <div class="r-pub-inner r-hero-grid">
        <div class="r-hero-copy">
          <p class="r-eyebrow">Records by Karma · ComplyMgmt</p>
          <h1>Statutory registers and returns, prepared from the payroll data you already have.</h1>
          <p class="r-hero-sub">Upload one workbook. Records checks it, works out which Indian registers apply to each of your locations, and fills them in the printed format — ready to file for a labour, PF, ESI or factory inspection.</p>
          <div class="r-row r-hero-cta">
            <RLink to="/records/sign-up" class="r-btn r-primary r-lg">Start free</RLink>
            <RLink to="/records/coverage" class="r-btn r-lg">Browse the format library</RLink>
          </div>
          <p class="r-honest r-small"><span aria-hidden="true">ⓘ</span> Outputs are prepared from your data; legal certification remains with your compliance reviewer.</p>
        </div>
        <RegisterTeaser />
      </div>
    </section>

    <section class="r-pub-inner r-band" aria-labelledby="r-live">
      <h2 id="r-live" class="r-sr">Format library</h2>
      <div class="r-live-card r-card r-raised">
        <div v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading live library counts…</div>
        <template v-else-if="stats">
          <div class="r-stat"><strong data-test="formats-total">{{ num(stats.total) }}</strong><span>formats in library</span></div>
          <div class="r-stat"><strong data-test="acts-total">{{ num(stats.acts) }}</strong><span>Acts and Codes</span></div>
          <div class="r-stat"><strong data-test="states-total">{{ num(stats.states) }}</strong><span>states and UTs with state formats</span></div>
          <p class="r-xs r-muted r-live-note">Live from the library. A format in the library is a source format we can render; it is not a statement of compliance coverage for your establishment. <RLink to="/records/coverage">See every Act and state</RLink></p>
        </template>
        <p v-else class="r-muted" role="status">{{ statsError }} <RLink to="/records/coverage">Open coverage</RLink></p>
      </div>
    </section>

    <section class="r-pub-inner r-section" aria-labelledby="r-problem">
      <p class="r-eyebrow">The problem</p>
      <h2 id="r-problem">Registers are repetitive, state-specific and unforgiving.</h2>
      <div class="r-grid r-three">
        <article v-for="[t, d] in problems" :key="t" class="r-card"><h3>{{ t }}</h3><p class="r-muted">{{ d }}</p></article>
      </div>
    </section>

    <section class="r-pub-inner r-section" aria-labelledby="r-how">
      <p class="r-eyebrow">How it works</p>
      <h2 id="r-how">Upload → Map and validate → Generate registers → Download bundles</h2>
      <ol class="r-steps">
        <li v-for="([t, d], i) in steps" :key="t" class="r-card">
          <span class="r-step-n" aria-hidden="true">{{ i + 1 }}</span>
          <h3>{{ t }}</h3>
          <p class="r-muted">{{ d }}</p>
        </li>
      </ol>
    </section>

    <section class="r-pub-inner r-section" aria-labelledby="r-tiers">
      <div class="r-spread">
        <div><p class="r-eyebrow">Validation tiers</p><h2 id="r-tiers">Mandatory checks free. Deeper checks when you need them.</h2></div>
        <RLink to="/records/pricing" class="r-btn">Compare plans</RLink>
      </div>
      <div class="r-grid r-tiers">
        <article v-for="([t, s, d], i) in tiers" :key="t" class="r-card r-tier-card" :class="{first: i === 0}">
          <span class="r-badge" :class="i === 0 ? 'r-ok' : 'r-accent'">{{ t }}</span>
          <h3>{{ s }}</h3>
          <p class="r-muted r-small">{{ d }}</p>
        </article>
      </div>
      <p class="r-small r-muted">Every finding carries its rule source and a status — verified, corroborated, unverified or engineering default — so you know how much weight it bears.</p>
    </section>

    <section class="r-pub-inner r-section">
      <div class="r-cta-band">
        <div>
          <h2>Try it with the demo company first.</h2>
          <p>Create a free account and load <em>Karma Demo Manufacturing</em> — four locations, 28 synthetic employees and planted issues — to see validation and register bundles end to end.</p>
        </div>
        <RLink to="/records/sign-up" class="r-btn r-primary r-lg">Create free account</RLink>
      </div>
    </section>
  </div>
</template>

<style>
.r-hero{background:linear-gradient(180deg,#fff 0%,var(--r-surface) 100%);border-bottom:1px solid var(--r-rule);padding:56px 0 64px}
.r-hero-grid>*{min-width:0}
.r-landing .r-section{margin-top:64px}
.r-hero-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.05fr);gap:48px;align-items:center}
.r-hero h1{font-size:clamp(30px,4vw,44px);line-height:1.12;margin-bottom:18px}
.r-hero-sub{font-size:18px;color:var(--r-text-2);max-width:560px}
.r-hero-cta{margin:26px 0 18px}
.r-honest{display:flex;gap:8px;color:var(--r-text-2);border-left:3px solid var(--r-orange);padding:4px 0 4px 12px;max-width:520px}
.r-band{margin-top:-34px;position:relative}
.r-live-card{display:grid;grid-template-columns:repeat(3,minmax(0,1fr)) minmax(0,1.6fr);gap:24px;align-items:center}
.r-live-note{margin:0}
.r-three{grid-template-columns:repeat(3,minmax(0,1fr))}
.r-steps{list-style:none;padding:0;display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;counter-reset:s}
.r-steps li{position:relative;padding-top:52px}
.r-step-n{position:absolute;top:18px;left:24px;width:28px;height:28px;border-radius:50%;background:var(--r-orange);color:#fff;font-weight:800;display:grid;place-items:center;font-size:14px}
.r-tiers{grid-template-columns:repeat(4,minmax(0,1fr));margin:16px 0}
.r-tier-card h3{margin:10px 0 6px}
.r-tier-card.first{border-color:#BFDCC8}
.r-cta-band{display:flex;justify-content:space-between;align-items:center;gap:24px;flex-wrap:wrap;background:var(--r-surface);border:1px solid var(--r-rule);border-left:4px solid var(--r-orange);border-radius:var(--r-radius);padding:28px}
.r-cta-band p{margin:0;color:var(--r-text-2);max-width:640px}
@media (max-width:1024px){.r-hero-grid{grid-template-columns:1fr;gap:32px}.r-steps,.r-tiers{grid-template-columns:repeat(2,minmax(0,1fr))}.r-live-card{grid-template-columns:repeat(3,minmax(0,1fr))}.r-live-note{grid-column:1/-1}}
@media (max-width:640px){.r-hero{padding:32px 0 56px}.r-steps,.r-tiers,.r-three{grid-template-columns:minmax(0,1fr)}.r-live-card{grid-template-columns:repeat(2,minmax(0,1fr))}.r-hero-sub{font-size:16.5px}}
</style>
