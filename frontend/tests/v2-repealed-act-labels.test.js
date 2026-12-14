// RB-71: ticking a repealed Act for a Labour Code month. The tick-box says the Act
// was repealed and names the Code that replaced it, and the assistant sends the
// Acts it understood (Code acts included) instead of dropping the Code acts.
import {describe, test, expect} from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import {ACTS, ACT_SUCCESSOR, CODES_COMMENCEMENT, OLD_LAW_UNTIL, actTickLabel} from '../src/v2/constants.js';
import {requestFor} from '../src/v2/chat.js';
import {buildBundleRequest} from '../src/v2/store.js';
import {mountAt, settle, apiCalls, btn} from '../src/v2/testing/harness.js';
import {afterEach, vi} from 'vitest';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

describe('repealed Act labels', () => {
  test('an old-law Act says it applies up to 20-11-2025 and names the Code(s) that replaced it', () => {
    expect(CODES_COMMENCEMENT).toBe('21-11-2025');
    expect(OLD_LAW_UNTIL).toBe('20-11-2025');
    expect(actTickLabel('clra')).toBe('Contract Labour (R&A) Act (old law, up to 20-11-2025; from 21-11-2025: OSH & Working Conditions Code, 2020)');
    expect(actTickLabel('er')).toContain('Code on Wages, 2019');
    expect(actTickLabel('bonus')).toContain('Code on Wages, 2019');
    expect(actTickLabel('mb')).toContain('Code on Social Security, 2020');
    expect(actTickLabel('eoc')).toContain('Code on Wages, 2019 and OSH & Working Conditions Code, 2020');
    expect(actTickLabel('eecnv')).toContain('Code on Social Security, 2020');
  });
  test('Acts the Codes do not repeal, and the Codes themselves, keep their plain label', () => {
    for (const c of ['se', 'pt', 'lwf', 'code_wages', 'code_oshwc', 'code_ss', 'code_ir']) expect(actTickLabel(c)).toBe(ACTS[c]);
  });
  test('every successor is a Code the tick-boxes offer', () => {
    for (const [act, codes] of Object.entries(ACT_SUCCESSOR)) {
      expect(ACTS[act], act + ' is tickable').toBeTruthy();
      for (const code of codes) {
        expect(code.startsWith('code_'), act).toBe(true);
        expect(ACTS[code], code).toBeTruthy();
      }
    }
  });
  test('the tick-box mapping equals the backend successorOf (backend/compliance/resolve.go)', () => {
    const go = fs.readFileSync(path.resolve(process.cwd(), '../backend/compliance/resolve.go'), 'utf8');
    const block = go.slice(go.indexOf('successorOf = map[string][]string{'));
    const body = block.slice(0, block.indexOf('\n\t}\n'));
    const parsed = {};
    for (const m of body.matchAll(/"([a-z_]+)":\s*\{([^}]*)\}/g)) parsed[m[1]] = [...m[2].matchAll(/"([a-z_]+)"/g)].map(x => x[1]);
    expect(Object.keys(parsed).length).toBeGreaterThan(15);
    expect(ACT_SUCCESSOR).toEqual(parsed);
  });
  test('Acts the library holds that the tick-boxes used to lack can be ticked', () => {
    for (const a of ['ismw', 'ec', 'iesoa', 'eecnv', 'eoc', 'apprentices', 'clpra', 'common']) expect(ACTS[a], a).toBeTruthy();
    expect(actTickLabel('apprentices')).toBe(ACTS.apprentices);
    expect(actTickLabel('clpra')).toBe(ACTS.clpra);
  });
});

describe('assistant request keeps Code acts', () => {
  const ds = {id: 'ds1', periods: ['2026-10']};
  const e = acts => ({period: {months: ['2026-10']}, acts, locationIds: ['l1'], allLocations: false, zones: [], inspection: ''});
  test('old and Code acts are both sent', () => {
    const {req} = requestFor(e(['clra', 'code_wages']), ds);
    expect(req.act_codes).toEqual(['clra', 'code_wages']);
    expect(req.period_from).toBe('2026-10');
  });
  test('only a Code act is still sent', () => {
    expect(requestFor(e(['code_oshwc']), ds).req.act_codes).toEqual(['code_oshwc']);
  });
  test('an inspection preset sends no acts', () => {
    expect(requestFor({...e(['clra']), inspection: 'labour'}, ds).req.act_codes).toBeUndefined();
  });
});

test('builder request carries the ticked old Acts unchanged (the backend maps them to the Code)', () => {
  const r = buildBundleRequest({datasetId: 'd', from: '2026-10', to: '2026-10', acts: ['clra', 'er', 'mb', 'bonus'], locationIds: ['l1']});
  expect(r.act_codes).toEqual(['clra', 'er', 'mb', 'bonus']);
});

test('Forms step: the Contract Labour tick-box says it was repealed and ticking it still posts clra', async () => {
  const {w, mock} = await mountAt('/app/bundles');
  const label = w.find('input[type=checkbox][value=clra]').element.closest('label').textContent;
  expect(label).toContain('old law, up to 20-11-2025');
  expect(label).toContain('OSH & Working Conditions Code, 2020');
  expect(w.find('input[type=checkbox][value=code_wages]').element.closest('label').textContent.trim()).toBe('Code on Wages, 2019');
  await w.find('input[type=checkbox][value=clra]').setValue(true);
  await btn(w, 'Check applicability').trigger('click');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/applicability')[0].body).act_codes).toEqual(['clra']);
});
