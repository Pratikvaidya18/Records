# Roles, capabilities and navigation contract (phase 1)

Source of truth for menus and screens: `docs/design/Records_UI_UX/MENU_CONFIG.json`
(owner design handover, 2026-10-18, bundle sha256 in BUNDLE_SHA256.txt). It supersedes
docs/visual-reference where they differ. Hiding a menu item is not access control:
every capability below is enforced by the API (403 `{"error":"forbidden","capability":...}`).

## Model
- `org.kind`: `company` | `consultant` | `contractor` (chosen at registration; default company).
- Each user has one membership in one org: `role` (MENU_CONFIG role id) and optional
  `location_ids` (non-empty only for `location_user`: all data, bundles, returns and
  validation are filtered to those locations server-side).
- The registering user is `company_admin` / `consultant_admin` / `contractor_admin` by org kind.

## Phase-1 roles and capabilities (server-side table)
| role | workspace menu | capabilities |
|---|---|---|
| company_admin, group_admin, consultant_admin, contractor_admin | company / consultant / contractor | all below |
| company_user | company | read.*, source.write, validation.run, output.create, return.write |
| location_user | company | as company_user, limited to `location_ids` |
| preparer, consultant_preparer, contractor_preparer | by org kind | read.*, source.write, validation.run, output.create, return.write |
| reviewer, client_approver | review | read.*, approval.decide |
| auditor | audit | read.* (no mutation at all) |

`read.*` = workspace.read run.read source.read mapping.read validation.read output.read
repository.read inspection.read return.read obligation.read location.read organization.read approval.read billing.read.
Admin-only: location.manage, organization.manage, access.manage, billing.manage, dataset.delete.
Karma, governance and administration roles (karma_*, compliance_*, release_publisher, cms_editor,
pricing_editor, billing_admin, platform_admin, privacy_admin, support_operator) are phase 2:
not assignable yet; their screens render the spec's Unavailable state with the reason.

## API
- `GET /api/v2/me` adds `role`, `role_label`, `workspace` (MENU_CONFIG menu id), `org_kind`,
  `capabilities` (sorted list), `location_ids`.
- `GET /api/v2/members` (access.manage or organization.read) → `{items:[{id,email,name,role,role_label,location_ids,created_at,last_login_at}]}`
- `POST /api/v2/members` (access.manage) `{email,name,role,location_ids,initial_password}` → 201.
  No email is sent (needs owner permission); the admin hands over the initial password. Synthetic data only.
- `PATCH /api/v2/members/{id}` (access.manage) `{role?,location_ids?}`; an admin cannot demote the last admin (409).
- `DELETE /api/v2/members/{id}` (access.manage); not self, not the last admin.
- `GET /api/v2/roles` → assignable roles for this org kind with labels and capabilities.
- `POST /api/v2/register` accepts `org_kind`.
- Demo seed (`POST /api/v2/demo` or existing seeding) also creates synthetic personas in the
  demo org: preparer, reviewer, auditor, location_user (Bengaluru only), all with the documented
  demo password, listed in docs/project/PRODUCT_WALKTHROUGH.md.
- Every existing mutating route declares its capability; every read route filters by `location_ids`.

## Frontend
- Shell renders the menu whose id = `me.workspace`, groups and labels exactly from MENU_CONFIG
  (import the JSON at build time), items filtered by `me.capabilities` ⊇ screen.requiredCapabilities.
- Routes = `proposedRoute`. Old routes redirect.
- A screen with no backend yet renders the Unavailable state: title, goal from MENU_CONFIG,
  "Not available in this build" and the reason. Never fake data.
- Run stepper uses `runStepper` from MENU_CONFIG; steps without a backend show Unavailable.
- Design tokens from `docs/design/Records_UI_UX/design-tokens.css`; Manrope headings, DM Sans body
  (@fontsource, OFL). Statutory output styling is unchanged (renderer).
