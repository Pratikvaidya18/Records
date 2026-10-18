<script setup>
import {ref, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import Icon from '../components/Icon.vue';
import DocStack from '../components/DocStack.vue';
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
function toHow(e) {
  e.preventDefault();
  const el = document.getElementById('r-how');
  el?.scrollIntoView({behavior: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start'});
  el?.focus?.({preventScroll: true});
}

const values = [
  ['file', 'Every state’s printed format', 'The same wage register has a different form, rule number and column order in each state. Records fills the layout each format in the library prescribes.'],
  ['eye', 'Missing facts stay visible', 'Blank cells are reported as not supplied, never read as zero, so gaps show up in your review before an inspection does.'],
  ['folder', 'One bundle per inspection', 'A ZIP organised by location, Act and period: the printed-style PDF, an editable XLSX and an index of what is inside.'],
];
const personas = [
  ['buildings', 'Company / group', 'One organisation, every location.', 'Add your establishments, bring payroll data and prepare the registers that apply to each site and period.', '/records/sign-up', 'Start as a company'],
  ['briefcase', 'Consultant', 'Each client kept separate.', 'Each client is its own organisation account in this build, with its own files, runs and returns.', '/records/sign-up', 'Start as a consultant'],
  ['truck', 'Contractor', 'Every site, ready for inspection.', 'Record the sites where you deploy workers, with the principal employer named, and keep registers period by period.', '/records/sign-up', 'Start as a contractor'],
  ['life', 'Karma managed service', 'Prepared with you, reviewed by you.', 'Managed-service queues and handoffs are planned and not available in this build. See what is available today.', '/records/help', 'See product status'],
];
const steps = [
  ['Upload', 'Fill the Records input template or bring your payroll export. Employees, monthly wages, attendance and events in one workbook.'],
  ['Map and validate', 'We check identities, arithmetic, attendance and dates first. Higher tiers add PF/ESI, minimum wage and Wage Code checks, each with its rule source.'],
  ['Generate registers', 'Pick locations, period and inspection type. Records works out which formats apply and fills each one from your data.'],
  ['Download for inspection', 'Get a ZIP organised by location, Act and period: the printed-style PDF, an editable XLSX and an index.'],
];
const tiers = [
  ['Free', 'Mandatory checks', 'Identity, duplicates, missing vs zero, gross/deduction/net arithmetic, attendance and dates. Never behind a paywall.'],
  ['Basic', 'Statutory completeness', 'Missing facts per applicable register, PF and ESI bases with effective-dated ceilings and rates.'],
  ['Premium', 'Deep checks', 'Minimum wage against sourced state tables, overtime at double rate, PT and LWF by state, leave reconciliation.'],
  ['Platinum', 'Restructuring', 'Code on Wages 50% rule: excluded components added back, PF/ESI/gratuity base impact and a proposed restructure per employee.'],
];
const faqs = [
  ['Does Records file returns for me?', 'No. Records prepares registers and tracks what you record against each obligation. It does not file anything with an authority; mark an item as filed only after you have filed it.'],
  ['Which Acts and states can it prepare?', 'The format library lists every format Records can render, by Act and state, before you sign up. A format in the library is not a statement that your establishment is compliant or that every obligation is covered.'],
  ['Is the output certified?', 'No. Outputs are prepared from your data and the formats in the library. Legal certification stays with your compliance reviewer.'],
  ['What data do I need?', 'The Records input template: employees, monthly wages, attendance and events in one workbook. Cells you leave blank stay “not supplied”.'],
  ['Can I try it without real data?', 'Yes. Create a free account and load the synthetic demo company to see validation and register bundles end to end.'],
];
</script>

<template>
  <div class="r-landing">
    <div class="r-pub-inner">
      <section class="r-l-intro" aria-labelledby="r-l-h1">
        <div>
          <p class="r-eyebrow">Records · Registers and returns</p>
          <h1 id="r-l-h1">Statutory registers and returns, prepared from the payroll data you already have.</h1>
          <p class="r-l-sub">Upload one workbook. Records checks it, works out which Indian registers apply to each of your locations, and fills them in the printed format — ready for your review before a labour, PF, ESI or factory inspection.</p>
        </div>
        <RLink to="/records/coverage" class="r-btn r-l-intro-btn">Browse the format library <Icon name="arrowUpRight" :size="17" /></RLink>
      </section>

      <section class="r-l-hero" aria-labelledby="r-l-hero-h">
        <div class="r-l-hero-copy">
          <p class="r-l-hero-eyebrow">From everyday files to a reviewable record</p>
          <h2 id="r-l-hero-h">Your data.<br>The right records.<br>One guided workflow.</h2>
          <p class="r-l-hero-sub">Upload your files, review field mappings and prepare the records supported by your data and applicable requirements.</p>
          <div class="r-row r-l-hero-cta">
            <RLink to="/records/sign-up" class="r-btn r-primary r-lg">Start preparing records <Icon name="arrowRight" /></RLink>
            <a href="#r-how" class="r-btn r-lg r-l-on-dark" @click="toHow">See how it works</a>
          </div>
          <p class="r-honest r-small"><Icon name="info" :size="18" /> Outputs are prepared from your data; legal certification remains with your compliance reviewer.</p>
        </div>
        <div class="r-l-hero-art"><DocStack tone="dark" back="SOURCE FILE" front="REGISTER" /></div>
      </section>

      <section class="r-l-values" aria-label="What Records does">
        <article v-for="[ico, t, d] in values" :key="t" class="r-l-value">
          <span class="r-l-ico" aria-hidden="true"><Icon :name="ico" :size="22" /></span>
          <h3>{{ t }}</h3>
          <p>{{ d }}</p>
        </article>
      </section>

      <section class="r-panel r-l-library" aria-labelledby="r-live">
        <div class="r-l-lib-copy">
          <p class="r-eyebrow">Format library</p>
          <h2 id="r-live">Source formats, rendered in their printed layout.</h2>
          <div class="r-live-card">
            <div v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading live library counts…</div>
            <template v-else-if="stats">
              <div class="r-l-stats">
                <div class="r-stat"><strong data-test="formats-total">{{ num(stats.total) }}</strong><span>formats in library</span></div>
                <div class="r-stat"><strong data-test="acts-total">{{ num(stats.acts) }}</strong><span>Acts and Codes</span></div>
                <div class="r-stat"><strong data-test="states-total">{{ num(stats.states) }}</strong><span>states and UTs with state formats</span></div>
              </div>
              <p class="r-xs r-muted r-live-note">Live from the library. A format in the library is a source format we can render; it is not a statement of compliance coverage for your establishment. <RLink to="/records/coverage">See every Act and state</RLink></p>
            </template>
            <p v-else class="r-l-unavail" role="status"><Icon name="lock" :size="18" /> <span>{{ statsError }} <RLink to="/records/coverage">Open coverage</RLink></span></p>
          </div>
        </div>
        <RegisterTeaser />
      </section>

      <section class="r-panel r-section" aria-labelledby="r-who">
        <div class="r-panel-head"><div><h2 id="r-who">Who it is for</h2><p>Start in the workspace that matches how you work.</p></div></div>
        <div class="r-l-personas">
          <article v-for="[ico, chip, t, d, to, cta] in personas" :key="chip" class="r-l-persona">
            <div class="r-spread"><span class="r-l-pico" aria-hidden="true"><Icon :name="ico" :size="22" /></span><span class="r-badge">{{ chip }}</span></div>
            <h3>{{ t }}</h3>
            <p>{{ d }}</p>
            <RLink :to="to" class="r-btn r-soft r-sm r-l-arrow">{{ cta }} <Icon name="arrowRight" :size="16" /></RLink>
          </article>
        </div>
      </section>

      <section id="r-how" tabindex="-1" class="r-panel r-section" aria-labelledby="r-how-h">
        <div class="r-panel-head"><div><p class="r-eyebrow">How it works</p><h2 id="r-how-h">Upload → Map and validate → Generate registers → Download bundles</h2><p>Each stage shows its assumptions and the next decision.</p></div></div>
        <ol class="r-steps">
          <li v-for="([t, d], i) in steps" :key="t">
            <span class="r-step-n" aria-hidden="true">{{ String(i + 1).padStart(2, '0') }}</span>
            <h3>{{ t }}</h3>
            <p>{{ d }}</p>
          </li>
        </ol>
      </section>

      <section class="r-panel r-section" aria-labelledby="r-tiers">
        <div class="r-panel-head">
          <div><p class="r-eyebrow">Validation tiers</p><h2 id="r-tiers">Mandatory checks free. Deeper checks when you need them.</h2></div>
          <RLink to="/records/pricing" class="r-btn">Compare plans <Icon name="arrowRight" :size="16" /></RLink>
        </div>
        <div class="r-tiers">
          <article v-for="([t, s, d], i) in tiers" :key="t" class="r-tier-card" :class="{first: i === 0}">
            <span class="r-badge" :class="i === 0 ? 'r-ok' : 'r-accent'">{{ t }}</span>
            <h3>{{ s }}</h3>
            <p>{{ d }}</p>
          </article>
        </div>
        <p class="r-small r-muted r-m0">Every finding carries its rule source and a status — verified, corroborated, unverified or engineering default — so you know how much weight it bears. Prices are illustrative.</p>
      </section>

      <section class="r-panel r-section" aria-labelledby="r-faq">
        <div class="r-panel-head"><div><h2 id="r-faq">Questions</h2><p>What Records does, and what it does not.</p></div></div>
        <div class="r-faq">
          <details v-for="[q, a] in faqs" :key="q"><summary>{{ q }}<Icon name="chevronDown" :size="18" /></summary><p>{{ a }}</p></details>
        </div>
      </section>

      <section class="r-section">
        <div class="r-cta-band">
          <div>
            <h2>Try it with the demo company first.</h2>
            <p>Create a free account and load <em>Karma Demo Manufacturing</em> — four locations, 28 synthetic employees and planted issues — to see validation and register bundles end to end.</p>
          </div>
          <RLink to="/records/sign-up" class="r-btn r-primary r-lg">Create free account</RLink>
        </div>
      </section>
    </div>
  </div>
</template>

<style>
.r-landing{padding-top:44px}
.r-l-intro{display:flex;justify-content:space-between;align-items:flex-start;gap:24px;margin-bottom:30px}
.r-l-intro h1{font-size:clamp(28px,3vw,36px);max-width:860px;margin-bottom:12px}
.r-l-sub{color:var(--r-text-2);font-size:17px;max-width:720px;margin:0}
.r-l-intro-btn{flex:none}
/* navy hero */
.r-l-hero{display:flex;align-items:center;justify-content:space-between;gap:32px;background:var(--r-navy);border-radius:16px;padding:52px 56px;min-height:380px;color:#fff;position:relative;overflow:hidden}
.r-l-hero::after{content:"";position:absolute;right:-120px;top:-140px;width:420px;height:420px;border-radius:50%;background:radial-gradient(closest-side,rgba(223,87,57,.18),rgba(223,87,57,0));pointer-events:none}
.r-l-hero-copy{max-width:640px;position:relative;z-index:1}
.r-l-hero-eyebrow{font-size:12px;font-weight:700;letter-spacing:.16em;text-transform:uppercase;color:#E9B9A9;margin:0 0 14px}
.r-l-hero h2{color:#fff;font-size:clamp(34px,4.4vw,52px);font-weight:500;line-height:1.1;letter-spacing:-.035em;margin:0 0 18px}
.r-l-hero-sub{color:#C4CBD4;font-size:17.5px;line-height:1.75;margin:0 0 26px;max-width:600px}
.r-l-hero-cta{gap:12px}
.r-l-on-dark{background:#fff;border-color:#fff;color:var(--r-head)}
.r-l-on-dark:hover{background:#EEF1F5;border-color:#EEF1F5}
.r-l-hero .r-btn.r-primary{box-shadow:none}
.r-honest{display:flex;gap:10px;align-items:flex-start;color:#C4CBD4;margin:24px 0 0;max-width:520px}
.r-honest .r-ico{margin-top:2px;color:#E9B9A9}
.r-l-hero-art{flex:none;width:300px;position:relative;z-index:1;margin-right:12px}
/* value cards */
.r-l-values{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px;margin-top:20px}
.r-l-value{background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);padding:24px;box-shadow:var(--r-shadow-2)}
.r-l-value h3{margin:14px 0 6px;font-size:17px}
.r-l-value p{color:var(--r-text-2);font-size:14.5px;margin:0}
.r-l-ico{color:var(--r-head);display:inline-flex}
/* panels */
.r-panel{background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:var(--r-shadow-2);padding:32px}
.r-landing .r-section{margin-top:24px}
.r-l-library{display:grid;grid-template-columns:minmax(0,.9fr) minmax(0,1.1fr);gap:36px;align-items:center;margin-top:24px}
.r-l-library h2{font-size:clamp(22px,2vw,26px);margin-bottom:18px}
.r-l-stats{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px;margin-bottom:14px}
.r-l-stats .r-stat{border:1px solid var(--r-rule);border-radius:12px;padding:14px 16px;background:var(--r-surface)}
.r-l-stats .r-stat strong{font-size:30px}
.r-l-stats .r-stat span{font-size:13px;line-height:1.35}
.r-live-note{margin:0}
.r-l-unavail{display:flex;gap:10px;align-items:flex-start;padding:14px 16px;border:1px solid var(--r-rule);border-radius:12px;background:var(--r-surface);color:var(--r-text-2);margin:0}
.r-l-unavail .r-ico{margin-top:3px}
/* personas */
.r-l-personas{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
.r-l-persona{border:1px solid var(--r-rule);border-radius:14px;padding:24px;display:flex;flex-direction:column;align-items:flex-start;transition:border-color var(--r-dur) var(--r-ease),box-shadow var(--r-dur) var(--r-ease)}
.r-l-persona:hover{border-color:#DCE2EB;box-shadow:var(--r-shadow-2)}
.r-l-persona .r-spread{width:100%}
.r-l-pico{color:#5A6F92;display:inline-flex}
.r-l-persona h3{margin:16px 0 8px;font-size:17px}
.r-l-persona p{color:var(--r-text-2);margin:0 0 18px;flex:1}
.r-l-arrow{gap:8px}
/* workflow */
.r-landing #r-how{outline:none;scroll-margin-top:100px}
.r-steps{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
.r-steps li{border:1px solid var(--r-rule);border-radius:12px;padding:18px 18px 20px;position:relative}
.r-steps li::after{content:"";position:absolute;top:30px;right:-12px;width:12px;height:1px;background:var(--r-rule-strong)}
.r-steps li:last-child::after{display:none}
.r-step-n{display:block;font-size:12px;font-weight:700;letter-spacing:.14em;color:var(--r-orange-ink);margin-bottom:10px}
.r-steps h3{font-size:16.5px;margin:0 0 6px}
.r-steps p{color:var(--r-text-2);font-size:14px;margin:0}
/* tiers */
.r-tiers{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin:0 0 16px}
.r-tier-card{border:1px solid var(--r-rule);border-radius:12px;padding:18px}
.r-tier-card h3{margin:12px 0 6px;font-size:16.5px}
.r-tier-card p{color:var(--r-text-2);font-size:14px;margin:0}
.r-tier-card.first{border-color:#CFE5D6;background:#FBFDFB}
/* faq */
.r-faq{border-top:1px solid var(--r-rule)}
.r-faq details{border-bottom:1px solid var(--r-rule)}
.r-faq summary{list-style:none;display:flex;justify-content:space-between;align-items:center;gap:16px;padding:18px 4px;font-weight:600;color:var(--r-head);font-size:16px;min-height:44px}
.r-faq summary::-webkit-details-marker{display:none}
.r-faq summary .r-ico{color:var(--r-text-2);transition:transform var(--r-dur) var(--r-ease)}
.r-faq details[open] summary .r-ico{transform:rotate(180deg)}
.r-faq details p{color:var(--r-text-2);margin:0 4px 18px;max-width:820px}
/* closing band */
.r-cta-band{display:flex;justify-content:space-between;align-items:center;gap:24px;flex-wrap:wrap;background:var(--r-orange-tint);border:1px solid var(--r-orange-line);border-radius:var(--r-radius);padding:30px 32px}
.r-cta-band h2{margin:0 0 6px}
.r-cta-band p{margin:0;color:var(--r-text);max-width:680px}
@media (max-width:1024px){
  .r-l-hero{padding:40px}
  .r-l-hero-art{width:220px}
  .r-l-library{grid-template-columns:minmax(0,1fr)}
  .r-steps,.r-tiers{grid-template-columns:repeat(2,minmax(0,1fr))}
  .r-steps li::after{display:none}
}
@media (max-width:760px){
  .r-landing{padding-top:24px}
  .r-l-intro{flex-direction:column;gap:16px}
  .r-l-sub{font-size:16px}
  .r-l-hero{padding:28px 22px;min-height:0}
  .r-l-hero h2{font-size:34px}
  .r-l-hero-sub{font-size:15.5px}
  .r-l-hero-art{display:none}
  .r-l-hero-cta .r-btn{width:100%}
  .r-l-values,.r-l-personas,.r-steps,.r-tiers{grid-template-columns:minmax(0,1fr)}
  .r-panel{padding:22px 18px}
  .r-l-stats{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}
  .r-cta-band{padding:22px 20px}
}
</style>
