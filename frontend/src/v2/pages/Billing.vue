<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import AdminTabs from '../components/admin/AdminTabs.vue'; // phase 2 E: billing area tabs
import {BILLING_TABS} from '../admin-nav.js';
import {api, asList, session, refreshMe, newIdempotencyKey} from '../api.js';
import {route} from '../router.js';
import {currentTier} from '../store.js';
import {usePlans} from '../plans.js';
import {money, dateLabel, TIER_LABEL, TIER_SHORT, tierRank} from '../constants.js';

const {plans, error: plansError, loading, load} = usePlans();
const orders = ref([]);
const ordersError = ref(null);
const planId = ref(typeof route.query.plan === 'string' ? route.query.plan : '');
const months = ref(1);
const busy = ref(false);
const error = ref(null);
const result = ref(null);
// One key per purchase attempt: reused if the same attempt is retried after a
// network failure, replaced once it succeeds or the selection changes.
const attemptKey = ref(newIdempotencyKey());
watch([planId, months], () => { attemptKey.value = newIdempotencyKey(); result.value = null; error.value = null; });

async function loadOrders() {
  try { orders.value = asList(await api('/orders'), 'orders'); ordersError.value = null; } catch (e) { ordersError.value = e; }
}
onMounted(async () => {
  await Promise.all([load(), loadOrders(), refreshMe().catch(() => {})]);
  if (!plans.value.some(p => p.id === planId.value)) planId.value = plans.value.find(p => Number(p.price_inr_month) > 0)?.id || '';
  loadQuote();
});
const plan = computed(() => plans.value.find(p => p.id === planId.value));
const paid = computed(() => plans.value.filter(p => Number(p.price_inr_month) > 0));
// The total shown is the server's quote (POST /checkout/quote), priced by the
// same function as the order: billable headcount × unit price × months + GST.
const quote = ref(null);
const quoteError = ref(null);
const quoting = ref(false);
let quoteSeq = 0;
async function loadQuote() {
  const my = ++quoteSeq;
  quote.value = null; quoteError.value = null;
  if (!plan.value) return;
  quoting.value = true;
  try { const r = await api('/checkout/quote', {method: 'POST', body: {plan_id: plan.value.id, tier: plan.value.tier, months: months.value}}); if (my === quoteSeq) quote.value = r.quote; }
  catch (e) { if (my === quoteSeq) quoteError.value = e; }
  finally { if (my === quoteSeq) quoting.value = false; }
}
watch([planId, months], loadQuote);
const sub = computed(() => session.subscription);
const ent = computed(() => [...(sub.value?.entitlements || [])].sort((a, b) => String(b.valid_until).localeCompare(String(a.valid_until)))[0]);

async function checkout() {
  if (!plan.value || busy.value) return;
  busy.value = true; error.value = null; result.value = null;
  try {
    result.value = await api('/checkout', {method: 'POST', headers: {'Idempotency-Key': attemptKey.value}, body: {plan_id: plan.value.id, tier: plan.value.tier, months: months.value}});
    attemptKey.value = newIdempotencyKey();
    await Promise.all([refreshMe().catch(() => {}), loadOrders()]);
  } catch (e) {
    error.value = e;
    if (e.status && e.status !== 0 && e.status < 500) attemptKey.value = newIdempotencyKey(); // a definite rejection ends this attempt
  } finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Plans &amp; pricing</p><h1>Plans &amp; pricing</h1><p>Your plan, the plans available, test-mode checkout and order history.</p></div><a href="/records/pricing" class="r-btn r-ghost">Compare all plan features</a></div>
    <div class="r-testmode" role="note"><strong>Test mode – no real payment.</strong> Checkout creates a test order and entitlement only. Prices are illustrative.</div>
    <AdminTabs :tabs="BILLING_TABS" label="Billing areas" />

    <div class="r-bill-grid">
      <section class="r-card" aria-labelledby="r-sub-h">
        <h2 id="r-sub-h">Current subscription</h2>
        <p class="r-plan-now"><span class="r-badge r-accent">{{ TIER_SHORT[currentTier] }}</span> {{ TIER_LABEL[currentTier] }}</p>
        <dl class="r-dl">
          <div><dt>Status</dt><dd>{{ sub?.status === 'active' ? 'Active (test-mode entitlement)' : sub?.status === 'trial' ? 'Trial' : sub?.status || 'Free' }}</dd></div>
          <div v-if="ent"><dt>Entitlement</dt><dd>{{ TIER_SHORT[ent.tier] || ent.tier }} until {{ dateLabel(ent.valid_until) }}<span v-if="ent.order_id" class="r-xs r-muted"> · order {{ ent.order_id }}</span></dd></div>
          <div v-if="sub?.trial_bundles_left !== undefined"><dt>Trial bundle downloads left</dt><dd>{{ sub.trial_bundles_left }}</dd></div>
        </dl>
        <p class="r-small r-muted">Mandatory checks remain free on every plan.</p>
      </section>

      <section class="r-card r-raised" aria-labelledby="r-co-h">
        <h2 id="r-co-h">Change plan <span class="r-badge r-warn">TEST MODE</span></h2>
        <ApiAlert :error="plansError" @dismiss="plansError = null" />
        <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading plans…</p>
        <form v-else @submit.prevent="checkout" class="r-stack">
          <fieldset>
            <legend class="r-label">Plan</legend>
            <div class="r-bill-plans">
              <label v-for="p in paid" :key="p.id" class="r-kind" :class="{sel: planId === p.id}">
                <input type="radio" name="plan" :value="p.id" v-model="planId" />
                <span><strong>{{ p.name }} <span class="r-xs r-muted">· {{ TIER_SHORT[p.tier] }}</span></strong><small>{{ money(p.price_inr_month) }} {{ p.price_basis || '/ month' }}<template v-if="tierRank(p.tier) <= tierRank(currentTier) && p.tier !== 'free'"> · your tier already includes this</template><template v-if="p.includes?.length"><br>{{ p.includes.join(' · ') }}</template></small></span>
              </label>
            </div>
          </fieldset>
          <label class="r-field r-months"><span>Months</span><select v-model.number="months"><option :value="1">1 month</option><option :value="3">3 months</option><option :value="12">12 months</option></select></label>
          <p v-if="quoting && !quote" class="r-small r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Pricing…</p>
          <ApiAlert :error="quoteError" title="The price could not be quoted." @dismiss="quoteError = null" />
          <table v-if="quote" class="r-table r-bill-quote" data-test="plan-quote" aria-label="Price before purchase">
            <tbody>
              <tr><td>{{ quote.plan_name }}: {{ quote.headcount }} employee{{ quote.headcount === 1 ? '' : 's' }} × {{ money(quote.unit_price_inr_employee_month) }} × {{ quote.months }} month{{ quote.months === 1 ? '' : 's' }}</td><td class="r-num">{{ money(quote.subtotal) }}</td></tr>
              <tr><td>{{ quote.gst_label }}</td><td class="r-num">{{ money(quote.gst) }}</td></tr>
              <tr class="r-bill-total r-total"><td>Total</td><td class="r-num"><strong data-test="plan-quote-total">{{ money(quote.amount) }}</strong></td></tr>
            </tbody>
          </table>
          <p v-if="quote" class="r-xs r-muted r-m0">Billed for {{ quote.headcount }} employees: the larger of the employees on your locations and the most in any one dataset. Illustrative prices, test mode.</p>
          <ApiAlert :error="error" title="Test checkout failed." @dismiss="error = null" />
          <div v-if="result" class="r-alert r-ok" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><div>Test order <strong class="r-mono">{{ result.id }}</strong> recorded · {{ money(result.amount) }} · status <strong>{{ result.status }}</strong>. No money was charged.</div></div>
          <button type="submit" class="r-btn r-primary r-lg" :disabled="!plan || !quote || busy">{{ busy ? 'Recording test order…' : quote ? `Confirm test-mode purchase of ${money(quote.amount)}` : 'Confirm test-mode purchase' }}</button>
          <p class="r-xs r-muted">Attempt reference <span class="r-mono">{{ attemptKey.slice(0, 8) }}</span> — retrying after a network error will not create a second order.</p>
        </form>
      </section>
    </div>

    <section class="r-card r-flush r-section" aria-labelledby="r-ord-h">
      <div class="r-card-head"><h2 id="r-ord-h">Orders and invoices <span class="r-badge r-warn">test mode</span></h2></div>
      <ApiAlert :error="ordersError" @dismiss="ordersError = null" />
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Orders">
        <table class="r-table">
          <thead><tr><th scope="col">Order</th><th scope="col">Date</th><th scope="col">Plan</th><th scope="col">Months</th><th scope="col" class="r-num">Amount</th><th scope="col">Status</th></tr></thead>
          <tbody>
            <tr v-for="o in orders" :key="o.id"><td class="r-mono">{{ o.id }}</td><td>{{ dateLabel(o.created_at) }}</td><td>{{ o.plan_id || '—' }}<span v-if="o.tier" class="r-xs r-muted"> · {{ TIER_SHORT[o.tier] || o.tier }}</span></td><td>{{ o.months ?? '—' }}</td><td class="r-num">{{ money(o.amount) }}</td><td><span class="r-badge" :class="o.status === 'paid_test' ? 'r-ok' : ''">{{ o.status === 'paid_test' ? 'Paid (test)' : o.status }}</span></td></tr>
            <tr v-if="!orders.length"><td colspan="6" class="r-empty">No orders yet.</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style>
.r-testmode{border:2px dashed #D9B44A;background:#FFF6D9;color:#5C3D08;border-radius:var(--r-radius);padding:14px 18px;font-size:17px;margin-bottom:18px}
.r-bill-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.4fr);gap:16px;align-items:start}
@media (max-width:900px){.r-bill-grid{grid-template-columns:minmax(0,1fr)}}
.r-plan-now{font-size:18px;font-weight:700;display:flex;gap:10px;align-items:center}
.r-bill-plans{display:grid;gap:10px;margin-top:8px}
.r-months{max-width:220px}
.r-total{font-size:18px;margin:0}
.r-bill-quote td{font-size:14.5px}
.r-bill-total td{border-top:2px solid var(--r-rule-strong)}
</style>
