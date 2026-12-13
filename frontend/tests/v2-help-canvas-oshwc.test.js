import {describe, it, expect} from 'vitest';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {JOURNEYS, guideIdFor} from '../src/v2/help/library.js';
import {MENU_HELP} from '../src/v2/help/menus.js';

// H-01 (staging 886d337): the Help Centre did not cover the Register Editor's
// visual canvas or name OSHWC.
const journey = id => JSON.stringify(JOURNEYS.find(j => j.id === id)).toLowerCase();
const read = f => readFileSync(join(__dirname, '..', 'src', 'v2', 'help', f), 'utf8');

describe('Help Centre covers the visual canvas and OSHWC', () => {
  it('explains the visual canvas in the register editor lesson', () => {
    const ed = journey('editor');
    for (const t of ['visual canvas', 'custom positions on', 'use automatic layout', 'reset to automatic layout', 'snap to grid', '5 mm', 'millimetres', 'x, y, w and h', 'drag a block', 'a4, a3 or letter', 'saved by itself'.replace('saved by itself', 'saves by itself')]) {
      expect(ed, t).toContain(t);
    }
  });

  it('explains importing .xlsx, .docx, .html and compact-table .pdf files', () => {
    const ed = journey('editor');
    for (const t of ['.xlsx', '.docx', '.pdf', '.html', 'compact table', 'heading row', 'scanned pdf']) expect(ed, t).toContain(t);
  });

  it('names OSHWC and explains its registers, abstracts and notices', () => {
    const reg = journey('registers'), nt = journey('notices');
    for (const t of ['oshwc', 'occupational safety, health and working conditions code', 'every state and union territory', 'central osh code form', 'reference copy', 'entries are made by hand']) expect(reg, t).toContain(t);
    for (const t of ['oshwc', 'abstract', '11 languages', 'unofficial translation']) expect(nt, t).toContain(t);
  });

  it('adds the canvas and the PDF import to the register editor menu help', () => {
    const t = JSON.stringify(MENU_HELP.GOV01).toLowerCase();
    for (const w of ['visual canvas', 'x, y, w and h', 'snap to grid', 'where each word is printed', 'heading row']) expect(t, w).toContain(w);
  });

  it('routes canvas and OSHWC questions to their lessons', () => {
    expect(guideIdFor('how do I use the visual canvas drag and drop')).toBe('editor');
    expect(guideIdFor('what does snap to grid do')).toBe('editor');
    expect(guideIdFor('can I import a pdf register')).toBe('editor');
    expect(guideIdFor('which OSHWC register applies')).toBe('registers');
    expect(guideIdFor('osh code abstract to display')).toBe('notices');
  });

  it('has the words the staging retest looks for in the help sources', () => {
    const src = read('library.js') + read('menus.js');
    expect(src).toContain('Visual canvas');
    expect(src).toContain('visual canvas');
    expect(src).toContain('OSHWC');
  });

  it('has no raw keys, placeholders, links or script in the new text', () => {
    for (const id of ['editor', 'registers', 'notices']) {
      const t = journey(id);
      for (const bad of ['{{', '}}', 'undefined', '[object', 'lorem', 'todo', 'tbd', 'http://', 'https://', 'help.', '<script']) expect(t, id + ': ' + bad).not.toContain(bad);
    }
  });
});
