# Status

Updated 28 October 2026. Branch `main`, commit `f365b9b`. Staging is
https://staging.karmamgmt.in/records and the store there is PostgreSQL.

## Update, 14 December 2026

The text below is the status of 28 October 2026. Since then object storage (`faf1ac7`, which includes `d38b2e2`) and the document split (`a0eef81`, `2bcae11`) were merged on 14 December 2026.
`2bcae11` was deployed to staging at 13:47:15 IST on 14 December 2026, by stop-then-start, and the deploy passed its checks. `main` is now `2bef9f2`, which adds only documentation. It is not deployed to staging, and it changes nothing the program runs except the Help text, so deploying it is optional. Changes: the modular code structure, Tamil Nadu IR Form II and OSH&WC
Forms XVIII-E and XVIII-F as fixed-row hand-entry copies (25, 13 and 13 rows), no failed `/api/v2/me` call when a
signed-out visitor opens Help, sign-in limiter state in Postgres, and a sign-in that takes a median 2.41 s instead
of 8.92 s. The staging store is still PostgreSQL. Object storage and the platform-document split are
live on staging since 13:47 IST, with the object storage settings unset. On staging, API sign-in has a median of 0.849 s. The staging verification record is in
[docs/handover/VALIDATION_AND_ACCEPTANCE.md](docs/handover/VALIDATION_AND_ACCEPTANCE.md#staging-verification-record-14-december-2026).
Notice PDFs: the staging compose override sets the LibreOffice path (`deploy/compose.staging.yaml`), so the
"Notice PDFs on staging" row in the table below may be out of date. It was not re-checked for this update.

## Working on staging

- Sign-in, including show-password and forgot password. The Karma desk
  (Pratik, Divya, Abhishek, Tejaswi, sales@karmamgmt.com) signs in with
  each person's own password (no shared password; see
  docs/security/STAFF_PASSWORD_ROTATION.md). A duplicate email no longer stops the server.
- Locations before data: establishment type, state, weekly off (5-day, 6-day
  or staggered), and a manual merge of a client site or remote group into the
  establishment that keeps the registers.
- Client engagement: the scope of work is up to 1,500 characters and keeps
  line breaks. After the engagement is saved, the scope page of the agreement
  can be attached as a PDF or a picture, with the fees already masked. The
  file is stored as uploaded. Figures are not read from it.
- Upload, synonym match, then a saved company template. A leave register with
  no day-by-day attendance becomes a muster: leave abbreviations stay, the
  weekly off is marked, other days are present, and a wage row of 26 days is
  brought to 26 with the difference shown as absent. A client who sends a
  daily rate, or the amount paid each day, has that choice on the wage
  structure. The month is calculated. A monthly figure they already sent is
  not replaced.
- Validation packs. Identity problems (UAN, duplicate name, bank account,
  blood group written as given but not a recognised group) are advisory.
  They do not stop a register. A statutory failure stops it unless the
  preparer ticks print anyway. The advisory has a letterhead and a short
  list of what to do next.
- Registers on screen and as PDF, including an older-law version and a labour
  code version for the period. Bulk sets go to the download centre. A short
  question is asked after a register is produced and after it is downloaded.
- Returns calendar and the prepared files (EPF ECR, ESIC, PT, LWF). Filing
  with the authority is recorded by the user. The product does not file.
- Abstracts to display, and an inspector notice. Help and the role manuals
  are behind sign-in.

## Not done

| Item | What is missing |
|---|---|
| Notice PDFs on staging | LibreOffice is not set (`RECORDS_SOFFICE_PATH`). Notices are produced as DOCX. Register PDFs use Chromium and are produced. |
| Email leaving the server | The mail code is present. Staging has no SMTP account, so a reset link and an alert are not sent. |
| Live money | Razorpay is test mode. Cheque and RTGS, with an approver and a mail to the system administrator, are not a live collection. |
| Wages product | The handoff is a bridge in this repository. The wages service is not connected, so a restructure is not calculated here. |
| Payroll products | Keka, greytHR, Opportune, Osource and the others are not connected. Upload and the Records template are the ways in. |
| Another country, or a domain that is not labour | The catalogue can hold another pack. None is loaded. India labour registers, returns and notices are the pack in use. |
| Picture tutorials | The written journey and the role manual are in the product. There is not a filmed walk-through of every screen. |
| Legal sign-off | `legal_qualification` is false. A register from this product is not a government filing and is not certified. |

## Before a production cut

Confirm notice PDFs and outbound mail with one real client file. Do not point a
live Razorpay key at this staging database.
