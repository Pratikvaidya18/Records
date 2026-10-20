<script setup>
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import {api, session} from '../api.js';
import {navigate} from '../router.js';
import {money, tierRank, TIER_SHORT} from '../constants.js';
import {usePlans} from '../plans.js';

const TIER_ICON = {free: 'checkCircle', basic: 'shield', premium: 'layers', platinum: 'sparkle'};
const {plans, tiers, error, loading, load, matrix, limitRows} = usePlans();
// Rule counts come from the engine's catalogue; a failure only hides the counts.
const ruleCounts = ref(null);
const ruleCategories = ref([]);
async function loadRuleCounts() {
  try { const c = await api('/validation/rules'); ruleCounts.value = c?.counts?.plan_cumulative || null; ruleCategories.value = c?.categories || []; }
  catch { ruleCounts.value = null; ruleCategories.value = []; }
}
onMounted(() => { load(); loadRuleCounts(); });

function choose(p) {
  const target = session.user ? `/records/workspace/billing?plan=${encodeURIComponent(p.id)}` : `/records/sign-up?plan=${encodeURIComponent(p.id)}`;
  navigate(target);
}
</script>

<template>
  <div class="r-pub-inner r-pricing">
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Pricing</p>
        <h1>Plans by validation depth</h1>
        <p>Mandatory checks are free on every plan. Higher tiers add statutory, deep and restructuring analysis. <strong>Prices are illustrative</strong> and checkout runs in test mode — no real payment is taken.</p>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading plans…</p>

    <div v-if="plans.length" class="r-plan-grid">
      <article v-for="p in plans" :key="p.id" class="r-card r-plan" :class="{feature: p.tier === 'premium'}" :aria-labelledby="'plan-' + p.id">
        <div class="r-spread"><span class="r-plan-ico" aria-hidden="true"><Icon :name="TIER_ICON[p.tier] || 'file'" :size="22" /></span><span class="r-badge" :class="p.tier === 'free' ? 'r-ok' : 'r-accent'">{{ TIER_SHORT[p.tier] || p.tier }} tier</span></div>
        <h2 :id="'plan-' + p.id">{{ p.name }}</h2>
        <p class="r-price"><strong>{{ Number(p.price_inr_month) ? money(p.price_inr_month) : 'Free' }}</strong><span v-if="Number(p.price_inr_month)"> / employee / month</span></p>
        <p class="r-xs r-muted r-basis">{{ p.price_basis || ' ' }}</p>
        <p v-if="ruleCounts?.[p.tier]" class="r-small r-plan-rules" :data-rules="ruleCounts[p.tier]"><strong>{{ ruleCounts[p.tier] }}</strong> validation rules · <RLink to="/records/help/rules">catalogue</RLink></p>
        <ul class="r-includes"><li v-for="i in (p.includes || [])" :key="i">{{ i }}</li></ul>
        <button type="button" class="r-btn" :class="p.tier === 'free' ? '' : 'r-primary'" @click="choose(p)">
          {{ session.user ? (Number(p.price_inr_month) ? 'Choose plan' : 'Use free plan') : (Number(p.price_inr_month) ? 'Sign up and choose' : 'Start free') }}
        </button>
      </article>
    </div>
    <p v-if="plans.length" class="r-xs r-muted">Illustrative prices in Indian rupees, exclusive of taxes. Final commercial terms are agreed separately.</p>

    <section v-if="plans.length && matrix.length" class="r-card r-flush r-section" aria-labelledby="r-matrix">
      <div class="r-card-head"><h2 id="r-matrix">Feature matrix</h2></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Feature matrix, scrolls horizontally">
        <table class="r-table r-matrix">
          <thead><tr><th scope="col">Check or limit</th><th v-for="p in plans" :key="p.id" scope="col" class="r-c">{{ p.name }}</th></tr></thead>
          <tbody>
            <tr v-for="row in matrix" :key="row.tier + row.check">
              <th scope="row"><span class="r-badge r-outline r-xs">{{ TIER_SHORT[row.tier] || row.tier }}</span> {{ row.check }}</th>
              <td v-for="p in plans" :key="p.id" class="r-c">
                <span v-if="tierRank(p.tier) >= tierRank(row.tier)" class="r-yes">✓<span class="r-sr">Included</span></span>
                <span v-else class="r-no">—<span class="r-sr">Not included</span></span>
              </td>
            </tr>
            <tr v-for="c in ruleCategories" :key="'c-' + c.id" class="r-matrix-cat" :data-category="c.id">
              <th scope="row">{{ c.label }} rules</th>
              <td v-for="p in plans" :key="p.id" class="r-c">{{ c.plan_cumulative?.[p.tier] ?? '—' }}</td>
            </tr>
            <tr v-for="row in limitRows" :key="'l-' + row.key">
              <th scope="row">{{ row.label }}</th>
              <td v-for="p in plans" :key="p.id" class="r-c">{{ row.values[p.id] }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <p class="r-small r-muted r-section">Already have an account? <RLink to="/records/sign-in?next=/records/workspace/billing">Sign in to change plan</RLink>.</p>
  </div>
</template>

<style>
.r-pricing{padding-top:44px}
.r-pricing .r-page-head p{max-width:760px}
.r-plan-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:16px;margin-bottom:12px}
.r-plan{display:flex;flex-direction:column;gap:8px;padding:26px 24px;transition:border-color var(--r-dur) var(--r-ease),box-shadow var(--r-dur) var(--r-ease)}
.r-plan:hover{border-color:#DCE2EB}
.r-plan-ico{color:#5A6F92;display:inline-flex}
.r-plan h2{margin:10px 0 0;font-size:19px}
.r-plan.feature{border-color:#DF8F7A;background:#FFFCFA;box-shadow:0 0 0 3px var(--r-orange-tint),var(--r-shadow-2)}
.r-price{margin:4px 0 0;color:var(--r-text-2);font-size:14px}
.r-price strong{font-family:var(--r-font-heading);font-size:32px;font-weight:600;letter-spacing:-.03em;color:var(--r-head);font-variant-numeric:tabular-nums}
.r-basis{min-height:1.4em;margin:0}
.r-includes{font-size:var(--r-fs-sm);color:var(--r-text-2);flex:1;list-style:none;padding:12px 0 0;margin:4px 0 12px;border-top:1px solid var(--r-rule)}
.r-includes li{margin:7px 0;padding-left:24px;position:relative}
.r-includes li::before{content:"";position:absolute;left:2px;top:6px;width:11px;height:6px;border-left:1.8px solid var(--r-ok);border-bottom:1.8px solid var(--r-ok);transform:rotate(-45deg)}
.r-plan .r-btn{width:100%}
.r-matrix th[scope=row]{font-weight:500;color:var(--r-text);white-space:normal;font-size:var(--r-fs-sm);border-top:1px solid var(--r-rule);text-transform:none;letter-spacing:0;background:#fff;position:static}
.r-matrix .r-c{text-align:center}
.r-yes{color:var(--r-ok);font-weight:800}
.r-no{color:#9AA5B3}
</style>
