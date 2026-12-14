// Shared vocabularies for the v2 UI. Values match backend/workforce/types.go.

export const STATES = [
  'Andhra Pradesh', 'Arunachal Pradesh', 'Assam', 'Bihar', 'Chhattisgarh', 'Goa', 'Gujarat', 'Haryana',
  'Himachal Pradesh', 'Jharkhand', 'Karnataka', 'Kerala', 'Madhya Pradesh', 'Maharashtra', 'Manipur',
  'Meghalaya', 'Mizoram', 'Nagaland', 'Odisha', 'Punjab', 'Rajasthan', 'Sikkim', 'Tamil Nadu', 'Telangana',
  'Tripura', 'Uttar Pradesh', 'Uttarakhand', 'West Bengal',
];
// The catalogue names Delhi "New Delhi" (formats/source folders); value kept as catalogued.
export const UNION_TERRITORIES = [
  {value: 'Andaman and Nicobar Islands', label: 'Andaman and Nicobar Islands'},
  {value: 'Chandigarh', label: 'Chandigarh'},
  {value: 'Dadra and Nagar Haveli and Daman and Diu', label: 'Dadra and Nagar Haveli and Daman and Diu'},
  {value: 'New Delhi', label: 'Delhi (NCT)'},
  {value: 'Jammu and Kashmir', label: 'Jammu and Kashmir'},
  {value: 'Ladakh', label: 'Ladakh'},
  {value: 'Lakshadweep', label: 'Lakshadweep'},
  {value: 'Puducherry', label: 'Puducherry'},
];

export const EST_TYPES = [
  {value: 'shop', label: 'Shop'},
  {value: 'commercial', label: 'Commercial establishment'},
  {value: 'factory', label: 'Factory'},
  {value: 'contractor_site', label: 'Contractor site (CLRA)'},
  {value: 'bocw_site', label: 'Building / construction site (BOCW)'},
];

export const ORG_KINDS = [
  {value: 'company', label: 'Company or group', hint: 'You keep registers for your own establishments.'},
  {value: 'consultant', label: 'Compliance consultant', hint: 'You prepare registers for client organisations.'},
  {value: 'contractor', label: 'Contractor', hint: 'You deploy workers at principal employers’ sites.'},
  {value: 'managed_service', label: 'Managed service team', hint: 'You run compliance operations on behalf of others.', phase2: true},
];
/** Kinds a new account can choose (docs/project/CONTRACTS_ROLES.md); managed service is phase 2. */
export const SIGNUP_KINDS = ORG_KINDS.filter(k => !k.phase2);
export const orgKindLabel = k => ORG_KINDS.find(o => o.value === k)?.label || k || '—';

export const ACTS = {
  clra: 'Contract Labour (R&A) Act',
  se: 'Shops & Establishments',
  factories: 'Factories Act',
  bocw: 'Building & Other Construction Workers',
  mw: 'Minimum Wages Act',
  pow: 'Payment of Wages Act',
  er: 'Equal Remuneration Act',
  mb: 'Maternity Benefit Act',
  pg: 'Payment of Gratuity Act',
  bonus: 'Payment of Bonus Act',
  pf: 'EPF & MP Act',
  esi: 'ESI Act',
  pt: 'Professional Tax',
  lwf: 'Labour Welfare Fund',
  ismw: 'Inter-State Migrant Workmen Act',
  ec: "Employees' Compensation Act",
  iesoa: 'Industrial Employment (Standing Orders) Act',
  eecnv: 'Employment Exchanges (Compulsory Notification of Vacancies) Act',
  eoc: 'Ease of Compliance registers (EoC Rules 2017)',
  common: 'Common wage register (old law)',
  apprentices: 'Apprentices Act (not repealed by the Codes)',
  clpra: 'Child and Adolescent Labour (P&R) Act (not repealed by the Codes)',
  code_wages: 'Code on Wages, 2019',
  code_oshwc: 'OSH & Working Conditions Code, 2020',
  code_ss: 'Code on Social Security, 2020',
  code_ir: 'Industrial Relations Code, 2020',
};
export const actLabel = c => ACTS[c] || (c ? c.toUpperCase() : '—');

/** The Labour Codes took effect on 21-11-2025 (repealing the old Acts they replaced). */
export const CODES_COMMENCEMENT = '21-11-2025';
/** The last day the old law applies (the day before the Codes). */
export const OLD_LAW_UNTIL = '20-11-2025';
/** Repealed Act → the Labour Code(s) that replaced it (mirrors successorOf in backend/compliance/resolve.go). */
export const ACT_SUCCESSOR = {
  clra: ['code_oshwc'], factories: ['code_oshwc'], bocw: ['code_oshwc'], ismw: ['code_oshwc'],
  mw: ['code_wages'], pow: ['code_wages'], er: ['code_wages'], bonus: ['code_wages'],
  mb: ['code_ss'], esi: ['code_ss'], pf: ['code_ss'], pg: ['code_ss'], ec: ['code_ss'], eecnv: ['code_ss'],
  iesoa: ['code_ir'],
  eoc: ['code_wages', 'code_oshwc'], common: ['code_wages'],
};
/** Tick-box label of an Act: an old-law Act says it applies up to 20-11-2025 and names the Code(s) that replaced it. */
export const actTickLabel = c => ACT_SUCCESSOR[c]
  ? `${actLabel(c)} (old law, up to ${OLD_LAW_UNTIL}; from ${CODES_COMMENCEMENT}: ${ACT_SUCCESSOR[c].map(x => ACTS[x]).join(' and ')})`
  : actLabel(c);

export const INSPECTIONS = [
  {value: 'labour', label: 'Labour inspection'},
  {value: 'pf', label: 'PF'},
  {value: 'esi', label: 'ESI'},
  {value: 'pt', label: 'PT'},
  {value: 'lwf', label: 'LWF'},
  {value: 'factory', label: 'Factory'},
  {value: 'bocw', label: 'BOCW'},
];

export const TIERS = ['free', 'basic', 'premium', 'platinum'];
export const TIER_LABEL = {free: 'Free (mandatory checks)', basic: 'Basic', premium: 'Premium (deep)', platinum: 'Platinum (restructuring)'};
export const TIER_SHORT = {free: 'Free', basic: 'Basic', premium: 'Premium', platinum: 'Platinum'};
export const tierRank = t => Math.max(0, TIERS.indexOf(t));

export const SEVERITIES = ['critical', 'error', 'warning', 'info'];
export const SEVERITY_LABEL = {critical: 'Critical', error: 'Error', warning: 'Warning', info: 'Information'};
export const SEVERITY_CLASS = {critical: 'r-err', error: 'r-err', warning: 'r-warn', info: ''};

export const PROVENANCE = {
  official_verified: {label: 'Verified', cls: 'r-ok', title: 'Official source verified'},
  corroborated_secondary: {label: 'Corroborated', cls: 'r-teal', title: 'Corroborated by secondary sources'},
  owner_supplied_unverified: {label: 'Unverified', cls: 'r-warn', title: 'Owner supplied, not yet verified'},
  engineering_default: {label: 'Default', cls: 'r-outline', title: 'Engineering default, no legal source'},
};

export const BUNDLE_STATUS = {
  queued: {label: 'Queued', cls: ''},
  running: {label: 'Running', cls: 'r-accent'},
  done: {label: 'Done', cls: 'r-ok'},
  partial: {label: 'Partial', cls: 'r-warn'},
  failed: {label: 'Failed', cls: 'r-err'},
  cancelled: {label: 'Cancelled', cls: ''}, // phase 2 E: cancelled by operations
};
export const TERMINAL_BUNDLE = new Set(['done', 'failed', 'partial', 'cancelled']);

export const APPLICABILITY = {
  applicable: {label: 'Applicable', cls: 'r-ok'},
  not_applicable: {label: 'Not applicable', cls: 'r-outline'},
  insufficient_evidence: {label: 'Insufficient evidence', cls: 'r-warn'},
  format_not_supplied: {label: 'Format not supplied', cls: 'r-err'},
};

const inr = new Intl.NumberFormat('en-IN', {style: 'currency', currency: 'INR', maximumFractionDigits: 0});
export const money = v => (v === null || v === undefined || v === '') ? '—' : inr.format(Number(v));
export const num = v => (v === null || v === undefined || v === '') ? '—' : new Intl.NumberFormat('en-IN').format(Number(v));
/** Decimal-string display. Empty means not supplied, never zero. */
export const dec = v => (v === null || v === undefined || v === '') ? 'not supplied' : String(v);

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
export function periodLabel(p) {
  const m = /^(\d{4})-(\d{2})$/.exec(p || '');
  return m ? `${MONTHS[Number(m[2]) - 1]} ${m[1]}` : (p || '—');
}
export function dateLabel(d) {
  if (!d) return '—';
  const t = new Date(d);
  return isNaN(t) ? String(d) : t.toLocaleDateString('en-IN', {day: 'numeric', month: 'short', year: 'numeric'});
}
export const sortPeriods = ps => [...(ps || [])].sort();

export const RETURN_STATUS = {
  due: {label: 'Due', cls: 'r-accent'},
  overdue: {label: 'Overdue', cls: 'r-err'},
  prepared: {label: 'Prepared', cls: 'r-teal'},
  filed: {label: 'Filed', cls: 'r-ok'},
  acknowledged: {label: 'Acknowledged', cls: 'r-ok'},
};
/** Statuses a person can record against an obligation (the rest are computed from dates). */
export const RETURN_MARKS = [
  {status: 'prepared', label: 'Mark as prepared'},
  {status: 'filed', label: 'Mark as filed'},
  {status: 'acknowledged', label: 'Mark as acknowledged'},
];

/** YYYY-MM for a Date (local), optionally shifted by n months. */
export function monthOf(d = new Date(), n = 0) {
  const t = new Date(d.getFullYear(), d.getMonth() + n, 1);
  return `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, '0')}`;
}
export function todayISO(d = new Date()) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** Persona copy for MySpace by organisation kind (from /me). */
export const PERSONA = {
  company: {title: 'Your work, in one place.', sub: 'A clear view across your locations, reporting periods and returns.'},
  consultant: {title: 'Your client work, kept separate.', sub: 'Each client is its own organisation account in this build; this workspace holds one organisation’s files, runs and returns.'},
  contractor: {title: 'Every site, ready for inspection.', sub: 'Keep registers for the establishments where you deploy workers, period by period.'},
  managed_service: {title: 'Keep every handoff moving.', sub: 'See what is running, what failed and what is missing before it reaches a reviewer.'},
};
