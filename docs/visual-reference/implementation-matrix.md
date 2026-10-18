# Records Prototype Route Guide

This handover guide is the target of the prototype's existing matrix download link. The static prototype is a design review with fixed synthetic data. Its screens are not proof of implemented services or production readiness. See `../common/SCREENS_AND_JOURNEYS.md` for actual frontend source components and the full journey map.

## Available standalone hash routes

| Route | Review purpose | Boundary |
|---|---|---|
| `#landing` | Family-styled public entry | Proposed marketing/UI |
| `#pricing` | Four-model commercial calculator | Illustrative prices and scenarios |
| `#onboarding`, `#login` | Persona entry | No accounts, credentials or identity |
| `#home`, `#queue` | MySpace and work queues | Synthetic status examples |
| `#context` | Entity/site, country/state, industry, type, period and per-law government | No legal determination |
| `#upload`, `#discovery` | Source choices and layout confirmation | Fixed source fixtures |
| `#processing` | Progress, partial, failure and retry states | Fixed checkpoints, not workers |
| `#mapping` | Template/synonym and manual-review concepts | Browser-local demonstrations |
| `#readiness`, `#advisory` | Source blockers and legal-review questions | No paid/expert service or legal conclusion |
| `#forms` | Available versus blocked documents | No qualified statutory catalogue |
| `#preview`, `#checkout` | Exact-version specimen and package choices | Fixed artifacts, no payment |
| `#repository` | Filters and selected sample downloads | Bundled synthetic files only |
| `#clients` | Consultant client selection | No production tenant isolation |
| `#directreturn`, `#returns` | Return preparation and reminder concepts | No filing or scheduled notifications |
| `#service` | Karma preparation/handoff queue | No real assignment enforcement |
| `#admin` | Rule/form author sandbox concept | No production rule publication |
| `#evidence` | Historical source relationship narrative | Earlier snapshot, not the latest source inventory |

## Deliberately unavailable implementation links

`/records`, `/myspace/records` and `/records/workspace` are linked by the unchanged prototype but are not served by this folder. The older compiled frontend, wrappers and hosting files were excluded. Open the separately supplied `source/frontend` application through its documented development workflow instead. Its API-dependent actions need the associated backend and configuration.

## Provenance and status

Some prototype screens use patterns that exist in source, such as guided intake, manual mapping, data checks, version review and history. Pattern reuse does not make these static screens API-integrated. Source-side Form T and layout-builder components added in the later snapshot are listed in the common handover documents, even though the preserved prototype's evidence screen describes an older state.
