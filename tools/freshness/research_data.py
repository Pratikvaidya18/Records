# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Researched parameter rows (workstream V, freshness review of 19 October 2026).

Every value here was read from the page named by its source id. Pages were
downloaded once on the retrieval date; sha256 is of the bytes as served (pages
with view counters change on every request, so a later download can differ).
Status of every row: records_research_unverified. Nothing here replaces an
owner-supplied value: build_freshness.py keeps both and lists every difference
as a conflict for the owner.
"""

RETRIEVED = '2026-10-19'

# id: (url, publisher, kind, document date (as printed by the source), sha256, title)
SOURCES = {
    'mw_cs_oct26': ('https://www.sgcms.com/regulatory-updates/central-sphere-vda-revision-w-e-f-1-october-2026-revised-minimum-wages/', 'SGCMS', 'secondary', '2026-09-30', 'ec9d00d1d3ab9961b37e01e5866a470ff954dc69c3542490ce7441a48c44776f', 'Central sphere VDA revision w.e.f. 1 October 2026 (Labour Bureau order File No. 6/1/2026-VDA dated 30 Sep 2026, as reported)'),
    'mw_cs_oct26_dcps': ('https://www.dcpsol.com/central-sphere-minimum-wages-vda-revised-october-2026', 'DCPS', 'secondary', '2026-09-30', '96ff41af4a0b12101e6b2b452b0648a6011877b7b60afb586a4e1abb4f34c3e2', 'Central sphere minimum wages and VDA revised from 1 October 2026 (File No. 6/1/2026-VDA, s.69(2) Code on Wages)'),
    'mw_cs_apr26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-central-government/', 'SGCMS', 'secondary', '2026-03-30', 'b0bc535946b651bece869072dc8695e5d4eb8b9ef5715133cd156f9577817e2d', 'Central sphere minimum wages w.e.f. 1 April 2026 (rates in an attached PDF, not read)'),
    'mw_od_oct26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-odisha-october-2026/', 'SGCMS', 'secondary', '2026-10-08', '23cbae2be01b7d99e98e8d5b3401566f36903c1135889bbad038df1e22ffd4a0', 'Odisha VDA w.e.f. 1 October 2026 (notification 8 Oct 2026)'),
    'mw_gj_oct26': ('https://www.sgcms.com/regulatory-updates/minwagegujarat/', 'SGCMS', 'secondary', '2026-10-05', 'de21c0abbe016793903b3819cb23d1445ea5d72e27a084cf8f2c3d4ad18e69ad', 'Gujarat special allowance 1 Oct 2026 to 31 Mar 2027 (notification 5 Oct 2026)'),
    'mw_ap_oct26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-andhra-pradesh-october-2026/', 'SGCMS', 'secondary', '2026-09-28', '9ece949c1bddc36fe2d370a9e02c5e8440dbd694d4f8f85a141d2ae53655d0fa', 'Andhra Pradesh VDA w.e.f. 1 October 2026 (notification 28 Sep 2026)'),
    'mw_mp_oct26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-madhya-pradesh-october-2026/', 'SGCMS', 'secondary', '2026-10-01', '0ba858ab2eef7ee5d4f7125b69afea8f70511c981e07bae36e583c4b9d0ed42c', 'Madhya Pradesh VDA 1 Oct 2026 to 31 Mar 2027'),
    'mw_ch_apr26': ('https://www.sgcms.com/regulatory-updates/chandigarh-minimum-wages-revision-april-2026-september-2026-notification/', 'SGCMS', 'secondary', '2026-09-07', '387f9da47ce781bb14899aaf192fa20860fec3367c0e5c4916ea42f8b56218c3', 'Chandigarh minimum wages 1 Apr 2026 to 30 Sep 2026 (notification 7 Sep 2026)'),
    'mw_mh_aug26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-maharashtra-august-2026/', 'SGCMS', 'secondary', '2026-08-05', 'f01e3d9fd9542ae92c4d3770eec5a59348d94055835a94b4bfba9382e7a910d7', 'Maharashtra special allowance 1 Jul 2026 to 31 Dec 2026 (notification 5 Aug 2026)'),
    'mw_jh_may26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-jharkhand-may-2026/', 'SGCMS', 'secondary', '2026-05-25', '6eec145f797868578d16015c9ff0f5cdeac637d14382c9172bd47b7404909ab1', 'Jharkhand VDA w.e.f. 1 April 2026 (notification 25 May 2026, s.6 Code on Wages)'),
    'mw_wb_jul26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-west-bengal-july-2026/', 'SGCMS', 'secondary', '2026-06-22', '2b6612cda42c83f5f096cdafa2e9c05047f09a41ee0f4ece7d889b523dc64230', 'West Bengal shops and establishments 1 Jul 2026 to 31 Dec 2026 (notification 22 Jun 2026)'),
    'mw_kl_may26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-kerala-may-2026/', 'SGCMS', 'secondary', '2026-04-01', 'ed1d0ca7d9783a1821d44d61d5d5893737dd381745059800e48a73c0fc213419', 'Kerala shops: district-wise DA w.e.f. 1 April 2026'),
    'mw_tg_may26': ('https://www.sgcms.com/regulatory-updates/telangana-minimum-rate-of-wages-may-2026/', 'SGCMS', 'secondary', '2026-05-30', '2de3a6d76e95c20ee9e321d72631e9965b85b8f52a213d21a8f594c2f900c2b1', 'Telangana G.O.Ms.No.6 dated 30.05.2026: basic minimum wages w.e.f. 1 June 2026 under the Code on Wages'),
    'mw_tg_apr26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-telangana-2/', 'SGCMS', 'secondary', '2026-04-01', '88fccc1d03feb721fda5eae792f1123a07d69d1272020e9d0999532ad2c8abed', 'Telangana shops and commercial establishments VDA 1 Apr 2026 to 30 Sep 2026'),
    'mw_ka_may26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-karnataka-may-2026/', 'SGCMS', 'secondary', '2026-05-22', 'fa2f585c4ec52b1fbfc7a1d1f5772ef6e80e8b2cc2d2132f68efa75bde36a79d', 'Karnataka minimum wages final notification (May 2026)'),
    'mw_ga_apr26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-goa-2/', 'SGCMS', 'secondary', '2026-04-29', '8b2914303865daafa8c0ef8c98e19728774cb09ef8b10f341c8394f79954d41f', 'Goa VDA w.e.f. 1 April 2026 (notification 29 Apr 2026)'),
    'mw_cg_may26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-chhattisgarh-may-2026/', 'SGCMS', 'secondary', '2026-04-01', 'e091a8c0d097bf1873aed0d6fac6ebb0c0cb3711f6ec677d2a27ede2a656ee56', 'Chhattisgarh minimum wages w.e.f. 1 April 2026'),
    'mw_cg_oct26': ('https://www.dcpsol.com/chhattisgarh-minimum-wages-notification-october-2026', 'DCPS', 'secondary', '2026-10-01', '20e986930f0fdd43005408d8d0c86eae27c7aee72fbfe3e00c8c4882ba97e07b', 'Chhattisgarh shops and establishments w.e.f. 1 October 2026 (No. 8/New Way/Sh.A/2026/2660)'),
    'mw_pb_may26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-punjab-may-2026/', 'SGCMS', 'secondary', '2026-05-01', 'cf27dc337614ceed698e5f5ad2c0d3f2104cbda85dcdae8b40f5f528879fec7d', 'Punjab shops and establishments w.e.f. 1 May 2026'),
    'mw_up_apr26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-uttar-pradesh-april-2026/', 'SGCMS', 'secondary', '2026-04-17', '71de55be7d1fc998678e0567861cc704e5301f8cb07633cf5dc10e4f4c2732ec', 'Uttar Pradesh minimum wages April 2026 (notification 17 Apr 2026)'),
    'mw_hr_apr26': ('https://www.sgcms.com/regulatory-updates/minimum-rate-of-wages-haryana-april-2026/', 'SGCMS', 'secondary', '2026-04-01', '34619cb60fccafd92f45e1f6ea4d45066ea158f5cd3a3de4a97359c38cd08dc3', 'Haryana basic minimum wages for all employments w.e.f. 1 April 2026 (gazette notification)'),
    'mw_ml_oct26': ('https://www.dcpsol.com/meghalaya-minimum-wages-vda-revision-october-2026', 'DCPS', 'secondary', '2026-10-01', '76c9366c391430e0b3588ace7cd3d126fd42605c36752e9ddfb119a0680af22d', 'Meghalaya shops and establishments w.e.f. 1 October 2026 (LE&SD.9/2023/Pt/33)'),
    'pt_wb_aug26': ('https://www.sgcms.com/regulatory-updates/west-bengal-overhauls-professional-tax-new-schedule-notified/', 'SGCMS', 'secondary', '2026-08-07', '94de0fef52fb3ad454197876bbc651b9303967208c910ab38e08dc635907d19c', 'West Bengal profession tax: new Schedule (Notification No. 756-L dated 07.08.2026; salaried slabs from 1 Oct 2026)'),
    'pt_od_apr26': ('https://www.sgcms.com/regulatory-updates/odisha-abolishes-professional-tax/', 'SGCMS', 'secondary', '2026-04-21', '2395f4146702db35ddb920129455c0be57079db0a68c27557cd25bc0ec42962e', 'Odisha Ordinance 02 of 2026 repeals the Odisha profession tax Act w.e.f. 1 April 2026'),
    'pt_mh_mar26': ('https://www.sgcms.com/regulatory-updates/amendment-in-professional-tax-maharashtra/', 'SGCMS', 'secondary', '2026-02-28', '21484f5637e1c9910d7874b6a45ce138b19403ffaf0a938c66c8d587ef4af99a', 'Maharashtra PT rule 11(3) amended: due date the 15th of the month (notification 28 Feb 2026)'),
    'pt_ka_jan26': ('https://www.sgcms.com/regulatory-updates/karnataka-profession-tax-alert-pay-%e2%82%b9300-for-february-2026/', 'SGCMS', 'secondary', '2026-01-21', 'c70f199be8fc3fb6a07c253daf0355fb3fe7411cef3f8b491d44dc281a8f4dfd', 'Karnataka PT: Rs 300 for February 2026, Rs 200 otherwise at Rs 25,000 and above'),
    'lwf_hr_may26': ('https://www.sgcms.com/regulatory-updates/haryana-labour-welfare-board-revises-contribution-limits-effective-01-01-2026/', 'SGCMS', 'secondary', '2026-05-08', '3c87edf8181b2eb1c0f524596a4a14917758e7d01d74c9679791ef20725a7eff', 'Haryana LWF ceiling Rs 35 (employee) w.e.f. 1 Jan 2026 (HLWB/REV/2026/3436 dated 08.05.2026)'),
    'lwf_ka_jan26': ('https://www.sgcms.com/regulatory-updates/karnataka-expands-labour-welfare-fund-reach-with-new-2025-amendment/', 'SGCMS', 'secondary', '2026-01-07', 'b05cc4dff76cb4708767f9a3db5d8e249bbc6306f9facae22b1e2a99a41788ad', 'Karnataka Labour Welfare Fund (Amendment) Act 2025 (Act 05 of 2026), coverage 10+ employees from 7 Jan 2026'),
    'pib_2313829': ('https://www.pib.gov.in/PressReleasePage.aspx?PRID=2313829', 'Press Information Bureau (Ministry of Labour and Employment)', 'official', '2026-09-17', 'c30e1b9cc65112fcbb1ae46a9c97a1fa24eddcb94c7d45760b7c15bf04f0a18c', 'EPF wage ceiling Rs 25,000 per month effective 17 September 2026 (S.O. 5109(E))'),
    'pib_2310973': ('https://www.pib.gov.in/PressReleasePage.aspx?PRID=2310973', 'Press Information Bureau (Cabinet)', 'official', '2026-09-16', 'c77c6f83baa1824e28c87452543064b58c1a5e8824e56a9fdcd840c074881ad8', 'Cabinet approves EPF wage ceiling Rs 25,000 with effect from 17 September 2026'),
    'epf_ceiling_sep26': ('https://www.sgcms.com/regulatory-updates/epfo-wage-ceiling-increased-from-15000-to-25000/', 'SGCMS', 'secondary', '2026-09-17', '9c53b2f37be166ff1153e378e5f6524b671e58d671fd0efed80385fd46201c56', 'S.O. 5109(E) dated 17 Sep 2026 under s.2(89) CoSS; supersedes S.O. 2702(E) dated 29 May 2026'),
    'epf_faq_sep26': ('https://www.sgcms.com/regulatory-updates/faqs-by-epfo-wage-ceiling-raised-to-25000/', 'SGCMS', 'secondary', '2026-09-24', 'c46b3cfa6c38ab192b651495a2dce7f63e309b020915ff37ba4161f31ae4f577', 'EPFO FAQs: single ECR for September 2026, split 1-16 / 17-30 September'),
    'eps_sep26': ('https://www.sgcms.com/regulatory-updates/eps-2026-amended-excluded-epf-members-earning-up-to-the-new-wage-ceiling-brought-into-pension-coverage/', 'SGCMS', 'secondary', '2026-09-25', '3596eda620b28dc50aa4ef9b3356fa13b8fa3b1e2139eb21e0bc9ca5b9228525', 'G.S.R. 847(E) dated 25 Sep 2026 amends EPS 2026 para 7(1) w.e.f. 17 Sep 2026'),
    'epf_ecr_oct26': ('https://www.sgcms.com/regulatory-updates/epfo-extends-ecr-due-date-for-september-2026-to-31-october-2026/', 'SGCMS', 'secondary', '2026-10-13', '61d7326b98100444e4c4af4494af42508ec92931446a065931d24c9337e98ada', 'EPFO circular 13.10.2026: September 2026 ECR and contributions due 31 October 2026'),
    'bonus_scc': ('https://www.scconline.com/blog/post/2026/08/26/bonus-rules-under-code-on-wages-eligibility-calculation/', 'SCC Online blog', 'secondary', '2026-08-25', '736a6d8d25fa95fc6e507ebb5dee5f92ae52ae215877b222b4f00254891d5433', 'Bonus eligibility (Rs 21,000) and calculation (Rs 7,000 or minimum wage) ceilings under the Code on Wages, deemed in force from 21 Nov 2025'),
    'esi_azb': ('https://www.azbpartners.com/?p=89618', 'AZB & Partners', 'secondary', '2026-09-22', '130f3b6692d8a691564cf5b9b6675c56a4171e437d4495f1500c1db71746a219', 'Code on Social Security update (EPF ceiling; ESIC wage definition)'),
    'esi_draft_reg': ('https://www.sgcms.com/regulatory-updates/draft-regulations-employees-state-insurance-general-regulations-2026/', 'SGCMS', 'secondary', '2026-08-02', 'b9de09508c9e8cfd915561630c2aeeeede0f37e7405400725cf4eb3dac768f88', 'Draft ESI (General) Regulations 2026'),
    'lc_ladakh': ('https://www.sgcms.com/regulatory-updates/final-labour-code-rules-ladakh/', 'SGCMS', 'secondary', '2026-10-05', 'f2b34a7b475be70856102d6f17b390fc0c98e1a204172b46b523b917db82b8d9', 'Ladakh final rules: Code on Wages, Social Security, Industrial Relations'),
    'lc_lakshadweep': ('https://www.sgcms.com/regulatory-updates/final-labour-code-rules-lakshadweep/', 'SGCMS', 'secondary', '2026-10-05', '096a3caa73c9ecf5ec28e4c282c5cfd8e650b7efd17924bf60beb4bfc52c8440', 'Lakshadweep final rules: Code on Wages, Social Security, Industrial Relations'),
    'lc_arunachal': ('https://www.sgcms.com/regulatory-updates/final-labour-code-rules-arunachal-pradesh/', 'SGCMS', 'secondary', '2026-10-01', '89e7dae4dbc58d3a18f45a1b82d79e26480888fba1a6e24e9a1c2966a318f611', 'Arunachal Pradesh final rules: Code on Wages, Social Security, Industrial Relations (attachments named 2021/2022)'),
    'lc_up': ('https://www.sgcms.com/regulatory-updates/uttar-pradesh-code-on-wages-rules-2026/', 'SGCMS', 'secondary', '2026-08-27', '28f2f8c6384a5d89953223305d75e3a02f6c050b93a999d1744503adfb6cf78d', 'Uttar Pradesh Code on Wages Rules 2026 (No. 1377, 12 Aug 2026) and OSH&WC Rules 2026 (No. 962, 27 Aug 2026)'),
    'lc_ap_rj_br_tr': ('https://www.sgcms.com/regulatory-updates/final-labour-codes-andhra-pradesh/', 'SGCMS', 'secondary', '2026-08-17', '2a9c314070463560e2ab165c86f16dfef1b02a2e1e769b8ce0fd01cc215b56f0', 'Final rules: Andhra Pradesh (OSH 07.08.2026, CoW, IR), Bihar (all four), Rajasthan (OSH), Tripura (OSH)'),
    'lc_rj': ('https://www.sgcms.com/regulatory-updates/final-labour-codes-rules-rajasthan/', 'SGCMS', 'secondary', '2026-07-03', 'dba7587245a4e8174a822504ac0eb57c1acfbd8c0be2bc47226cd7c463dcad69', 'Rajasthan OSH&WC Rules 2026 final'),
    'lc_mz_ss': ('https://www.dcpsol.com/code-on-social-security-mizoram-rules-2026', 'DCPS', 'secondary', '2026-10-13', 'f0483bc036b9fd2c47a74a89cbc5fbc4d70b7b6e37582ead29c3ee94c39a138e', 'Code on Social Security (Mizoram) Rules 2026 (B.14015/6/2019-LESDE)'),
    'lc_mz_osh': ('https://www.dcpsol.com/mizoram-occupational-safety-health-working-conditions-rules-2026', 'DCPS', 'secondary', '2026-10-13', 'e3412813dbbc51b557545e96f94ca457d354445797fc8eafe47ae608f2cb9612', 'Mizoram OSH&WC Rules 2026 (B-11011/12/2026-LESDE)'),
}

# Official sites tried from this environment on 19-20 Oct 2026 (curl, 20 s timeout).
UNREACHABLE = [
    ('https://clc.gov.in/clc/', 'connection reset'),
    ('https://www.epfindia.gov.in/ (redirects to www.epfo.gov.in)', 'connection reset after redirect'),
    ('https://www.esic.gov.in/', 'connection reset'),
    ('https://egazette.gov.in/ and https://egazette.nic.in/', 'proxy refused / 502'),
    ('https://shramsuvidha.gov.in/', 'connection reset'),
    ('https://labour.karnataka.gov.in/', 'connection reset'),
    ('https://labour.delhi.gov.in/', 'connection reset'),
    ('https://labour.gujarat.gov.in/', 'timed out'),
    ('https://hrylabour.gov.in/', 'connection reset'),
    ('https://labour.wb.gov.in/', 'connection reset'),
    ('https://uplabour.gov.in/', 'connection reset'),
    ('https://labour.kerala.gov.in/', 'connection reset'),
    ('https://labour.punjab.gov.in/', 'proxy 502'),
    ('https://labour.odisha.gov.in/', 'connection reset'),
    ('https://labour.rajasthan.gov.in/', 'connection reset'),
    ('https://labour.ap.gov.in/', 'connection reset'),
    ('https://labour.mp.gov.in/', 'connection reset'),
    ('https://labour.bihar.gov.in/', 'proxy 502'),
    ('https://labourcommissioner.chd.gov.in/ and https://chandigarh.gov.in/', 'proxy 502 / refused'),
    ('https://cms.tn.gov.in/', 'connection reset'),
    ('https://gazettes.uk.gov.in/', 'connection reset'),
    ('https://labour.telangana.gov.in/', 'HTTP 403'),
]
REACHABLE = [
    'https://www.labour.gov.in/ (200)', 'https://www.pib.gov.in/ (200)', 'https://www.indiacode.nic.in/ (200)',
    'https://mahakamgar.maharashtra.gov.in/ (200)', 'https://labour.maharashtra.gov.in/ (200)',
    'https://labour.tn.gov.in/ (200)', 'https://labour.goa.gov.in/ (200)',
]


def mw(state, zone, skill, monthly, frm, to, to_basis, src, *, daily=None, basic=None, vda=None,
       sched='', category='', basis='total', note=''):
    return dict(state=state, zone=zone, skill_category=skill, mw_rate_monthly=monthly, mw_rate_daily=daily,
                basic_monthly=basic, vda_monthly=vda, effective_from=frm, effective_to=to,
                effective_to_basis=to_basis, scheduled_employment=sched, category=category,
                rate_basis=basis, source_id=src, note=note)


SK = ['unskilled', 'semi_skilled', 'skilled', 'highly_skilled']
SHOPS = 'Shops and commercial establishments'
ALL = 'All scheduled employments'


def _mw_rows():
    r = []
    # Gujarat: special allowance from 1 Oct 2026; basic unchanged (46 scheduled employments).
    for z, vals in (('I', (452.00, 462.00, 474.00)), ('II', (441.00, 452.00, 462.00))):
        for sk, b in zip(SK[:3], vals):
            d = b + 72.50
            r.append(mw('Gujarat', z, sk, round(d * 26), '2026-10-01', '2027-03-31', 'notification period', 'mw_gj_oct26',
                        daily=d, basic=round(b * 26), vda=round(72.50 * 26, 2), sched=ALL, category=f'Zone {z} {sk} (46 scheduled employments)',
                        note='monthly = daily x 26 as printed by the source'))
    # Odisha: VDA +6/day from 1 Oct 2026; daily rates only (monthly x26 indicative).
    for sk, d in zip(SK, (478, 528, 578, 628)):
        r.append(mw('Odisha', '', sk, d * 26, '2026-10-01', '2027-03-31', 'assumed half-yearly VDA', 'mw_od_oct26',
                    daily=d, sched=ALL, basis='daily', note='notification prescribes daily rates incl. weekly rest; monthly x26 is indicative'))
    # Madhya Pradesh: VDA +150/month from 1 Oct 2026.
    for sk, (b, v, t) in zip(SK, ((9575, 3000, 12575), (10571, 3000, 13571), (12294, 3000, 15294), (13919, 3000, 16919))):
        r.append(mw('Madhya Pradesh', '', sk, t, '2026-10-01', '2027-03-31', 'notification period', 'mw_mp_oct26',
                    basic=b, vda=v, sched=ALL, category=f'Khand-B (67 scheduled employments incl. shops) {sk}'))
    for sk, (b, v, t) in zip(SK, ((6500, 4450, 10950), (7057, 4750, 11807), (8435, 4750, 13185), (9735, 4750, 14485))):
        r.append(mw('Madhya Pradesh', '', sk, t, '2026-10-01', '2027-03-31', 'notification period', 'mw_mp_oct26',
                    basic=b, vda=v, sched='Textiles, apparel and footwear (Khand-A)', category=f'Khand-A {sk}'))
    # Chandigarh: 1 Apr 2026 to 30 Sep 2026 (notified 7 Sep 2026), general schedule.
    for cat, sk, m, d in (('Un-skilled', 'unskilled', 14737, 567), ('Semi-Skilled-II', 'semi_skilled', 14887, 573),
                          ('Semi-Skilled-I', 'semi_skilled', 14987, 576), ('Skilled-II', 'skilled', 15187, 584),
                          ('Skilled-I', 'skilled', 15412, 593), ('Highly Skilled', 'highly_skilled', 15812, 608),
                          ('Class III (Staff)', '', 15012, 577), ('Class II (Staff)', '', 15162, 583), ('Class I (Staff)', '', 15522, 597)):
        r.append(mw('Chandigarh', '', sk, m, '2026-04-01', '2026-09-30', 'notification period', 'mw_ch_apr26',
                    daily=d, sched=ALL, category=f'General schedule {cat}'))
    # Jharkhand: VDA from 1 Apr 2026 (notified 25 May 2026), areas A/B/C.
    for z, vals in (('A', ((515, 13385), (540, 14043), (712, 18504), (821, 21336))),
                    ('B', ((491, 12756), (515, 13385), (679, 17646), (783, 20363))),
                    ('C', ((467, 12155), (491, 12756), (647, 16817), (746, 19391)))):
        for sk, (d, m) in zip(SK, vals):
            r.append(mw('Jharkhand', z, sk, m, '2026-04-01', '2026-09-30', 'assumed half-yearly VDA', 'mw_jh_may26',
                        daily=d, sched=ALL, category=f'Category {z} {sk}'))
    # West Bengal shops: 1 Jul 2026 to 31 Dec 2026.
    for z, vals in (('Zone A', ((10558, 406), (11615, None), (12777, 491), (14054, 541))),
                    ('Zone B', ((9760, 375), (10733, 413), (11807, 454), (12990, 500)))):
        for sk, (m, d) in zip(SK, vals):
            r.append(mw('West Bengal', z, sk, m, '2026-07-01', '2026-12-31', 'notification period', 'mw_wb_jul26',
                        daily=d, sched=SHOPS, category=f'Shops and establishments {z} {sk}',
                        note='source prints Rs 491/day for semi-skilled Zone A (same as skilled); daily left blank' if (z == 'Zone A' and sk == 'semi_skilled') else ''))
    # Telangana shops VDA 1 Apr 2026 (to 31 May 2026: G.O.Ms.No.6 replaces the earlier notifications from 1 Jun 2026).
    for cat, sk, z1, z2 in (('Manager / Field Officer / Development Officer / Office Incharge / Computer Programmer', 'highly_skilled', 14965, 14546),
                            ('Accountant / Asst. Manager / Sales Executive / Supervisor / Purchaser / Store Keeper', 'skilled', 14130, 13928),
                            ('Salesman, Stenographer, Receptionist, Electrician, Fitter, Welder, Plumber etc.', 'skilled', 13928, 13710),
                            ('Clerk / Typist / Godown Incharge / Lineman / Asst. Salesman / Asst. Accountant', 'semi_skilled', 13510, 13294),
                            ('Weighman / Kolgari / Computer Operator', 'semi_skilled', 13294, 13165),
                            ('Peon / Attender / Watchman / Water Boy / Helper / Messenger', 'unskilled', 13108, 12778)):
        for z, m in (('Zone I', z1), ('Zone II', z2)):
            r.append(mw('Telangana', z, sk, m, '2026-04-01', '2026-05-31', 'superseded by G.O.Ms.No.6 from 1 Jun 2026 (per source)', 'mw_tg_apr26',
                        vda=9408, sched=SHOPS, category=cat,
                        note='skill mapping of the designation rows is the source table label; Manager row mapped to highly skilled by Records'))
    for sk, vals in zip(SK, ((16000, 15000, 14000), (17000, 16000, 15000), (18500, 17500, 16500), (20000, 19000, 18000))):
        for z, m in zip(('Zone I', 'Zone II', 'Zone III'), vals):
            r.append(mw('Telangana', z, sk, m, '2026-06-01', '', 'until revised', 'mw_tg_may26', basic=m, sched=ALL, basis='basic',
                        category=f'{z} {sk} (G.O.Ms.No.6, all establishments)',
                        note='basic minimum wage; any VDA on top is not stated by the source, so this floor is a lower bound'))
    # Uttar Pradesh: April 2026 (notification 17 Apr 2026, interim hike reported retrospective from 1 Apr 2026).
    for z, vals in (('Gautam Budh Nagar and Ghaziabad', (13690, 15059, 16868)), ('Other Municipal Corporations', (13006, 14306, 16025)),
                    ('Other Districts', (12356, 13591, 15224))):
        for sk, m in zip(SK[:3], vals):
            r.append(mw('Uttar Pradesh', z, sk, m, '2026-04-01', '2026-09-30', 'assumed half-yearly', 'mw_up_apr26', sched=ALL,
                        category=f'{z} {sk}', note='replaces the March 2026 VDA rates (Rs 11,313 unskilled) per the source; check the order text'))
    # Chhattisgarh shops from 1 Oct 2026.
    for sk, vals in zip(SK, ((11534.48, 11274.48, 11014.48), (12184.48, 11924.48, 11664.48), (12964.48, 12704.48, 12444.48), (13744.48, 13484.48, 13224.48))):
        for z, m in zip(('Zone A', 'Zone B', 'Zone C'), vals):
            r.append(mw('Chhattisgarh', z, sk, m, '2026-10-01', '2027-03-31', 'assumed half-yearly VDA', 'mw_cg_oct26', vda=3214.48,
                        basic=round(m - 3214.48, 2), sched=SHOPS, category=f'Shops and establishments {z} {sk}'))
    # Meghalaya shops from 1 Oct 2026 (single secondary source).
    for sk, d, m in zip(SK, (564, 608, 650, 693), (14664, 15808, 16900, 18018)):
        r.append(mw('Meghalaya', '', sk, m, '2026-10-01', '2027-03-31', 'assumed half-yearly VDA', 'mw_ml_oct26', daily=d, sched=SHOPS,
                    category=f'Shops and establishments {sk}', note='single secondary source; April 2026 rates (Rs 555-682/day) not held'))
    # Verification rows for cycles the owner tables already hold (used to confirm or flag conflicts).
    for z, vals in (('Zone -1', (23376.43, 25714.07, 28285.47, 31114.02)), ('Zone -2', (21251.30, 23376.43, 25714.07, 28285.47)),
                    ('Zone -3', (19319.36, 21251.30, 23376.43, 25714.07))):
        for sk, m in zip(SK, vals):
            r.append(mw('Karnataka', z, sk, m, '2026-05-22', '', 'until revised', 'mw_ka_may26', sched=ALL, category=f'{z} {sk}',
                        note='notification challenged in the Karnataka High Court (status unsettled)'))
    for z, vals in (('Zone - I', (14155, 14990, 15766)), ('Zone - II', (13559, 14394, 15170)), ('Zone - III', (12962, 13798, 14574))):
        for sk, m in zip(SK[:3], vals):
            r.append(mw('Maharashtra', z, sk, m, '2026-07-01', '2026-12-31', 'notification period', 'mw_mh_aug26', vda=4134, sched=SHOPS,
                        category=f'Shops and commercial establishments {z} {sk}'))
    for sk, vals in zip(SK, ((11402, 11142, 10882), (12052, 11792, 11532), (12832, 12572, 12312), (13612, 13352, 13092))):
        for z, m in zip(('Zone A', 'Zone B', 'Zone C'), vals):
            r.append(mw('Chhattisgarh', z, sk, m, '2026-04-01', '2026-09-30', 'assumed half-yearly VDA', 'mw_cg_may26', vda=3082, sched=SHOPS,
                        category=f'{z} {sk}'))
    for sk, m in zip(SK, (13486, 14383, 15414, 16601)):
        r.append(mw('Punjab', '', sk, m, '2026-05-01', '2026-10-31', 'owner period', 'mw_pb_may26', sched=SHOPS, category=f'Shops and establishments {sk}',
                    note='source prints the unskilled monthly as "1,3486"; read as 13,486' if sk == 'unskilled' else ''))
    for z, vals in (('Zone A', ((14586, 561), (16172, 622), (17602, 677))), ('Zone B', ((14456, 556), (16042, 617), (17472, 672)))):
        for sk, (m, d) in zip(SK[:3], vals):
            r.append(mw('Goa', z, sk, m, '2026-04-01', '2026-09-30', 'assumed half-yearly VDA', 'mw_ga_apr26', daily=d, sched=ALL, category=f'{z} {sk}'))
    for sk, m in zip(SK, (15220.71, 16780.74, 18500.81, 19425.85)):
        r.append(mw('Haryana', '', sk, m, '2026-04-01', '', 'until revised', 'mw_hr_apr26', sched=ALL, category=f'All employments {sk}'))
    # Central sphere from 1 Oct 2026 (daily; monthly x26 indicative). Not applied to state locations.
    cs = {
        'Agriculture': {'A': (537, 587, 637, 705), 'B': (491, 539, 587, 655), 'C': (486, 496, 538, 587)},
        'Construction and maintenance': {'A': (840, 933, 1024, 1111), 'B': (704, 794, 933, 1024), 'C': (565, 661, 794, 933)},
        'Sweeping and cleaning': {'A': (840,), 'B': (704,), 'C': (565,)},
        'Loading and unloading': {'A': (840,), 'B': (704,), 'C': (565,)},
        'Mines (non-coal), above ground': {'': (565, 704, 840, 979)},
        'Mines (non-coal), below ground': {'': (704, 840, 979, 1095)},
    }
    for emp, areas in cs.items():
        for area, vals in areas.items():
            for sk, d in zip(SK, vals):
                r.append(mw('Central', ('Area ' + area) if area else '', sk, d * 26, '2026-10-01', '2027-03-31', 'half-yearly VDA (Apr/Oct)', 'mw_cs_oct26',
                            daily=d, sched=emp, basis='daily', category=f'Central sphere {emp} {sk}',
                            note='central-sphere establishments only; monthly x26 is indicative'))
    for area, (wo, wa) in {'A': (1024, 1111), 'B': (933, 1024), 'C': (794, 933)}.items():
        r.append(mw('Central', 'Area ' + area, '', wo * 26, '2026-10-01', '2027-03-31', 'half-yearly VDA (Apr/Oct)', 'mw_cs_oct26', daily=wo,
                    sched='Watch and ward (without arms)', basis='daily', category='Central sphere watch and ward without arms'))
        r.append(mw('Central', 'Area ' + area, '', wa * 26, '2026-10-01', '2027-03-31', 'half-yearly VDA (Apr/Oct)', 'mw_cs_oct26', daily=wa,
                    sched='Watch and ward (with arms)', basis='daily', category='Central sphere watch and ward with arms'))
    return r


MW_ROWS = _mw_rows()

# Other families: (family, jurisdiction, key, value, unit, effective_from, effective_to, source_id, note)
OTHER_ROWS = [
    ('epf', 'Central', 'epf.wage_ceiling', '25000.00', 'INR/month', '2026-09-17', '', 'pib_2313829',
     'Confirms the value already in params.v1.json; S.O. 5109(E) supersedes S.O. 2702(E) of 29 May 2026 (Rs 15,000 under the Code). Gazette text not read.'),
    ('epf', 'Central', 'epf.september_2026_split', '1-16 Sep at 15000; 17-30 Sep at 25000; one ECR', 'rule', '2026-09-01', '2026-09-30', 'epf_faq_sep26',
     'EPFO FAQ as reported; pro-rata by calendar days of the month.'),
    ('epf', 'Central', 'eps.membership_new_ceiling', 'EPF members outside EPS with wages <= ceiling on 17 Sep 2026 join EPS', 'rule', '2026-09-17', '', 'eps_sep26',
     'G.S.R. 847(E) dated 25 Sep 2026 (EPS 2026 para 7(1)(iii)).'),
    ('epf', 'Central', 'epf.ecr_due.2026-09', '2026-10-31', 'date', '2026-10-13', '', 'epf_ecr_oct26',
     'September 2026 wage month only; October 2026 contributions remain due 15 Nov 2026. The owner returns calendar has 15 Oct 2026.'),
    ('bonus', 'Central', 'bonus.eligibility_salary_max', '21000', 'INR/month', '2025-11-21', '', 'bonus_scc',
     'S.O. 4711(E) (25 Aug 2026), deemed in force from 21 Nov 2025; params.rules.v1.json holds the pre-Code value to 20 Nov 2025 only.'),
    ('bonus', 'Central', 'bonus.calc_ceiling', '7000', 'INR/month', '2025-11-21', '', 'bonus_scc',
     'S.O. 4710(E) (25 Aug 2026): Rs 7,000 or the minimum wage, whichever is higher; central v state minimum wage reading unsettled.'),
    ('pt', 'Odisha', 'pt.levied', '0', 'flag', '2026-04-01', '', 'pt_od_apr26',
     'Odisha Ordinance 02 of 2026 (21 Apr 2026) repealed the Act with effect from 1 Apr 2026; dues before then remain recoverable.'),
    ('pt', 'West Bengal', 'pt.slabs', '0-20000:0; 20001-30000:100; 30001-50000:140; 50001-100000:170; >100000:208', 'INR/month', '2026-10-01', '', 'pt_wb_aug26',
     'Source describes the new Schedule as "proposed to substitute" under Notification No. 756-L of 07.08.2026; confirm the final notification before use.'),
    ('pt', 'Karnataka', 'pt.february_amount', '300', 'INR', '2026-02-01', '2026-02-28', 'pt_ka_jan26',
     'Confirms month_amounts 02 = 300 in params.v1.json for February 2026.'),
    ('pt', 'Maharashtra', 'pt.due_day', '15', 'day of month', '2026-02-28', '', 'pt_mh_mar26',
     'Rule 11(3) amended: monthly and annual (15 March) due dates move to the 15th. Matches the owner returns calendar.'),
    ('lwf', 'Haryana', 'lwf.employee_contribution', '0.2% of wages, max 35', 'INR/month', '2026-01-01', '', 'lwf_hr_may26',
     'Employer twice the employee share (max Rs 70). Earlier cap Rs 34 from 1 Jan 2025.'),
    ('lwf', 'Karnataka', 'lwf.coverage_headcount', '10', 'employees', '2026-01-07', '', 'lwf_ka_jan26',
     'Karnataka Act 05 of 2026: any establishment with 10 or more employees (was more than 50).'),
]

# Labour Code state rules reported by secondary sources:
# (state, code, date ('' when the source gives none), source, note)
CODE_RULES = [
    ('Uttar Pradesh', 'code_wages', '2026-08-12', 'lc_up', 'Notification No. 1377/XXXVI-03-2026-1901341 dated 12 Aug 2026; in force from gazette publication.'),
    ('Uttar Pradesh', 'code_oshwc', '2026-08-27', 'lc_up', 'Notification No. 962/XXXVI-03-2026-1903305 dated 27 Aug 2026.'),
    ('Andhra Pradesh', 'code_oshwc', '2026-08-07', 'lc_ap_rj_br_tr', 'Attachment named "OSHWC-Andhra-Pradesh-Rules-2026_07.08.2026".'),
    ('Andhra Pradesh', 'code_wages', '', 'lc_ap_rj_br_tr', 'Final rules listed; date not stated by the source.'),
    ('Andhra Pradesh', 'code_ir', '', 'lc_ap_rj_br_tr', 'Final rules listed; date not stated by the source.'),
    ('Bihar', 'code_wages', '', 'lc_ap_rj_br_tr', 'Attachment named "Code-on-Wages-Bihar-Rules-2026-july032026".'),
    ('Bihar', 'code_ir', '', 'lc_ap_rj_br_tr', 'Attachment named "Industrial-Relation-Bihar-Rules-2026-july072026".'),
    ('Bihar', 'code_ss', '', 'lc_ap_rj_br_tr', 'Final rules listed; date not stated.'),
    ('Bihar', 'code_oshwc', '', 'lc_ap_rj_br_tr', 'Final rules listed; date not stated.'),
    ('Rajasthan', 'code_oshwc', '', 'lc_rj', 'Final OSH&WC Rules 2026 reported 3 Jul 2026; date not stated.'),
    ('Tripura', 'code_oshwc', '', 'lc_ap_rj_br_tr', 'Tripura OSH&WC Rules 2026 reported 17 Aug 2026; date not stated.'),
    ('Ladakh', 'code_wages', '', 'lc_ladakh', 'Reported 5 Oct 2026; date not stated.'),
    ('Ladakh', 'code_ss', '', 'lc_ladakh', 'Reported 5 Oct 2026; date not stated.'),
    ('Ladakh', 'code_ir', '', 'lc_ladakh', 'Reported 5 Oct 2026; date not stated.'),
    ('Lakshadweep', 'code_wages', '', 'lc_lakshadweep', 'Reported 5 Oct 2026; attachment named "code-on-wages-central-rules-2026"; date not stated.'),
    ('Lakshadweep', 'code_ss', '', 'lc_lakshadweep', 'Reported 5 Oct 2026; date not stated.'),
    ('Lakshadweep', 'code_ir', '', 'lc_lakshadweep', 'Reported 5 Oct 2026; date not stated.'),
    ('Arunachal Pradesh', 'code_wages', '', 'lc_arunachal', 'Reported 1 Oct 2026 as final; attachment named "...rules-2022"; whether these are 2026 final rules is unclear.'),
    ('Arunachal Pradesh', 'code_ss', '', 'lc_arunachal', 'Reported 1 Oct 2026 as final; attachment named "...rules-2021"; unclear.'),
    ('Arunachal Pradesh', 'code_ir', '', 'lc_arunachal', 'Reported 1 Oct 2026 as final; attachment named "...rules-2021"; unclear.'),
    ('Mizoram', 'code_ss', '', 'lc_mz_ss', 'B.14015/6/2019-LESDE; reported 13 Oct 2026; date not stated.'),
    ('Mizoram', 'code_oshwc', '', 'lc_mz_osh', 'B-11011/12/2026-LESDE; reported 13 Oct 2026; date not stated.'),
]

# Per-state/family research outcome notes that are not rows (checked, nothing loadable).
CHECK_NOTES = {
    ('min_wage', 'Andhra Pradesh'): ('newer_found_not_loaded', ['mw_ap_oct26'],
                                     'October 2026 VDA notified 28 Sep 2026 (Rs 9,171.20/month reported), but the source table does not add up (e.g. 3,700 + 9,171.20 is printed as 12,647.20) and is headed "Apr-Sep 2026"; not loaded.'),
    ('min_wage', 'Kerala'): ('newer_found_not_loaded', ['mw_kl_may26'],
                             'April 2026 shops rates are district- and grade-wise (DA differs by district); not encoded because locations carry no Kerala district grade.'),
    ('min_wage', 'Delhi'): ('not_found', [], 'No April 2026 or October 2026 Delhi order found; aggregators repeat the April 2025 rates (Rs 18,456 unskilled) and FactoHR reports a fake October 2025 DA order. labour.delhi.gov.in unreachable.'),
    ('min_wage', 'Haryana'): ('confirmed', ['mw_hr_apr26'], 'April 2026 notified rates applied under D-022 (highly skilled 19,425.85, owner row 19,425.84 kept for history); no October 2026 revision found. hrylabour.gov.in unreachable.'),
    ('min_wage', 'Bihar'): ('confirmed', [], 'TeamLease RegTech (via search) reports Rs 436/452/551/672 per day from 1 Apr 2026 = owner rows x26; no October 2026 revision found.'),
    ('min_wage', 'Uttarakhand'): ('not_found', [], 'April 2026 revision held (notification 1203/4-01/2024 of 23 Apr 2026, as reported); no October 2026 revision found.'),
    ('min_wage', 'Rajasthan'): ('not_found', [], 'No 2026 revision found; last reported rate Rs 285/day unskilled.'),
    ('min_wage', 'Karnataka'): ('conflict', ['mw_ka_may26'], '22 May 2026 notification: published figures differ from the owner table; under D-022 the notified figures are applied and the owner rows kept for history. Writ appeals pending before a Division Bench (LiveLaw 21 Sep 2026; Bar & Bench).'),
    ('min_wage', 'Central'): ('newer_found', ['mw_cs_oct26', 'mw_cs_oct26_dcps', 'mw_cs_apr26'], 'Central sphere VDA from 1 Oct 2026 (CPI-IW 424.80 to 431.42). April 2026 order listed but its PDF was not read.'),
    ('esi', 'Central'): ('not_found', ['esi_azb', 'esi_draft_reg'], 'No revision of the Rs 21,000 ESI ceiling or the 0.75%/3.25% rates found. ESIC treats the CoSS wage definition as in force from 21 Nov 2025 and the Central SS Rules from 8 May 2026 (as reported). Draft ESI (General) Regulations 2026 published Aug 2026. esic.gov.in unreachable.'),
    ('gratuity', 'Central'): ('not_found', [], 'No Code-era notification of the gratuity ceiling found; params.rules.v1.json holds Rs 20 lakh only to 20 Nov 2025. Reports of Rs 25 lakh concern Central Government employees, not the Code.'),
    ('holidays', 'Central'): ('not_held', [], 'No dated 2026 or 2027 holiday lists are held in the repository (only the owner NFH matrix). The owner\'s Holiday Notification 2025 and 2026 files could not be opened from this session (access refused); a Bihar 2027 government holiday list was published 16 Oct 2026 (DCPS).'),
    ('labour_codes', 'Central'): ('resolved_d022', [], 'Switch date 21 Nov 2025, the commencement in force (S.O. 5319-5322(E)), per owner ruling D-022; Central rules G.S.R. 342-345(E) of 8 May 2026 recorded as a fact only.'),
}

# Last minimum-wage notification seen per jurisdiction: (notification date, number or reference, effective date, source id).
# Number '' = not printed by the source. Jurisdictions not listed: only the owner matrix is held (no notification identified).
MW_LAST_NOTIFICATION = {
    'Central': ('2026-09-30', 'Labour Bureau File No. 6/1/2026-VDA', '2026-10-01', 'mw_cs_oct26'),
    'Gujarat': ('2026-10-05', 'Special allowance order 01-10-2026 to 31-03-2027', '2026-10-01', 'mw_gj_oct26'),
    'Odisha': ('2026-10-08', 'Odisha_SMW_OCT26 (VDA order)', '2026-10-01', 'mw_od_oct26'),
    'Madhya Pradesh': ('2026-10-01', 'VDA order 01.10.2026 to 31.03.2027', '2026-10-01', 'mw_mp_oct26'),
    'Andhra Pradesh': ('2026-09-28', 'Commissioner of Labour, Vijayawada (A.P. Gazette Extraordinary, same day)', '2026-10-01', 'mw_ap_oct26'),
    'Chhattisgarh': ('2026-10-01', '8/New Way/Sh.A/2026/2660', '2026-10-01', 'mw_cg_oct26'),
    'Meghalaya': ('2026-10-01', 'LE&SD.9/2023/Pt/33', '2026-10-01', 'mw_ml_oct26'),
    'Chandigarh': ('2026-09-07', 'Chandigarh Administration notification (rates 01.04.2026 to 30.09.2026)', '2026-04-01', 'mw_ch_apr26'),
    'Maharashtra': ('2026-08-05', 'Labour Commissioner special allowance notification (01.07.2026 to 31.12.2026)', '2026-07-01', 'mw_mh_aug26'),
    'West Bengal': ('2026-06-22', 'Labour Department notification (01.07.2026 to 31.12.2026)', '2026-07-01', 'mw_wb_jul26'),
    'Telangana': ('2026-05-30', 'G.O.Ms.No.6, LET&F', '2026-06-01', 'mw_tg_may26'),
    'Jharkhand': ('2026-05-25', 'JHMWR2026May25 (s.6 Code on Wages)', '2026-04-01', 'mw_jh_may26'),
    'Karnataka': ('2026-05-22', 'Final notification (81 scheduled employments; challenged before the High Court)', '2026-05-22', 'mw_ka_may26'),
    'Punjab': ('2026-05-01', 'Revision of minimum wages notification 01.05.2026', '2026-05-01', 'mw_pb_may26'),
    'Goa': ('2026-04-29', 'VDA_April_2026', '2026-04-01', 'mw_ga_apr26'),
    'Uttar Pradesh': ('2026-04-17', 'UP minimum wages order (April 2026)', '2026-04-01', 'mw_up_apr26'),
    'Haryana': ('2026-04-01', 'Gazette notification (reported as No. 2/25/26-2 Lab.)', '2026-04-01', 'mw_hr_apr26'),
    'Kerala': ('2026-04-01', 'Shops and commercial establishments DA (district-wise)', '2026-04-01', 'mw_kl_may26'),
}

# Basis for each cycle assumption (shown with the expected dates).
MW_CYCLE_BASIS = {
    'apr_oct': 'VDA revised twice a year from 1 April and 1 October on the CPI-IW average (state VDA practice; e.g. UP and Bihar Code on Wages rules r.5, as reported)',
    'jan_jul': 'special allowance / VDA revised from 1 January and 1 July (notifications held for these dates)',
    'annual_apr': 'one notification a year effective 1 April (notifications held for these dates)',
    'irregular_6m': 'no fixed cycle in the notifications held; reviewed six months after the last one',
    'irregular_12m': 'no fixed cycle in the notifications held; reviewed twelve months after the last one',
    'sector_wise': 'sector-wise notifications on separate dates (Kerala); reviewed twelve months after the last one held',
}

# Owner decision D-022 (20 Oct 2026): where a researched value conflicts with an owner row, the value officially
# notified and in force wins; the owner rows are kept for history but no longer used.
D022 = 'D-022 (owner ruling, 20 Oct 2026): the officially notified value in force wins; owner rows kept for history only'
# States whose researched minimum-wage rows prevail over the owner rows for the same cycle.
MW_PREVAILS = {('Karnataka', '2026-05-22'), ('Haryana', '2026-04-01')}
