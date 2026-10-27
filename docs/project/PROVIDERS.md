# External providers: administrator guide

Every external provider is configured in **Administration → Settings and decisions → Providers** (screen ADM-SET-01,
platform organisation only). Each provider is one setting, `providers.<id>`, with the same rules as every other setting:

- **Per environment.** Set it for the platform or for one environment (`RECORDS_ENV=uat|prod`). The environment's value
  wins, so UAT can use a sandbox and production the real service, and either can be switched **off** on its own.
- **Maker-checker.** Every provider change waits for a second person with `settings.approve` (platform administrator or
  compliance checker). The requester cannot approve it. History, rollback and export/import work as for all settings.
- **Secrets are references, never values.** A secret field accepts only `env:NAME` (an environment variable of the API
  process), `file:/absolute/path` (a file readable only by the API user; `..` is refused) or `vault:path` (reserved for a
  secret store; not connected in this build, so it resolves to nothing). The screen and the API never show a secret.
- **Environment fallback.** While no value is stored for a provider, the adapter keeps reading the `RECORDS_*` variables
  listed below, so existing deployments are unchanged. Once a value is stored, it is the only source for that provider's
  fields; switches outside the provider (`RECORDS_NOTIFY_LIVE`) still come from the environment.
- **Test connection.** Checks the fields as typed (before saving) or the configuration in force, resolves each secret
  reference on the server and reports only whether it could be read. It sends at most one test message, only to the
  administrator (or a number they give), and only when live sending is approved.
- **Owner decisions.** Live delivery to customers needs `RECORDS_NOTIFY_LIVE=1`, set only after the owner approves the
  provider (tracker §5). Nothing in these settings bypasses that switch.

| Provider | Modes | Adapter in this build | Environment fallback |
|---|---|---|---|
| Email | smtp, api | wired: SMTP, or a generic HTTPS JSON API `{from, to, subject, text}` with the key in `Authorization: Bearer` or a named header (reminders, outbox, sign-in codes) | `RECORDS_SMTP_HOST`, `_PORT`, `_USERNAME`, `_PASSWORD`, `_FROM` |
| WhatsApp Business Cloud API | cloud_api | wired | `RECORDS_WHATSAPP_TOKEN`, `_PHONE_NUMBER_ID`, `_API_BASE`, `_API_VERSION` |
| SMS (DLT) | http_api | wired: generic HTTPS gateway, JSON `{sender, to, message, template_id, entity_id, variables}`; a message whose template has no registered DLT id is refused (sign-in codes use the `otp` template) | — |
| OCR | default, vision | U's engine reads the settings through `s.OCRSettings()`; vision mode is the self-hosted vision model (`vision_url` base address, `vision_model`, optional key), also used by the AI service's extraction (D-026) | `RECORDS_AI_VISION_URL`, `_VISION_MODEL`, `_VISION_KEY` |
| AI models (self-hosted) | self_hosted | wired: `backend/aiclient`, the AI service `/svc/ai/v1` (assistant answers, mapping and allowance suggestions, advisory drafts, document checks); see `AI.md` | `RECORDS_AI_URL`, `_CHAT_MODEL`, `_EMBED_URL`, `_EMBED_MODEL`, `_API_KEY`, `_TIMEOUT_SECONDS`, `_FEATURES` |
| Digital signing | pkcs12, pem, service, esign_asp | wired (employee documents, signed packs) | `RECORDS_SIGN_PROVIDER`, `RECORDS_SIGN_P12_FILE`, `_P12_PASSWORD_FILE`, `_CERT_FILE`, `_KEY_FILE`, `_SERVICE_URL`, `_SERVICE_TOKEN_FILE`, `_SERVICE_REFERENCE`, `_SERVICE_CERT_FILE` |
| Two-factor login | totp, sms_otp, email_otp | wired: TOTP built in (RFC 6238), recovery codes, email/SMS codes through the providers above; policy under Security (`security.mfa_policy`, `security.mfa_enforce_unenrolled`) | — |
| Hosting and deployment | deployment | wired: links in messages, calendar feeds and pack downloads use the stored public address | `RECORDS_PUBLIC_BASE_URL`; `RECORDS_SECURE_COOKIES` (start-up only) |
| HR connectors and sister modules | — | I's settings (`integrations.module_*`, `integrations.hrms_secret_ref`) in the Integrations area; see `CONNECTORS.md` | `RECORDS_MODULE_*`, `RECORDS_CONN_*` |

## Go-live steps

### Email
1. Owner chooses the service (Amazon SES, Microsoft 365, Zoho or SendGrid SMTP) and the sending domain.
2. Publish SPF, DKIM and DMARC records for the domain; verify the From address with the service.
3. Put the SMTP password in the API's environment (for example `RECORDS_SMTP_PASSWORD`) or in a root-owned file.
4. In UAT: Providers → Email → Change → One environment: UAT; mode smtp; host, port 587, user,
   password `env:RECORDS_SMTP_PASSWORD`, From; tick **On in this layer**; **Test connection** (it connects; it sends
   to you only when `RECORDS_NOTIFY_LIVE=1`); give a reason and **Request change**. A second administrator approves.
5. Production: export the UAT layer and import it into production (compare first), or enter the production values; the
   change again needs approval. Set `RECORDS_NOTIFY_LIVE=1` only after the owner's go-ahead.

### WhatsApp Business (Cloud API)
1. Owner's Meta Business Manager verified; WhatsApp Business account with a display name approved.
2. Create a system user with a permanent token (whatsapp_business_messaging); store it as `env:` or `file:`.
3. Submit and get approval for every message template the reminders use (names in `alerts_templates.go`).
4. Enter the phone number id, token reference, API base and version; Test connection with your own number (+91…).
5. Approve, then production as for email.

### SMS (DLT)
1. The principal entity registers on a DLT portal (Jio, Airtel, Vi or BSNL) and gets its 19-digit PE id.
2. Register a 6-letter header (sender id) and each template (reminders, OTP); note the 19-digit template ids.
3. Contract a gateway (MSG91, Gupshup or Textlocal) and keep its API key as a reference.
4. Enter gateway, API address, key reference, sender id, PE id and `name=template id` lines (at least `otp` for sign-in
   codes). Test connection validates them and, once live sending is approved, sends the `otp` template to your number.
   If the chosen gateway expects a different JSON shape, a thin adapter is an engineering task.

### OCR
1. Default mode runs inside the deployment: set the languages (for example `eng+hin+kan`).
2. Vision mode sends page images to the self-hosted vision model only (D-026): start the `ai-vision` compose profile,
   then enter its base address as the API sees it (for example `http://ai-vision:8080/v1`), the model name and, if the
   server was started with a key, its reference. Public AI services are refused by the field check.

### AI models (self-hosted)
1. Fetch the pinned models (`sh deploy/ai/fetch-models.sh cpu|vision|all`); start `docker compose --profile ai up`
   (CPU) or `--profile ai-gpu` (GPU). Sizing and go-live steps are in `AI.md`.
2. UAT: Providers → AI models → One environment: UAT; chat endpoint `http://ai-chat:8080/v1`, chat model
   `qwen2.5-1.5b-instruct`, embedding endpoint `http://ai-embed:8080/v1`, model `bge-m3`, API key `file:/run/secrets/ai_api_key`
   (or `env:`), timeout 120; tick **On in this layer**; **Test connection** lists the served models and runs one short
   completion and one embedding with synthetic text; request the change; a second administrator approves.
3. Run the evaluation against the endpoint (`AI.md`, Evaluation) and keep its results with the change.
4. Production: the same with the 7B model on GPU; organisations can switch AI off (`ai.org_enabled`).

### Digital signing
1. UAT: a test certificate as PKCS#12 (`file:/…/uat.p12` and a password file) or PEM (certificate and key files). Outputs
   say the key is for testing.
2. Production: a Class 3 document-signer certificate from a licensed CA held in an HSM or signing service; mode
   `service` with its HTTPS address, token file and signer reference. `esign_asp` (Aadhaar eSign) needs an ESP agreement
   and is reported as unavailable until then.
3. Test connection loads the certificate or service and signs a test digest.

### Two-factor login
1. Policy (Settings and decisions → Security, per organisation, needs a second approver): `required_for_sensitive`
   (default: administrators, approvers and holders of sensitive capabilities), `required_for_all` or `optional`.
2. Every user sets it up under Account → Two-factor sign-in: scan the QR code (drawn by the server; the key never leaves
   Records) or type the key, confirm a code, keep the ten recovery codes. Enrolled users are always asked for a code
   after the password; five wrong codes lock that user and IP out like passwords; every enrolment, failure, recovery-code
   use and reset is audited.
3. Roll-out: while `security.mfa_enforce_unenrolled` is off, required users who have not enrolled see a prompt on every
   screen; turn it on (second approver) to let them only enrol until they do.
4. Optional email/SMS codes appear on the sign-in step once those providers are configured and live; SMS needs a DLT
   `otp` template and the user's mobile number in their reminder preferences.
5. Lost phone and codes: another administrator of the organisation resets the factor (never their own).
6. The issuer name shown in authenticator apps is the Two-factor provider's `issuer` field (default ComplyMgmt Records).

### Hosting and deployment
1. Point DNS at the deployment and install the TLS certificate.
2. Set `RECORDS_PUBLIC_BASE_URL=https://…` and `RECORDS_SECURE_COOKIES=true` on the API and restart it.
3. Providers → Hosting → Test connection: both checks must pass. Retention bounds are under Privacy and retention.

### HR connectors and sister modules
See `CONNECTORS.md`. Module addresses are settings in the Integrations area (UAT may point at test modules); connector
secrets are `env:RECORDS_CONN_<ORGTAG>_<NAME>` references held per organisation.
