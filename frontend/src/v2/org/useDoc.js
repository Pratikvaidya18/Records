// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Load and save one versioned company document (settings, profile,
// policies, wage_structure) for the company in the route.
import {ref, reactive} from 'vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {useUnsaved} from '../workContext.js';
import {resolveEntityId, errorList} from './ui.js';

const PATH = {settings: 'settings', profile: 'profile', policies: 'policies', wage_structure: 'wage-structure'};

export function useDoc(kind, {empty, label}) {
  const st = reactive({loading: true, saving: false, error: null, errs: [], saved: '', meta: null, entity: null, version: 0, fallback: false});
  const form = ref(empty());
  let initial = '';
  useUnsaved('doc-' + kind, label, () => !st.loading && JSON.stringify(form.value) !== initial, () => {});
  async function load() {
    st.loading = true; st.error = null;
    try {
      const r = await resolveEntityId(route.params.organizationId || '');
      st.fallback = Boolean(r.fallback);
      const m = await api(`/entities/${encodeURIComponent(r.id)}/${PATH[kind]}`);
      st.meta = m; st.entity = m.entity; st.version = m.version || 0;
      form.value = {...empty(), ...(m.data || {})};
    } catch (e) { st.error = e; }
    finally { st.loading = false; initial = JSON.stringify(form.value); }
  }
  async function save(body, note = '') {
    st.saving = true; st.errs = []; st.error = null; st.saved = '';
    try {
      const r = await api(`/entities/${encodeURIComponent(st.entity.id)}/${PATH[kind]}`, {method: 'PUT', body: {data: body ?? form.value, version: st.version, note}});
      st.version = r.version; form.value = {...empty(), ...r.data}; initial = JSON.stringify(form.value);
      st.saved = `Saved (version ${r.version}). The change is in the company history.`;
      return r;
    } catch (e) {
      if (e.status === 409) st.error = e; else st.errs = errorList(e);
      return null;
    } finally { st.saving = false; }
  }
  return {st, form, load, save};
}
