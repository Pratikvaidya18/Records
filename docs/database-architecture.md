# Shared database, billing, and country coverage

Decision date: 28 October 2026.

This records the database agreed for Registers, Records and Returns. It amends the reading of the registers BRD and PRD. It does not replace them.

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
