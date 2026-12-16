// How-to topics: short step-by-step answers for common tasks.
// Labels are the ones the screens show. Plain words, like the menu guides.

export const ROLLBACK_EMPTY = 'No published releases yet; library formats cannot be rolled back.';

export const HOWTO = [
  {
    id: 'page-setup',
    title: 'Change an existing register’s page setup (page size, orientation, margins)',
    screen: 'GOV01',
    what: 'Set a register to A3, Legal (216 × 356 mm) or Foolscap (216 × 330 mm), change it between landscape and portrait, or change its margins. The built-in library format is not edited in place: you make a copy in the Register editor and publish the copy.',
    steps: [
      'Open Register editor. Under Start a new layout, choose Start from an existing format.',
      'Use Search the format library to find the register, select it, and press Create draft from this format. The draft opens at step 2.',
      'Open step 6. Page setup. Under Page size choose Smallest that fits (A4, then Foolscap, Legal, then A3), A4 (warn if it needs A3), A3, Legal (216 × 356 mm) or Foolscap (216 × 330 mm). Legal and Foolscap print on that paper in the Orientation you choose, portrait or landscape.',
      'Under Orientation choose Landscape or Portrait. Under Margins in millimetres (empty = standard) set Top, Right, Bottom and Left, each from 5 to 25 mm. An empty margin uses the standard margin. The draft saves automatically.',
      'Open step 2. Scope (the heading reads 2. What it is and where it applies). Under Who can use it once published choose Only one organisation (a client format) and pick the Organisation, or Every organisation (global library).',
      'Open step 8. Test cases and validation and run the validation, then step 9. Submit for approval. Enter a Release title and press Create release, then Run the sandbox and Submit for approval.',
      'A compliance checker (not you) approves the release, then a release publisher (neither of you) publishes it. Only then is the new page setup used.',
      'The copy is a new format with its own id. There is no button in the Register editor that replaces the built-in library format in place, so the original library format stays as it was.',
    ],
  },
  {
    id: 'rollback',
    title: 'Roll back a published format',
    screen: 'GOV04',
    what: 'Undo a release that was published from the Register editor, so the previous versions apply again. Only a Published release can be rolled back. Built-in library formats are not releases, so they cannot be rolled back.',
    steps: [
      'Open Review, publication and rollback (Register formats).',
      'In the Releases list, choose a release marked Published. The Rollback section appears only for a Published release, and only for a release publisher.',
      'If there is no Published release, the page says: ' + ROLLBACK_EMPTY,
      'Read what the rollback would change (each item shows before → after). If it cannot be rolled back, the page says why, for example because a later release superseded it.',
      'Fill in Why roll back? and press Roll back this release.',
      'The maker of a release cannot roll it back: for the maker the button stays disabled. Another release publisher does it.',
      'The rollback is recorded in the release History. Outputs already generated with the rolled-back version are not changed.',
    ],
  },
  {
    id: 'establishment-types',
    title: 'Set a site’s establishment types (for example Shop or Commercial establishment for S&E)',
    screen: 'CL-LOC-03',
    what: 'The establishment types of a site decide which Acts and registers apply there, such as the Shops and Establishments registers.',
    steps: [
      'For a consultant: open Consultant client portfolio, open the client, then open the Locations tab (Company locations). A company opens Establishments and locations.',
      'Open the site by its name. The location page opens.',
      'Under What it is, find Establishment types (choose every one that applies; an S&E establishment is Shop and/or Commercial).',
      'Tick every type that is true for the site, for example Shop and/or Commercial establishment for an office. Several types can be ticked together.',
      'Press Save location. At least one establishment type is required.',
    ],
  },
  {
    id: 'add-person',
    title: 'Add a login for a person',
    screen: 'ORG04',
    what: 'Create a sign-in for someone in your organisation and give them a role.',
    steps: [
      'Open People and access and press Add a person at the top right.',
      'Fill in Name, Email, Role and Initial password (at least 10 characters).',
      'Press Add person. No invitation email is sent: hand the initial password to the person yourself.',
      'The roles offered depend on the organisation. A consultant organisation offers Consultant administrator, Consultant preparer, Independent reviewer, Client approver and Auditor / read only, plus any roles saved from the access matrix.',
      'Locations this person may see appears only when the role is Location user.',
      'Afterwards, use the access matrix on the same page to change what that person can do.',
    ],
  },
  {
    id: 'one-client-access',
    title: 'Give someone access to just one client (for now)',
    screen: 'ORG04',
    what: 'Limit a consultant login to one client by naming that person on the client’s engagement. Limit: this person can PREPARE registers for that client, not just view them. Each engagement has one Responsible preparer slot and one Reviewer slot. A proper view-only client login is coming.',
    steps: [
      'Open People and access, press Add a person, and add the person with the role Consultant preparer. Press Add person and hand over the initial password yourself; no invitation email is sent.',
      'Open Consultant client portfolio and open the client.',
      'In the Engagement section press Edit (or Record engagement if none is recorded).',
      'Under Responsible preparer choose the person, then press Save engagement. A Consultant preparer can be named as Responsible preparer; the Reviewer list offers only a consultant administrator, an independent reviewer or a client approver.',
      'On the client card in Consultant client portfolio, Assign preparer with Assign also names the Responsible preparer.',
      'A consultant preparer sees and works only on the clients whose engagement names them as preparer or reviewer. They can prepare registers for those clients, not only view them.',
      'Each engagement has one Responsible preparer and one Reviewer, so naming this person replaces whoever held that slot. The reviewer must be a different person from the preparer.',
      'A proper view-only client login is coming.',
    ],
  },
];
