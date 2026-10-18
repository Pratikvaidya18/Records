// GET /plans (public) shared by Pricing and Billing.
import {ref, computed} from 'vue';
import {api, asList} from './api.js';
import {tierRank} from './constants.js';

const LIMIT_LABELS = {
  locations: 'Locations', employees: 'Employees per dataset', datasets: 'Datasets', bundles_per_month: 'Bundles per month',
  downloads: 'ZIP downloads', users: 'Users', periods: 'Periods per bundle', trial_downloads: 'Trial downloads',
};
const titleCase = k => LIMIT_LABELS[k] || k.replace(/_/g, ' ').replace(/^./, c => c.toUpperCase());
const showLimit = v => v === null || v === undefined || v === '' ? '—' : (v === -1 || v === 'unlimited' ? 'Unlimited' : String(v));

export function usePlans() {
  const plans = ref([]);
  const tiers = ref([]);
  const error = ref(null);
  const loading = ref(false);
  async function load() {
    loading.value = true; error.value = null;
    try {
      const r = await api('/plans');
      plans.value = asList(r, 'plans').slice().sort((a, b) => tierRank(a.tier) - tierRank(b.tier) || Number(a.price_inr_month || 0) - Number(b.price_inr_month || 0));
      tiers.value = Array.isArray(r?.tiers) ? r.tiers : [];
    } catch (e) { error.value = e; }
    finally { loading.value = false; }
  }
  const matrix = computed(() => tiers.value.slice().sort((a, b) => tierRank(a.tier) - tierRank(b.tier))
    .flatMap(t => (t.checks || []).map(check => ({tier: t.tier, check}))));
  const limitRows = computed(() => {
    const keys = [...new Set(plans.value.flatMap(p => Object.keys(p.limits || {})))];
    return keys.map(key => ({key, label: titleCase(key), values: Object.fromEntries(plans.value.map(p => [p.id, showLimit(p.limits?.[key])]))}));
  });
  return {plans, tiers, error, loading, load, matrix, limitRows};
}
