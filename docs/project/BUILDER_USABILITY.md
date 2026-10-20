# Register builder usability audit (20 October 2026)

The owner asked to check how easy the register builder is to use: editing, testing and publishing, and handling dates.
We walked the builder as a non-technical compliance author, then as the checker and the publisher. We used a scripted
browser on the real API with synthetic data. The walk ran twice with the same steps, once before the fixes and once
after. Screens are in `docs/evidence/phase2/screens/D/usability-before-*.png` and `usability-after-*.png`, all
1440×900 viewport. The timeline screen is also captured at 390×844.

Clicks count every click, selection and checkbox. "Typed" counts each field filled in. Signing in and opening the
page are not counted.

## Results

| Task | Before | After |
|---|---|---|
| A. Copy an owner format and add one column bound to an existing field | 10 clicks, 4 typed | 7 clicks, 3 typed |
| B. Edit a calculation (Basic + DA changed to Basic + HRA) | 14 clicks, 4 typed (remove the column, then build it again) | 10 clicks, 3 typed (edit in place) |
| C. Test on demo data, submit, check and publish (three personas) | **Dead end** after 10 clicks and 2 typed: the sandbox failed and the screen gave no reason | Finished in 17 clicks with nothing typed, across author, checker and publisher, including one column that needed fixing |

## Findings and fixes

| # | Before (what confused the user) | Fix | Screens |
|---|---|---|---|
| 1 | The library search matched the exact phrase only. "Karnataka wages" found nothing, and nothing was listed until you searched. | The library loads when "Start from an existing format" is chosen. The list filters as you type, and every word must match, so "Karnataka wages" lists 12 formats. The empty state says to try fewer words. | before-a1, after-a1 |
| 2 | A new column was named "New column" and could only be bound in step 4, on a different screen. | The heading box starts empty, with an example placeholder, and gets the focus. A "Choose field" button on the same row binds the column without leaving the step. | before-a2/a3, after-a2 |
| 3 | A calculated column could not be edited. You had to remove it in step 3 and build it again in step 5. | An "Edit" button sits on each calculated column, in step 5 and in the step 3 row. It loads the calculation into the form, and "Update calculated column" keeps the column's position and heading. "Cancel" leaves it unchanged. | before-b1, after-b1/b2 |
| 4 | Expected test values had to be typed from memory, because the screen did not show what the register prints. | After validating, "What the test prints (first rows)" shows the first five rows. Clicking a value adds it as an expected value. | after-c1 |
| 5 | Validation listed 18 problems as plain text with no route to the fix. Most were "confirm the suggested field" on columns copied from the library. | Each issue has a "Fix in <step>" button that opens the step that fixes it. "Confirm all suggested fields and validate again" clears all the suggestions at once. Repeated warnings are folded into one line with a count, for example "Column number 11 is used twice (×29)". Issues also appear next to the column they concern. | before-c1/c1b, after-c1b/c1c/c1d |
| 6 | **Dead end.** The default test chose a month in which the format printed no rows, so the sandbox failed. The builder showed only "0 of 1 tests passed", Submit refused, and the reason was on another screen. | A test that prints no rows gets a plain warning that suggests another location or month, or the "Boundary" kind. A failed sandbox lists its reasons on the submit step, each with a "Fix in" link. | before-c2, after-c2 |
| 7 | Nothing showed what had changed before submitting. | The submit step shows "What changed since …". It compares against the published version if there is one, otherwise the original library format, otherwise revision 1. The checker sees the same list in the release. | after-c2 |
| 8 | Publishing asked for no date. The new version replaced the old one for every period, past and future. | Publishing asks for "In force from", defaulting to the start of the next wage period. It shows the versions in force and when the current one will end. A past date over locked packs needs a confirmation that lists those packs. | after-c3 |
| 9 | There was no way to see which version a period uses. | ADM-TPL-05 shows a timeline per format: each version's dates and whether it is in force today, scheduled, ended, superseded or rolled back. | after-c4, after-d1 |
| 10 | A published format could not be edited starting from what is published. | "Edit published version" (in the builder list) and "Edit" (on the timeline) start a new draft from the published version. The submit step shows the differences from it. | after-d3/d4 |
| 11 | 62 library formats have no data bindings and printed empty registers that reported done (PG-17). | Bundles now report these formats as blocked: "Layout has no data bindings … open it in the register builder". The builder has a "Library formats needing bindings" list with a filter and "Fix in builder", which drafts a replacement under the same format id, or "Continue fixing" if a draft already exists. | after-d2 |

## Still to improve

- Copied library columns arrive as suggestions that must be confirmed. That rule is deliberate, because the legal
  heading has to be bound knowingly, and it now takes one click.
- The duplicate column numbers in copied formats, such as Form T, come from the catalogue extraction. They are
  warnings, not errors.
- The walk took a Karnataka wage register. An Accident Book with the default Bengaluru test still prints no rows.
  The builder now says so and suggests what to change, but it does not pick a better month on its own.

## Tests

- `frontend/tests/v2-governance.test.js` covers:
  - editing a calculation in place;
  - adding an expected value from the printed sample, and the "confirm all suggested fields" control;
  - the needs-bindings list, including the 409 "already fixing" route;
  - the "What changed" summary against the published version;
  - publishing with an effective date, with the back-dated locked-pack acknowledgement;
  - the version timeline, and editing from a published version.
- `backend/platform/gov_versions_test.go` covers:
  - two versions straddling 1 Sep 2026: August uses v1 and September uses v2 in the preview and in bundles, and
    rollback restores v1;
  - the back-dated publish warning over locked packs;
  - the `NO_DATA_BINDINGS` blocker, the replacement fix flow and editing from a published version.
