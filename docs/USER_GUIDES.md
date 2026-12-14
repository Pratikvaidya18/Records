# User guides

Records is documented for end users in two places.

## In-app Help Centre

Every signed-in user can open the Help Centre from the application. It explains each menu and screen
in plain words, with step-by-step instructions for the user's role. Its content lives in
`frontend/src/v2/help/`:

| File | Contents |
|---|---|
| `frontend/src/v2/help/library.js` | Help articles and workflows |
| `frontend/src/v2/help/menus.js` | Per-menu explanations keyed by screen |

## End-User Manual

The Records End-User Manual (Word and PDF) is the printable guide for teams. It covers the
end-to-end workflows — sign-in, organisation and location setup, data upload and mapping, validation,
registers, returns, notices and abstracts, approvals, the Register Editor, the SMERA assistant and
DPDP privacy controls — and role-by-role guides for administrators, consultants, client users,
contractors and auditors.

When a screen changes, update the Help Centre content and the End-User Manual together so they
describe the same steps.

## Hand-entry copies of some forms

A few Tamil Nadu forms are printed as **hand-entry copies**: the form's own grid, with empty ruled rows for writing
by hand. Records does not fill them from your data, because the Gazette copy gives no usable column headings and
Records does not guess a heading.

| Form | Empty ruled rows | Paper |
|---|---|---|
| Tamil Nadu IR Form II (register of membership and subscription) | 25 | A4 portrait |
| Tamil Nadu OSH&WC Form XVIII-E (home worker's employment register) | 13 | A4 landscape |
| Tamil Nadu OSH&WC Form XVIII-F (register of overtime work) | 13 | A4 landscape |

Each copy is one page, with a note under the rows saying that entries are made by hand. It is a reference copy, not
a filled register. Print it and write in it, as you would with the printed form. It is not a government filing.
The same wording is in the Help Centre
(Produce the registers, then Hand-entry reference copies).

## Signing in and Help

If you open the Help Centre while signed out, you are sent to the
sign-in page and nothing is shown as an error. Sign in, and Help opens as usual.

## Role Quick-Start Guides

Short guides for people who only need their own part of the product:

| Guide | Audience |
|---|---|
| Client HR Quick-Start | Company administrators, preparers and location users |
| Client Approver Quick-Start | Approvers and reviewers |
| Consultant Quick-Start | Consultant administrators and preparers |
| Contractor Quick-Start | Contractor administrators and preparers |
| Auditor Quick-Start | Auditors and read-only users |

Role journeys and the permissions matrix are in [User journeys](USER_JOURNEYS.md).

## Related diagrams

- [Workflows](WORKFLOWS.md) — the monthly statutory cycle and the Register Editor workflow
- [User journeys](USER_JOURNEYS.md) — journeys for each role group
