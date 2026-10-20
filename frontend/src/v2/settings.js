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

export const UPLOAD_DEFAULT_BYTES = 10 * 1024 * 1024;

/** Forgets the loaded values (sign-out and tests). */
export function resetEnvSettings() {
  pending = null;
  Object.assign(envSettings, {loaded: false, environment: '', banner: null, public: {}});
}
