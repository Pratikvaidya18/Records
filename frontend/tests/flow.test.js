import { mount, flushPromises } from '@vue/test-utils';
import { expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';
const fetchReal = globalThis.fetch;
globalThis.fetch = async (url, opts = {}) => {
  // Adapt jsdom file objects into wire multipart without mocking the backend.
  if (opts.body instanceof FormData) {
    const boundary = 'UIBOUNDARY'; let body = '';
    for (const [key, value] of opts.body.entries()) {
      body += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
      if (value instanceof File) {
        const content = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(value); });
        body += `; filename="${value.name}"\r\nContent-Type: ${value.type}\r\n\r\n${content}\r\n`;
      } else body += `\r\n\r\n${value}\r\n`;
    }
    body += `--${boundary}--\r\n`; opts = { ...opts, body, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
  }
  return fetchReal('http://127.0.0.1:8080' + url, opts);
};
const button = (w, label) => w.findAll('button').find(b => b.text().includes(label));
async function until(check) { await vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 }); }
async function workspaceReady(w) {
  await until(() => {
    expect(w.text()).toContain('Local API connected');
    expect(w.text()).toContain('Recent work');
    expect(button(w, 'Refresh').attributes('disabled')).toBeUndefined();
  });
}
async function inspect(w) {
  await button(w, 'Inspect and map').trigger('click');
  await until(() => expect(button(w, 'Continue to field mapping').attributes('disabled')).toBeUndefined());
  await button(w, 'Continue to field mapping').trigger('click');
  await until(() => expect(w.text()).toContain('Review source mappings'));
}
async function mapSample(w) {
  await w.find('.grain select').setValue('monthly');
  // Explicit INR and scale belong to these named synthetic demo fixtures only.
  for (const [label, key] of [['Employee ID (A)', 'employee_id'], ['Employee Name (B)', 'employee_name'], ['Establishment (C)', 'establishment'], ['Period (D)', 'period'], ['Gross Wages (E)', 'gross_wages'], ['Attendance Days (F)', 'attendance_days'], ['Currency (G)', 'currency'], ['Money Scale (H)', 'money_scale']]) {
    await w.find(`select[aria-label="Map ${label}"]`).setValue(key);
  }
  const keepUnmapped = button(w, 'keep remaining unassigned columns unmapped');
  if (keepUnmapped) await keepUnmapped.trigger('click');
}

test('real API warning flow, acknowledgement, preview, history and hard blocker', async () => {
  const w = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  await workspaceReady(w);
  await button(w, 'New run').trigger('click'); await button(w, 'Continue to source').trigger('click');
  await button(w, 'Load sample').trigger('click'); expect(w.text()).toContain('synthetic-warning.csv');
  await inspect(w);
  let r = await fetchReal('http://127.0.0.1:8080/api/batches?client_id=demo'); const b = (await r.json()).batches[0];
  await mapSample(w);
  await button(w, 'Save mapping').trigger('click');
  await until(() => expect(w.text()).toContain('Review and acknowledge'));
  expect(button(w, 'Continue with').attributes('disabled')).toBeDefined();
  await w.find('input[type="checkbox"]').setValue(true); await button(w, 'Continue with').trigger('click');
  await until(() => expect(w.text()).toContain('Preview ready'));
  expect(w.text()).toMatch(/30,000|30000\.00/); expect(w.text()).toMatch(/58,000|58000\.00/); expect(w.find('a.download-button').attributes('href')).toContain('/export.csv');
  r = await fetchReal('http://127.0.0.1:8080' + w.find('a.download-button').attributes('href')); expect(r.ok).toBe(true); expect(await r.text()).toContain('30000');
  await button(w, 'Back to workspace').trigger('click'); await workspaceReady(w); expect(w.text()).toContain(b.id);
  // Create a separate missing-identity source, preserving that negative test.
  await button(w, 'New run').trigger('click'); await button(w, 'Continue to source').trigger('click'); await button(w, 'Try a blocker').trigger('click'); await inspect(w);
  await button(w, 'Back to workspace').trigger('click'); await workspaceReady(w);
  r = await fetchReal('http://127.0.0.1:8080/api/batches?client_id=demo'); const blocked = (await r.json()).batches.find(x => x.id !== b.id);
  await button(w, 'Refresh').trigger('click'); await workspaceReady(w);
  const row = w.findAll('tbody tr').find(t => t.text().includes(blocked.id)); await row.find('button').trigger('click');
  await until(() => expect(w.text()).toContain('Review source mappings'));
  await mapSample(w); await button(w, 'Save mapping').trigger('click');
  await until(() => expect(w.text()).toContain('MISSING_IDENTITY'));
  expect(button(w, 'Prepare preview').attributes('disabled')).toBeDefined(); expect(w.findAll('.acknowledgement').length).toBe(0);
  w.unmount();
});

test('real API reviewed profiles transfer reordered next-month columns only inside the same client', async () => {
  const w = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); await workspaceReady(w);
  async function newRun(client, period) {
    await button(w, 'New run').trigger('click'); await w.find('input[placeholder="Client ID"]').setValue(client); await w.find('input[type="month"]').setValue(period); await button(w, 'Continue to source').trigger('click');
  }
  await newRun('profile-live', '2026-09'); await button(w, 'Load sample').trigger('click'); await inspect(w); await mapSample(w);
  await button(w, 'Save mapping').trigger('click'); await until(() => expect(w.text()).toContain('Your data checks are ready'));
  await button(w, 'Back to workspace').trigger('click'); await workspaceReady(w);
  // Explicit synthetic INR source declaration, matching the first-month demo fixture.
  const csv = 'Gross Wages,Employee ID,Employee Name,Establishment,Period,Attendance Days,Currency,Money Scale,Review Note\n31000,E001,Asha Rao,Bengaluru,2026-10,26,INR,2,Synthetic next month\n';
  async function addReordered() {
    const input = w.find('input[type="file"]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], 'october-reordered.csv', { type: 'text/csv' })] }); await input.trigger('change'); await inspect(w);
  }
  await newRun('profile-live', '2026-10'); await addReordered(); expect(button(w, 'Use saved mapping v1')).toBeDefined(); expect(w.find('select[aria-label="Map Gross Wages (A)"]').element.value).toBe('');
  await button(w, 'Use saved mapping v1').trigger('click'); expect(w.find('select[aria-label="Map Gross Wages (A)"]').element.value).toBe('gross_wages'); expect(w.find('select[aria-label="Map Employee ID (B)"]').element.value).toBe('employee_id');
  await button(w, 'Save mapping').trigger('click'); await until(() => expect(w.text()).toContain('Your data checks are ready'));
  await button(w, 'Review mappings').trigger('click'); expect(w.text()).toContain('Last committed mapping started from saved mapping v1'); expect(w.text()).toContain('Reviewed mapping saved as v2');
  await button(w, 'Back to workspace').trigger('click'); await workspaceReady(w);
  await newRun('profile-other', '2026-10'); await addReordered(); expect(button(w, 'Use saved mapping')).toBeUndefined(); expect(w.find('select[aria-label="Map Employee ID (B)"]').element.value).toBe(''); w.unmount();
});
