# Workflows

This document shows the core end-to-end workflows in ComplyMgmt.ai Records.

## Monthly statutory cycle

```mermaid
flowchart TD
    A["Client / establishment onboarding<br/>state, establishment type, weekly off,<br/>appropriate government"] --> B["Data upload<br/>Excel / CSV workbook or client file"]
    B --> C{"Columns recognised?"}
    C -- "Saved company template or synonyms" --> E["Columns mapped"]
    C -- "Unmatched columns" --> D["User confirms mapping<br/>and saves it as the company template"]
    D --> E
    E --> F["Pre-generation validations"]
    F --> G{"Result"}
    G -- "Advisory warnings<br/>(identity, formatting)" --> H["Advisory report<br/>generation continues"]
    G -- "Blocking statutory errors" --> I{"Preparer corrects data?"}
    I -- "Yes" --> F
    I -- "No: print anyway, recorded" --> J
    G -- "Passed" --> J["Applicability per location and period"]
    H --> J
    J --> K["Statutory registers<br/>PDF"]
    J --> L["Returns packages<br/>EPF ECR, ESIC, PT, LWF"]
    J --> M["Notices and abstracts<br/>English and regional languages"]
    K --> N{"Download approval gate on?"}
    L --> N
    M --> N
    N -- "Yes" --> O["Different person reviews<br/>and approves the exact version"]
    N -- "No" --> P["Released"]
    O -- "Approved" --> P
    O -- "Rejected or missing information" --> Q["Returned to preparer"]
    Q --> B
    P --> R["Evidence repository delivery<br/>download centre, secure links, receipts"]
    R --> S[("Audit trail")]
    O --> S
```

**Steps**

1. **Onboarding.** The organisation and each location are set up with state, establishment type and
   weekly off. Client sites or remote groups can be merged into the establishment that keeps the registers.
2. **Upload.** The Records workbook or the client's own spreadsheet is uploaded and preserved as the source.
3. **Mapping.** Synonyms and the saved company template match columns first; the user confirms the rest.
4. **Validation.** Advisory warnings do not stop a register. Statutory failures stop it unless the
   preparer explicitly chooses to print anyway.
5. **Production.** Registers, returns packages and multilingual notices and abstracts are produced for
   each applicable location and period.
6. **Approval and delivery.** Outputs are released through the download approval gate and delivered
   from the download centre, with every step recorded in the audit trail.

## Appropriate Government and validation decisions

```mermaid
flowchart TD
    A["Location details<br/>state, establishment type, address"] --> B{"State, establishment type and<br/>Appropriate Government confirmed?"}
    B -- "No" --> C["Location stays unconfirmed<br/>registers for it are not produced"]
    C --> A
    B -- "Yes" --> D{"Client site or remote group without<br/>its own Shops and Establishments licence?"}
    D -- "Yes" --> E["Merge by hand into the establishment<br/>that keeps the registers"]
    D -- "No" --> F
    E --> F{"Period"}
    F -- "Up to 20 Nov 2025" --> G["Old-law formats"]
    F -- "From 21 Nov 2025" --> H{"State Labour Code rules in force?"}
    H -- "Yes" --> I["State Labour Code formats"]
    H -- "No" --> J["Central fallback formats"]
    G --> K["Add continuing S and E, PT and LWF formats"]
    I --> K
    J --> K
    K --> L["Run validation pack"]
    L --> M{"Finding type"}
    M -- "Identity or formatting issue" --> N["Advisory warning<br/>listed on the advisory report<br/>register still prints"]
    M -- "Statutory failure" --> O{"Fixed?"}
    O -- "Yes: correct data and re-run" --> L
    O -- "No: preparer ticks print anyway" --> P["Register prints<br/>choice recorded"]
    M -- "No finding" --> Q["Register ready"]
    N --> Q
```

## Download approval sequence

```mermaid
sequenceDiagram
    autonumber
    actor P as Preparer
    participant R as Records API
    actor A as Approver (different person)
    participant E as Evidence repository

    P->>R: Produce register pack, return file or notices pack
    R->>E: Store output with content hash
    P->>R: Request download
    alt Download gate on (default)
        R-->>P: Awaiting approval
        A->>R: Open My approvals and inspect the exact version
        alt Approved
            A->>R: Approve version
            R->>E: Record approval bound to the output hash
            P->>R: Download
            R-->>P: File released, receipt recorded
        else Rejected or information missing
            A->>R: Reject with reason or request information
            R-->>P: Returned for correction
        end
    else Download gate switched off
        R-->>P: File released
    end
    Note over P,E: A regenerated output is a new version and needs its own approval.
```

## Register Editor

```mermaid
flowchart TD
    A["Start a format"] --> B{"How to start?"}
    B -- "Copy" --> C["Copy a statutory library format"]
    B -- "Import" --> D["Import an owner file<br/>.xlsx / .docx / .html / .pdf"]
    B -- "Paste" --> E["Paste headings or an HTML table"]
    B -- "Blank" --> F["Start blank"]
    C --> G["Draft format"]
    D --> G
    E --> G
    F --> G
    G --> H["Visual drag-and-drop canvas<br/>and column / formula configuration"]
    H --> I["Scope, print language and<br/>regional-language headings"]
    I --> J["Save revision<br/>draft versioning and diff"]
    J --> K["Live PNG / PDF preview<br/>with synthetic data"]
    K --> L{"Looks right?"}
    L -- "No" --> H
    L -- "Yes" --> M["Submit for review"]
    M --> N{"Different checker approves?"}
    N -- "No" --> H
    N -- "Yes" --> O["Different publisher publishes"]
    O --> P["Published format available<br/>for the chosen scope"]
    P -. "Rollback if needed" .-> Q["Previous published version"]
```

**Notes**

- Import reads the column headings from an Excel (.xlsx), Word (.docx), PDF or HTML (.html/.htm)
  register. Old Word .doc files must be saved as .docx first. Suggested field bindings must be confirmed.
- A copy of a statutory format keeps the prescribed headings; any change to them is flagged to the checker.
- Blank values stay blank and are never turned into zero.

## Related documents

- [Architecture](ARCHITECTURE.md)
- [User journeys](USER_JOURNEYS.md)
- [User guides](USER_GUIDES.md)
