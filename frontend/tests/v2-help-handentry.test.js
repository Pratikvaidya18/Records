import {describe, it, expect} from 'vitest';
import {JOURNEYS, guideIdFor} from '../src/v2/help/library.js';

// Help Centre explains the Tamil Nadu hand-entry reference copies (fixed rows: Form II 25,
// XVIII-E 13, XVIII-F 13; backend/statutory/hand_entry_rows.go).
const journey = id => JSON.stringify(JOURNEYS.find(j => j.id === id)).toLowerCase();

describe('Help Centre explains the Tamil Nadu hand-entry copies', () => {
  it('names the three forms and their row counts', () => {
    const reg = journey('registers');
    for (const t of ['hand-entry reference copies', 'form ii', 'xviii-e', 'xviii-f', '25 ruled rows', '13 each', 'a4 portrait', 'a4 landscape', 'one page', 'does not fill these forms', 'reference copies, not a filled register']) {
      expect(reg, t).toContain(t);
    }
  });

  it('routes a hand-entry question to the registers lesson', () => {
    expect(guideIdFor('what is a hand-entry copy of a form')).toBe('registers');
  });

  it('has no raw keys, placeholders, links or script in the new text', () => {
    const t = journey('registers');
    for (const bad of ['{{', '}}', 'undefined', '[object', 'lorem', 'todo', 'tbd', 'http://', 'https://', '<script']) expect(t, bad).not.toContain(bad);
  });
});
