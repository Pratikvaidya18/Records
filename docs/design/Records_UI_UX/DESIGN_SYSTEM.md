# Records design system and interaction direction

## Product character
A professional member of the ComplyMgmt Wages/Audits family: warm white, restrained orange, charcoal, spacious layouts and subtle elevation. Premium and calm, without glossy excess or a generic flat admin template. Retain the supplied family wordmark; do not invent the Karma mark. Existing visual reference is illustrative; these specifications define the target production implementation.

## Proposed tokens
- Canvas #F7F6F3; surface #FFFFFF; raised surface #FFFFFF.
- Primary text #202735; secondary text #566173; border #E1E4E8.
- Brand accent #D95616, soft accent #FFF0E5. Use dark text on pale orange; validate all final foreground/background combinations. Do not assume this proposed palette already passes accessibility testing.
- Critical #B42318; warning #8A4B00; success #236445; information #3458A8. Pair all status colour with explicit text and icon. Green is a small semantic status colour, not the portal theme.
- Heading Manrope; body DM Sans, with system sans-serif fallback. Confirm licences before production redistribution; reference asset provenance is supplied.
- Body 16px/1.55; form labels 14–16px; table cells minimum14px; primary controls16px; captions12–13px only for secondary metadata. Do not compress employee tables into tiny text.
- Page headings28–36px; section headings20–24px; landing headline40–56px desktop,32–38px mobile.
- Spacing4/8/12/16/24/32/48px; cards16px radius, inputs10px, buttons10px.
- Card elevation: 0 8px 24px rgba(32,39,53,.06), 0 1px 3px rgba(32,39,53,.04). Use a fine top highlight on elevated surfaces; no heavy neumorphism that hides boundaries.

## Layout
Desktop: 240px left navigation, flexible work area, optional300px right assistance rail. Header64–76px. Global context displays organisation/client, location scope and processing period. Changes warn before discarding or invalidating work.
MySpace: central conversational task flow with structured evidence/cards, right rail for upcoming returns, missing information, approvals and processing jobs. Chat is an alternate entry to the same workflows, never a parallel untracked calculation engine.
At tablet width collapse navigation to drawer and right rail into an accessible task panel. On iPad portrait use one main column. Tables scroll within their container with sticky identifiers; never hide critical columns without a visible chooser. Primary touch targets44px minimum. At320px page content must reflow except intentionally scrollable data tables.

## Landing page
Family wordmark + Records product name; Product, How it works, Who it is for, Pricing, Guides, Sign in. Hero: “Your data. The right records. One guided workflow.” Supporting copy: “Upload your files, review field mappings and prepare the records supported by your data and applicable requirements.” CTAs: Start preparing records / See how it works.
Follow with intake→mapping→review→output story, product preview, personas, verified coverage selector, optional advisory explanation, configurable pricing, trust controls with evidence, FAQ and support footer. Never advertise universal coverage, guaranteed compliance, certification or country availability without evidence.

## Dashboard and interaction rules
Use purposeful raised summary cards: Ready to prepare, Missing information, Awaiting review, Upcoming returns. Each number links to the exact filtered worklist, preserving scope and period. No decorative numbers. All filters are visible, resettable and keyboard usable.
Primary CTA names the next action. Keep secondary actions quiet. Use a sticky bottom action bar in long wizards, with Save draft, Back and the explicit next step. Display step progress separately from job processing progress.
Motion:120–180ms subtle transitions; respect reduced-motion; no automatic scrolling or bouncing financial/status numbers. Skeletons only while real requests are pending. Long running jobs show server-reported stage and completed/total units; show indeterminate status where denominator is unknown.

## Mapping is a flagship experience
Source file/sheet/column and sample values on the left; proposed internal field, rationale and confidence centrally; user decision on the right. Always allow authorised users to override or clear suggestions. Support search, keyboard selection, bulk consistent decisions and undo. Show synonyms, saved client mappings and AI suggestions as distinct sources. A mapped allowance name does not determine statutory inclusion/exclusion.
Client mapping templates have name, owner scope, version and last-used date. Save new, replace with confirmation, restore and compare changes are explicit. Sharing a synonym requires governed review; no client values, personal details or private policies enter global suggestions.

## Register builder
Guided steps: choose existing design/import/start blank → define scope → arrange sections and columns → bind fields → configure safe calculations → preview with test data → validate → submit for approval → publish version. Offer plain-language labels, search and reusable column blocks. Advanced expressions stay behind an optional expert panel with restricted typed operations. No arbitrary code execution.
Expose page size/orientation, repeating headers, margins, bilingual labels, row grouping, totals, permitted extra client columns and watermark safe zones. Undo/redo, autosave, draft history and rollback are mandatory. Show missing bindings and overflow before approval. Publication requires permissions, reviewer and test evidence. Publishing a template does not deploy infrastructure.

## Output appearance
Readable statutory typography and exact prescribed structure take precedence over branding. Restrained orange in permitted non-substantive areas only; keep a faithful statutory output mode. K watermark must use approved artwork and configurable size/opacity/placement; no invented logo, hidden data, obscured values, signatures or official marks. Preserve original form titles, column sequence and language. Do not add review disclaimers inside a prescribed register; place unresolved qualifications in companion status/review documents and prevent misleading final release.
Client-format and hybrid outputs are clearly labelled and separately versioned. Redaction must remove underlying data from PDFs, spreadsheets, ZIPs and metadata, not place translucent shapes over text.

## Required states and quality gates
Every screen: loading, empty, no access, validation error, service failure, stale data, partial success and retry where relevant. Errors identify file/sheet/row/field with correction guidance and preserve entered work.
Target WCAG2.2AA: keyboard navigation, focus order, contrast, labelled controls, accessible errors, zoom/reflow, screen-reader status announcements. Test rather than claim compliance.
Test representative desktop and iPad sizes, dark text readability, touch mapping, table navigation, bilingual rendering and output pagination. No dead-end buttons, false success toasts or fabricated completion percentages.
