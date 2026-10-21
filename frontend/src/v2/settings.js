// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream K: the environment (RECORDS_ENV), the UAT banner and the public
// effective settings every signed-in screen may read (GET /settings/environment).
import {reactive} from 'vue';
import {api} from './api.js';

export const envSettings = reactive({loaded: false, environment: '', banner: null, public: {}});
let pending = null;

/** Loads once per session; force reloads (after a change on the settings screen). */
export function loadEnvSettings(force = false) {
  if (pending && !force) return pending;
  pending = api('/settings/environment').then(d => {
    Object.assign(envSettings, {loaded: true, environment: d?.environment || '', banner: d?.banner || null, public: d?.public || {}});
    return envSettings;
  }).catch(() => { envSettings.loaded = true; return envSettings; });
  return pending;
}

/** A public setting's effective value, or the fallback until it is known. */
export const publicSetting = (key, fallback) => (envSettings.public && envSettings.public[key] !== undefined && envSettings.public[key] !== null ? envSettings.public[key] : fallback);

export const UPLOAD_DEFAULT_BYTES = 50 * 1024 * 1024;
// workstream U: per-sheet column and row caps and the workbook cell cap (uploads.max_columns / max_rows / max_cells)
export const UPLOAD_DEFAULT_COLUMNS = 512;
export const UPLOAD_DEFAULT_ROWS = 100000;
/** The upload caps in force, read live from the public settings. */
export const uploadLimits = () => ({
  bytes: Number(publicSetting('uploads.max_bytes', UPLOAD_DEFAULT_BYTES)) || UPLOAD_DEFAULT_BYTES,
  columns: Number(publicSetting('uploads.max_columns', UPLOAD_DEFAULT_COLUMNS)) || UPLOAD_DEFAULT_COLUMNS,
  rows: Number(publicSetting('uploads.max_rows', UPLOAD_DEFAULT_ROWS)) || UPLOAD_DEFAULT_ROWS,
});

/** Forgets the loaded values (sign-out and tests). */
export function resetEnvSettings() {
  pending = null;
  Object.assign(envSettings, {loaded: false, environment: '', banner: null, public: {}});
}
