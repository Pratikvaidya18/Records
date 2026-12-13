import {describe, it, expect} from 'vitest';
import {readdirSync, readFileSync, statSync} from 'node:fs';
import {join} from 'node:path';
import {JOURNEYS, MANUALS, guideIdFor, journeyForScreen} from '../src/v2/help/library.js';
import {MENU_HELP} from '../src/v2/help/menus.js';

const HELP_DIR = join(__dirname, '..', 'src', 'v2', 'help');
function filesIn(dir) {
  return readdirSync(dir).flatMap(n => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? filesIn(p) : [p];
  });
}
const helpFiles = filesIn(HELP_DIR);
const all = JSON.stringify({JOURNEYS, MANUALS, MENU_HELP}).toLowerCase();
const journey = id => JSON.stringify(JOURNEYS.find(j => j.id === id)).toLowerCase();

describe('in-app help is written for end users', () => {
  it('has no staging, GitHub, commit, branch or deploy jargon anywhere in src/v2/help', () => {
    expect(helpFiles.length).toBeGreaterThan(0);
    const banned = [
      /\bstaging\b/i, /github/i, /\bcommits?\b/i, /\bbranch(es)?\b/i, /\bdeploy(ed|ment)?\b/i,
      /\bpull request\b/i, /\bworktree\b/i, /\bTODO\b/, /\bFIXME\b/, /\bendpoint\b/i,
    ];
    // A commit hash: 7 to 40 hex characters that contain at least one digit and one letter a-f.
    const hash = /\b(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{7,40}\b/i;
    const hits = [];
    for (const f of helpFiles) {
      const text = readFileSync(f, 'utf8');
      for (const re of [...banned, hash]) {
        const m = text.match(re);
        if (m) hits.push(f + ': ' + m[0]);
      }
    }
    expect(hits).toEqual([]);
  });

  it('keeps every existing journey id, so contextual links keep working', () => {
    const ids = JOURNEYS.map(j => j.id);
    for (const id of ['start', 'locations', 'engagement', 'upload', 'checks', 'registers', 'returns', 'notices', 'inspection', 'access', 'editor', 'approvals', 'billing']) {
      expect(ids).toContain(id);
    }
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('covers the key end-user topics', () => {
    for (const t of ['appropriate government', 'mapping', 'validation', 'billing', 'invoice', 'mis', 'smera', 'dpdp']) {
      expect(all, t).toContain(t);
    }
  });

  it('routes each key topic to a lesson that explains it', () => {
    const routes = {
      'what is the appropriate government for my factory': ['locations', 'appropriate government'],
      'how do I map my columns': ['upload', 'mapping'],
      'what do the validation findings mean': ['checks', 'errors versus warnings'],
      'where is my invoice': ['billing', 'invoices and gst'],
      'billing query': ['billing', 'billing quer'],
      'show me the MIS dashboard': ['reports', 'mis'],
      'how do I ask SMERA a question': ['start', 'smera'],
      'DPDP retention policy': ['privacy', 'retention'],
    };
    for (const [q, [id, word]] of Object.entries(routes)) {
      expect(guideIdFor(q), q).toBe(id);
      expect(journey(id), id).toContain(word);
    }
  });

  it('gives step-by-step guides for Appropriate Government, mapping, validations and the editor', () => {
    const loc = journey('locations');
    for (const t of ['central sphere', 'state sphere', 'override policy', 'establishment type', 'bocw', 'clra']) expect(loc).toContain(t);
    const up = journey('upload');
    for (const t of ['location matching', 'wage row', 'template', 'synonym']) expect(up).toContain(t);
    const ck = journey('checks');
    for (const t of ['warning', 'print even if a statutory check failed', 're-run']) expect(ck).toContain(t);
    const ed = journey('editor');
    for (const t of ['start blank', 'xlsx', 'html table', '10 indian regional languages', 'odia', 'render preview', 'download the full pdf', 'draft history']) expect(ed).toContain(t);
  });

  it('explains SMERA packs and modes, and DPDP retention, sweep and role access', () => {
    const st = journey('start');
    for (const t of ['knowledge packs', 'rule-based', 'hybrid']) expect(st).toContain(t);
    const pv = journey('privacy');
    for (const t of ['retention', 'daily sweep', 'legal hold', 'anonymise', 'security right']) expect(pv).toContain(t);
    expect(journeyForScreen('ADM05')?.id).toBe('privacy');
  });

  it('explains reports, MIS and billing screens in the menu help', () => {
    for (const k of ['CL-INS-01', 'CL-INS-02', 'CL-INS-04', 'CL-BILL-05', 'CL-LOC-03', 'CL-COMP-03']) expect(MENU_HELP[k], k).toBeTruthy();
    expect(MENU_HELP['CL-BILL-05'].title).toContain('Invoices');
  });
});
