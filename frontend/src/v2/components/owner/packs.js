// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Pack versions and locks for the repository (GET /packs), loaded once and
// shared by every PackLock in the table.
import {reactive} from 'vue';
import {api} from '../../api.js';
export const packs = reactive({byId: {}, loaded: false});
let pending = null;
export function refreshPacks() {
  pending = api('/packs').then(r => { packs.byId = Object.fromEntries((r.items || []).map(p => [p.bundle_id, p])); packs.loaded = true; }).catch(() => { packs.loaded = true; }).finally(() => { pending = null; });
  return pending;
}
export function ensurePacks() { return packs.loaded ? Promise.resolve() : (pending || refreshPacks()); }
