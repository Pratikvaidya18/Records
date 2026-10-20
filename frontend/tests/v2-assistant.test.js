// MySpace guided assistant: rule-based intent and entity parsing
// (src/v2/assistant.js). Pure functions; no API, no DOM. Today is fixed at
// 19 Oct 2026 and the workspace is the synthetic demo company.
import {describe, test, expect} from 'vitest';
import {parse, normalise, fuzzyEq, editDistance, parsePeriod, parseDate, isFollowUp, mergeEntities, missingFor, understoodChips, LEXICON} from '../src/v2/assistant.js';

const locations = [
  {id: 'blr', name: 'Bengaluru HQ office', city: 'Bengaluru', state: 'Karnataka', zone: 'South'},
  {id: 'pune', name: 'Pune plant', city: 'Pune', state: 'Maharashtra', zone: 'West'},
  {id: 'chn', name: 'Chennai contractor site', city: 'Chennai', state: 'Tamil Nadu', zone: 'South'},
  {id: 'ggn', name: 'Gurugram sales office', city: 'Gurugram', state: 'Haryana', zone: 'North'},
  {id: 'hyd', name: 'Hyderabad warehouse', city: 'Hyderabad', state: 'Telangana', zone: 'South'},
];
const ctx = {locations, datasetPeriods: ['2025-10', '2025-12', '2026-08', '2026-09'], today: new Date(2026, 9, 19)};
const P = text => parse(text, ctx);

// [phrase, intent, expectations on entities]
const CASES = [
  // returns
  ["What's due this month?", 'returns', {from: '2026-10', to: '2026-10'}],
  ['returns this month', 'returns', {from: '2026-10'}],
  ['any reminders?', 'returns', {}],
  ['What is overdue', 'returns', {}],
  ['pending deadlines for Bangalore', 'returns', {ids: ['blr']}],
  ['PF kab due hai', 'returns', {inspection: 'pf'}],
  ['last quarter returns', 'returns', {from: '2026-07', to: '2026-09'}],
  ['show remittance calendar for Gurgaon next month', 'returns', {ids: ['ggn'], from: '2026-11'}],
  // validation
  ['Check my data', 'validate', {}],
  ['validate September', 'validate', {from: '2026-09'}],
  ['check my data for sep 26', 'validate', {from: '2026-09'}],
  ['valdate my septmber data', 'validate', {from: '2026-09'}],
  ['any errors in the Aug 2026 payroll?', 'validate', {from: '2026-08'}],
  ['data check karo for 2026-09', 'validate', {from: '2026-09'}],
  ['run validation for last month', 'validate', {from: '2026-09'}],
  // prepare
  ['Prepare labour inspection registers for Bengaluru for September 2026', 'prepare', {ids: ['blr'], from: '2026-09', inspection: 'labour'}],
  ['prepare labour inspecton registers for bengalru septmber 2026', 'prepare', {ids: ['blr'], from: '2026-09', inspection: 'labour'}],
  ['sept ka PF pack', 'prepare', {from: '2026-09', inspection: 'pf'}],
  ['PF pack for Gurgaon last month', 'prepare', {ids: ['ggn'], from: '2026-09', inspection: 'pf'}],
  ['ESIC registers for Pune Sep 2026', 'prepare', {ids: ['pune'], inspection: 'esi'}],
  ['ESI pack south zone FY 2025-26', 'prepare', {zones: ['South'], from: '2025-04', to: '2026-03', inspection: 'esi'}],
  ['muster roll for Pune 2026-09', 'prepare', {ids: ['pune'], from: '2026-09', registers: ['attendance']}],
  ['generate wage register for Chennai Q2 FY 2026-27', 'prepare', {ids: ['chn'], from: '2026-07', to: '2026-09', registers: ['wages']}],
  ['payroll register Hyderabad 09/2026', 'prepare', {ids: ['hyd'], from: '2026-09', registers: ['wages']}],
  ['build a factory inspection pack for Pune plant for Aug 2026', 'prepare', {ids: ['pune'], from: '2026-08', inspection: 'factory'}],
  ['jul to sep 2026 PF registers all locations', 'prepare', {all: true, from: '2026-07', to: '2026-09', inspection: 'pf'}],
  ['professional tax registers for Karnataka sep 2026', 'prepare', {ids: ['blr'], inspection: 'pt'}],
  ['welfare fund pack for Chennai', 'prepare', {ids: ['chn'], inspection: 'lwf'}],
  ['which registers apply to Gurugram in Dec 2025', 'prepare', {ids: ['ggn'], from: '2025-12'}],
  ['labour registers banao Bangalore ke liye sept', 'prepare', {ids: ['blr'], inspection: 'labour', from: '2026-09'}],
  // missing
  ["What's missing?", 'missing', {}],
  ['missing information', 'missing', {}],
  ['any gaps in the Bengaluru bundle', 'missing', {ids: ['blr']}],
  ['kya missing hai', 'missing', {}],
  // explainer
  ['What is the PF wage ceiling?', 'explain', {topic: 'pf_ceiling'}],
  ['epf ceiling', 'explain', {topic: 'pf_ceiling'}],
  ['provident fund ceiling', 'explain', {topic: 'pf_ceiling'}],
  ['esic ceiling', 'explain', {topic: 'esi_ceiling'}],
  ['what changed on 17 Sep', 'explain', {date: '2026-09-17'}],
  ['what changed on 17 September 2026?', 'explain', {date: '2026-09-17'}],
  ['labour codes', 'explain', {topic: 'labour_codes', inspection: ''}],
  ['explain the Code on Wages 50% rule', 'explain', {topic: 'labour_codes'}],
  ['which formats apply in November 2025', 'explain', {topic: 'formats', from: '2025-11'}],
  ['minimum wage in Haryana', 'explain', {topic: 'min_wage'}],
  // upload, queue, repository, summary, run start
  ['Upload new data', 'upload', {}],
  ['where is the input template', 'upload', {}],
  ['show the work queue', 'jobs', {}],
  ['recent bundles to download', 'repository', {}],
  ['overview please', 'summary', {}],
  ['start a new run', 'runstart', {}],
  // nothing recognised
  ['asdf qwerty', 'unknown', {}],
  ['may I ask something', 'unknown', {}],
];

describe('intent and entities: ' + CASES.length + ' phrasings', () => {
  test.each(CASES)('%s → %s', (text, intent, x) => {
    const p = P(text);
    expect(p.intent).toBe(intent);
    const e = p.entities;
    if (x.ids) expect(e.locationIds).toEqual(x.ids);
    if (x.all) expect(e.allLocations).toBe(true);
    if (x.zones) expect(e.zones).toEqual(x.zones);
    if (x.from) expect(e.period?.from).toBe(x.from);
    if (x.to) expect(e.period?.to).toBe(x.to);
    if ('inspection' in x) expect(e.inspection).toBe(x.inspection);
    if (x.registers) expect(e.registers).toEqual(x.registers);
    if (x.topic) expect(e.topic).toBe(x.topic);
    if (x.date) expect(e.date).toBe(x.date);
  });
  test('the table has at least 40 phrasings', () => expect(CASES.length).toBeGreaterThanOrEqual(40));
});

describe('normalising and typo tolerance', () => {
  test('case, punctuation and extra spaces', () => {
    expect(normalise("  What's   DUE, this month?!  ")).toBe('what due this month');
    expect(normalise('FY 2025–26')).toBe('fy 2025-26');
  });
  test('edit distance counts a transposition as one edit', () => {
    expect(editDistance('inspcetion', 'inspection')).toBe(1);
    expect(editDistance('bengalru', 'bengaluru')).toBe(1);
  });
  test('short words must match exactly; long words allow 1–2 edits', () => {
    expect(fuzzyEq('pt', 'pf')).toBe(false);
    expect(fuzzyEq('bengalru', 'bengaluru')).toBe(true);
    expect(fuzzyEq('septmber', 'september')).toBe(true);
    expect(fuzzyEq('regsters', 'registers')).toBe(true);
    expect(fuzzyEq('pune', 'pine')).toBe(false);
    expect(fuzzyEq('chennai', 'kerala')).toBe(false);
  });
  test('synonyms: Bangalore and Gurgaon resolve to the real locations', () => {
    expect(P('Bangalore').entities.locationIds).toEqual(['blr']);
    expect(P('Gurgaon').entities.locationIds).toEqual(['ggn']);
  });
});

describe('periods and dates', () => {
  const pp = t => parsePeriod(normalise(t), ctx);
  test('relative months and quarters', () => {
    expect(pp('this month').from).toBe('2026-10');
    expect(pp('last month').from).toBe('2026-09');
    expect(pp('pichle mahine').from).toBe('2026-09');
    expect(pp('last quarter')).toMatchObject({from: '2026-07', to: '2026-09'});
    expect(pp('this quarter')).toMatchObject({from: '2026-10', to: '2026-12'});
  });
  test('financial years expand to April–March months', () => {
    const fy = pp('FY 2025-26');
    expect(fy).toMatchObject({from: '2025-04', to: '2026-03'});
    expect(fy.months).toHaveLength(12);
    expect(pp('fy26')).toMatchObject({from: '2025-04', to: '2026-03'});
  });
  test('a bare month takes its year from the dataset periods', () => {
    expect(pp('december').from).toBe('2025-12');
    expect(pp('sept').from).toBe('2026-09');
  });
  test('two-digit numbers after a month: 20–40 is a year, otherwise a day', () => {
    expect(pp('sep 26').from).toBe('2026-09');
    expect(parseDate(normalise('sep 17'), ctx)).toBe('2026-09-17');
    expect(parseDate(normalise('on 2026-09-17'), ctx)).toBe('2026-09-17');
    expect(parseDate(normalise('17/09/2026'), ctx)).toBe('2026-09-17');
  });
  test('"may" as a word is not a month', () => {
    expect(pp('may I see it')).toBe(null);
    expect(pp('in may 2026').from).toBe('2026-05');
  });
});

describe('several entities at once, follow-ups and what is still missing', () => {
  test('location + period + inspection in one sentence, shown as understood chips', () => {
    const p = P('Prepare labour inspection registers for Bengaluru for September 2026');
    expect(p.understood).toEqual(['Bengaluru', 'Sep 2026', 'Labour inspection']);
  });
  test('prepare without a location asks for one; without a period asks for that first', () => {
    expect(missingFor('prepare', P('sept ka PF pack').entities)).toBe('location');
    expect(missingFor('prepare', P('PF pack for Pune').entities)).toBe('period');
    expect(missingFor('prepare', P('PF pack for Pune sep 2026').entities)).toBe('');
  });
  test('a reply with only a place is a follow-up, merged into the pending request', () => {
    const pending = P('sept ka PF pack');
    const reply = P('Bengaluru');
    expect(isFollowUp(reply)).toBe(true);
    const merged = mergeEntities(pending.entities, reply.entities);
    expect(merged).toMatchObject({inspection: 'pf', locationIds: ['blr']});
    expect(merged.period.from).toBe('2026-09');
    expect(understoodChips('prepare', merged)).toEqual(['Bengaluru', 'Sep 2026', 'PF']);
  });
  test('rules live in one data table: adding a synonym needs no code change', () => {
    expect(P('Mumbai office pack sep 2026').entities.locationIds).toEqual([]);
    LEXICON.places['navi mumbai'] = 'pune'; // a data-only change
    try { expect(P('pf pack navi mumbai sep 2026').entities.locationIds).toEqual(['pune']); }
    finally { delete LEXICON.places['navi mumbai']; }
  });
});

// Release round: asking when a challan is due is a due-date question (returns),
// while filing or paying one opens the challans module prompt.
describe('challan questions', () => {
  test('"pf challan kab hai" asks for the due date', () => {
    expect(parse('pf challan kab hai', ctx).intent).toBe('returns');
    expect(parse('when is the esi challan due', ctx).intent).toBe('returns');
  });
  test('filing or paying a challan is the module prompt', () => {
    expect(parse('file pf challan', ctx).intent).toBe('module_challan');
    expect(parse('pay esi challan', ctx).intent).toBe('module_challan');
  });
});
