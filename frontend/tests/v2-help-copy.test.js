import {describe, it, expect} from 'vitest';
import {JOURNEYS, MANUALS, guideIdFor} from '../src/v2/help/library.js';
import {MENU_HELP} from '../src/v2/help/menus.js';

const all = JSON.stringify({JOURNEYS, MANUALS, MENU_HELP});

describe('in-app help matches the live release (main 80eab87)', () => {
  it('points the Register editor at /records/workspace/builder and never at the retired legacy pages', () => {
    expect(all).toContain('/records/workspace/builder');
    expect(all).not.toContain('/records/app/layout-builder');
    expect(all).not.toContain('/records/app/register-layouts');
  });
  it('explains print languages, typed calculations and draft history in the editor journey', () => {
    const ed = JSON.stringify(JOURNEYS.find(j => j.id === 'editor'));
    for (const t of ['Print language', 'never a zero', 'Draft history', 'Nothing is translated automatically']) expect(ed).toContain(t);
  });
  it('covers the holiday calendar, bulk uploads, security flags and the download gate', () => {
    expect(MENU_HELP['holiday-calendar'].does).toContain('.ics');
    expect(all).toContain('packaged 2026 calendar');
    expect(all).toContain('Onboarding workbook');
    expect(all).toContain('5-day, 6-day or staggered');
    expect(all).toContain('nothing is saved');
    expect(MENU_HELP.ADM05.steps.join(' ')).toContain('HTTPS');
    expect(all).toContain('SameSite');
    expect(all).toContain('awaiting approval');
    expect(all).toContain('Central Form IX layout');
  });
  it('routes the new topics to the right lesson', () => {
    expect(guideIdFor('how do I add a holiday')).toBe('notices');
    expect(guideIdFor('print language')).toBe('editor');
    expect(guideIdFor('why is my download awaiting approval')).toBe('registers');
  });
});
