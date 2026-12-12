// MySpace guided assistant: deterministic, rule-based language understanding.
// No AI service is involved. parse(text, ctx) turns a sentence into an intent
// and entities (period, locations, zone, inspection, Acts, registers, explainer
// topic, date) using only the LEXICON table below and the caller's real
// workspace lists (locations, dataset periods). Adding a phrase or synonym is
// a data change in LEXICON, not a code change.
//
// Pure module: no API, no Vue, no DOM, so it is unit-tested directly
// (tests/v2-assistant.test.js). chat.js turns a parse into real API calls.
//
// Beyond India: the organisation's MySpace packs (myspace-packs.js, loaded
// from GET /myspace/config) add intent aliases, switch intents off, and add
// knowledge answers. With the default packs (global-core + in-labour) the
// parse is exactly the India behaviour above.
import {aliasTermsFor, intentDisabled, packState, ORG_PACK} from './myspace-packs.js';

// ---------------------------------------------------------------------------
// The rule table
// ---------------------------------------------------------------------------
export const LEXICON = {
  // Each intent scores the sum of the weights of the terms found in the text.
  // Multi-word terms match as consecutive words. Words of 5+ letters tolerate
  // small typos (see fuzzyEq). Highest score wins; ties go to the earlier intent.
  intents: [
    // Direct navigation and explainers that share words with the status intents
    // ("calendar" with returns, "approval" with approvals): listed first and
    // weighted above them so "Open the holiday calendar" and "What is the
    // download approval gate?" are not read as a returns or approvals query.
    {id: 'holiday', terms: {'holiday calendar': 9, 'holiday list': 8, 'holiday calender': 9, holidays: 6, holiday: 6, 'public holidays': 3, 'national holidays': 3, 'festival holidays': 3, chhutti: 4, 'chhutti ki list': 4}},
    {id: 'gate', terms: {'approval gate': 12, 'download gate': 12, 'download approval': 11, 'approval-gated': 12, 'gated download': 11, 'download gated': 11, 'release gate': 11}},
    // phase 2 B: approvals and missing-information requests (chat-review.js)
    {id: 'unanswered', terms: {unanswered: 7, answered: 6, 'not answered': 7, 'no answer': 6, 'not replied': 6, replied: 4, responded: 4}},
    {id: 'approve', terms: {approve: 6, 'sign off': 5, signoff: 4}},
    {id: 'approvals', terms: {approvals: 6, approval: 4, 'pending approvals': 7, 'approval inbox': 7, 'awaiting review': 6}},
    {id: 'missing', terms: {missing: 4, gaps: 3, gap: 3, blank: 2, blanks: 2, incomplete: 2, 'missing information': 5, 'missing facts': 5, 'missing data': 5, 'kya missing': 2}},
    {id: 'explain', terms: {ceiling: 4, ceilings: 4, changed: 3, change: 2, changes: 2, 'labour codes': 5, 'labour code': 5, 'code on wages': 4, 'wage code': 4, regime: 4, 'which formats': 5, 'formats apply': 5, formats: 2, rate: 2, rates: 2, threshold: 3, limit: 2, slab: 3, slabs: 3, 'minimum wage': 4, 'min wage': 4, effective: 2, explain: 3, meaning: 2, commencement: 3, overtime: 3, 'what is': 1}},
    {id: 'validate', terms: {validate: 5, validation: 5, verify: 3, check: 2, checks: 2, errors: 3, error: 2, findings: 3, anomalies: 3, anomaly: 3, mistakes: 3, 'check my data': 6, 'data check': 6, 'data ok': 4, 'data correct': 4, reconcile: 2, sahi: 2, galti: 3}},
    {id: 'prepare', terms: {prepare: 3, generate: 4, build: 3, make: 2, create: 2, register: 2, registers: 2, pack: 3, packs: 3, bundle: 3, inspection: 2, forms: 1, 'muster roll': 2, 'wage register': 2, 'payroll register': 2, 'attendance register': 2, applicability: 3, 'which registers': 4, 'what applies': 3, banao: 3, bana: 2, taiyar: 3}},
    {id: 'returns', terms: {due: 3, deadline: 3, deadlines: 3, pending: 2, overdue: 3, return: 2, returns: 3, reminder: 3, reminders: 3, filing: 2, challan: 2, remittance: 2, calendar: 2, obligation: 3, obligations: 3, 'due dates': 4, kab: 1}},
    {id: 'upload', terms: {upload: 5, template: 4, import: 3, 'new data': 5, spreadsheet: 2, excel: 3, xlsx: 3, 'connect source': 4, 'add data': 4}},
    {id: 'jobs', terms: {queue: 4, jobs: 4, job: 3, processing: 3, running: 2, progress: 2, 'work queue': 6, generating: 2}},
    {id: 'repository', terms: {repository: 5, documents: 3, downloads: 3, download: 2, evidence: 2, zip: 2, 'past bundles': 4, 'recent bundles': 4, bundles: 2}},
    {id: 'summary', terms: {overview: 4, summary: 4, status: 2, 'where do i stand': 5, dashboard: 3, hello: 1, hi: 1, hey: 1, namaste: 1, 'good morning': 1}},
    // phase 2 C: managed service (Karma)
    {id: 'karma_status', terms: {'service requests': 8, 'service request': 7, 'my requests': 6, 'request status': 6, 'karma requests': 7, 'karma request': 6, 'status of my requests': 8}},
    {id: 'karma_help', terms: {karma: 4, 'help from karma': 9, 'ask karma': 8, 'karma advisor': 8, 'karma team': 6, 'request help': 7, 'managed service': 6, 'expert help': 5, 'need help': 4, 'madad': 3}},
    {id: 'portal', terms: {'how do i': 8, 'how to': 7, 'show me how': 8, 'user manual': 9, manual: 6, tutorial: 7, 'guided journey': 8, 'what documents': 8, 'which documents': 8, 'documents do i': 8, 'what details': 8, 'details do i': 7, 'what do i need': 7, portal: 6, onboarding: 6, 'column mapping': 8, synonym: 6, synonyms: 6, 'download centre': 8, 'download center': 8, 'notice to display': 8, 'abstracts to display': 8, 'establishment type': 7, 'appropriate government': 7, 'what can i do': 6, 'guide me': 7, 'help page': 6}},
    {id: 'runstart', terms: {'new run': 6, 'start a run': 6, 'run details': 6, 'new register run': 7, 'guided run': 6}},
  ],
  // Words removed before matching (English filler and light Hinglish).
  stopwords: ['the', 'a', 'an', 'my', 'me', 'please', 'pls', 'can', 'you', 'could', 'would', 'show', 'tell', 'give', 'i', 'we', 'our', 'us', 'is', 'are', 'be',
    'ka', 'ki', 'ke', 'ko', 'kya', 'hai', 'hain', 'batao', 'bataiye', 'karo', 'kar', 'do', 'dikhao', 'mujhe', 'zara', 'jee', 'ji', 'wala', 'wali'],
  // Place synonyms: the left side is rewritten to the right before matching.
  places: {bangalore: 'bengaluru', bengalooru: 'bengaluru', blr: 'bengaluru', gurgaon: 'gurugram', ggn: 'gurugram', bombay: 'mumbai', madras: 'chennai',
    poona: 'pune', calcutta: 'kolkata', hyd: 'hyderabad', mysore: 'mysuru', 'new delhi': 'delhi', ncr: 'delhi'},
  // Generic words in location names that never identify a location alone.
  genericPlaceWords: ['office', 'plant', 'site', 'hq', 'head', 'sales', 'contractor', 'warehouse', 'branch', 'unit', 'factory', 'demo', 'synthetic', 'the', 'and', 'of', 'main'],
  inspections: [
    {value: 'labour', label: 'Labour inspection', terms: ['labour', 'labor', 'labour inspection', 'shops and establishments', 'shop and establishment', 's&e', 'se act', 'shops act']},
    {value: 'pf', label: 'PF', terms: ['pf', 'epf', 'epfo', 'provident fund', 'provident']},
    {value: 'esi', label: 'ESI', terms: ['esi', 'esic', 'state insurance']},
    {value: 'pt', label: 'PT', terms: ['pt', 'professional tax', 'prof tax']},
    {value: 'lwf', label: 'LWF', terms: ['lwf', 'welfare fund', 'labour welfare fund', 'labour welfare']},
    {value: 'factory', label: 'Factory', terms: ['factory', 'factories', 'factories act']},
    {value: 'bocw', label: 'BOCW', terms: ['bocw', 'construction workers', 'building and other construction']},
  ],
  acts: [
    {code: 'code_wages', label: 'Code on Wages', terms: ['code on wages', 'wage code', 'wages code']},
    {code: 'code_ss', label: 'Code on Social Security', terms: ['code on social security', 'social security code']},
    {code: 'code_oshwc', label: 'OSH Code', terms: ['osh code', 'oshwc', 'occupational safety']},
    {code: 'code_ir', label: 'IR Code', terms: ['industrial relations code', 'ir code']},
    {code: 'clra', label: 'Contract Labour Act', terms: ['clra', 'contract labour', 'contract labor']},
    {code: 'mw', label: 'Minimum Wages Act', terms: ['minimum wages act']},
    {code: 'pow', label: 'Payment of Wages Act', terms: ['payment of wages']},
    {code: 'mb', label: 'Maternity Benefit Act', terms: ['maternity', 'maternity benefit']},
    {code: 'bonus', label: 'Payment of Bonus Act', terms: ['bonus']},
    {code: 'pg', label: 'Payment of Gratuity Act', terms: ['gratuity']},
  ],
  registers: [
    {id: 'attendance', label: 'Attendance register (muster roll)', terms: ['muster roll', 'muster', 'attendance register', 'attendance']},
    {id: 'wages', label: 'Wage register', terms: ['wage register', 'wages register', 'payroll register', 'salary register', 'register of wages']},
    {id: 'leave', label: 'Leave register', terms: ['leave register', 'leave with wages']},
  ],
  // Explainer topics: parameter keys (GET /parameters) and whether the
  // regime (GET /regime) is part of the answer.
  topics: [
    {id: 'pf_ceiling', label: 'EPF wage ceiling', keys: ['epf.wage_ceiling'], history: true, terms: ['pf ceiling', 'epf ceiling', 'pf wage ceiling', 'epf wage ceiling', 'pf limit', 'pf wage limit', 'provident fund ceiling', 'wage ceiling pf']},
    {id: 'esi_ceiling', label: 'ESI wage ceiling', keys: ['esi.wage_ceiling'], history: true, terms: ['esi ceiling', 'esic ceiling', 'esi wage ceiling', 'esi limit', 'esi wage limit']},
    {id: 'pf_rates', label: 'EPF contribution rates', keys: ['epf.employee_rate', 'epf.employer_rate', 'epf.eps_rate'], terms: ['pf rate', 'epf rate', 'pf rates', 'pf contribution', 'eps rate']},
    {id: 'esi_rates', label: 'ESI contribution rates', keys: ['esi.employee_rate', 'esi.employer_rate'], terms: ['esi rate', 'esi rates', 'esi contribution']},
    {id: 'labour_codes', label: 'Labour Codes', keys: ['labour_codes.commencement', 'code_rules.final', 'code_wages.exclusion_cap'], regime: true, terms: ['labour codes', 'labour code', 'code on wages', 'new codes', 'wage code', '50 rule', 'fifty percent']},
    {id: 'formats', label: 'Which formats apply', keys: ['labour_codes.commencement'], regime: true, terms: ['which formats', 'formats apply', 'format regime', 'regime', 'pre code', 'post code']},
    {id: 'pt', label: 'Professional tax slabs', prefix: 'pt.slabs', terms: ['professional tax', 'pt slab', 'pt slabs']},
    {id: 'min_wage', label: 'Minimum wages', prefix: 'min_wage.monthly', terms: ['minimum wage', 'min wage', 'minimum wages']},
    {id: 'ot', label: 'Overtime', keys: ['ot.multiplier', 'ot.hours_per_day'], terms: ['overtime', 'ot rate']},
    {id: 'ceilings', label: 'Wage ceilings', keys: ['epf.wage_ceiling', 'esi.wage_ceiling'], history: true, terms: ['ceiling', 'ceilings', 'wage ceiling']},
  ],
  months: {january: 1, jan: 1, february: 2, feb: 2, march: 3, mar: 3, april: 4, apr: 4, may: 5, june: 6, jun: 6, july: 7, jul: 7, august: 8, aug: 8,
    september: 9, sep: 9, sept: 9, october: 10, oct: 10, november: 11, nov: 11, december: 12, dec: 12},
  // Month words that are also everyday words: only a month next to a year or after these words.
  ambiguousMonths: ['may', 'mar', 'jun'],
  monthLead: ['in', 'for', 'of', 'during', 'from', 'to', 'till', 'until', 'on', 'ka', 'ki', 'ke', 'since'],
  relative: {
    'this month': 0, 'current month': 0, 'is mahine': 0, 'iss mahine': 0,
    'last month': -1, 'previous month': -1, 'prev month': -1, 'pichle mahine': -1, 'pichhle mahine': -1, 'pichla mahina': -1,
    'next month': 1, 'agle mahine': 1, 'coming month': 1,
  },
  allLocations: ['all locations', 'every location', 'all sites', 'all establishments', 'sabhi locations', 'all branches', 'everywhere'],
};

// ---------------------------------------------------------------------------
// Text helpers
// ---------------------------------------------------------------------------
/** Lower-case, unify quotes and dashes, drop punctuation (keeps - / & % in tokens), collapse spaces. */
export function normalise(text) {
  return String(text || '')
    .toLowerCase()
    .replace(/[’‘`]/g, "'")
    .replace(/[–—]/g, '-')
    .replace(/(\d)(st|nd|rd|th)\b/g, '$1')
    .replace(/'s\b/g, '')
    .replace(/'(\d{2})\b/g, ' $1')
    .replace(/[^a-z0-9\u0900-\u097f\s\-/&%.]/g, ' ')
    .replace(/(^|\s)[.\-/]+|[.\-/]+(?=\s|$)/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/** Optimal string alignment distance (Levenshtein plus adjacent transpositions), capped. */
export function editDistance(a, b, cap = 3) {
  if (a === b) return 0;
  if (Math.abs(a.length - b.length) > cap) return cap + 1;
  const d = Array.from({length: a.length + 1}, (_, i) => [i, ...Array(b.length).fill(0)]);
  for (let j = 1; j <= b.length; j++) d[0][j] = j;
  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1;
      d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + cost);
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
    }
  }
  return d[a.length][b.length];
}

/** Word equality with typo tolerance: exact under 5 letters, ≤1 edit for 5–7, ≤2 for 8+. Numbers are exact. */
export function fuzzyEq(word, term) {
  if (word === term) return true;
  if (/\d/.test(word) || /\d/.test(term)) return false;
  const n = Math.min(word.length, term.length);
  if (n < 5) return false;
  if (word[0] !== term[0]) return false; // typos rarely change the first letter; avoids drift
  return editDistance(word, term, 2) <= (n >= 8 ? 2 : 1);
}

const words = s => s.split(' ').filter(Boolean);

/** Index of the first occurrence of phrase (array of words) in tokens, or -1. */
function findPhrase(tokens, phrase, start = 0) {
  outer: for (let i = start; i <= tokens.length - phrase.length; i++) {
    for (let j = 0; j < phrase.length; j++) if (!fuzzyEq(tokens[i + j], phrase[j])) continue outer;
    return i;
  }
  return -1;
}
const has = (tokens, term) => findPhrase(tokens, words(normalise(term))) >= 0;

// ---------------------------------------------------------------------------
// Periods and dates
// ---------------------------------------------------------------------------
const pad = n => String(n).padStart(2, '0');
export const ym = (y, m) => `${y}-${pad(m)}`;
export function addMonths(period, n) {
  const [y, m] = period.split('-').map(Number);
  const t = y * 12 + (m - 1) + n;
  return ym(Math.floor(t / 12), (t % 12) + 1);
}
export function monthsBetween(from, to) {
  const out = [];
  for (let p = from; p <= to && out.length < 120; p = addMonths(p, 1)) out.push(p);
  return out;
}
const MONTH_SHORT = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
export const periodText = p => { const [y, m] = String(p).split('-'); return m ? `${MONTH_SHORT[Number(m) - 1]} ${y}` : p; };
function todayParts(today) {
  const t = today instanceof Date ? today : new Date(today || Date.now());
  return {y: t.getFullYear(), m: t.getMonth() + 1, d: t.getDate(), period: ym(t.getFullYear(), t.getMonth() + 1), iso: `${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}`};
}
const fullYear = s => { const n = Number(s); return s.length === 2 ? 2000 + n : n; };
// A two-digit number after a month is a year when it reads as 2020–2040 ("sep 26");
// otherwise it is a day ("sep 17"). Four digits are always a year.
const isTwoDigitYear = s => /^\d{2}$/.test(s) && Number(s) >= 20 && Number(s) <= 40;
function yearAfterMonth(next, after) {
  if (/^(19|20)\d{2}$/.test(next || '')) return Number(next);
  if (isTwoDigitYear(next) && !/^(19|20)\d{2}$/.test(after || '')) return fullYear(next);
  return 0;
}
function dayAfterMonth(next, after) {
  if (!/^\d{1,2}$/.test(next || '') || Number(next) < 1 || Number(next) > 31) return 0;
  if (/^(19|20)\d{2}$/.test(after || '')) return Number(next); // "sep 17 2026"
  return isTwoDigitYear(next) ? 0 : Number(next);
}
const fyQuarter = m => (m >= 4 ? Math.floor((m - 4) / 3) + 1 : 4);
function fyStart(period) { const [y, m] = period.split('-').map(Number); return m >= 4 ? y : y - 1; }
function quarterRange(fy, q) { const startMonth = 4 + (q - 1) * 3; const s = startMonth > 12 ? ym(fy + 1, startMonth - 12) : ym(fy, startMonth); return [s, addMonths(s, 2)]; }

/** Month token → month number, or 0. Typos tolerated for full month names. */
function monthOf(token) {
  if (LEXICON.months[token]) return LEXICON.months[token];
  if (token.length >= 5) for (const [name, n] of Object.entries(LEXICON.months)) if (name.length >= 5 && fuzzyEq(token, name)) return n;
  return 0;
}

/**
 * Periods mentioned in the text. Returns {from, to, months, label, source} or null.
 * datasetPeriods choose the year of a bare month ("sept") when one matches.
 */
export function parsePeriod(norm, {datasetPeriods = [], today} = {}) {
  const now = todayParts(today);
  const tokens = words(norm);
  const range = (from, to, source) => ({from, to, months: monthsBetween(from, to), label: from === to ? periodText(from) : `${periodText(from)} – ${periodText(to)}`, source});
  // relative months
  for (const [phrase, n] of Object.entries(LEXICON.relative)) if (findPhrase(tokens, words(phrase)) >= 0) { const p = addMonths(now.period, n); return range(p, p, 'relative'); }
  // quarters
  if (has(tokens, 'last quarter') || has(tokens, 'previous quarter') || has(tokens, 'pichla quarter')) {
    const curStart = quarterRange(fyStart(now.period), fyQuarter(now.m))[0];
    const s = addMonths(curStart, -3); return range(s, addMonths(s, 2), 'relative');
  }
  if (has(tokens, 'this quarter') || has(tokens, 'current quarter')) { const [s, e] = quarterRange(fyStart(now.period), fyQuarter(now.m)); return range(s, e, 'relative'); }
  // financial year: "fy 2025-26", "fy2025-26", "fy 25-26", "fy26", "financial year 2025-26"
  const fy = /\b(?:fy|financial year)\s?((?:19|20)?\d{2})(?:\s?[-/]\s?((?:19|20)?\d{2}))?\b/.exec(norm);
  const q = /\bq([1-4])\b/.exec(norm);
  if (fy) {
    let start = fullYear(fy[1]);
    if (!fy[2] && fy[1].length === 2) start -= 1; // FY26 = FY 2025-26
    if (q) { const [s, e] = quarterRange(start, Number(q[1])); return range(s, e, 'fy'); }
    return range(ym(start, 4), ym(start + 1, 3), 'fy');
  }
  if (q) { const [s, e] = quarterRange(fyStart(now.period), Number(q[1])); return range(s, e, 'fy'); }
  // ISO and numeric months: 2026-09, 2026/09, 09/2026, 9-2026
  const found = [];
  for (const m of norm.matchAll(/\b((?:19|20)\d{2})[-/](0?[1-9]|1[0-2])\b(?![-/]\d)/g)) found.push({p: ym(Number(m[1]), Number(m[2])), at: m.index});
  for (const m of norm.matchAll(/(?<![-/\d])\b(0?[1-9]|1[0-2])[-/]((?:19|20)\d{2})\b/g)) found.push({p: ym(Number(m[2]), Number(m[1])), at: m.index});
  // month words with optional year: "september 2026", "sep 26", "sept"
  let pos = 0;
  tokens.forEach((t, i) => {
    const at = norm.indexOf(t, pos); pos = at + t.length;
    const mo = monthOf(t);
    if (!mo) return;
    const next = tokens[i + 1] || '', prev = tokens[i - 1] || '';
    const year = yearAfterMonth(next, tokens[i + 2]);
    const dayBefore = /^\d{1,2}$/.test(prev) && Number(prev) <= 31;
    if (LEXICON.ambiguousMonths.includes(t) && !year && !LEXICON.monthLead.includes(prev) && !dayBefore) return;
    found.push({mo, year, at});
  });
  if (!found.length) return null;
  // resolve years: explicit, else carried from a later mention, else dataset/nearest
  const sorted = found.sort((a, b) => a.at - b.at);
  for (let i = sorted.length - 1; i >= 0; i--) {
    const f = sorted[i];
    if (f.p) continue;
    if (!f.year) { const later = sorted.slice(i + 1).find(x => x.year || x.p); if (later) f.year = later.year || Number(later.p.slice(0, 4)); }
    if (!f.year) {
      const ds = [...datasetPeriods].sort().reverse().find(p => Number(p.slice(5)) === f.mo);
      if (ds) f.year = Number(ds.slice(0, 4));
      else { const thisYear = ym(now.y, f.mo); f.year = monthsBetween(now.period, thisYear).length - 1 > 6 ? now.y - 1 : now.y; }
    }
    f.p = ym(f.year, f.mo);
  }
  const ps = sorted.map(f => f.p);
  // "jul to sep" or two months: a range; a later month before an earlier one keeps order
  const from = ps.reduce((a, b) => (a < b ? a : b));
  const to = ps.reduce((a, b) => (a > b ? a : b));
  return range(from, to, 'explicit');
}

/** A calendar date in the text ("17 Sep", "17 September 2026", "2026-09-17", "17/09/2026"), or ''. */
export function parseDate(norm, {today} = {}) {
  const now = todayParts(today);
  let m = /\b((?:19|20)\d{2})-(\d{1,2})-(\d{1,2})\b/.exec(norm);
  if (m) return `${m[1]}-${pad(m[2])}-${pad(m[3])}`;
  m = /\b(\d{1,2})[/-](\d{1,2})[/-]((?:19|20)\d{2})\b/.exec(norm);
  if (m) return `${m[3]}-${pad(m[2])}-${pad(m[1])}`;
  const tokens = words(norm);
  for (let i = 0; i < tokens.length; i++) {
    const mo = monthOf(tokens[i]);
    if (!mo) continue;
    const before = tokens[i - 1] || '';
    let day = /^\d{1,2}$/.test(before) && Number(before) >= 1 && Number(before) <= 31 ? Number(before) : 0;
    let yearAt = i + 1;
    if (!day) { day = dayAfterMonth(tokens[i + 1], tokens[i + 2]); yearAt = i + 2; }
    if (!day) continue;
    let year = yearAfterMonth(tokens[yearAt], tokens[yearAt + 1]) || (/^(19|20)\d{2}$/.test(tokens[yearAt] || '') ? Number(tokens[yearAt]) : 0);
    if (!year) { const iso = `${now.y}-${pad(mo)}-${pad(day)}`; year = iso <= now.iso ? now.y : now.y - 1; }
    return `${year}-${pad(mo)}-${pad(day)}`;
  }
  return '';
}

// ---------------------------------------------------------------------------
// Places
// ---------------------------------------------------------------------------
function rewritePlaces(norm) {
  let out = ` ${norm} `;
  for (const [from, to] of Object.entries(LEXICON.places)) out = out.replace(new RegExp(`(?<=\\s)${from.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?=\\s)`, 'g'), to);
  return out.trim();
}

/** Locations named in the text: by name, distinctive name word, city or state; typos and synonyms tolerated. */
export function parseLocations(norm, locations = []) {
  const tokens = words(norm);
  if (LEXICON.allLocations.some(p => findPhrase(tokens, words(p)) >= 0)) return {all: true, ids: (locations || []).map(l => l.id), matched: ['All locations']};
  const generic = new Set(LEXICON.genericPlaceWords);
  const ids = [], matched = [];
  for (const l of locations || []) {
    const name = normalise(rewritePlaces(normalise(l.name)));
    const keys = new Set();
    keys.add(name);
    if (l.city) keys.add(rewritePlaces(normalise(l.city)));
    for (const w of words(name)) if (!generic.has(w) && w.length >= 4) keys.add(w);
    let hit = [...keys].some(k => k && findPhrase(tokens, words(k)) >= 0);
    let how = hit ? (l.city || l.name) : '';
    if (!hit && l.state && findPhrase(tokens, words(normalise(l.state))) >= 0) { hit = true; how = l.state; }
    if (hit) { ids.push(l.id); if (!matched.includes(how)) matched.push(how); }
  }
  return {all: false, ids, matched};
}

/** Zones named with the word "zone" or "region" ("south zone", "zone: North"). */
export function parseZones(norm, locations = []) {
  const tokens = words(norm);
  if (!tokens.some(t => t === 'zone' || t === 'zones' || t === 'region' || fuzzyEq(t, 'region'))) return [];
  const zones = [...new Set((locations || []).map(l => l.zone).filter(Boolean))];
  return zones.filter(z => findPhrase(tokens, words(normalise(z))) >= 0);
}

// ---------------------------------------------------------------------------
// parse
// ---------------------------------------------------------------------------
function matchList(tokens, list, key) {
  const out = [];
  for (const item of list) if (item.terms.some(t => findPhrase(tokens, words(normalise(t))) >= 0)) out.push(item[key]);
  return out;
}

/** Weight of one pack alias (a configured synonym for a canonical intent). */
export const ALIAS_WEIGHT = 6;
/** Weight of one knowledge keyword phrase. */
export const KNOWLEDGE_WEIGHT = 6;

function scoreIntents(tokens) {
  const scores = {};
  for (const it of LEXICON.intents) {
    let s = 0;
    for (const [term, w] of Object.entries(it.terms)) if (findPhrase(tokens, words(term)) >= 0) s += w;
    for (const term of aliasTermsFor(it.id)) if (findPhrase(tokens, words(normalise(term))) >= 0) s += ALIAS_WEIGHT;
    scores[it.id] = intentDisabled(it.id) ? 0 : s;
  }
  return scores;
}

/**
 * The best knowledge entry from the active packs and the organisation's own
 * entries for these tokens, or null. Org entries win ties, then entries for
 * the organisation's default country.
 */
export function matchKnowledge(tokens) {
  const st = packState();
  if (intentDisabled('knowledge')) return null;
  let best = null;
  for (const k of st.knowledge) {
    const matched = (k.keywords || []).filter(kw => { const ph = words(normalise(kw)); return ph.length && findPhrase(tokens, ph) >= 0; });
    if (!matched.length) continue;
    let score = matched.length * KNOWLEDGE_WEIGHT;
    if (k.pack_id === ORG_PACK) score += 2;
    if (k.country_scope && k.country_scope === st.config.default_country) score += 1;
    if (!best || score > best.score) best = {entry: k, score, matched};
  }
  return best;
}

/**
 * parse(text, ctx) → {
 *   text, norm, intent, scores,
 *   entities: {period, date, locationIds, allLocations, places, zones, inspection, acts, registers, topic},
 *   understood: [labels shown to the user as chips]
 * }
 * ctx: {locations: [{id,name,city,state,zone}], datasetPeriods: ['YYYY-MM'], today: Date}
 */
export function parse(text, ctx = {}) {
  const norm = rewritePlaces(normalise(text));
  const stop = new Set(LEXICON.stopwords);
  const all = words(norm);
  const tokens = all.filter(t => !stop.has(t));
  const scores = scoreIntents(all);
  let intent = 'unknown', best = 0;
  for (const it of LEXICON.intents) if (scores[it.id] > best) { best = scores[it.id]; intent = it.id; }

  const period = parsePeriod(norm, ctx);
  const date = parseDate(norm, ctx);
  const loc = parseLocations(norm, ctx.locations);
  const zones = parseZones(norm, ctx.locations);
  const inspections = matchList(all, LEXICON.inspections, 'value');
  // "labour" inside "labour codes" / "labour welfare" is not a labour inspection
  const inspection = inspections.find(v => v !== 'labour' || !(has(all, 'labour codes') || has(all, 'labour code') || has(all, 'labour welfare'))) || '';
  const acts = matchList(all, LEXICON.acts, 'code');
  const registers = matchList(all, LEXICON.registers, 'id');
  const topics = matchList(all, LEXICON.topics, 'id');
  // the most specific topic wins: the generic "ceilings" only when nothing else matched
  const topic = topics.find(t => t !== 'ceilings') || topics[0] || (inspection === 'pf' && has(all, 'ceiling') ? 'pf_ceiling' : '');

  // A bare inspection or register request ("sept ka PF pack", "muster roll for Pune") is preparation.
  if (intent === 'unknown' && (inspection || registers.length) && (period || loc.ids.length)) intent = 'prepare';
  // Pack knowledge fills gaps: when nothing else matched, or when the only
  // match is a generic explainer with no rules-library topic or date (which
  // would just ask "which rule?"). An entry from any active pack, or the
  // organisation's own, also overrides a built-in intent it outscores: a
  // generic portal word such as "documents" (repository, weight 3) must not
  // beat a phrase the pack itself ships ("employee documents", weight 6; the
  // UAE quick prompt "Which employee documents should we keep in the UAE?",
  // M-04). Ties keep the built-in intent.
  const knowledge = matchKnowledge(all);
  const bareExplain = intent === 'explain' && !topic && !date;
  const useKnowledge = knowledge && (intent === 'unknown' || bareExplain || knowledge.score > best);
  if (useKnowledge) intent = 'knowledge';
  // "what changed on 17 Sep" with no topic is still an explainer
  if (intent === 'explain' && !topic && !date && !period) intent = 'explain';

  const entities = {
    period, date,
    locationIds: loc.ids, allLocations: loc.all, places: loc.matched,
    zones, inspection, acts, registers, topic,
  };
  if (useKnowledge) entities.knowledgeId = knowledge.entry.id;
  return {text: String(text || ''), norm, tokens, intent, scores, entities, understood: understoodChips(intent, entities)};
}

const INSPECTION_LABEL = Object.fromEntries(LEXICON.inspections.map(i => [i.value, i.label]));
const ACT_LABEL = Object.fromEntries(LEXICON.acts.map(a => [a.code, a.label]));
const REGISTER_LABEL = Object.fromEntries(LEXICON.registers.map(r => [r.id, r.label]));
const TOPIC = Object.fromEntries(LEXICON.topics.map(t => [t.id, t]));
export const inspectionLabel = v => INSPECTION_LABEL[v] || v;
export const topicOf = id => TOPIC[id] || null;

/** Labels for what was understood, in a stable order: place · period · inspection · Acts · registers · topic. */
export function understoodChips(intent, e) {
  const out = [];
  if (e.allLocations) out.push('All locations');
  else if (e.places?.length) out.push(...e.places);
  if (e.zones?.length) out.push(e.zones.map(z => `${z} zone`).join(', '));
  if (e.date && intent === 'explain') out.push(dateText(e.date));
  else if (e.period) out.push(e.period.label);
  if (e.inspection && intent !== 'explain') out.push(INSPECTION_LABEL[e.inspection]);
  for (const a of e.acts || []) if (!(intent === 'explain' && e.topic)) out.push(ACT_LABEL[a]);
  for (const r of e.registers || []) out.push(REGISTER_LABEL[r]);
  if (e.topic && intent === 'explain') out.push(TOPIC[e.topic].label);
  return out;
}
export function dateText(iso) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso || '');
  return m ? `${Number(m[3])} ${MONTH_SHORT[Number(m[2]) - 1]} ${m[1]}` : iso;
}

/** True when a parse adds detail but no intent of its own (a reply to a clarifying question). */
export function isFollowUp(p) {
  const e = p.entities;
  return p.intent === 'unknown' && Boolean(e.period || e.locationIds.length || e.allLocations || e.zones.length || e.inspection || e.acts.length);
}

/** Merge a follow-up's entities into a pending parse (the newer value wins when given). */
export function mergeEntities(base, extra) {
  const e = {...base};
  for (const [k, v] of Object.entries(extra || {})) {
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && !v.length) || v === false) continue;
    e[k] = v;
  }
  if (extra?.allLocations) { e.allLocations = true; }
  else if (extra?.locationIds?.length) { e.allLocations = false; }
  return e;
}

/** What still has to be asked before an intent can run: 'period' | 'location' | ''. */
export function missingFor(intent, e) {
  if (intent === 'prepare') {
    if (!e.period) return 'period';
    if (!e.allLocations && !e.locationIds?.length && !e.zones?.length) return 'location';
  }
  if (intent === 'validate' && !e.period) return 'period';
  return '';
}
