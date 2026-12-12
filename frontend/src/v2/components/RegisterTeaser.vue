<script setup>
// A statutory-register-like specimen built in HTML (not an image). Synthetic.
const cols = ['Sl. No.', 'Name of workman', 'Serial No. in register of workmen', 'Designation / nature of work', 'No. of days worked', 'Units of work done', 'Daily rate of wages / piece rate', 'Basic wages', 'Dearness allowance', 'Overtime', 'Other cash payments', 'Total', 'Deductions, if any', 'Net amount paid'];
const rows = [
  ['1', 'Asha Kulkarni', '014', 'Machine operator', '26', '—', '692.31', '14,000', '4,000', '1,250', '—', '19,250', '2,160', '17,090'],
  ['2', 'ರವಿ ಕುಮಾರ್ (Ravi Kumar)', '021', 'Helper', '24', '—', '576.92', '11,500', '3,500', '—', '500', '15,500', '1,800', '13,700'],
  ['3', 'Meena Iyer', '027', 'Housekeeping', '26', '—', '538.46', '10,500', '3,500', '600', '—', '14,600', '1,680', '12,920'],
];
</script>
<template>
  <figure class="r-teaser" aria-labelledby="r-teaser-cap">
    <div class="r-teaser-sheet">
      <div class="r-teaser-wm" aria-hidden="true"></div>
      <div class="r-teaser-titles">
        <strong>FORM XVII</strong>
        <span>[See rule 78(1)(a)(i)]</span>
        <strong>Register of Wages</strong>
      </div>
      <dl class="r-teaser-header">
        <div><dt>Name and address of contractor</dt><dd>Sample Facility Services, Chennai</dd></div>
        <div><dt>Name and address of establishment in/under which contract is carried on</dt><dd>Karma Demo Manufacturing Pvt Ltd</dd></div>
        <div><dt>Nature and location of work</dt><dd>Housekeeping · Chennai site</dd></div>
        <div><dt>Wage period</dt><dd>Monthly · September 2026</dd></div>
      </dl>
      <div class="r-teaser-scroll" tabindex="0" role="region" aria-label="Specimen register table, scrolls horizontally">
        <table>
          <thead>
            <tr><th v-for="c in cols" :key="c" scope="col">{{ c }}</th></tr>
            <tr class="r-teaser-nums"><th v-for="(c, i) in cols" :key="i" scope="col">({{ i + 1 }})</th></tr>
          </thead>
          <tbody><tr v-for="r in rows" :key="r[0]"><td v-for="(v, i) in r" :key="i">{{ v }}</td></tr></tbody>
        </table>
      </div>
      <div class="r-teaser-foot"><span>Signature of contractor or authorised representative</span><span>Prepared with Records by Karma · page 1 of 1</span></div>
    </div>
    <figcaption id="r-teaser-cap" class="r-xs r-muted">Specimen in HTML with invented names and figures. Real outputs follow the exact printed format for each Act and state.</figcaption>
  </figure>
</template>
<style>
.r-teaser{margin:0}
.r-teaser-sheet{position:relative;background:#fff;border:1px solid var(--r-rule);border-top:3px solid var(--r-orange);border-radius:6px;box-shadow:var(--r-shadow-2);padding:18px 16px 12px;overflow:hidden;font-family:"Liberation Sans",Arial,sans-serif;color:#000}
.r-teaser-wm{position:absolute;inset:0;background:url(/brand/karma-k.png) center 62%/auto 62% no-repeat;opacity:.05;pointer-events:none}
.r-teaser-titles{display:flex;flex-direction:column;align-items:center;gap:1px;font-size:12.5px;position:relative}
.r-teaser-titles strong{font-size:13.5px}
.r-teaser-header{display:grid;grid-template-columns:1fr 1fr;gap:4px 14px;margin:12px 0 10px;font-size:11px;position:relative}
.r-teaser-header div{display:flex;flex-direction:column;border-bottom:1px solid var(--r-rule)}
.r-teaser-header dt{color:#333}
.r-teaser-header dd{font-weight:700;margin:0}
.r-teaser-scroll{overflow-x:auto;position:relative}
.r-teaser table{border-collapse:collapse;font-size:10.5px;min-width:640px;width:100%}
.r-teaser th,.r-teaser td{border:1px solid var(--r-rule-strong);padding:4px 5px;vertical-align:top;color:#000;white-space:normal;letter-spacing:0}
.r-teaser thead th{background:var(--r-peach);font-weight:700;font-size:10px;text-align:center}
.r-teaser .r-teaser-nums th{font-weight:400;padding:2px}
.r-teaser td{background:rgba(255,255,255,.6);font-size:10.5px}
.r-teaser-foot{display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-top:14px;font-size:10px;color:#333;position:relative}
.r-teaser figcaption{margin-top:8px}
</style>
