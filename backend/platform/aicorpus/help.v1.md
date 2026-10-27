<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<!-- Help corpus for the MySpace assistant's AI answers (ai_corpus.go). One section per "## slug | title | screen"
     line. Plain product facts only; statutory values are never written here: they come from the governed
     parameters through the assistant's tools. Sources: Help (PUB06), docs/research/VALIDATION_RULES.md,
     docs/project/DECISIONS.md, PROVIDERS.md, PRODUCT_WALKTHROUGH.md. -->

## getting-started | Getting started with Records | /records/help
Create an account and choose your organisation kind, or sign in. Add your establishments under Establishments and locations, or load the synthetic demo company. Upload your data in the Records input template (.xlsx or .csv). Blank cells stay "not supplied". Run the mandatory checks, choose registers, generate, preview and download the ZIP. Record what you file under Obligations, reminders and filing evidence: a downloaded file is not a filed return.

## upload-data | Uploading payroll data | /records/workspace/data
Upload payroll, attendance and employee master data under Data. The Records input template (Employees, Monthly, Attendance and Accidents sheets) is read directly. Any other XLSX or CSV export goes through column mapping first. Scanned PDFs and images need text recognition before their values can be used, and every value read from a scan must be confirmed by a person. The upload size limit is a platform setting.

## column-mapping | Mapping your own file's columns | /records/workspace/runs/new/mapping
Map your own file: every column of an XLSX or CSV export is proposed a Records field from, in order of precedence, a saved mapping template, an organisation synonym, the canonical field name, the owner's synonym dictionary, the Records header dictionary and curated suggestions. Ambiguous headers and two columns proposing one field are never decided for you. Nothing is saved until you convert. Columns you decide by hand become learned synonyms for your organisation. Mapping a pay component says nothing about its statutory treatment; classify it in Facts and classification.

## ai-mapping-suggestions | AI suggestions for unmatched columns | /records/workspace/runs/new/mapping
When no template, synonym or dictionary entry matches a header, and the self-hosted AI models are on, Records compares the header's meaning with every Records field and shows the closest one as an "AI suggestion" with a lower confidence. It is never applied automatically: you accept it or choose another field, and your choice is learned like any other manual decision. Only the header text is compared, never the column's values.

## validation-tiers | Which checks run on which plan | /records/help/rules
Validation rules are grouped by plan tier (decision D-020). Free runs integrity, payroll arithmetic, mapping, completeness, consistency, attendance and component-mapping rules. Basic adds PF, ESI, payment, contract-labour and returns-readiness rules. Premium adds minimum wages, professional tax, labour welfare fund, leave, overtime, bonus, state rules and risk analytics. Platinum adds Code on Wages s.2(y) restructuring. Results on a lower plan say plainly which checks were not run.

## validation-results | What a check result means | /records/help/rules
Each rule reports one outcome per run: passed (evaluated on every applicable record, no finding above info), failed, partial (passed where it could run; other records not checked, reasons listed; not a pass), not checked (inputs or parameters missing, with the reason), not applicable (nothing in scope it applies to), locked (tier above the plan: it ran, only counts are shown) or inactive. Unknown, not run and unsupported never count as passed.

## validation-flags | Stop-run and register-blocking rules | /records/help/rules
A failure of a stop-run rule (for example a missing employee identifier or name) blocks every register for the affected location and period until it is fixed. A failure of a register-blocking rule blocks only the registers it names, for example the PF register for a PF rule. Severity: owner Critical is critical and blocking, High is error, Medium and Low are warning.

## rule-categories | Rule categories | /records/help/rules
Every rule has one category besides its family and tier: Statutory (a requirement of an Act, rule or notification), Arithmetic (sums and computations in the data), Logical / consistency (dates, attendance and balances that must agree), Data quality / completeness (identifiers, masters, mappings and register particulars) and Cross-domain (agreement between registers, returns and periods, and risk analytics). The rule catalogue lists every rule with its legal reference and source.

## registers-bundles | Preparing registers and bundles | /records/workspace/runs/new/context
Choose the dataset, period and locations; Records checks which registers apply before anything is generated. Generating a bundle is an explicit action that may use your plan's downloads or credits. Bundles run in the background; you can follow progress and download the ZIP when it finishes. Registers whose template is not found or uncertain must be resolved before preview and generation.

## register-regime | Which register formats are used | /records/coverage
Wage months ending on or before the Labour Codes commencement use the old-law formats. Later months use the state's own Labour Code formats once its final rules are in force; otherwise the Central Code format is used as interim practice (decision D-015). State Shops and Establishments, Professional Tax and Labour Welfare Fund formats continue after the Codes (D-017). The commencement date and the state rule dates are governed parameters.

## inspection-packs | Inspection packs | /records/workspace/inspection-packs/new
An inspection pack prepares the registers for one inspection type (labour, PF, ESI, PT, LWF, factory or BOCW), period and scope. The PF and ESI packs contain wage registers, muster-cum-wage rolls, employee registers, PF and ESI statements and, for ESI, the accident book (D-012).

## signing | Signing registers | /records/workspace/repository
Every register is signed before a bundle can be locked as final or delivered (D-025): digitally through the configured signing provider, or signed by hand with the scan of the signed pages uploaded and the signer named. The latest signed copy of each register is kept as the employer's register of record for the organisation's retention period.

## returns-calendar | Returns, due dates and reminders | /records/workspace/returns
The compliance calendar lists each return and remittance with its due date and status for your locations. Reminders go out before due dates by the channels you choose; quiet hours apply. Mark a return filed with its acknowledgement reference as evidence. Penalty references are shown for information with "verify with your adviser"; they are not a calculation of liability.

## advisory | Advisory report | /records/workspace/runs/new/advisory
The advisory report is built from one validation run in three versions: payroll (row-level fixes), compliance (obligations at risk, exposure, owners) and management (no employee data). It is advisory, not legal advice, and never hides a mandatory finding. An AI plain-language summary can be drafted from the computed findings; it is labelled "AI draft, review before issue" and appears in the report only after a person accepts it.

## wage-restructuring | Code on Wages 50% rule | /records/workspace/runs/new/validation
Where the s.2(y) wage-definition finding appears, the card "Restructure on wages.complymgmt.ai" explains the three steps: download the restructuring workbook, upload it on the wages site, and bring the returned structure back, which re-validates. Records sends nothing to the other site.

## karma-help | Getting help from Karma | /records/help
Ask Karma for help from MySpace or the Help page: a managed-service request records what you need, and the Karma team works on it under a time-bound support access grant that your administrator controls. Read grants cannot change anything.

## settings-decisions | Settings and decisions | /records/workspace/admin/settings
Business settings (task due days, reminder defaults, upload size, providers and AI assistance) are typed, versioned settings with history and rollback. Sensitive settings wait for a second person with the approve permission. An organisation administrator can switch AI assistance off for the organisation.

## ai-assistant | How the AI assistant answers | /myspace/records
The MySpace assistant first uses its rule-based intents. Only when it does not recognise a question, and AI is on, does a self-hosted open-source model draft an answer from Records' own help, rule catalogue, coverage and the data your role may read (your findings and calendar). Every AI answer cites its sources, never computes a statutory amount itself (it quotes the governed parameters and the validation engine), never changes data, and refuses questions outside Records. Check the cited sources before relying on it. No data is sent to an external AI service.

## privacy-data | Data protection | /records/help
Identity numbers are masked (PAN, Aadhaar and bank account show the last four characters only). Payroll and identity data is never written to logs. AI requests are recorded in the audit log by fingerprint (hash), model and time, never by their text. Demonstration data is synthetic.

## out-of-scope | What the assistant does not do | /myspace/records
The assistant answers questions about Records, your workspace data, Indian labour-law registers and returns as Records prepares them. It does not give legal advice, does not answer general knowledge, coding or personal questions, does not file returns or make payments, and does not change data. Legal certification remains with your compliance reviewer.
