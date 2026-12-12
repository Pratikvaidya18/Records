# User journeys

This document shows how each main role group works in ComplyMgmt.ai Records. Each diagram is a
swimlane: the lanes show who acts, and the arrows show the order of work.

## 1. System Administrator and Karma Vertical Head

```mermaid
flowchart LR
    subgraph SA["System Administrator"]
        A1["Sign in"] --> A2["Manage organisations,<br/>users and roles"]
        A2 --> A3["Set DPDP retention,<br/>export and deletion"]
        A3 --> A4["Oversee billing,<br/>credits and invoices"]
        A4 --> A5["Review audit log<br/>and sessions"]
    end
    subgraph VH["Karma Vertical Head"]
        B1["Oversee client portfolio<br/>and desk workload"] --> B2["Grant time-bound<br/>support access"]
        B2 --> B3["Govern formats in the<br/>Register Editor"]
        B3 --> B4["Review, approve and<br/>publish format releases"]
    end
    A2 -. "roles and capabilities" .-> B1
    B4 -. "published formats used by all tenants" .-> A5
```

## 2. Consultant Administrator and Preparer

```mermaid
flowchart LR
    subgraph CA["Consultant Administrator"]
        A1["Add client engagements<br/>and scope of work"] --> A2["Bulk onboard clients<br/>and locations"]
        A2 --> A3["Invite desk users<br/>and assign clients"]
        A3 --> A4["Monitor portfolio<br/>by month"]
    end
    subgraph CP["Consultant Preparer"]
        B1["Choose client and month<br/>(active context shown)"] --> B2["Upload client data"]
        B2 --> B3["Confirm column mapping"]
        B3 --> B4["Resolve validation issues"]
        B4 --> B5["Produce registers, returns,<br/>notices and abstracts"]
        B5 --> B6["Submit for review"]
    end
    A3 --> B1
    B6 --> A4
```

## 3. Client / Company HR User and Location User

```mermaid
flowchart LR
    subgraph HR["Client / Company HR User"]
        A1["Set up company<br/>and locations"] --> A2["Upload monthly<br/>payroll and attendance"]
        A2 --> A3["Confirm mapping<br/>(saved as template)"]
        A3 --> A4["Review validations<br/>and advisories"]
        A4 --> A5["Produce registers"]
        A5 --> A6["Request download"]
    end
    subgraph LU["Location User"]
        B1["Open assigned<br/>establishment"] --> B2["Upload location data"]
        B2 --> B3["Check location results"]
        B3 --> B4["Request download<br/>for the location"]
    end
    A1 -. "assigns locations" .-> B1
    A6 --> C["Approver reviews"]
    B4 --> C
```

## 4. Client Approver / Independent Reviewer

```mermaid
flowchart LR
    subgraph AP["Client Approver / Independent Reviewer"]
        A1["Open approval queue"] --> A2["Open the exact version<br/>submitted for approval"]
        A2 --> A3["Inspect registers, returns<br/>or notices and validation notes"]
        A3 --> D{"Decision"}
        D -- "Approve" --> A4["Approve: download released"]
        D -- "Reject" --> A5["Reject with reason"]
        D -- "Information missing" --> A6["Request missing information"]
    end
    subgraph SYS["Records"]
        S1[("Approval bound to<br/>the output hash")]
        S2[("Audit trail")]
    end
    A4 --> S1
    A5 --> S2
    A6 --> S2
    S1 --> S2
    A5 --> P["Preparer corrects and resubmits"]
    A6 --> P
```

An approver cannot approve their own request or an output they prepared.

## 5. Contractor Administrator and Preparer

```mermaid
flowchart LR
    subgraph KA["Contractor Administrator"]
        A1["Set up the contractor organisation"] --> A2["Add principal-employer sites<br/>as locations"]
        A2 --> A3["Merge sites without their own licence<br/>and map workers to where they worked"]
        A3 --> A4["Add contractor users<br/>and set their access"]
    end
    subgraph KP["Contractor Preparer"]
        B1["Open the assigned site"] --> B2["Upload site workforce data"]
        B2 --> B3["Confirm mapping<br/>and validations"]
        B3 --> B4["Produce site registers<br/>within granted access"]
        B4 --> B5["Submit for approval"]
    end
    A4 --> B1
```

## 6. Auditor / Read-Only User

```mermaid
flowchart LR
    subgraph AU["Auditor / Read-Only User"]
        A1["Sign in with<br/>read-only access"] --> A2["Open Evidence vault"]
        A2 --> A3["Inspect registers and<br/>bundles for a period"]
        A3 --> A4["Verify approval trail<br/>and exact versions"]
        A4 --> A5["Note visible gaps"]
    end
    subgraph SYS["Records"]
        S1[("Stored outputs<br/>and source files")]
        S2[("Approval records<br/>and audit trail")]
    end
    A2 --> S1
    A4 --> S2
```

Auditors and read-only users can view and verify records but cannot change data, approve or publish.

## 7. Karma Operator / Service Manager

```mermaid
flowchart LR
    subgraph KO["Karma Operator / Service Manager"]
        A1["Open the service queue"] --> A2["Take a client request"]
        A2 --> D{"Client has granted<br/>support access?"}
        D -- "No" --> A3["Ask the client<br/>for access"]
        A3 --> D
        D -- "Yes" --> A4["Work in the client workspace<br/>within the grant"]
        A4 --> A5["Write the reply in the case"]
        A5 --> A6["Grant ends:<br/>access stops"]
    end
    subgraph VH["Karma Vertical Head"]
        B1["Format changes go through<br/>the Register Editor review"]
    end
    A4 -. "format problems are escalated, not changed from the queue" .-> B1
```

## Nine-role permissions matrix

| Role group | Scope | Set up locations | Upload and map | Produce outputs | Approve downloads | Manage users and access | Register Editor | Administration |
|---|---|---|---|---|---|---|---|---|
| System Administrator | Whole platform | Yes | No (does not prepare client wages) | No | No | Yes | Yes | Platform configuration, billing oversight, DPDP, security flags, audit log |
| Karma Vertical Head | All handed clients | Yes | Yes | Yes | Per capability | Yes, for clients | Yes | Dashboard, service queue, security flags |
| Consultant Administrator | Clients handed to the firm | Yes | Yes | Yes | Per capability | Yes, for own desk and clients | No | Client engagements and desk oversight |
| Consultant Preparer | Assigned clients | Yes | Yes | Yes | No | No | No | None |
| Client HR (company administrator, preparer, company user) | Own company or group | Administrator only | Yes | Yes | No | Administrator only | No | Company settings, holiday calendar |
| Location User | Assigned sites only | No | Yes, for assigned sites | Yes, for assigned sites | No | No | No | None |
| Client Approver / Reviewer | Own organisation | No | No | No | Yes, never own request | No | No | None |
| Contractor Administrator and Preparer | Own contractor organisation and sites | Administrator | Yes | Yes | No | Administrator | No | None |
| Auditor / Read-only | Granted organisation, read-only | No | No | No | No | No | No | View repository, inspection packs and approval trail |

Karma Operators work the service queue and see a client workspace only while the client has granted
time-bound support access. Compliance authors, checkers and release publishers maintain rules and
formats; the author, checker and publisher of a release are different people.

Capabilities can be adjusted per person, and the server enforces the result.

## Related documents

- [Workflows](WORKFLOWS.md)
- [Architecture](ARCHITECTURE.md)
- [User guides](USER_GUIDES.md)
