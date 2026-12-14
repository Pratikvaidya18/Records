// Help for each journey, each menu, and each role.
// Plain words. A prepared register is not a government filing.
// The system administrator can open every manual. Everyone else sees their own.

export const JOURNEYS = [
  {
    id: 'start',
    title: 'Sign in and see your own work',
    menu: 'MySpace',
    screens: ['PUB04', 'PUB05', 'HOME01', 'HOME02'],
    who: 'Everyone who has an account.',
    what: 'MySpace is your desk. It shows the organisation you are in, the work waiting, and the next honest step. It does not prepare a register by itself.',
    steps: [
      {screen: 'Sign in', see: 'Email and password. You can show the password while you type.', do: 'Use the account you were given. Do not share it.'},
      {screen: 'MySpace', see: 'Your organisation, and a short list of what to do next.', do: 'Read the next step. If it says locations are missing, do that before any upload.'},
      {screen: 'Workspace overview', see: 'Counts of locations, open runs, and what is not ready.', do: 'Open the item that is blocking you. Do not skip a red gap.'},
      {screen: 'SMERA compliance assistant', see: 'The SMERA question box at the bottom of MySpace, suggested questions such as “What’s due this month?” or “What’s missing?”, and “Packs:” naming the knowledge packs MySpace answers from.', do: 'Type a question, or click a suggested question. SMERA answers using your workspace data and the active knowledge packs, and links to the screen where you can act. Ask about your role (“What can I do?”), applicability, appropriate government, weekly offs, mapping, validations, approvals, returns or notices. Treat answers as guidance, and check statutory points against the Act or your consultant.'},
      {screen: 'Knowledge packs', see: '“Packs:” on MySpace, and MySpace settings for administrators.', do: 'MySpace answers from country and domain packs. The default packs are Global core and India: labour compliance and registers. An administrator opens MySpace settings to switch packs on or off and to add the organisation’s own verified answers, which take priority over the built-in answers.'},
      {screen: 'Rule-based or hybrid mode', see: 'MySpace settings, the assistant engine: Rule-based, or Hybrid (rules first, then AI).', do: 'Rule-based gives fixed answers and portal actions only; no AI service is called. Hybrid keeps portal actions rule-based and sends open questions the rules cannot match to the server’s AI provider, answered from your active packs and your own answers only; no employee or wage data is sent. Hybrid can be chosen only when an AI provider is configured on the server. If none is configured, SMERA stays rule-based.'},
    ],
  },
  {
    id: 'locations',
    title: 'Tell us each location before any data',
    menu: 'Organization · Establishments and locations',
    screens: ['ORG02', 'ORG03'],
    who: 'A company administrator, or the person onboarding the client.',
    what: 'Registers follow the location. Each site needs its state or union territory, the type of establishment, and the appropriate government. A factory, a shop or establishment, a construction site, and a contractor site do not keep the same forms.',
    steps: [
      {screen: 'Company profile', see: 'The legal name and how the organisation is set up.', do: 'Confirm the name that should appear on the register. This is not a government registration.'},
      {screen: 'Locations', see: 'A list of sites, or an empty list.', do: 'Add each office, factory, or site that is a real establishment. You can type them or upload a list. A client site or a remote group with no address is not its own establishment.'},
      {screen: 'One location', see: 'State, district or city, PIN if you have it, establishment type, appropriate government, and the weekly off.', do: 'If the PIN is unknown, choose the city, district, and state. Do not guess a PIN. First say whether weekly offs are company-wide, or differ by location, department, or employee category. Officers can be a 5-day week while housekeeping is a 6-day week, and finance can take the second and fourth Saturday. If it is not company-wide, download the single-company Locations & Weekly offs template, fill Weekly Off (5-day, 6-day or staggered) on the Locations sheet and the richer patterns, departments and employee categories on the Weekly offs sheet, then upload it on Bulk upload locations under Single company. Both sheets are checked strictly. A Weekly Off value that is not 5-day, 6-day or staggered, or a Weekly offs row with a pattern that is not recognised, an unknown location, an Applies to value that is not recognised, or a missing Department or Employee Category, is refused with the row named. A file with any such row is not saved at all. Correct the row and upload again. The product does not guess Sunday. A person who travels, or works from home, stays on the establishment they are on the rolls of.'},
      {screen: 'Bulk upload locations', see: 'Two different files on one page: the Onboarding workbook for many companies, and a Locations & Weekly offs template for one company.', do: 'Use the Onboarding workbook when you are setting up several companies at once: companies, locations of any type, contractors and registrations in one file. Use the single-company Locations & Weekly offs template, under Single company, for the locations and weekly offs of the one company you have open. The single-company file cannot add contractors, registrations, or other companies. Download the template for the one you need, because the two files are not interchangeable. Nothing is saved until the whole file has no problems.'},
      {screen: 'Merge', see: 'A tick on each place, and a choice of the establishment that keeps the registers.', do: 'Tick the client sites and remote groups that have no Shops & Establishments licence. Choose the establishment that has the address. Merge only when you mean to. Their people are then printed on that establishment’s registers. Separate puts the place back. Nothing is merged for you.'},
      {screen: 'Applicability', see: 'How many registers, returns, and abstracts apply to the places you named.', do: 'Read the list. If a form is not on file for that state, the screen says so. It does not invent one.'},
      {screen: 'Appropriate Government: what it means', see: 'On a location, the badge State sphere or Central sphere, and the Appropriate government choice inside the location.', do: 'Under Indian labour law each Act is administered for an establishment either by the Central Government or by the State Government. That authority is the Appropriate Government, and it decides which rules, which forms and which authority apply. Most shops, offices and factories follow the rules of their state. Certain establishments, such as central public sector undertakings, railways, ports, mines and banks, are in the Central sphere.'},
      {screen: 'Appropriate Government: choose State or Central', see: 'The location detail page, with State and Central under Appropriate government.', do: 'Open Establishments and locations, open the location, and under Appropriate government choose State or Central. Save. The location then shows State sphere or Central sphere. It decides, for example, whether the Central or the state CLRA, BOCW and ISMW rules and formats apply. In the bulk files use the Appropriate Government column with the value state or central. At company level, open the Compliance profile and set the Appropriate Government default: State, Central, or Derived, which means Records decides from the company and location attributes.'},
      {screen: 'Appropriate Government: overrides per Act', see: 'Company settings, the Appropriate government section and its override policy.', do: 'Records derives the Appropriate Government per Act and location. Under Company settings > Appropriate government the organisation chooses its override policy: Not allowed (always use the derived value), Administrators may override with a reason, or Any preparer may override with a reason. An override records who decided and why. It does not change the law.'},
      {screen: 'Establishment types', see: 'Shop, Commercial establishment, Factory, Contractor site (CLRA) and Building / construction site (BOCW). Tick every type that is true for the site.', do: 'A shop (retail store, showroom) or a commercial establishment (office, IT/ITES, service centre) is considered under the state Shops & Establishments Act. A factory follows the Factories Act or the OSH Code, the factory rules of its state, and minimum wages by scheduled employment. A contractor site (CLRA) keeps the contract labour registers, and a building or construction site (BOCW) follows the Building & Other Construction Workers Act and its cess registration.'},
      {screen: 'How it drives registers, returns, notices and abstracts', see: 'The Applicability step and the Scope matrix: location, Act, and the registers, returns and records that apply, with why each applies.', do: 'Once each location has its state, its establishment type and its Appropriate Government, Records applies the legal rules in force for that state and period. Registers: the statutory registers, cards, slips and statements for each Act that applies to the site. Returns: monthly, half-yearly and annual returns such as PT, PF, ESI, LWF and state returns, shown in the returns calendar. Notices and abstracts: the display notices and abstracts the site must put up, in the languages the rules require. The period matters: a month before the Labour Codes uses the older form where that form is on file, and later months use the Labour Code version. If a register is not listed for your site, check the state, the establishment type and the Appropriate Government before anything else. Also set the minimum-wage zone on the location, or notice wage rates can print blank.'},
    ],
  },
  {
    id: 'engagement',
    title: 'Record the scope of work',
    menu: 'Organization · Clients',
    screens: ['CON02'],
    who: 'A consultant, or a Karma person who onboards a client.',
    what: 'The scope says what this engagement covers. It is not a government registration, and it is not the fee.',
    steps: [
      {screen: 'Scope of work', see: 'A box of up to 1,500 characters.', do: 'Paste the clause. Line breaks, numbers and punctuation are kept. It is shown as text, not as a formatted page.'},
      {screen: 'Agreement page', see: 'A place to attach one file, on the new-client form and on the organisation step.', do: 'Mask the fees and commercials first. Upload only the section that states the scope. A PDF or a picture, up to 8 MB. The file is kept as you uploaded it. Figures are not read out of it.'},
    ],
  },
  {
    id: 'upload',
    title: 'Upload the month and map the columns',
    menu: 'Prepare · Upload or connect source',
    screens: ['RUN01', 'RUN03', 'RUN06'],
    who: 'A preparer, company user, consultant, or contractor who maintains the records.',
    what: 'You bring the month’s data. The product first matches your column names to its fields from the synonym list, then asks where it is still unsure. You can save that match as your company’s template so the next month is quicker.',
    steps: [
      {screen: 'Run details', see: 'The period, the locations, and the kind of output you want.', do: 'Choose the month and the sites. A location that is not onboarded cannot be mapped later by force.'},
      {screen: 'Upload', see: 'A place for the Records template, your own spreadsheet, or a file you already keep.', do: 'Upload the file. Blank cells stay “not supplied”. They are not treated as zero. A blood group is printed as written. If it is not A, B, O or AB, it is also listed as an anomaly. On each location, say whether the week is 5-day, 6-day or staggered. If the client has a leave register and no day-by-day attendance, use the Leave sheet. Those dates keep their abbreviation, such as CL or EL. The weekly off is marked from the location. Every other day is present. If the wage row says 26 days, the muster is brought to 26 and the difference is shown as absent. If this client pays a daily rate, set that on the wage structure before the upload. The month is the rate times the payable days. The daily rate is not replaced. A monthly figure they already sent is kept, and the difference is written on the row.'},
      {screen: 'Suggested match', see: 'Each of your columns, and the field the synonym list suggested.', do: 'Accept a suggestion only if it is the same fact. Basic wages is not gross wages.'},
      {screen: 'Still unmatched', see: 'Columns nobody could match.', do: 'Choose the field yourself, or leave it unmapped. If you override a suggestion, you will be warned. A wrong map is stored as your choice, and the register can come out wrong.'},
      {screen: 'Your template', see: 'A saved map for this company.', do: 'Save it. Next time, pick this template. If the file no longer matches, you can overwrite the template or save a second one.'},
      {screen: 'Prepare your sheets', see: 'An employee master, an attendance or leave sheet, and a payroll or wages sheet, in the Records template or in your own layout.', do: 'Keep the employee code, name, father’s or spouse’s name, gender, dates of birth and joining, designation, department, UAN, ESIC number, bank account and the location each person is on the rolls of. Keep day-by-day attendance codes, or a Leave sheet when only a leave register exists. Keep one wage row per employee per month: earnings (basic, DA, allowances), deductions (PF, ESI, PT, LWF), payable days and net pay.'},
      {screen: 'Location matching', see: 'Each employee row, and the location it is matched to.', do: 'Every employee row must match a location that is already onboarded. A location that is not onboarded cannot be mapped later by force: add it on Locations first. A person who travels, or works from home, stays on the establishment they are on the rolls of. If a location is matched to the wrong site, correct the location in the file or add the missing site, then upload again.'},
      {screen: 'Wage rows and attendance', see: 'One wage row per employee per month, and the muster built from attendance.', do: 'If the wage row says 26 days, the muster is brought to 26 and the difference is shown as absent. A monthly figure the client already sent is kept, and any difference from the calculated figure is written on the row. If the client pays a daily rate, set that on the wage structure before the upload: the month is then the rate times the payable days. A blank cell stays “not supplied” and is never treated as zero.'},
      {screen: 'Synonyms and your template', see: 'Prepare > Input templates and synonyms, and the saved mapping templates.', do: 'Administrators can extend the list of recognised headings under Prepare > Input templates and synonyms, so that your organisation’s usual column names are matched automatically. After mapping, save the result as your company’s template. Next month pick the template and the mapping is applied at once. A file for one client must never be mapped with another client’s template.'},
    ],
  },
  {
    id: 'checks',
    title: 'Run the checks you paid for',
    menu: 'Prepare · Validation',
    screens: ['RUN07', 'RUN08', 'RUN09'],
    who: 'The person preparing the month, and the reviewer who will read the advisory.',
    what: 'Checks compare the rows you supplied with the rules in the pack you chose. A higher pack checks more. The report says what was checked, what failed, and what this pack does not cover. It is an advisory on your data. It is not a legal opinion and it does not file anything.',
    steps: [
      {screen: 'Choose the pack', see: 'The checks included in your plan, and any wider pack you can add.', do: 'Read what is not included. A starter pack must not be described as a full wage review.'},
      {screen: 'Run', see: 'A count of rows and the findings.', do: 'Open each finding. Fix the source, or record why you are leaving it. A starter finding does not stop the register. It is printed on the register and in the advisory. Only a statutory finding stops that register.'},
      {screen: 'Apprentices, interns, NAPS and NATS', see: 'A warning named ENG-001, and the people it names.', do: 'These people are left off the ordinary employment registers. An apprentice register still includes them. A person who may edit rules can include them again. That choice applies to every client.'},
      {screen: 'Advisory', see: 'A written report of failures and the next step.', do: 'Download it if you need to show what was and was not checked. Wage restructuring, where it applies, is handed to the wages product. It is not calculated here by treating a blank as zero.'},
      {screen: 'Errors versus warnings', see: 'Checks run, passed, findings and blocking items, and each finding with its rule, the employees named and the suggested next step.', do: 'A statutory check that failed is an error: a rule required by law is not met, for example a wage below the notified minimum. It stops that register until it is fixed, unless you knowingly choose to print with the anomalies documented. An anomaly in the data is a warning: a data quality issue such as a missing UAN, an unusual blood group value or a bank account problem. It does not stop the register and it is printed on the advisory. Apprentices, interns, NAPS and NATS (ENG-001) are left off ordinary employment registers but stay on the apprentice register. Rules outside your plan’s pack are listed as not checked, so you know what was not reviewed.'},
      {screen: 'Fix the source, then re-run', see: 'The finding, the row it names, and the advisory.', do: 'Correct the value in your source file, upload the month again, and re-run the checks. Where a finding is correct as supplied, record why you are leaving it. If the minimum-wage zone is missing, set the zone on the location so rates and notices are filled. Download the advisory report when you need to show what was and was not checked.'},
      {screen: 'Generate with flagged anomalies documented', see: 'The generate step and the tick “print even if a statutory check failed”.', do: 'Warnings never stop a register; they are recorded on the advisory. A statutory finding stops only the register concerned. If you have read the anomalies and still need the registers, tick “print even if a statutory check failed”. The anomalies stay documented in the advisory and in the run history, so an approver can see exactly what was accepted.'},
    ],
  },
  {
    id: 'registers',
    title: 'Produce the registers and take them from the download centre',
    menu: 'Prepare · Documents',
    screens: ['RUN10', 'RUN11', 'RUN14', 'REP01'],
    who: 'The preparer, and anyone who may download an approved copy.',
    what: 'After locations, mapping, and the checks you chose, you can produce one register or a set: by period, Act, state, or location. You can read a register on screen and download the PDF. A spreadsheet is not in the pack until a different person has approved that request.',
    steps: [
      {screen: 'What can be produced', see: 'Registers the data can fill, and registers still missing a fact.', do: 'Produce only what is ready, or go back and supply the missing fact. Do not expect a form the state does not have on file. For Gujarat, the wage register Form IX is printed in the Central Form IX layout on one A3 page, and its header says it is not prescribed by the Gujarat Rules. The Central Form IX is not printed beside it. A place you merged does not get its own set. Its people are on the establishment you chose.'},
      {screen: 'Generate', see: 'One register, or a bulk set, and the old-law or labour-code version for that period.', do: 'Choose the period. A month before the labour codes uses the older form where that form is on file. Tick “print even if a statutory check failed” only when you have read the anomalies and still want the registers. Employee code, name, UAN and bank-account problems are already on the advisory. They do not stop the register. Correct them in the file for a more accurate result.'},
      {screen: 'OSH Code (OSHWC) registers in every state', see: 'Registers under the Occupational Safety, Health and Working Conditions Code, 2020 (OSHWC) in the list for each location, for a shop and for a factory in every state and union territory.', do: 'Where a state’s final OSH rules are in force Records uses the state’s own form; where they are not, it uses the Central OSH Code form, so every state and union territory has a set. A state’s DRAFT sheet, for rules not yet in force, is not in the default set: it prints only as a reference copy marked not in force, when that form is asked for by name. Some draft state forms are not filled from employee or wage data: the Karnataka register of work permitted outside the industrial premises prints the employer and the premises, and the Tamil Nadu home-worker employment and overtime registers print the establishment with the form’s numbered columns, because the Gazette copy gives column numbers only. Their entries are made by hand, and Records does not guess a heading.'},
      {screen: 'Hand-entry reference copies', see: 'Three Tamil Nadu forms in the list that print as one page of empty ruled rows: IR Form II (register of membership and subscription), and OSH&WC Forms XVIII-E (home worker’s employment register) and XVIII-F (register of overtime work). Each has a note that entries are made by hand.', do: 'Print the copy and write in it. IR Form II has 25 ruled rows on A4 portrait. Forms XVIII-E and XVIII-F have 13 each on A4 landscape. Each is one page. Records does not fill these forms from your data, because the Gazette copy gives no usable headings, and it does not guess a heading. They are reference copies, not a filled register.'},
      {screen: 'On screen', see: 'The register for the filter you set.', do: 'Read it. If a column is not in the form, it is not printed.'},
      {screen: 'Download centre', see: 'Packs by period, Act, state, and location.', do: 'Take the PDF from here. Downloads are approval-gated unless your organisation has switched the gate off in Approval: a register pack, return file or notices pack is released only after a different person approves that exact version, and until then the download is refused as awaiting approval. If you generate again, the new version needs its own approval. If you need a spreadsheet, request it. You cannot approve your own request. After the registers are produced, and again after you download them, a short question asks whether they came out right. Not now closes it. A request for a change goes to the Karma queue. It does not change the file you already downloaded.'},
    ],
  },
  {
    id: 'returns',
    title: 'Prepare a return, then record what was actually filed',
    menu: 'Prepare · Returns',
    screens: ['RET01', 'RET03'],
    who: 'The person who prepares returns, and the person who keeps the filing evidence.',
    what: 'A return can be prepared from the same data as the registers, for the period and the Act. Preparing it here does not file it on a government portal. When you do file, online or at the office, you record the acknowledgement here. Until that acknowledgement is stored, the return is not marked filed.',
    steps: [
      {screen: 'Returns overview', see: 'Which returns apply this period, and which are still short of data.', do: 'Open one. Supply the missing rows the same way you supplied the register data. For an annual or half-yearly return, you can instead open the return workbench and type the figures: no register run is needed.'},
      {screen: 'Prepared return', see: 'The form filled from your rows, for your review.', do: 'Check the totals against the register. Do not mark it filed from this screen.'},
      {screen: 'Filing evidence', see: 'A place for the acknowledgement, challan, or the note of an offline filing.', do: 'Store the proof you actually received. A download from this product is not that proof.'},
    ],
  },
  {
    id: 'notices',
    title: 'Abstracts to display, and a notice from an inspector',
    menu: 'Organization · Locations',
    screens: ['ORG03'],
    who: 'The person responsible for what is put up at the establishment, and the person who receives an inspector.',
    what: 'Two different things sit here. An abstract or notice to display is the text the establishment must put up. A notice from an inspector is a document you received. This product can prepare the display copy from the location you onboarded. It does not serve the notice on the department, and it does not reply to the inspector.',
    steps: [
      {screen: 'Location', see: 'The site, its Act, and its language where a regional copy is kept.', do: 'Confirm the site. A display notice for the wrong establishment type is the wrong notice.'},
      {screen: 'Display set', see: 'The abstracts that apply, and any that are not on file.', do: 'Prepare the set. Put up the copy at the site. Record the date you did that, if you keep that note. An abstract is labelled “summary prepared by Karma (not an official abstract)”, and a translated copy is labelled “Unofficial translation – verify”. Keep those labels on the copy you put up. A Maharashtra establishment that is not a shop, such as a factory, gets the minimum-wage notice with rates for its own scheduled employment, not the shop notice.'},
      {screen: 'OSH Code (OSHWC) abstracts and notices', see: 'The abstract of the Occupational Safety, Health and Working Conditions Code, 2020 (OSHWC) and the notices to display, for each location, in English, Hindi and, where the pack holds one, the state’s regional language. The pack covers 11 languages: English, Hindi, Marathi, Kannada, Tamil, Telugu, Gujarati, Bengali, Malayalam, Punjabi and Odia.', do: 'Prepare the set for the location’s state. Where no copy in the regional language is on file, the English copy is used and the screen says so. A regional copy is labelled “Unofficial translation – verify”; keep that label on what you put up.'},
      {screen: 'Holiday calendar', see: 'Settings · Holiday calendar: the holidays your notices print, for one year at a time, with the year switcher, filters, and a note that says where the year’s holidays come from.', do: 'Add holidays yourself, one at a time, or import them. A holiday applies to every location, to one state, to one client, or to one establishment. For one date, an establishment entry replaces a client entry, which replaces a state entry, which replaces an entry for every location. Import the Excel template or an .ics calendar: you choose the type and place for an .ics file, and yearly repeating events are listed only for the years you choose. Every import is previewed first. Rows with errors stop the import and nothing is saved. A location that none of your entries reaches keeps the packaged 2026 calendar, which is owner supplied and unverified, so check it before you put it up. For any other year with nothing entered, the holiday table prints blank, and the notice, the pack README and the generation report carry an advisory naming that year. Add or import that year’s holidays and prepare the notices again. Seeing and changing holidays are separate rights (holiday_calendar.read and holiday_calendar.manage), and the server enforces them.'},
      {screen: 'Minimum-wage rates', see: 'Settings · Minimum-wage rates: the rate rows each notice and check uses.', do: 'Registers, notices and checks take the rate that was in force for the period, so a revised rate applies from its effective date and earlier months keep the earlier row. Wage ceilings, such as the PF ceiling, are looked up by period in the same way. The built-in tables have no two different rates for the same state, zone, employment, skill and date. When a state revises a rate, add a new row and keep the old one.'},
      {screen: 'Inspector notice', see: 'A place to keep the notice you were given, and the date.', do: 'Store the notice. The reply, if one is due, is your action outside this register. The inspection module in the experience platform is the place for the visit itself.'},
    ],
  },
  {
    id: 'inspection',
    title: 'Make an inspection pack',
    menu: 'Records · Inspection pack',
    screens: ['REP02', 'REP01'],
    who: 'A preparer or an auditor assembling what an inspector, a client, or an internal review asked to see.',
    what: 'You choose the period and the registers. The pack lists what was produced and what is still missing, including records this product does not keep, such as a PF challan or a wage register from payroll. Signing is optional. Use it only when you are handing the pack to a client, an auditor, or an inspection.',
    steps: [
      {screen: 'Choose the period and the sites', see: 'The same locations you onboarded.', do: 'Do not include a site that was not in the run.'},
      {screen: 'Contents', see: 'Registers in the pack, and gaps named in words.', do: 'Leave a gap visible. Do not drop it to make the pack look complete.'},
      {screen: 'Sign, if you are handing it on', see: 'Your name, or a person you assign to sign.', do: 'Skip signing if you are only reading. Signing does not file the pack.'},
    ],
  },
  {
    id: 'access',
    title: 'Decide who can see and change what',
    menu: 'Organization · People and access',
    screens: ['ORG04'],
    who: 'A company administrator, or the system administrator.',
    what: 'Each person has a role. The role decides view, add, edit, and delete. Hiding a menu is not the control: the server checks the person’s role on every request, so a person without the right is refused even if they open the address directly. An auditor can read. An auditor cannot ask Karma for help and cannot change a register.',
    steps: [
      {screen: 'People', see: 'Everyone in this organisation and their role.', do: 'Give the smallest role that lets the person do their work.'},
      {screen: 'A location user', see: 'The sites that person may open.', do: 'Tick only those sites. They will not see the others.'},
      {screen: 'Save', see: 'The rights you ticked.', do: 'Save. Ask the person to sign in again if their menu does not change. A person who tries something their role does not allow sees a refusal (403). The fix is to change the role, not to look for another way in.'},
    ],
  },
  {
    id: 'editor',
    title: 'Change a register format',
    menu: 'Governance · Register editor (/records/workspace/builder)',
    screens: ['GOV01', 'GOV04'],
    who: 'A Karma vertical head, a compliance author, or the system administrator. A client never edits the statutory form.',
    what: 'The Register editor is one place to build or change a register, return or abstract format: for one client, or for everyone, in English or with a printed regional language. The older layout builder and register layouts pages are retired. A bookmark to either opens this editor. A client can raise a comment if a format looks wrong. That note comes to the vertical head. Adopting a fix for everyone is a separate decision from fixing it for one client.',
    steps: [
      {screen: 'Start', see: 'Start a new layout: what it is (Register, Return, Abstract, Display notice or Statement) and how to start: Start from an existing format, Import an owner file, Paste headings, or Start blank.', do: 'Copy a library format when the form already exists: search the format library by Act, state, form number or title, pick a result, and create the draft. The copy keeps the prescribed headings. If you change one, the checker is told it is a statutory modification. If you start from another client’s layout, you can keep the result for that client or adopt it for every company. A copied format can also be started as a replacement: when it is published, it is published under the original format’s own id, which is how a catalogue format is corrected. Do not overwrite the statutory version to fix one client.'},
      {screen: 'Scope and who can use it', see: 'The Act, state, establishment types, effective dates, and whether it is for every organisation or one client.', do: 'Choose the narrowest scope that is true. A place-only change is recorded on the client’s format and named in the discussion. The library does not keep a separate layout per place.'},
      {screen: 'Import a template', see: 'Import an owner file: an Excel (.xlsx), Word (.docx), PDF or HTML register.', do: 'Choose Import an owner file and select the company’s own register. Records reads the column headings from an .xlsx, .docx, .pdf, .html or .htm file. In a PDF, the headings are read from where each word is printed, so a compact table whose columns sit close together still gives one heading per column. Records suggests the heading row: check it, and choose the right row if it picked a title line or a data row. A scanned PDF is a picture with no text to read: use the .xlsx, .docx or .html copy. Suggested fields must be confirmed before they are used. You can also paste headings, one per line, or paste an HTML table, and Records reads the first row. An old Word .doc file is not read: save it as .docx first. Then check every heading and bind each column to its field.'},
      {screen: 'Visual canvas (drag and drop)', see: 'Under Sections and columns, two buttons: Structured editor and Visual canvas. In Visual canvas the sheet is drawn with the title, Act line, establishment name, period, signature line and every column as a block, and the badge Custom positions on shows. Above it: Sheet (A4, A3 or Letter), Orientation, Snap to grid, Grid (mm) and Reset to automatic layout.', do: 'Drag a block to move it, and drag an edge or corner to resize it. Or select a block and type its X, Y, W and H in millimetres from the top-left corner of the sheet; the arrow keys move a selected block, and Shift with the arrows resizes it. Snap to grid is on by default with a 5 mm grid (choose 1, 2.5, 5 or 10 mm). A block outside the sheet or on top of another is marked, and a position outside the sheet is refused when the draft saves. Columns print left to right in the order you draw them, and text never shrinks or is cut off: a block grows to fit its text. The draft saves by itself: Unsaved changes changes to Saved with the revision number. Use Reset to automatic layout to put every block back where the automatic layout would place it, or Use automatic layout to switch Custom positions off; your positions are kept if you turn them on again. Check the result in the preview before you submit.'},
      {screen: 'Columns and fields', see: 'Sections, columns, and the field each column prints.', do: 'Move a column only if the form allows it. A column that is not part of the form is refused. Choose a field from the list; do not type one.'},
      {screen: 'Calculations', see: 'A short list of approved operations such as sum, difference, product and a count of an attendance code.', do: 'Pick the operation and the fields. These are typed formulas that the server checks and calculates exactly. Nothing typed here is run as code, and a blank field gives a blank result that is reported, never a zero.'},
      {screen: 'Print language and regional languages', see: 'Second language for headings: one of 10 Indian regional languages (Hindi, Marathi, Gujarati, Kannada, Tamil, Telugu, Bengali, Malayalam, Punjabi, Odia). Print language: English by default, or Marathi, Hindi, Gujarati or Kannada where offered.', do: 'Choose a second language to add a second heading under each column, typed alongside English. Choose a print language to print the whole register in that language, by typing the translated title, header fields, column headings and footer lines. Type each heading from the official translated form. Anything you leave blank prints in English. Nothing is translated automatically.'},
      {screen: 'Live PNG and PDF preview', see: 'The register drawn by the real statutory renderer from synthetic test data: the page image, the page count and the number of missing values.', do: 'In the Preview step choose a synthetic dataset, location and wage month, then click Render preview. Check each page, and use Download the full PDF to read every page. Then run the tests and validation. A good-looking preview does not publish anything.'},
      {screen: 'Draft history', see: 'Every saved revision, with a compare and a restore, and the published versions of this format.', do: 'Compare a revision with the current draft or with the published version. Restore an earlier revision as a new revision. Nothing is deleted. The oldest revisions move to an archive and the first and latest stay on the list. A layout you no longer need can be archived, but not while it is published or waiting in a release: roll that release back first. If someone else saved while you were editing, your edits stay on the screen and you load the latest revision before saving.'},
      {screen: 'Submit for approval', see: 'A release, a sandbox run, and the checker and publisher steps.', do: 'Submit it. A different compliance checker approves, and a different release publisher publishes it as a new library version. A wrong form can be rolled back. An unknown layout kind is refused.'},
      {screen: 'Comment from a client', see: 'The note, the client, and the format.', do: 'Decide: fix it for that client, adopt it where the law is the same, or decline it. Record the reason.'},
    ],
  },
  {
    id: 'approvals',
    title: 'Approve one version',
    menu: 'Work · My approvals',
    screens: ['HOME03', 'HOME04', 'RUN12'],
    who: 'A reviewer, or a preparer looking at their own queue.',
    what: 'The queue is the work in progress. An approval is a decision on one exact version. Approving it does not file it.',
    steps: [
      {screen: 'Work queue', see: 'Runs that are generating, waiting, or finished.', do: 'Open yours. A finished run can still have gaps.'},
      {screen: 'My approvals', see: 'Requests waiting for you, with the version named.', do: 'Decide on that version. Say what you checked.'},
    ],
  },
  {
    id: 'billing',
    title: 'Billing, plans and invoices',
    menu: 'Account · Billing, checkout and invoices',
    screens: ['ADM03', 'CL-BILL-01', 'CL-BILL-02', 'CL-BILL-03', 'CL-BILL-04', 'CL-BILL-05', 'CL-BILL-06', 'CL-BILL-07'],
    who: 'Whoever may see the account. Only an administrator can change a plan.',
    what: 'The Account area shows your subscription, credits, usage, invoices and payments. The plan decides which checks and which register packs you can run. A wider validation pack, if you add one, is priced on its own and is described in the advisory as covered or not covered.',
    steps: [
      {screen: 'Subscription', see: 'Current subscription: your plan (Free, Basic, Premium or Platinum) and what each plan includes. Higher plans include wider validation packs.', do: 'Read the list of checks your plan includes. Do not assume a higher pack is included. Use Change plan to compare plans and proceed to checkout.'},
      {screen: 'Credits and usage', see: 'The credits wallet (credits available, purchases and consumption) and Usage (what was consumed, by client and by service).', do: 'Check the balance before a large month. Notices and abstracts packs are included with your subscription and never charged.'},
      {screen: 'Checkout', see: 'The plan you chose and the checkout steps.', do: 'Review the plan and the amount before you confirm. If online payment is not available, the page says payment is not available; ask your administrator or Karma about payment instead.'},
      {screen: 'Invoices and GST', see: 'Account > Invoices and GST: each invoice with its GST details.', do: 'Open the invoice, check the period, the amount and the GST details, and download the invoice PDF for your accounts.'},
      {screen: 'Payments and billing queries', see: 'Payment status and receipts: every payment with its status and receipt. Billing queries: your queries and their status.', do: 'Match each receipt to its invoice. If something looks wrong, use Raise a billing query and follow its status under Billing queries. System administrators also manage pricing and entitlement configuration, credit packs, credit consumption rules and invoice configuration under Commercial.'},
    ],
  },
  {
    id: 'reports',
    title: 'Reports and MIS dashboards',
    menu: 'Work · Compliance score, anomalies, trends · Portfolio',
    screens: ['CL-INS-01', 'CL-INS-02', 'CL-INS-03', 'CL-INS-04', 'CL-TASK-01', 'CL-TASK-02', 'CL-TASK-03', 'CON01', 'CL-REP-02'],
    who: 'A manager, consultant administrator, vertical head, or auditor who needs the compliance picture across clients, sites and months.',
    what: 'MIS is management information: dashboards and reports on compliance status. Records gives managers a live picture across clients, sites and months, and lets them export it. A report describes your records. It is not a filing.',
    steps: [
      {screen: 'Compliance status dashboards', see: 'MySpace and Workspace overview: counts of open runs, registers ready, returns due, missing information and blockers. The consultant client portfolio: every client and its stage for the chosen wage month.', do: 'Read the counts, then open the item that is waiting. On the portfolio, filter clients by stage: upload, mapping, checks, documents, approval, delivery.'},
      {screen: 'Compliance score', see: 'Work > Compliance score: a score by company, location, Act and domain, with every component behind the number.', do: 'Open the score, read which components lower it, and open the component to see the findings behind it.'},
      {screen: 'Anomaly and variance report', see: 'Warnings from the data: minimum wage, weekly off, attendance versus payroll, overtime and leave.', do: 'Read each warning, go back to the source data or the location to correct it, and re-run the checks.'},
      {screen: 'Site-wise and month-wise MIS tracking', see: 'The wage month selector on the portfolio, and Trends and hotspots: month-over-month scores and risk hotspots by site.', do: 'Use the wage month selector to move between months; stages, next actions and reminders are always for the selected month. Use the Register viewer and the Documents and evidence repository, filtered by month, Act and location, for a site-wise view of what was produced.'},
      {screen: 'Returns insight', see: 'Returns summary: filed, due and overdue returns. The Returns evidence vault: each acknowledgement with its return, reference and upload date.', do: 'Check overdue returns first. Returns summary flags any return marked filed without an acknowledgement; store the acknowledgement.'},
      {screen: 'Pending actions', see: 'Tasks, SLA and escalations, Recommendations, My approvals and the right-hand panel.', do: 'Work Tasks (follow-ups created from findings and recommendations). Read SLA and escalations for due dates, in-app chasers and overdue rules. Use Recommendations, a fix plan derived from findings, to create tasks. Clear decisions waiting in My approvals.'},
      {screen: 'Export management reports', see: 'Locations list export, the validation advisory, the notice pack generation report, the inspection pack and ZIP sets in the Download centre.', do: 'Export the locations list to CSV from Establishments and locations. Download the validation advisory, the GENERATION_REPORT.csv from notice packs, and the inspection pack from Records. Take bundles from the Download centre as ZIP sets by period, Act and location for board or client MIS packs; downloads follow the approval gate.'},
    ],
  },
  {
    id: 'privacy',
    title: 'DPDP data privacy and retention',
    menu: 'Platform · Processing operations · DPDP & session controls',
    screens: ['ADM05'],
    who: 'The system administrator and the Karma vertical head, who hold the security right. Other roles cannot open these controls.',
    what: 'The Digital Personal Data Protection (DPDP) Act, 2023 is India’s personal data law. Records lets administrators declare how long payroll data and statutory registers are kept, answer an employee’s data request, and see and end signed-in sessions. Every export, anonymisation and policy change is recorded in the audit log.',
    steps: [
      {screen: 'Open the controls', see: 'Processing operations, the DPDP & session controls section, shown only to holders of the security right.', do: 'Open Platform > Processing operations. If the section is not shown, your role does not hold the security right; ask the system administrator.'},
      {screen: 'Your sessions', see: 'Every signed-in device, with its network and times.', do: 'Review the list. If you see a device you do not recognise, use Sign out all other sessions and change your password.'},
      {screen: 'DPDP retention policy', see: 'Payroll data (days), Statutory registers (days), and the Data Protection Officer email.', do: 'Enter the retention days and the Data Protection Officer email, then Save policy. Each value must be between 1,095 days (three years) and 3,650 days; until a policy is saved, the default is 1,825 days. Erasure mode is anonymise. A legal hold suspends erasure. Labour laws require registers to be kept for prescribed periods, so set retention days no shorter than the longest statutory period that applies to you.'},
      {screen: 'Automated cleanup sweep', see: 'The daily retention sweep, and its dry run on the platform privacy page.', do: 'A daily sweep applies the retention settings and removes what is older than the periods set; an organisation on legal hold is skipped and listed as held. Before relying on a change, use Preview sweep (dry run) to see what the next sweep would delete. Each sweep is recorded as scheduled or manual.'},
      {screen: 'Employee data requests', see: 'An employee code, Export data (JSON), and Anonymise employee with a confirmation phrase.', do: 'Enter the employee code. Use Export data (JSON) to download everything stored about that employee. To erase, type the confirmation phrase and click Anonymise employee: personal details are re-keyed to a pseudonym and wage figures are unchanged. Both actions are recorded in the audit log.'},
      {screen: 'Role access', see: 'Who may see and change privacy settings.', do: 'Only the system administrator and the Karma vertical head hold the security right. Preparers, client users, approvers and auditors cannot change retention, export or anonymise employee data. A support grant can never carry this right.'},
    ],
  },
];

const chapter = (heading, paragraphs) => ({heading, paragraphs});

export const MANUALS = [
  {
    id: 'company-admin',
    title: 'Company administrator',
    roles: ['company_admin', 'group_admin'],
    audience: 'You run the account for one company or a group. You onboard locations, invite people, and you can prepare the month yourself.',
    chapters: [
      chapter('What you are responsible for', [
        'You confirm each location before anyone uploads a month. Without the state, the establishment type, and the appropriate government, the product cannot say which registers apply.',
        'A client site or a remote group with no Shops & Establishments licence is not a second establishment. On Locations, merge it into the office or factory that has the address. You can separate it later.',
        'You decide who may prepare, who may approve, and who may only read. An auditor is read-only.',
      ]),
      chapter('The month, in order', [
        'Locations, then the file, then the column match, then the checks in the pack you chose, then the registers. Returns and display notices use the same locations.',
        'If the company pays a daily rate, or the amount paid each day, say so on the wage structure before the upload. The month is calculated. A monthly figure already in the file is not replaced.',
        'If a column is unmatched, stop and map it. Saving a wrong map as the company template will repeat the mistake next month.',
      ]),
      chapter('Locations, weekly offs and holidays', [
        'For many companies at once, use the Onboarding workbook. For the locations of one company, use the single-company Locations & Weekly offs template under Single company on Bulk upload locations. On the Locations sheet, Weekly Off accepts 5-day, 6-day or staggered. Richer patterns such as 2nd-4th-sat, and rules by department or employee category, go on the Weekly offs sheet.',
        'A wrong value, a pattern that is not recognised, an unknown location, or a missing Department or Employee Category refuses the whole file and nothing is saved. Fix the row named and upload again.',
        'Enter your own holidays under Settings · Holiday calendar, by hand or from the Excel template or an .ics file, for every location, a state, a client or one establishment. An import is previewed before anything is saved. A location with no entries keeps the packaged 2026 calendar. For another year with nothing entered, the notices print the holiday table blank and say so in an advisory.',
      ]),
      chapter('What this product will not do', [
        'It will not file a return on a government portal. It will not treat a blank wage as zero. It will not release a register pack, return file or notices pack for download until a different person approves that exact version, unless your organisation has switched the download gate off. It will not put a spreadsheet in a pack until someone else approves that request.',
        'A PDF you download is your copy for review. It becomes a filed return only when you store the acknowledgement under filing evidence.',
      ]),
    ],
  },
  {
    id: 'preparer',
    title: 'Preparer and company user',
    roles: ['company_user', 'preparer'],
    audience: 'You prepare the month. You do not change who can sign in, and you do not publish a format.',
    chapters: [
      chapter('Your path', [
        'Open the run, choose the period and the locations, upload the file, and accept the column match only where you agree.',
        'Run the checks. A starter failure still lets the register print, with the anomaly on the advisory. A statutory failure stops that register until it is fixed.',
        'Produce the registers that the data can fill. Leave the others listed as not ready. Apprentices, interns, NAPS and NATS are not on an ordinary employment register.',
      ]),
      chapter('If you are unsure of a column', [
        'Do not guess. Ask for help from Karma if your role allows it. A human can tell you which field is right before you save the template.',
        'If you change a suggestion, the screen warns you. That warning is there because the register will follow your choice.',
      ]),
    ],
  },
  {
    id: 'location-user',
    title: 'Location user',
    roles: ['location_user'],
    audience: 'You see only the sites an administrator named for you.',
    chapters: [
      chapter('What you will and will not see', [
        'Lists, runs, and downloads are limited to your sites. Another factory in the same company stays hidden.',
        'You prepare those sites the same way a preparer does. You cannot add a location or change another person’s rights.',
      ]),
    ],
  },
  {
    id: 'reviewer',
    title: 'Reviewer',
    roles: ['reviewer', 'client_approver'],
    audience: 'You approve a named version, or you send it back. You do not silently change the rows.',
    chapters: [
      chapter('What you check', [
        'Open My approvals. The request names the version. Look at that version, not a later upload.',
        'Write what you checked, or what must change. Your name and the version are stored with the decision.',
      ]),
      chapter('Download approval', [
        'While your organisation’s download gate is on, which is the default, a register pack, a return file or a notices pack can be downloaded only after its exact version is approved. If it has not been approved, the download says it is awaiting approval. You approve the version you looked at. If the output is generated again, that is a new version and it needs a new approval.',
        'You cannot review your own request. A different person decides.',
      ]),
      chapter('Spreadsheet requests', [
        'If someone asks for a spreadsheet, a different person must approve it. If you asked, you cannot approve it yourself.',
      ]),
    ],
  },
  {
    id: 'auditor',
    title: 'Auditor',
    roles: ['auditor'],
    audience: 'You read. You do not prepare, approve, or edit a format.',
    chapters: [
      chapter('What you can open', [
        'The repository, the inspection pack, and the exact version that was approved. Use these to see what the client kept.',
        'You cannot raise a service request to Karma, and you cannot change a mapping, a location, or a register.',
      ]),
      chapter('What a gap means', [
        'If the pack says a challan or a payroll register is not here, it is not here. Do not treat a missing row as a zero.',
      ]),
    ],
  },
  {
    id: 'consultant',
    title: 'Consultant',
    roles: ['consultant_admin', 'consultant_preparer'],
    audience: 'You work for more than one client. Each client is its own organisation. You only see a client that has been handed to you.',
    chapters: [
      chapter('Before you upload', [
        'Open the client, not your own firm. Record the scope of work on the new-client form: paste the clause, and attach the scope page with the fees masked. The product does not read a fee out of that file. Locations are under Client setup, and again in the left menu. People and access is the same menu. Administration is in the left menu for a vertical head.',
        'Confirm that client’s locations. A file for one client must not be mapped with another client’s template.',
        'Where the client has twenty places and addresses for only some of them, merge the rest into the establishments that keep the registers. Do this on Locations, by hand.',
        'If the client pays a daily rate, set that on the wage structure before the upload. The month is the rate times the payable days. A monthly figure they already sent is kept.',
        'Hand a finished pack back to the client’s reviewer. Your preparation is not their approval.',
      ]),
    ],
  },
  {
    id: 'contractor',
    title: 'Contractor',
    roles: ['contractor_admin', 'contractor_preparer'],
    audience: 'You keep records for your own workers at a principal employer’s site.',
    chapters: [
      chapter('Sites and workers', [
        'Each place the workers attend can be a location. If that place has no Shops & Establishments licence of its own, merge it into the establishment whose registers should carry those workers.',
        'Map workers to the place they actually worked. After a merge, they are printed on the establishment you chose, not as a separate shop in that state.',
      ]),
    ],
  },
  {
    id: 'karma',
    title: 'Karma service',
    roles: ['karma_manager', 'karma_operator'],
    audience: 'You work the queue of clients who asked for help. You see a client’s workspace only while that client has granted access.',
    chapters: [
      chapter('The queue', [
        'Take a request, do the work you were asked to do, and write the reply in the case. Do not change a format from this queue. That belongs to the vertical head.',
        'When the grant ends, you stop. You do not keep a copy of the client’s file outside the product.',
      ]),
    ],
  },
  {
    id: 'karma-head',
    title: 'Karma vertical head',
    roles: ['karma_vertical_head'],
    audience: 'You keep many clients. You onboard them, see the dashboard and the queue, run their registers, and you are one of the few people who may edit a register format.',
    chapters: [
      chapter('Many clients', [
        'Open Clients and add each client. Then choose that client before you add its locations or start a run. One run never mixes two clients.',
        'The dashboard, the work queue and a run all belong to the client you have chosen. Switch client to see another.',
      ]),
      chapter('Formats', [
        'A comment from a client is a suggestion, not an instruction. If the form is wrong for the Act, fix the statutory version through the normal review. If it is a client preference, keep it on that client.',
        'Do not publish a format that adds a column the Act does not have.',
        'Use the Register editor at /records/workspace/builder. Copy a library format to start, type any regional-language headings yourself, and use Draft history to compare or restore a revision. The old layout builder and register layouts pages are retired.',
      ]),
      chapter('Security and session flags', [
        'You hold the security right with the system administrator. Under Processing operations, Security & session flags sets Secure session cookies and SameSite. See the system administrator manual before you change them.',
      ]),
    ],
  },
  {
    id: 'governance',
    title: 'Compliance author, checker, and publisher',
    roles: ['compliance_author', 'compliance_checker', 'release_publisher'],
    audience: 'You maintain rules and formats for the product. You do not prepare a client’s month.',
    chapters: [
      chapter('Separation', [
        'The person who drafts a rule does not approve their own release. The checker is a different person. The publisher is a different person again.',
        'In the Register editor, a copy of a library format keeps its prescribed headings, and a change to one is flagged to you as a statutory modification. Check it against the Act before you approve.',
        'A published change can turn a rule on or off, and can change its dates, title, and severity. It does not invent a new calculation.',
      ]),
    ],
  },
  {
    id: 'system-admin',
    title: 'System administrator',
    roles: ['platform_admin'],
    audience: 'You can open every screen the product has, and every manual on this page. You configure the platform. You do not use that right to prepare a client’s wages.',
    chapters: [
      chapter('Manuals', [
        'Choose any role below. Read it the way that person will read it, then open the screens as yourself.',
        'People and access is where a client’s administrator is created. Give yourself the platform administrator role only. Do not also act as the client’s preparer on the same review.',
      ]),
      chapter('What is still a server setting', [
        'Outgoing mail is not a page in the portal. The letters page edits the words only. The mailbox itself is set on the server, and mail stays queued until that is done.',
        'A live payment gateway and a live payroll connection are also off until they are configured. A payroll link saved here stays a draft. It is not a live feed.',
      ]),
      chapter('Security and session flags', [
        'Open Processing operations. The Security & session flags section is shown only to holders of the security.manage right: the system administrator and the Karma vertical head. Others get a refusal, and a support grant can never carry this right.',
        'Secure session cookies work only over HTTPS. Turn them on only when the site is served on https://. With them on, a browser on plain http:// cannot sign in, so the server refuses to turn them on while you are on plain HTTP. Until you save a choice here, the server’s RECORDS_SECURE_COOKIES setting is the default.',
        'SameSite can be Strict (recommended) or Lax. Lax lets a link from another site keep a person signed in. A change applies from the next sign-in or sign-out. People already signed in stay signed in. Reset to server defaults returns both settings to the server default and SameSite Strict.',
      ]),
      chapter('Formats and rules', [
        'Use the Register editor at /records/workspace/builder and the rule release path. A change for one client stays on that client until you deliberately adopt it more widely.',
        'Rule ENG-001 leaves apprentices, interns, NAPS and NATS off ordinary employment registers. Switching it off puts them back on every client’s employment registers. An apprentice register is not affected.',
        'Tomorrow’s notification is a data change, not a new program, when the rule already exists. You publish the new date and the new rate. You do not rewrite the product.',
      ]),
    ],
  },
];

const ROLE_TO_MANUAL = Object.fromEntries(MANUALS.flatMap(m => m.roles.map(r => [r, m.id])));

const WORKSPACE_MANUAL = {
  company: 'company-admin',
  consultant: 'consultant',
  contractor: 'contractor',
  karma: 'karma',
  review: 'reviewer',
  audit: 'auditor',
  governance: 'governance',
  administration: 'system-admin',
};

/** The manual for this signed-in role. Unknown roles follow the workspace. */
export function manualIdFor(role, workspace) {
  return ROLE_TO_MANUAL[role] || WORKSPACE_MANUAL[workspace] || 'company-admin';
}

/** System administrator reads every manual, and so does the Karma vertical head, who holds the same
 * administrator rights (Pratik's decision of 10 Dec 2026). Nobody else does. */
export function seesAllManuals(role) {
  return role === 'platform_admin' || role === 'karma_vertical_head';
}

export function journeyForScreen(screenId) {
  return JOURNEYS.find(j => j.screens.includes(screenId)) || null;
}

/** One sentence for a menu screen that has no journey of its own. */
export function screenFallback(screen) {
  if (!screen) return null;
  const goal = String(screen.goal || '').replace(/\s+/g, ' ').trim();
  return {
    title: screen.title,
    what: goal || 'This page is part of your menu. Use it only for the work your role allows.',
    steps: [
      {screen: screen.title, see: 'The page you have open.', do: 'Do the one action the page asks for. If it says unavailable, it is not ready. Do not look for a hidden control.'},
    ],
  };
}

// Phrases MySpace uses to choose a lesson. Longer phrases win.
const GUIDE_HINTS = [
  {id: 'manual', terms: ['user manual', 'my manual', 'what can i do', 'my role']},
  {id: 'documents', terms: ['what documents', 'which documents', 'documents do i', 'what details', 'details do i', 'what do i need']},
  {id: 'engagement', terms: ['scope of work', 'agreement page', 'engagement']},
  {id: 'reports', terms: ['mis dashboard', 'mis report', 'mis tracking', 'management information', 'mis report', 'reports', 'report', 'compliance score', 'trends', 'hotspots', 'dashboard']},
  {id: 'privacy', terms: ['dpdp', 'data privacy', 'privacy', 'retention', 'retention policy', 'data protection', 'anonymise', 'personal data']},
  {id: 'locations', terms: ['onboarding', 'establishment type', 'appropriate government', 'central sphere', 'state sphere', 'pin code', 'pincode', 'add a location', 'locations', 'weekly off', 'bulk upload', 'onboarding workbook']},
  {id: 'upload', terms: ['column mapping', 'synonym', 'synonyms', 'map my column', 'mapping']},
  {id: 'checks', terms: ['advisory', 'validation pack', 'what was not covered', 'validation', 'validations', 'anomaly', 'anomalies']},
  {id: 'registers', terms: ['hand-entry', 'hand entry', 'download centre', 'download center', 'spreadsheet', 'awaiting approval', 'download gate', 'oshwc', 'osh code register']},
  {id: 'returns', terms: ['acknowledgement', 'filing evidence', 'mark it filed', 'return']},
  {id: 'notices', terms: ['notice to display', 'abstracts to display', 'abstract', 'inspector', 'holiday', 'minimum wage', 'form ix', 'oshwc abstract', 'osh code abstract']},
  {id: 'inspection', terms: ['inspection pack', 'sign the pack']},
  {id: 'access', terms: ['people and access', 'who can see', 'permission', 'session cookie', 'secure cookies']},
  {id: 'editor', terms: ['register editor', 'regional language', 'change a format', 'print language', 'builder', 'import xlsx', 'live preview', 'visual canvas', 'drag and drop', 'snap to grid', 'import a pdf', 'import pdf']},
  {id: 'approvals', terms: ['my approvals', 'sign off', 'approval']},
  {id: 'billing', terms: ['checkout', 'credits', 'pricing', 'which plan', 'billing', 'invoice', 'invoices', 'gst']},
  {id: 'start', terms: ['sign in', 'password', 'myspace', 'smera', 'knowledge pack', 'hybrid mode', 'rule-based']},
];

/** The lesson id for a portal question, or '' when the question does not name a part. */
export function guideIdFor(text) {
  const n = String(text || '').toLowerCase();
  let best = '', score = 0;
  for (const h of GUIDE_HINTS) {
    let s = 0;
    for (const t of h.terms) if (n.includes(t)) s += t.length;
    if (s > score) { score = s; best = h.id; }
  }
  return best;
}
