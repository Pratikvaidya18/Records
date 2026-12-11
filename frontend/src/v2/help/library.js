// Help for each journey, each menu, and each role.
// Plain words. A prepared register is not a government filing.
// The system administrator and the Karma vertical head can open every manual. Everyone else sees their own.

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
      {screen: 'One location', see: 'State, district or city, PIN if you have it, establishment type, appropriate government, and the weekly off.', do: 'If the PIN is unknown, choose the city, district, and state. Do not guess a PIN. First say whether weekly offs are company-wide, or differ by location, department, or employee category. Officers can be a 5-day week while housekeeping is a 6-day week, and finance can take the second and fourth Saturday. If it is not company-wide, download the location template and fill Weekly Off, Department and Employee Category, then use Bulk upload. The product does not guess Sunday. A person who travels, or works from home, stays on the establishment they are on the rolls of.'},
      {screen: 'Merge', see: 'A tick on each place, and a choice of the establishment that keeps the registers.', do: 'Tick the client sites and remote groups that have no Shops & Establishments licence. Choose the establishment that has the address. Merge only when you mean to. Their people are then printed on that establishment’s registers. Separate puts the place back. Nothing is merged for you.'},
      {screen: 'Applicability', see: 'How many registers, returns, and abstracts apply to the places you named.', do: 'Read the list. If a form is not on file for that state, the screen says so. It does not invent one.'},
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
      {screen: 'What can be produced', see: 'Registers the data can fill, and registers still missing a fact.', do: 'Produce only what is ready, or go back and supply the missing fact. Do not expect a form the state does not have on file. A place you merged does not get its own set. Its people are on the establishment you chose.'},
      {screen: 'Generate', see: 'One register, or a bulk set, and the old-law or labour-code version for that period.', do: 'Choose the period. A month before the labour codes uses the older form where that form is on file. Tick “print even if a statutory check failed” only when you have read the anomalies and still want the registers. Employee code, name, UAN and bank-account problems are already on the advisory. They do not stop the register. Correct them in the file for a more accurate result.'},
      {screen: 'On screen', see: 'The register for the filter you set.', do: 'Read it. If a column is not in the form, it is not printed.'},
      {screen: 'Download centre', see: 'Packs by period, Act, state, and location.', do: 'Take the PDF from here. If you need a spreadsheet, request it. You cannot approve your own request. After the registers are produced, and again after you download them, a short question asks whether they came out right. Not now closes it. A request for a change goes to the Karma queue. It does not change the file you already downloaded.'},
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
      {screen: 'Display set', see: 'The abstracts that apply, and any that are not on file.', do: 'Prepare the set. Put up the copy at the site. Record the date you did that, if you keep that note.'},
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
    what: 'Each person has a role. The role decides view, add, edit, and delete. Hiding a menu is not the control. An auditor can read. An auditor cannot ask Karma for help and cannot change a register.',
    steps: [
      {screen: 'People', see: 'Everyone in this organisation and their role.', do: 'Give the smallest role that lets the person do their work.'},
      {screen: 'A location user', see: 'The sites that person may open, chosen when the person is added with the location user role.', do: 'Choose only those sites. At least one is needed. The Locations column shows each person’s sites, or All locations. A location user will not see the other sites.'},
      {screen: 'Granular access', see: 'A matrix for one person, pre-filled from their role.', do: 'Change ticks for that person only, or save the ticks as a named role. Reset to role puts the role back. Save access.'},
      {screen: 'Save', see: 'The rights you ticked.', do: 'Save. Ask the person to sign in again if their menu does not change.'},
      {screen: 'Support access', see: 'On Audit, privacy, retention and support access: grants given to a support organisation.', do: 'A client administrator can grant support access for a set time. Read only lets them view data, runs and documents and change nothing. Prepare also lets them upload, validate and generate, with no people, billing or location changes. Revoke it when it is no longer needed.'},
      {screen: 'Formats', see: 'The register viewer, where anyone in the company can recommend a change.', do: 'A company user cannot edit a format. The recommendation goes to the Karma vertical head. The register editor is for a Karma vertical head, a compliance author, or a platform administrator.'},
    ],
  },
  {
    id: 'editor',
    title: 'Change a register format',
    menu: 'Governance · Register editor',
    screens: ['GOV01', 'GOV04'],
    who: 'A Karma vertical head, a compliance author, or the system administrator. A company user cannot edit the format.',
    what: 'The register builder makes a layout for a register, a return, an abstract or a statement, step by step. It can be kept for one client, or published for every organisation. Drafts save automatically. Publishing needs a checker and a publisher.',
    steps: [
      {screen: 'Start', see: 'Four ways to begin, and the list of layouts.', do: 'Start from an existing format and copy it from the library. Or import an owner XLSX sheet: pick the sheet, the heading row and, if there is one, the group row. Or paste headings, one per line, or an HTML table. A PDF or a Word file is not read. Or start blank.'},
      {screen: 'Copied headings', see: 'A note that the copied headings are the prescribed legal text.', do: 'If you change a copied heading, validation flags it as a statutory modification for the checker.'},
      {screen: 'Scope', see: 'The document type, title, form number, Act, state, legal regime, effective from and effective to, and who can use it once published.', do: 'Set the dates the layout is effective from and to. Leave effective to empty if it is open-ended. Choose every organisation, or only one organisation as a client format.'},
      {screen: 'Sections and columns', see: 'Ready-made blocks, the columns, and the second language for headings.', do: 'Add blocks or single columns and arrange them. To print headings in a second language, choose it and type each second heading. This does not translate.'},
      {screen: 'Bind fields', see: 'Each column and the field it takes its value from.', do: 'Choose the field for each column. Confirm fields suggested from an imported sheet. Mark a column Filled by hand if the employer writes it in.'},
      {screen: 'Calculations', see: 'The approved operations, and the calculated columns in this layout.', do: 'Add a calculated column. It prints blank, and is reported, when any value it uses is missing. It is never treated as zero.'},
      {screen: 'Preview and validate', see: 'The layout rendered with test data by the real statutory renderer, and the validation result.', do: 'Read the preview. Run the validation and fix what it reports.'},
      {screen: 'Submit for approval', see: 'The release, the sandbox result, and the status.', do: 'Put the layout in a release, run the sandbox, and submit. A compliance checker reviews it with the sandbox evidence; a release publisher then publishes it as a new library version.'},
      {screen: 'Comment from a client', see: 'A discussion raised from the register viewer, with the suggested reach: this place, this company, or every company.', do: 'A Karma vertical head or a platform administrator acts on it. Decide: keep it for that place or that client, adopt it for every company, or decline it.'},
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
    title: 'See the plan you are on',
    menu: 'Account · Billing',
    screens: ['ADM03'],
    who: 'Whoever may see the account. Only an administrator can change a plan.',
    what: 'The plan decides which checks and which register packs you can run. Checkout on this staging site is a test. It does not take a real payment. A wider validation pack, if you add one, is priced on its own and is described in the advisory as covered or not covered.',
    steps: [
      {screen: 'Plan', see: 'The pack you are on, and what it includes.', do: 'Read the list of checks. Do not assume a higher pack is included.'},
      {screen: 'Checkout', see: 'A test purchase.', do: 'Use it only to see the steps. A real collection account is not charged from this screen today.'},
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
      chapter('What this product will not do', [
        'It will not file a return on a government portal. It will not treat a blank wage as zero. It will not put a spreadsheet in a pack until someone else approves that request.',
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
      chapter('Formats and rules', [
        'Use the register editor and the rule release path. A change for one client stays on that client until you deliberately adopt it more widely.',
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
  {id: 'locations', terms: ['onboarding', 'establishment type', 'appropriate government', 'pin code', 'pincode', 'add a location', 'locations']},
  {id: 'upload', terms: ['column mapping', 'synonym', 'synonyms', 'map my column', 'mapping']},
  {id: 'checks', terms: ['advisory', 'validation pack', 'what was not covered']},
  {id: 'registers', terms: ['download centre', 'download center', 'spreadsheet']},
  {id: 'returns', terms: ['acknowledgement', 'filing evidence', 'mark it filed', 'return']},
  {id: 'notices', terms: ['notice to display', 'abstracts to display', 'abstract', 'inspector']},
  {id: 'inspection', terms: ['inspection pack', 'sign the pack']},
  {id: 'access', terms: ['people and access', 'who can see', 'permission']},
  {id: 'editor', terms: ['register editor', 'regional language', 'change a format']},
  {id: 'approvals', terms: ['my approvals', 'sign off', 'approval']},
  {id: 'billing', terms: ['checkout', 'credits', 'pricing', 'which plan']},
  {id: 'start', terms: ['sign in', 'password', 'myspace']},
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
