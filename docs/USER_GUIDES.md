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
