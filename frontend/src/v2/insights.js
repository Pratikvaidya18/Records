// Upcoming returns and missing information, shared by MySpace and the right
// rail. Real data only: GET /returns, the latest bundle's items, and the
// latest validation run in this browser session.
import {ref, computed} from 'vue';
import {api, asList} from './api.js';
import {store, refreshBundles, bundleDetail, byNewest} from './store.js';
import {monthOf} from './constants.js';

const OPEN = new Set(['due', 'overdue']);

/** Obligations due this month and next (status due/overdue), soonest first. */
export function useUpcomingReturns() {
  const items = ref([]);
  const total = ref(0);
  const error = ref(null);
  const loaded = ref(false);
  async function load() {
    error.value = null;
    try {
      const r = await api(`/returns?from=${monthOf()}&to=${monthOf(new Date(), 1)}`);
      const all = asList(r, 'items');
      const open = all.filter(i => OPEN.has(i.status)).sort((a, b) => String(a.due_date).localeCompare(String(b.due_date)));
      items.value = open; total.value = all.length;
    } catch (e) { error.value = e; }
    finally { loaded.value = true; }
  }
  const overdue = computed(() => items.value.filter(i => i.status === 'overdue').length);
  return {items, total, overdue, error, loaded, load};
}

/** Missing facts in the latest bundle + the latest validation in this session. */
export function useMissingInfo() {
  const error = ref(null);
  const loaded = ref(false);
  const latestId = computed(() => byNewest(store.bundles)[0]?.id || '');
  // Read through the shared cache so a bundle being polled on Preview updates here too.
  const latest = computed(() => (latestId.value && store.bundleCache[latestId.value]) || null);
  async function load() {
    error.value = null;
    try {
      if (store.bundles === null) await refreshBundles();
      if (latestId.value && !store.bundleCache[latestId.value]) await bundleDetail(latestId.value);
    } catch (e) { error.value = e; }
    finally { loaded.value = true; }
  }
  const missing = computed(() => (latest.value?.items || []).reduce((s, i) => s + (Number(i.missing_count) || 0), 0));
  const validation = computed(() => store.lastValidation);
  return {latestId, latest, missing, validation, error, loaded, load};
}
