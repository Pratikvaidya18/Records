// In-memory mock of the Records HTTP API v2 (docs/project/CONTRACTS_V2.md),
// for component tests and local visual review only. Never imported by Root.
// All data is synthetic.

const json = (status, body, headers = {}) => ({status, body, headers});

export function demoLocations() {
  return [
    {id: 'loc-blr', org_id: 'org-1', name: 'Bengaluru HQ office', address: '12 Residency Road', state: 'Karnataka', city: 'Bengaluru', zone: 'South', establishment_types: ['shop', 'commercial'], registrations: {se: 'KA-SE-0001'}},
    {id: 'loc-pune', org_id: 'org-1', name: 'Pune plant', address: 'MIDC Bhosari', state: 'Maharashtra', city: 'Pune', zone: 'West', establishment_types: ['factory'], registrations: {factory_licence: 'MH-F-77'}},
    {id: 'loc-chn', org_id: 'org-1', name: 'Chennai contractor site', address: 'Guindy', state: 'Tamil Nadu', city: 'Chennai', zone: 'South', establishment_types: ['contractor_site'], principal_employer: 'Karma Demo Manufacturing Pvt Ltd', contractor: 'Sample Facility Services', nature_of_work: 'Housekeeping'},
    {id: 'loc-ggn', org_id: 'org-1', name: 'Gurugram sales office', address: 'Cyber City', state: 'Haryana', city: 'Gurugram', zone: 'North', establishment_types: ['shop', 'commercial']},
  ];
}

export function demoDataset() {
  const employees = [
    {code: 'E001', name: 'Asha Kulkarni', gender: 'F', doj: '2021-04-01', designation: 'Operator', skill_category: 'semi_skilled', engaged_via: 'direct', uan: '100200300401', location_id: 'loc-pune'},
    {code: 'E002', name: 'ರವಿ ಕುಮಾರ್', gender: 'M', doj: '2022-06-15', designation: 'Executive', skill_category: 'skilled', engaged_via: 'direct', uan: '', location_id: 'loc-blr'},
    {code: 'E003', name: 'மீனா ஐயர்', gender: 'F', doj: '2023-01-09', designation: 'Housekeeping', skill_category: 'unskilled', engaged_via: 'contractor', uan: '100200300403', location_id: 'loc-chn'},
    {code: 'E004', name: 'Vikram Sethi', gender: 'M', doj: '2020-11-02', designation: 'Sales manager', skill_category: 'highly_skilled', engaged_via: 'direct', uan: '100200300404', location_id: 'loc-ggn'},
  ];
  const months = [];
  for (const period of ['2025-10', '2025-12', '2026-08', '2026-09']) for (const e of employees) {
    months.push({employee_code: e.code, location_id: e.location_id, period, rate_of_wages: '20000.00', rate_basis: 'monthly', days_payable: '30', days_worked: '26', ot_hours: '', earnings: {basic: '12000.00', da: '2000.00', hra: '6000.00'}, deductions: {pf: '1680.00', pt: '200.00'}, gross: '20000.00', total_deductions: '1880.00', net_paid: '18120.00', payment_date: period + '-28'});
  }
  return {id: 'ds-demo', org_id: 'org-1', name: 'Karma Demo Manufacturing (synthetic)', origin: 'sample', periods: ['2025-10', '2025-12', '2026-08', '2026-09'], employees, months, created_at: '2026-10-01T10:00:00Z'};
}

export function demoPlans() {
  return {
    plans: [
      {id: 'free', name: 'Free', tier: 'free', price_inr_month: 0, price_basis: 'per organisation', includes: ['Mandatory checks', '1 location', 'Blank format previews'], limits: {locations: 1, bundles_per_month: 1}},
      {id: 'basic', name: 'Basic', tier: 'basic', price_inr_month: 2999, price_basis: 'per organisation, up to 5 locations', includes: ['Statutory completeness', 'PF / ESI checks', 'ZIP downloads'], limits: {locations: 5, bundles_per_month: 20}},
      {id: 'premium', name: 'Premium', tier: 'premium', price_inr_month: 7999, price_basis: 'per organisation, up to 25 locations', includes: ['Minimum wage', 'OT, PT, LWF', 'Leave reconciliation'], limits: {locations: 25, bundles_per_month: 100}},
      {id: 'platinum', name: 'Platinum', tier: 'platinum', price_inr_month: 19999, price_basis: 'per organisation', includes: ['Wage Code 50% restructuring', 'Everything in Premium'], limits: {locations: -1, bundles_per_month: -1}},
    ],
    tiers: [
      {tier: 'free', name: 'Free', checks: ['Identity and duplicates', 'Gross / deductions / net arithmetic', 'Attendance within calendar']},
      {tier: 'basic', name: 'Basic', checks: ['Statutory field completeness', 'PF base and contribution', 'ESI eligibility']},
      {tier: 'premium', name: 'Premium', checks: ['Minimum wage (sourced tables)', 'OT at double rate', 'PT and LWF by state']},
      {tier: 'platinum', name: 'Platinum', checks: ['Code on Wages s.2(y) 50% rule']},
    ],
  };
}

export function demoLibrary() {
  const formats = [
    {id: 'clra-karnataka-form-xiii', act: 'Contract Labour (Regulation and Abolition) Act, 1970', act_code: 'clra', state: 'Karnataka', form_code: 'Form XIII', title: 'Register of Workmen Employed by Contractor', rule_ref: 'Rule 75', regime: 'pre_code', kind: 'register', frequency: 'monthly', language: 'en', establishment_types: ['contractor_site'], inspections: ['labour'], status: 'binding_reviewed', source: {path: 'CLRA/Done Format/Karnataka/x.xlsx', origin: 'owner_supplied', type: 'xlsx'}},
    {id: 'se-maharashtra-form-ii', act: 'Maharashtra Shops and Establishments Act, 2017', act_code: 'se', state: 'Maharashtra', form_code: 'Form II', title: 'Muster Roll cum Wage Register', rule_ref: 'Rule 26', regime: 'pre_code', kind: 'register', frequency: 'monthly', language: 'en', establishment_types: ['shop', 'commercial'], inspections: ['labour'], status: 'source_format', source: {path: 'S & E/S & E/Maharashtra/y.xlsx', origin: 'owner_supplied', type: 'xlsx'}},
    {id: 'factories-tamil-nadu-form-25', act: 'Factories Act, 1948', act_code: 'factories', state: 'Tamil Nadu', form_code: 'Form 25', title: 'Muster Roll', rule_ref: 'Rule 103', regime: 'pre_code', kind: 'register', frequency: 'monthly', language: 'en', establishment_types: ['factory'], inspections: ['factory'], status: 'source_format', source: {path: 'Factory Format/z.xlsx', origin: 'owner_supplied', type: 'xlsx'}},
  ];
  return {formats, counts: {by_act: {clra: 120, se: 85, factories: 40}, by_state: {Karnataka: 30, Maharashtra: 28, 'Tamil Nadu': 25, Central: 12}}};
}

export function demoRuleCatalogue() {
  const prov = {source: 'Owner validation rule library', status: 'owner_supplied_unverified'};
  const rules = [
    {id: 'INTE-016', origin: 'owner', family: 'identity_master', exception_bucket: 'Identity/Master', title: 'Duplicate UAN detected', tier: 'free', severity: 'error', flags: {active: true, stop_run: false, register_blocking: true, registers_blocked: ['PF Register']}, legal_ref: 'EPF Scheme 1952 para 36B', provenance: prov, implementation_status: 'implemented'},
    {id: 'MAPP-022', origin: 'owner', family: 'data_quality', exception_bucket: 'Mapping', title: 'Low synonym coverage', tier: 'free', severity: 'error', flags: {active: true}, legal_ref: 'Records ingestion contract', provenance: prov, implementation_status: 'not_checkable', status_reason: 'mapping metadata is not passed to validation'},
    {id: 'DED-002', origin: 'records_extension', family: 'deductions_fines', exception_bucket: 'Deductions', title: 'Fines within 3% of wages', tier: 'basic', severity: 'error', flags: {active: true}, legal_ref: 'Payment of Wages Act 1936 s.8(5)', provenance: {source: 'Payment of Wages Act', status: 'corroborated_secondary'}, implementation_status: 'implemented'},
  ];
  return {version: 'rules.v1', total: rules.length, rules,
    counts: {by_tier: {free: 2, basic: 1, premium: 0, platinum: 0}, plan_cumulative: {free: 2, basic: 3, premium: 3, platinum: 3}, by_origin: {owner: 2, records_extension: 1}},
    families: [{id: 'identity_master', label: 'Identity and employee master', rules: 1}, {id: 'data_quality', label: 'Data quality', rules: 1}, {id: 'deductions_fines', label: 'Deductions and fines', rules: 1}]};
}

export function demoReport(tier = 'free') {
  return {
    tier, regime: 'labour_code', checks_run: 14, checks_passed: 11,
    findings: [
      {id: 'f1', tier: 'free', check: 'arith.gross', rule_id: 'ARITH-001', family: 'arithmetic', legal_ref: 'Payment of Wages Act 1936 s.13A', severity: 'error', blocking: true, employee: 'E004', location_id: 'loc-ggn', period: '2026-09', field: 'gross', observed: '20500.00', expected: '20000.00', message: 'Gross does not equal the sum of earnings.', remedy: 'Correct the gross or the earning components.', rule: {source: 'Records arithmetic rule', status: 'engineering_default'}},
      {id: 'f2', tier: 'free', check: 'identity.uan', rule_id: 'INTE-011', family: 'identity_master', severity: 'warning', blocking: false, employee: 'E002', location_id: 'loc-blr', period: '2026-09', field: 'uan', observed: '', expected: '12-digit UAN', message: 'UAN not supplied.', remedy: 'Add the UAN in the Employees sheet.', rule: {source: 'EPF Scheme 1952 para 36', status: 'official_verified'}},
    ],
    locked_by_tier: {premium: 12, basic: 0},
    unchecked: ['Minimum wage: table not loaded for Haryana'],
    rules: [
      {id: 'ARITH-001', origin: 'records_extension', exception_bucket: 'Payroll', family: 'arithmetic', title: 'Gross = Σ earnings', tier: 'free', status: 'failed', evaluations: 4, passed_evaluations: 3, findings: 1},
      {id: 'INTE-011', origin: 'owner', exception_bucket: 'Identity/Master', family: 'identity_master', title: 'UAN missing or invalid', tier: 'free', status: 'failed', evaluations: 4, passed_evaluations: 3, findings: 1},
      {id: 'MAPP-022', origin: 'owner', exception_bucket: 'Mapping', family: 'data_quality', title: 'Low synonym coverage', tier: 'free', status: 'not_checked', unchecked: ['mapping metadata is not passed to validation']},
    ],
    families: [
      {family: 'arithmetic', label: 'Arithmetic', rules: 1, run: 1, passed: 0, failed: 1, partial: 0, not_checked: 0, not_applicable: 0, locked: 0, findings: 1},
      {family: 'identity_master', label: 'Identity and employee master', rules: 1, run: 1, passed: 0, failed: 1, partial: 0, not_checked: 0, not_applicable: 0, locked: 0, findings: 1},
      {family: 'data_quality', label: 'Data quality', rules: 1, run: 0, passed: 0, failed: 0, partial: 0, not_checked: 1, not_applicable: 0, locked: 0, findings: 0},
    ],
    rule_totals: {family: 'all', label: 'All rules', rules: 3, run: 2, passed: 0, failed: 2, partial: 0, not_checked: 1, not_applicable: 0, locked: 0, findings: 2},
    buckets: [{bucket: 'Identity/Master', rules: 1, failed: 1, findings: 1}, {bucket: 'Payroll', rules: 1, failed: 1, findings: 1}],
    register_blocks: [{rule_id: 'INTE-016', message: 'Duplicate UAN detected', registers: ['PF Register'], location_id: 'loc-blr', period: '2026-09'}],
    parameters: [{key: 'pf.wage_ceiling', value: '25000', effective_from: '2026-09-17', provenance: {source: 'S.O. 5109(E)', status: 'corroborated_secondary'}}],
  };
}

export function demoReturns() {
  const prov = {source: 'EPF Scheme 1952 para 38 (15th of following month)', status: 'official_verified'};
  return {
    items: [
      {id: 'ret-pf-blr-2026-09', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', state: 'Karnataka', obligation: 'PF ECR and remittance', authority: 'EPFO', act_code: 'pf', period: '2026-09', due_date: '2026-10-15', status: 'overdue', computed_status: 'overdue', reference: '', note: '', updated_at: '', provenance: prov},
      {id: 'ret-esi-pune-2026-09', location_id: 'loc-pune', location_name: 'Pune plant', state: 'Maharashtra', obligation: 'ESI contribution', authority: 'ESIC', act_code: 'esi', period: '2026-09', due_date: '2026-10-15', status: 'filed', computed_status: 'overdue', reference: 'ESIC-CH-1', note: '', updated_at: '2026-10-14T10:00:00Z', provenance: {source: 'ESI (General) Regulations reg. 31', status: 'corroborated_secondary'}},
      {id: 'ret-pt-blr-2026-10', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', state: 'Karnataka', obligation: 'Professional tax return', authority: 'Karnataka PT department', act_code: 'pt', period: '2026-10', due_date: '2026-11-20', status: 'due', computed_status: 'due', reference: '', note: '', updated_at: '', provenance: {source: 'Karnataka PT Act s.6', status: 'owner_supplied_unverified', note: 'Due day not yet verified'}},
    ],
    unsupported: [
      {location_id: 'loc-chn', location_name: 'Chennai contractor site', state: 'Tamil Nadu', obligation: 'CLRA half-yearly return (Form XXIV)', reason: 'Contractor returns are not computed in this build.'},
    ],
    note: 'Due dates are computed from the sources shown. Records does not file returns.',
  };
}

/**
 * createMockApi({authed, tier, ...overrides}) → {fetch, calls, state}
 * overrides: {'METHOD /path': (ctx) => {status, body}} take precedence.
 */
export function createMockApi(opts = {}) {
  const state = {
    myspace: opts.myspace || null, // MySpace config (null: defaults)
    myspaceCanEdit: opts.myspaceCanEdit,
    llmAvailable: opts.llmAvailable === true, // GET /myspace/config llm_available
    authed: opts.authed ?? true,
    user: {id: 'u1', name: 'Priya Rao', email: 'priya@example.test'},
    org: {id: 'org-1', name: 'Rao Textiles', kind: opts.orgKind || 'company'},
    csrf: 'csrf-token-1',
    subscription: opts.subscription ?? {tier: opts.tier || 'free', status: opts.tier && opts.tier !== 'free' ? 'active' : 'trial', trial_bundles_left: 3, entitlements: [], test_mode: true},
    locations: opts.locations ?? demoLocations(),
    datasets: opts.datasets ?? [demoDataset()],
    bundles: opts.bundles ?? [],
    orders: [],
    returns: opts.returns ?? demoReturns(),
    bundlePolls: {},
    chat: opts.chat ?? [],
    seq: 1,
  };
  const calls = [];
  const planQuote = body => {
    const plan = demoPlans().plans.find(p => p.id === body.plan_id);
    if (!plan || !Number(plan.price_inr_month)) return null;
    const hc = Math.max(1, Number(body.headcount) || 0, ...state.datasets.map(d => d.employees.length));
    const sub = Math.round(Number(plan.price_inr_month) * 100) * hc * body.months;
    const gst = Math.round(sub * 18 / 100);
    const rs = p => (p / 100).toFixed(2);
    return {plan_id: plan.id, plan_name: plan.name, tier: plan.tier, months: body.months, headcount: hc, unit_price_inr_employee_month: plan.price_inr_month,
      subtotal: rs(sub), gst_label: 'GST 18% (illustrative — business to confirm)', gst_rate_percent: '18', gst: rs(gst), amount: rs(sub + gst), currency: 'INR'};
  };
  const summary = d => ({id: d.id, name: d.name, origin: d.origin, periods: d.periods, employee_count: d.employees.length, created_at: d.created_at});
  const routes = {
    'POST /auth/register': ({body}) => {
      if (body.email === 'taken@example.test') return json(409, {error: 'Email already registered', code: 'email_taken'});
      if ((body.password || '').length < 10) return json(400, {error: 'Password must be at least 10 characters', code: 'weak_password'});
      state.authed = true; state.user = {id: 'u2', name: body.name, email: body.email}; state.org = {id: 'org-2', name: body.org_name, kind: body.org_kind}; state.csrf = 'csrf-new';
      return json(201, {user: state.user, org: state.org, csrf: state.csrf});
    },
    'POST /auth/login': ({body}) => body.password === 'correct-horse'
      ? (state.authed = true, json(200, {user: state.user, org: state.org, csrf: state.csrf}))
      : json(401, {error: 'invalid credentials', code: 'unauthorized'}),
    'POST /auth/logout': () => { state.authed = false; return json(204, null); },
    'GET /me': () => json(200, {user: state.user, org: state.org, csrf: state.csrf, subscription: state.subscription, ...(opts.me || {})}),
    'GET /plans': () => json(200, demoPlans()),
    'GET /validation/rules': () => json(200, demoRuleCatalogue()),
    'GET /locations': ({query}) => { // phase 2 A: paged, filtered and searched like the server (location_list.go)
      if (!['limit', 'after', 'q', 'state', 'type', 'entity_id', 'zone', 'ids', 'fields'].some(k => k in query)) return json(200, state.locations);
      const q = (query.q || '').toLowerCase(), ids = query.ids ? query.ids.split(',') : null;
      const m = state.locations.filter(l => (!ids || ids.includes(l.id)) && (!query.state || l.state === query.state) && (!query.zone || l.zone === query.zone)
        && (!query.type || (l.establishment_types || []).includes(query.type)) && (!q || [l.name, l.code, l.city, l.pin, l.address].some(v => String(v || '').toLowerCase().includes(q))))
        .sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
      const count = (key, vals) => Object.entries(vals.reduce((o, v) => (v ? (o[v] = (o[v] || 0) + 1, o) : o), {})).map(([value, n]) => ({value, count: n})).sort((a, b) => a.value.localeCompare(b.value));
      const facets = {states: count('state', state.locations.map(l => l.state)), zones: count('zone', state.locations.map(l => l.zone)), types: count('type', state.locations.flatMap(l => l.establishment_types || []))};
      if (query.fields === 'id') return json(200, {ids: m.map(l => l.id), total: m.length, total_in_scope: state.locations.length, facets});
      const limit = Math.min(Number(query.limit) || 100, 500), from = query.after ? m.findIndex(l => l.id === query.after) + 1 : 0;
      const page = m.slice(from, from + limit);
      return json(200, {locations: page, total: m.length, total_in_scope: state.locations.length, facets, next: from + limit < m.length ? page[page.length - 1].id : ''});
    },
    'POST /locations': ({body}) => { const l = {...body, id: 'loc-' + state.seq++, org_id: state.org.id}; state.locations.push(l); return json(201, l); },
    'PUT /locations/:id': ({body, params}) => { const i = state.locations.findIndex(l => l.id === params.id); if (i < 0) return json(404, {error: 'not found', code: 'not_found'}); state.locations[i] = {...body, id: params.id}; return json(200, state.locations[i]); },
    'DELETE /locations/:id': ({params}) => { state.locations = state.locations.filter(l => l.id !== params.id); return json(204, null); },
    'GET /datasets': () => json(200, state.datasets.map(summary)),
    'POST /datasets/sample': () => {
      let d = state.datasets.find(x => x.origin === 'sample');
      if (!d) { d = demoDataset(); state.datasets.push(d); }
      for (const l of demoLocations()) if (!state.locations.some(x => x.id === l.id)) state.locations.push(l);
      return json(201, summary(d));
    },
    'POST /datasets/upload': () => json(422, {errors: [{sheet: 'Employees', row: 7, column: 'DOJ', message: 'Date of joining is not a date'}, {sheet: 'Monthly', row: 12, column: 'Gross', message: 'Not a number'}]}),
    'GET /datasets/:id': ({params}) => { const d = state.datasets.find(x => x.id === params.id); return d ? json(200, d) : json(404, {error: 'not found', code: 'not_found'}); },
    'GET /library': ({query}) => {
      const lib = demoLibrary();
      const f = lib.formats.filter(e => (!query.act_code || e.act_code === query.act_code) && (!query.state || e.state === query.state) && (!query.regime || e.regime === query.regime) && (!query.q || (e.form_code + e.title).toLowerCase().includes(query.q.toLowerCase())));
      return json(200, {formats: f, counts: lib.counts});
    },
    'GET /library/:id': ({params}) => {
      const e = demoLibrary().formats.find(x => x.id === params.id);
      if (!e) return json(404, {error: 'not found', code: 'not_found'});
      return json(200, {...e, title_lines: ['FORM XIII', '[See rule 75]', e.title], header_fields: [{label: 'Name and address of contractor', binding: 'loc.contractor'}, {label: 'Name of principal employer', binding: ''}],
        columns: [{key: 'c01', label: 'Sl. No.', number: '1', binding: 'calc.serial', confidence: 1}, {key: 'c02', label: 'Name and surname of workman', number: '2', binding: 'emp.name', confidence: 1}, {key: 'c03', label: 'Permanent home address of workman', number: '5', binding: '', confidence: 0}]});
    },
    'POST /validations': ({body}) => {
      const rank = ['free', 'basic', 'premium', 'platinum'];
      if (rank.indexOf(body.tier) > rank.indexOf(state.subscription?.tier || 'free')) return json(402, {error: 'upgrade required', code: 'payment_required', required_tier: body.tier});
      return json(200, demoReport(body.tier));
    },
    'POST /restructure': ({body}) => state.subscription?.tier !== 'platinum' ? json(402, {error: 'upgrade required', code: 'payment_required', required_tier: 'platinum'}) : json(200, {
      period: body.period, rule: {source: 'Code on Wages, 2019 s.2(y)', status: 'official_verified'}, summary: {employees: '4', affected: '1'},
      caveats: ['Proposal only; legal review required.'],
      employees: [{employee: 'E004', total_remuneration: '50000.00', wages_as_paid: '20000.00', exclusions: '30000.00', excess_over_50pct: '5000.00', wages_per_code: '25000.00', pf_base_now: '15000.00', pf_base_per_code: '25000.00', employer_pf_delta: '1200.00', proposal: 'Raise basic + DA to 25,000.00'}],
    }),
    'POST /applicability': ({body}) => json(200, {items: [
      {format_id: 'clra-karnataka-form-xiii', location_id: 'loc-chn', period: body.period_from, state: 'applicable', reason: 'Contractor site with CLRA licence'},
      {format_id: 'se-tamil-nadu-form-x', location_id: 'loc-chn', period: body.period_from, state: 'format_not_supplied', reason: 'No Tamil Nadu S&E format in the library'},
      {format_id: 'bonus-central-form-c', location_id: 'loc-blr', period: body.period_from, state: 'insufficient_evidence', reason: 'Bonus eligibility needs annual data'},
    ]}),
    'POST /bundles': ({body}) => { const b = {id: 'b-' + state.seq++, status: 'queued', done: 0, total: 3, items: [], request: body, created_at: new Date().toISOString()}; state.bundles.push(b); return json(202, {id: b.id, status: 'queued', total: 3}); },
    'GET /bundles': () => json(200, state.bundles.map(({items, ...b}) => b)),
    'GET /bundles/:id': ({params}) => {
      const b = state.bundles.find(x => x.id === params.id);
      if (!b) return json(404, {error: 'not found', code: 'not_found'});
      const n = state.bundlePolls[b.id] = (state.bundlePolls[b.id] || 0) + 1;
      if (opts.progressBundles !== false) {
        const steps = opts.bundleSteps || [['queued', 0], ['running', 1], ['running', 2], ['done', 3]];
        const [status, done] = steps[Math.min(n - 1, steps.length - 1)];
        b.status = status; b.done = done;
        b.items = Array.from({length: b.total}, (_, i) => ({format_id: 'clra-karnataka-form-xiii', location_id: 'loc-chn', period: b.request?.period_from || '2026-09', status: i < done ? 'done' : 'queued', pages: i < done ? 2 : 0, missing_count: i === 0 && i < done ? 3 : 0, error: ''}));
      }
      return json(200, b);
    },
    'GET /bundles/:id/download.zip': () => state.subscription?.tier === 'free' ? json(402, {error: 'Downloading needs a paid plan', code: 'payment_required', required_tier: 'basic'}) : json(200, 'ZIP'),
    // Same arithmetic as the server's planCheckoutQuote: billable headcount ×
    // unit price × months + 18% GST, in paise.
    // As handlePaymentConfig (admin_payments.go) answers on a demo server: no
    // gateway configured, test-mode purchases allowed (Billing.vue, 4edc5d8).
    'GET /billing/payments/config': () => json(200, {online: false, test_mode: true, bank_transfer: true, reason: 'Online payment not configured'}),
    'POST /checkout/quote': ({body}) => {
      const q = planQuote(body);
      return q ? json(200, {quote: q, test_mode: true}) : json(422, {error: 'unknown plan', code: 'invalid_plan'});
    },
    'POST /checkout': ({body, headers}) => {
      const key = headers['Idempotency-Key'];
      const prior = state.orders.find(o => o.key === key);
      if (prior) return json(200, prior.public);
      const order = {id: 'ord-' + state.seq++, amount: planQuote(body)?.amount || '0.00', status: 'paid_test', test_mode: true, plan_id: body.plan_id, tier: body.tier, months: body.months, created_at: '2026-10-18T09:00:00Z'};
      state.orders.push({key, public: order});
      state.subscription = {tier: body.tier, status: 'active', trial_bundles_left: 3, test_mode: true, entitlements: [{id: 'ent-' + order.id, tier: body.tier, valid_until: '2027-01-18T00:00:00Z', order_id: order.id, test_mode: true}]};
      return json(201, order);
    },
    'GET /orders': () => json(200, state.orders.map(o => o.public)),
    'GET /returns': ({query}) => {
      const inRange = i => (!query.from || i.period >= query.from) && (!query.to || i.period <= query.to) || (i.due_date && (!query.from || i.due_date.slice(0, 7) >= query.from) && (!query.to || i.due_date.slice(0, 7) <= query.to));
      return json(200, {...state.returns, items: state.returns.items.filter(inRange)});
    },
    'POST /returns/:id/status': ({params, body}) => {
      const i = state.returns.items.find(x => x.id === params.id);
      if (!i) return json(404, {error: 'not found', code: 'not_found'});
      if (!['prepared', 'filed', 'acknowledged', 'due'].includes(body?.status)) return json(400, {error: 'invalid status', code: 'invalid_request'});
      if (body.status === 'acknowledged' && !body.reference) return json(400, {error: 'reference is required', code: 'invalid_request'});
      Object.assign(i, {status: body.status === 'due' ? i.computed_status : body.status, reference: body.reference || '', note: body.note || '', updated_at: '2026-10-18T09:00:00Z'});
      return json(200, i);
    },
    'GET /regime': ({query}) => !/^\d{4}-\d{2}$/.test(query.period || '') ? json(400, {error: 'period must be YYYY-MM', code: 'invalid_period'})
      : json(200, {period: query.period, regime: query.period >= '2025-12' ? 'labour_code' : 'pre_code', commencement: {date: '2025-11-21', provenance: {source: 'S.O. 5319(E)–5322(E), 21 Nov 2025', status: 'corroborated_secondary', note: 'Format regime is per state.'}}}),
    'GET /parameters': ({query}) => json(200, {date: query.date, regime: 'labour_code', resolution: 'date', parameters: [
      {key: 'pf.wage_ceiling', value: '25000', effective_from: '2026-09-17', provenance: {source: 'S.O. 5109(E)', status: 'corroborated_secondary'}},
      {key: 'esi.wage_ceiling', value: '21000', effective_from: '2017-01-01', provenance: {source: 'G.S.R. 1225(E)', status: 'official_verified'}},
    ]}),
    'GET /myspace/conversation': () => json(200, {messages: state.chat.slice(-100), limit: 100}),
    'POST /myspace/messages': ({body}) => {
      if (!['user', 'assistant'].includes(body?.role)) return json(400, {error: 'role must be user or assistant', code: 'bad_role'});
      if (body.card && JSON.stringify(body.card).length > 16384) return json(413, {error: 'card too large', code: 'card_too_large'});
      const m = {id: 'msg-' + state.seq++, role: body.role, source: body.role === 'user' ? (body.source || 'typed') : undefined, text: body.text || '', card: body.card, created_at: '2026-10-19T09:00:00Z'};
      state.chat.push(m);
      return json(201, m);
    },
    'DELETE /myspace/conversation': () => { state.chat = []; return json(204, null); },
    // MySpace packs (myspace_config.go): a small catalogue, default India + global
    'GET /myspace/config': () => json(200, mockMySpaceView(state)),
    'GET /myspace/packs': () => json(200, {packs: MOCK_PACKS}),
    'PUT /myspace/config': ({body}) => {
      const cfg = {...mockMySpaceConfig(state)};
      if (body?.reset) Object.assign(cfg, MOCK_DEFAULT_CONFIG());
      for (const k of ['default_country', 'default_locale', 'assistant_mode', 'provider_name', 'provider_enabled', 'fallback_to_rules', 'custom_prompts', 'disabled_intents']) if (body && k in body) cfg[k] = body[k];
      if (cfg.assistant_mode === 'rule_based') cfg.provider_enabled = false;
      if (body?.enabled_packs) {
        const bad = body.enabled_packs.find(id => !MOCK_PACKS.some(p => p.id === id));
        if (bad) return json(422, {error: 'Unknown pack ' + bad, code: 'validation_failed', fields: {enabled_packs: 'Unknown pack ' + bad}});
        cfg.enabled_packs = ['global-core', ...body.enabled_packs.filter(id => id !== 'global-core')];
      }
      if (body?.custom_knowledge) cfg.custom_knowledge = body.custom_knowledge.map((k, i) => ({...k, id: k.id || 'org-' + (i + 1), country_scope: k.country_scope || 'GLOBAL'}));
      cfg.updated_by = 'priya@example.com';
      state.myspace = cfg;
      return json(200, mockMySpaceView(state));
    },
    // MySpace server resolve (myspace_config.go): rules only by default
    'POST /myspace/resolve': () => json(200, {intent: 'unknown', matched: [], score: 0, provider: 'rules'}),
    'GET /templates/input.xlsx': () => json(200, 'XLSX'),
    ...(opts.routes || {}),
  };

  function resolve(method, path) {
    for (const [key, fn] of Object.entries(routes)) {
      const [m, pattern] = key.split(' ');
      if (m !== method) continue;
      const pp = pattern.split('/'); const parts = path.split('/');
      if (pp.length !== parts.length) continue;
      const params = {}; let ok = true;
      for (let i = 0; i < pp.length; i++) {
        if (pp[i].startsWith(':')) params[pp[i].slice(1)] = decodeURIComponent(parts[i].replace(/\.(pdf|zip)$/, ''));
        else if (pp[i] !== parts[i]) { ok = false; break; }
      }
      if (ok) return {fn, params};
    }
    return null;
  }

  async function handle(method, url, headers = {}, rawBody) {
    const u = new URL(url, 'http://localhost');
    if (!u.pathname.startsWith('/api/v2')) return json(404, {error: 'not found'});
    const path = u.pathname.slice('/api/v2'.length);
    const query = Object.fromEntries(u.searchParams);
    let body = null;
    if (typeof rawBody === 'string') { try { body = JSON.parse(rawBody); } catch { body = null; } }
    const r = resolve(method, path);
    if (!r) return json(404, {error: 'no route ' + method + ' ' + path, code: 'not_found'});
    const isAuthRoute = path.startsWith('/auth/') || path === '/plans' || path === '/validation/rules';
    if (!isAuthRoute && !state.authed && !(opts.publicLibrary && path === '/library')) return json(401, {error: 'unauthorized', code: 'unauthorized'});
    if (method !== 'GET' && !path.startsWith('/auth/') && headers['X-CSRF-Token'] !== state.csrf) return json(403, {error: 'csrf', code: 'csrf'});
    return r.fn({body, query, params: r.params, headers});
  }

  const fetch = async (url, init = {}) => {
    const method = (init.method || 'GET').toUpperCase();
    const headers = init.headers || {};
    calls.push({url, method, headers, body: init.body, credentials: init.credentials});
    const r = await handle(method, url, headers, init.body);
    return {
      ok: r.status >= 200 && r.status < 300, status: r.status,
      headers: {get: k => (r.headers || {})[k.toLowerCase()] || null},
      json: async () => { if (r.body === null) throw new SyntaxError('no body'); return typeof r.body === 'string' ? JSON.parse(JSON.stringify(r.body)) : JSON.parse(JSON.stringify(r.body)); },
      blob: async () => new Blob([typeof r.body === 'string' ? r.body : JSON.stringify(r.body)]),
    };
  };
  return {fetch, calls, state, handle};
}


// ---- MySpace packs (mirrors backend/platform/myspace_config.go, trimmed) ----
export const MOCK_DEFAULT_CONFIG = () => ({enabled_packs: ['global-core', 'in-labour'], default_country: 'IN', default_locale: 'en-IN', assistant_mode: 'rule_based', provider_enabled: false, fallback_to_rules: true, custom_prompts: [], custom_knowledge: [], disabled_intents: []});
export const MOCK_PACKS = [
  {id: 'global-core', country_code: 'GLOBAL', domain: 'general', name: 'Global core', locale: 'en', currency: '', engine: 'core', always_on: true, starter: false, quick_prompts: ['How do I use this portal?'], intent_aliases: {},
    knowledge_entries: [{id: 'gc-legal', keywords: ['legal advice', 'is this advice'], title: 'Is this legal advice?', answer: 'No. MySpace explains what Records holds.', country_scope: 'GLOBAL', pack_id: 'global-core'}]},
  {id: 'in-labour', country_code: 'IN', domain: 'labour_compliance', name: 'India: labour compliance and registers', locale: 'en-IN', currency: 'INR', engine: 'lexicon', starter: false, quick_prompts: ['What is the PF wage ceiling?'], intent_aliases: {}, knowledge_entries: []},
  {id: 'ae-labour', country_code: 'AE', domain: 'labour_compliance', name: 'UAE: employment records (starter)', locale: 'en-AE', currency: 'AED', engine: 'knowledge', starter: true, quick_prompts: ['What is WPS?'],
    intent_aliases: {upload: ['salary sheet']},
    knowledge_entries: [{id: 'ae-wps', keywords: ['wps', 'wage protection'], title: 'Wage Protection System (WPS)', answer: 'In the UAE many private-sector salaries are paid through the Wage Protection System (WPS). Records does not create or submit WPS salary files.', country_scope: 'AE', pack_id: 'ae-labour'}]},
  {id: 'uk-employment', country_code: 'GB', domain: 'hr_ops', name: 'United Kingdom: employment records (starter)', locale: 'en-GB', currency: 'GBP', engine: 'knowledge', starter: true, quick_prompts: ['What is RTI payroll reporting?'], intent_aliases: {},
    knowledge_entries: [{id: 'uk-rti', keywords: ['rti', 'real time information'], title: 'Real Time Information (RTI)', answer: 'UK employers report pay to HMRC through RTI from their payroll software.', country_scope: 'GB', pack_id: 'uk-employment'}]},
];
function mockMySpaceConfig(state) { return state.myspace || MOCK_DEFAULT_CONFIG(); }
export function mockMySpaceView(state) {
  const cfg = mockMySpaceConfig(state);
  const packs = cfg.enabled_packs.map(id => MOCK_PACKS.find(p => p.id === id)).filter(Boolean);
  const aliases = {};
  for (const p of packs) for (const [k, v] of Object.entries(p.intent_aliases)) aliases[k] = [...(aliases[k] || []), ...v];
  return {config: cfg, packs, catalog: MOCK_PACKS,
    quick_prompts: packs.filter(p => p.engine === 'knowledge').flatMap(p => p.quick_prompts), custom_prompts: cfg.custom_prompts,
    knowledge: [...packs.flatMap(p => p.knowledge_entries), ...cfg.custom_knowledge.map(k => ({...k, pack_id: 'org'}))],
    intent_aliases: aliases, disabled_intents: cfg.disabled_intents, locale: cfg.default_locale,
    currency: (packs.find(p => p.country_code === cfg.default_country) || {}).currency || '', engine: 'rules', provider_status: 'rules_only',
    can_edit: state.myspaceCanEdit !== false, limits: {custom_prompts: 12, custom_knowledge: 50}, llm_available: state.llmAvailable === true};
}
