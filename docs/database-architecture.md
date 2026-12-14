# Shared database, billing, and country coverage

Decision date: 28 October 2026.

This records the database agreed for Registers, Records and Returns. It amends the reading of the registers BRD and PRD. It does not replace them. How a place is merged into an establishment, and who is left off an employment register, is in [docs/research/PLACES_AND_PEOPLE.md](research/PLACES_AND_PEOPLE.md).

## Boundary

One shared database. A person may belong to many tenants. A tenant may be hosted in many environments: shared cloud, a subdomain, or on-prem. The payer is a commercial account and need not be the tenant that owns the records. An invoice line is an amount. It does not contain an employee.

`records.platform_document` is a process cache. It is not the tenant boundary. The screens still write that cache. The tables below are the target.

## What is billed

A successful issued output is billed once. The usage event is unique for that output. A retry does not create a second event. A correction is a new adjustment. A price change does not rewrite an accepted order: the order pins an offer version. Card numbers are not stored.

## Countries and other domains

A domain (labour, tax, corporate, environment, quality) and a ruleset (that domain in a country) are rows. India labour forms stay in the format catalogue. They are not copied by the seed.

The seed of 28 October 2026 loads jurisdictions and a coverage statement. It does not load a prescribed form for any country.

| Ruleset | Status | Meaning |
|---|---|---|
| India labour | forms not in this database | The working catalogue is separate. States and union territories can be named. |
| UAE, United Kingdom, Singapore, Australia, United States, Hong Kong | partial | The record-keeping duty is known. No form pack is loaded. |
| Saudi Arabia, Germany | not loaded | Named so a place can exist. Not researched. |
| India tax, corporate, environment, quality | not loaded | The domain exists. No catalogue is loaded. |

A user who selects a partial or not-loaded ruleset must be told the coverage limit. The product must not invent a form or claim that the country is fully supported.

Sources reviewed on 28 October 2026: Federal Decree-Law No. 33 of 2021 and the MOHRE wage protection system; Working Time Regulations 1998 regulation 9, national minimum wage records and PAYE; the Singapore Employment Act; the Fair Work Act 2009 and Fair Work Regulations 2009; Fair Labor Standards Act recordkeeping, 29 CFR Part 516; the Hong Kong Employment Ordinance from a secondary summary only.

## Where this stands on 28 October 2026

This is not the final cutover. The tables exist. The running image does not use them.

The live staging application is the container `records-demo:local`. It connects to the Postgres container in the same stack, database `records`, and reads schema `records_platform` only.

| Schema | Tables | What it is |
|---|---|---|
| `records_platform` | 4: `documents`, `document_lines`, `entities`, `schema_migrations` | What the live image reads and writes |
| `records` | 73, including `collection_account` and `remittance` | The new design, loaded beside the old schema |

The old schema was not dropped. A host PostgreSQL on the same machine also holds a copy of the 73 tables. The live image does not connect to that copy. The role password on the host was left as the example text and must be changed before that copy is used.

Cheque, RTGS and NEFT are rows in `records.remittance`. Karma's collection account is `records.collection_account`, and only a platform administrator may change it. The default approver is pratik@karmamgmt.com. The running image does not write these tables. The newer code still queues that advice in the process cache, and no SMTP relay is configured, so the email is not sent.

## Not done

The screens still write `records.platform_document`. An issued file does not yet store the dataset it was built from. A return is still unique per Act, not per form. Razorpay attempts are not rows. There is no session table, no consent row, no payroll-connection row, and no wage-handoff row. An advisory letter is not stored against its validation run. A request for an Excel file has no approver. A displayed abstract has no confirmation of who put it up. A membership's place list is not checked against real places. The application role can still be given a way to turn off row security. That must not ship.

## Image, 28 October 2026

The code on Records `main` now reads the database secret the staging container already mounts (`RECORDS_PG_DSN_FILE`) and uses schema `records`. The image that is running was built before that code. It still does not use the new schema until that image is rebuilt from `main`. Rebuilding does not drop `records_platform`.

The rebuilt program stores its working state in `records.platform_document`. It does not yet read and write each of the other 72 tables.

## Rows added 28 October 2026

`backend/storage/gaps.sql` adds the rows that were still missing. The running screens do not write these rows yet. The staging database does not have them until `gaps.sql` is applied.

| Row | What it stores |
|---|---|
| `register_output.dataset_id` | The dataset an issued file was built from. A draft may omit it. An issued file may not. |
| `return_obligation.form_code` | A return is unique per place, period, Act and form. An empty form code is the old Act-only row. |
| `notice_display.displayed_by`, `displayed_at` | Who put the abstract up, and when. |
| `membership` trigger | A membership cannot name a place that does not exist. |
| `user_session` | A sign-in. It can expire or be revoked. |
| `consent` | A DPDP or GDPR consent, including withdrawal. |
| `payroll_connection` | A payroll vendor link. The secret itself is not a column. |
| `wage_handoff` | A validation run sent to the wages module, and whether it came back. |
| `advisory_letter` | The letter file for one validation run. |
| `excel_request` | A request for an Excel file, and who approved or refused it. |
| `payment_attempt` | One Razorpay order. The card number is not stored. |
| `mail_outbox` | A mail waiting to be sent. Nothing here sends it. SMTP is still not configured. |
| engagement scope | The scope of work (up to 1,500 characters, line breaks kept) and an optional scope-page file live on the engagement in the platform document. The file is stored under `DATA_DIR/scope-files`. Figures are not read from it. It is not yet a row in the target tables. |
| wage grain | A client may send monthly wages, a daily rate, or the amount paid each day. That choice is on the wage-structure document. The calculated month is written onto the month row. It is not yet a column on a target table. |

`records_app` must not be a superuser and must not bypass row security. Loading this file refuses to continue if that role has either right.

```mermaid
erDiagram
  dataset ||--o{ register_output : "issued from"
  validation_run ||--o{ advisory_letter : "explains"
  validation_run ||--o{ wage_handoff : "sends"
  register_output ||--o{ excel_request : "may export"
  app_user ||--o{ user_session : "signs in"
  app_user ||--o{ consent : "grants"
  tenant ||--o{ payroll_connection : "connects"
  payment ||--o{ payment_attempt : "tries Razorpay"
```

## Update, 14 December 2026

The sections above are dated 28 October 2026. This update states what `main` (`2bcae11`) does now. The decision on
one shared database stands.

**What changed on `main`.**

| Item | State |
|---|---|
| Working state | Still the document `records.platform_document` (`jsonb`, one row). Writes take a row lock (`SELECT ... FOR UPDATE`) since the document split, instead of relying on the optimistic revision alone. The relational rows of schema `records` are projected from it in the same transaction, and reads come back from those tables. The target of one table per aggregate is not reached. |
| Sessions | `records.user_session` exists and is written by the projection. `last_seen_at` is a stored column, so last-seen times survive a restart. This replaces the 28 October statement that there is no session table. |
| Limiter state | `records.rate_limit` is new. It is UNLOGGED and global: it has no tenant column and no row-level security, because sign-in and shared-link limits are keyed before any tenant is known. Keys are SHA-256 digests of the kind and key, never raw IP addresses or emails. A crash only resets the counters. |
| Indexes | Six added by `backend/storage/scale.sql` (idempotent): `user_session (tenant_id, user_id) WHERE revoked_at IS NULL`, `user_session (expires_at)`, `group_link (tenant_id, group_id)`, `month_fact (tenant_id, dataset_id)`, `month_fact (tenant_id, period)` and `employee (tenant_id, code)` (non-unique, because employee codes can repeat). The new table has one more index, `rate_limit (last_at)`. The six indexes were seen on staging on 14 December. |
| Save cost | A save used to re-project every tenant. `projection_sig.go` keeps two fingerprints per tenant, one for the core rows (organisation, locations, datasets, users, sessions, subscription) and one for the issued register outputs, and writes only a section whose fingerprint changed since this process's last committed save. The fingerprints are updated only after the commit and are cleared on a revision conflict. Issued outputs that do change are written with four set-based statements per tenant instead of six statements per output. |
| Tenant isolation | Forced row-level security stays on every tenant table. `records.rate_limit` is the one deliberate exception, as above. |

**Changed by the merges of 14 December 2026.** Object storage (`faf1ac7`, which includes `d38b2e2`) and the document split (`a0eef81`, `2bcae11`) were merged on 14 December 2026. `2bcae11` was deployed to staging at 13:47:15 IST on 14 December 2026, by stop-then-start, and the deploy passed its checks. `main` is now `2bef9f2`, which adds only documentation. It is not deployed to staging, and it changes nothing the program runs except the Help text, so deploying it is optional.

After the deploy, `records.app_user` held 83 rows: 35 with `doc_rev`, which are the users the document split moved, and 48 older rows without `doc_rev`. The 48 belong to organisations that are not in the document, and they are not loaded as document users. This is the expected state.

- Object storage (`faf1ac7`) puts artefacts behind an object store (S3, Cloudflare R2, MinIO or a directory) and moves notice-pack state to `records.notice_state`. It is off unless configured, except the notice-pack move, which happens whenever Postgres is configured. A populated `notices.json` is imported once; an empty seed is replaced under a row lock; an empty state never overwrites a populated file.
- The document split (`a0eef81`, `2bcae11`) makes sessions and users authoritative in their own tables (`user_session`, a new `work_context` table, `app_user` with `membership`), moves feedback, weekly-off policy, access grants, alerts per tenant and the admin audit chain to Postgres, and takes a row lock on the document for every write. Datasets, bundles and returns, governance, review, scope and MySpace stay in the document. Its deploys must be stop-then-start. Rolling back to an older build signs everyone out, and a rollback script, `backend/storage/docsplit_rollback_users.sql`, must be run first to put users back into the document.

Design, migration order and risks are in [phase2-next.md](architecture/phase2-next.md) and the gaps list in
[layer2-modular-plan.md](architecture/layer2-modular-plan.md).
