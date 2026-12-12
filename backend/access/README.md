> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Access foundation: isolated, NOT wired to the demonstration API

This package supplies tested authorization and authenticated-principal contracts. It is not a production login system, OIDC implementation, or a claim that the existing development routes are secured. No credentials, provider connections, OAuth grants, deployments, or account/security settings were created.

## Fail-closed integration requirement

A production executable MUST call `access.New` and abort startup on error, before serving any routes. It must require a real authenticated adapter, authoritative membership/session directory, configured issuer and audience, and an explicit assurance policy. There is deliberately no permissive default adapter or production test-login mode. Empty configuration fails. The current demonstration main/router is outside this package and has NOT been modified to enforce this startup gate: do not expose it publicly or use real personal data.

Real SSO/session integration, approved provider configuration, session-cookie/CSRF handling, callback redirect validation, durable replay storage, and an authoritative membership directory remain integration/release gates. Any provider connection, persistent grants, new credentials, or security setting changes require the applicable approval before implementation against a real account. The package does not silently accept an environment variable as proof that those gates have been met.

## Identity boundary

`AuthenticatedAdapter` is trusted server integration code. Its `Authenticate` method must verify the complete session or OIDC token cryptographically and return an `Identity` only after checking configured issuer, audience, expiration, session integrity and assurance evidence. No unsigned JWT decode, browser `client_id`, role header, subject parameter or request JSON establishes identity. This package deliberately does not implement a home-grown OIDC verifier: integrate a maintained, vetted provider library with key rotation and explicit algorithm/issuer/audience validation.

`Identity.MFA` must be mapped from authenticated provider evidence under a reviewed policy, not inferred from arbitrary strings, request headers, or a Lite-product deferral. `AuthenticatedAt` must be the relevant verified authentication/step-up time. `StrictAssurance` requires MFA within its configured positive maximum age for approval, membership administration, finance and download. Unknown actions/roles are denied.

Only `Service.Authenticate` returns a usable `Principal`; its private service seal prevents constructing a principal from claims or using another service's principal. A local adapter is a trusted code boundary, not a sandbox against malicious server code. Every authorization rechecks principal expiry, session activity and current directory membership, so a previously issued principal cannot bypass revocation. Directory outages deny access. Use server current UTC time for every `now` argument; never accept that time from a request.

## Scoped capabilities

- Maker: read, edit, download
- Reviewer: read, independently approve, download
- Admin: read, manage memberships, download; administration does not automatically give maker/reviewer/finance authority
- Billing: finance only; paying an invoice does not give document access

A user may have multiple explicit grants. Every grant has tenant, organization (the client/entity boundary), optional site, role, expiration and revoked state. Site grants cannot authorize organization-wide resources or other sites. Organization-wide grants must be issued deliberately by the authoritative directory. Every resource must be resolved server-side, then checked against its persisted ownership scope. Never copy a URL/query scope into a resource without resolving ownership. Site identity is a business authorization boundary, not merely a filter.

Approval requires a server-owned `CreatedBy` value. Self-approval is denied unless `AllowSelfApproval` was explicitly configured by an approved server policy; that option must never be request-controlled. It still requires reviewer permission, scope and MFA. Missing creator information denies approval even under the exception policy.

`AuthorizePaidDownload` requires both a current authoritative paid entitlement and scoped download authorization. The entitlement must belong to this exact resource/order and scope and be resolved server-side; a browser `paid=true`, another tenant's paid order, or a billing role is insufficient. Finance endpoints independently require `Finance`. Recheck authorization at byte-serving time, including any subsequent download URL use. Bind links to the authorized subject/scope/resource with short expiration; never publish raw object URLs.

## MySpace handoff contract

`HandoffVerifier` validates a domain-separated Ed25519-signed `key-id.payload.signature` application envelope. It is explicitly NOT JWT or OIDC. Both payload and signature use unpadded base64url. The signed bytes are `records-handoff-v1:` plus `key-id.payload`. Public keys must be pinned from the approved issuing application, not fetched from token-controlled URLs. Issuer, audience, subject, nonce, one-use ID, issue time, expiry and maximum TTL are checked. TTL configuration is positive and at most two minutes. Unknown fields, wrong signatures, unknown keys, expired/future tokens and unavailable replay storage fail closed.

The initiation session must generate a cryptographically random nonce, store it server-side, bind it to the initiating browser/session and expected destination, and supply it as `expectedNonce` independently of the incoming token. The issuer must authenticate the user before signing. Never accept a nonce from the callback query alone. `ReplayStore.Consume` must implement atomic insert-if-absent against a shared durable store across all service replicas, retaining entries through expiry. Restarting a process must not reopen consumed tokens. Rate limiting and input-size limits must also apply at the HTTP boundary.

Verification consumes the token and returns only a handoff assertion. It does NOT issue an access principal or grant any role. The approved integration must establish the authenticated local session, bind the stable issuer/subject to the local account, resolve fresh memberships, and then use the normal adapter boundary. This avoids an accidental signed-link shortcut around authorization or MFA. Replay atomicity is tested with an isolated test store; no production replay-store adapter is provided.

## Storage integration

The neighboring storage package exposes `Authenticator.Authenticate(context.Context) (storage.Scope, error)`. A production bridge should use a private context key containing the service-issued principal, resolve the intended resource from server-owned data, call this package's `Authorize` for the exact operation, then return the verified tenant/organization/actor scope. A generic storage membership check does not replace operation-specific authorization. Enforce site scope in resource loading and writes as well: the current storage Scope has no site field. Membership changes and writes must be transactionally protected against revocation/ownership races at the integration layer.

Do not use public context string keys, browser tenant headers, request role arrays, or a default client ID as this bridge. The bridge and HTTP middleware are not implemented here because the development router/storage rollout is a separate integration boundary.

## Verification

From `app/backend`:

```
GOCACHE=<operator-local-path> go test -race -cover ./access
GOCACHE=<operator-local-path> go vet ./access
```

Authentication fixtures, in-memory replay storage and ephemeral signing private keys exist ONLY in `_test.go` files. No test fixture is exported or compiled into production. Tests cover the role/action matrix, anonymous and foreign principals, unsigned browser claims, empty configuration, cross-tenant/entity/site attempts, organization-wide grants, membership/session revocation, expired grants, directory outages, independent review and explicit exception, MFA freshness, paid-download separation, handoff signature/claims/nonce/expiry/TTL, replay-store failure and concurrent replay attempts. Tests are local unit/race checks; they do not prove production identity integration or end-to-end API enforcement.
