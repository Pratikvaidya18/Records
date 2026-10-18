// Org-scoped lists shared across app screens. Refreshed explicitly; no
// optimistic writes. Cleared on sign-out.
import {reactive, computed} from 'vue';
import {api, asList, session} from './api.js';
import {tierRank} from './constants.js';

export const store = reactive({
  datasets: null,   // null = not loaded yet
  locations: null,
  datasetsError: '',
  locationsError: '',
});

export async function refreshDatasets() {
  try { store.datasets = asList(await api('/datasets'), 'datasets'); store.datasetsError = ''; }
  catch (e) { store.datasetsError = e.message; if (store.datasets === null) store.datasets = []; throw e; }
  return store.datasets;
}
export async function refreshLocations() {
  try { store.locations = asList(await api('/locations'), 'locations'); store.locationsError = ''; }
  catch (e) { store.locationsError = e.message; if (store.locations === null) store.locations = []; throw e; }
  return store.locations;
}
export function resetStore() { store.datasets = null; store.locations = null; store.datasetsError = ''; store.locationsError = ''; }

export const hasSampleData = computed(() => (store.datasets || []).some(d => d.origin === 'sample'));
export const locationName = id => (store.locations || []).find(l => l.id === id)?.name || id || '—';

/** Subscription tier from /me. Missing or inactive subscription means Free. */
export const currentTier = computed(() => {
  const s = session.subscription;
  if (!s) return 'free';
  if (s.status && !['active', 'trial', 'trialing', 'paid_test'].includes(s.status)) return 'free';
  return s.tier || 'free';
});
export const hasTier = t => tierRank(currentTier.value) >= tierRank(t);
