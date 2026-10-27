# AI in Records: self-hosted models and the AI service (workstream AI, D-026)

Owner instruction: implement AI properly, with open-source models served on the owner's own infrastructure. No
employee or client data goes to an external AI API. AI never decides: every output is labelled, cites what it rests
on, and is used only after a person accepts it. With AI switched off, every feature keeps its rule-based path.

## 1. Architecture

```
 Records screens (MySpace, mapping, facts, advisory, data)      other ComplyMgmt modules (audit tool, Document Review)
        │  /api/v2/ai/*  (screen routes)                                  │  HTTPS, service-account key, X-Tenant-ID
        ▼                                                                 ▼
 s.aiService() ─ aisvc.Client ─ svc.Client ─►  shared service host (backend/svc)  ─►  AI service /svc/ai/v1/<operation>
   (Records' own account, on_behalf_of the user)       scopes · tenant · rate limit · idempotency · audit · jobs + webhooks
                                       │ caller = the signed-in user (Records) or the module's account for its tenant
                                       │ gates: provider on · org switch · feature · capability · rate limit · audit (hashes)
                                       ├─ retrieval: help pages, rule catalogue, coverage (BM25 + bge-m3)
                                       ├─ read-only tools run as the caller (parameters, findings, calendar, penalties, regime)
                                       ├─ treatment tables (allowances.v1.json), library formats
                                       ▼
                                 backend/aiclient  (OpenAI-compatible; refuses hosted AI APIs and plain http outside)
                                       ▼
        llama.cpp server (CPU)  /  vLLM (GPU)   — compose profiles ai, ai-vision, ai-gpu, internal network, no egress
          chat: Qwen2.5 Instruct    embeddings: bge-m3    vision: Qwen2.5-VL
```

- **One client** (`backend/aiclient`): chat (with JSON-schema-constrained output), embeddings and vision; timeouts,
  response size limits, no redirects, no proxy, and errors that never contain prompt text. `CheckEndpoint` refuses
  public AI services (OpenAI, Azure OpenAI, Anthropic, Google, Mistral, Cohere, Groq, Together, OpenRouter, DeepSeek,
  DashScope, Hugging Face, Replicate, Fireworks and others) and plain http to anything but an internal host.
- **One service** on workstream Z's framework (`docs/project/SERVICES.md` §2.3): contract, spec and client in
  `backend/aisvc`, operations in `platform/ai_service.go`, hosted by `platform/ai_svc_host.go` on the same host as the
  validation and reconciliation services (`svc_wiring.go`). Records' screens call it through `aisvc.Client` over
  `svc.Client` with Records' own account, naming the signed-in user in `on_behalf_of` (accepted only from that account),
  so tools, location scope and the audit follow the user. Another module's account acts for its tenant with read-only
  rights. The Records process hosts the service because answers are grounded in Records' own data; the separate
  `records-svc` binary does not host it.
- **Configuration**: K's provider `providers.ai` (chat endpoint and model, embedding endpoint and model, key reference,
  timeout, features) and the OCR provider's vision mode (`vision_url`, `vision_model`, key) — per environment,
  maker-checker, test connection, inline help, `RECORDS_AI_*` as environment fallback. Settings `ai.org_enabled`
  (per organisation, tenant administrators), `ai.rate_per_user_hour`, `ai.rate_per_org_hour`,
  `ai.mapping_min_similarity` (Settings and decisions → AI assistance). `GET /ai/status` tells the screens what is on.

### The AI service operations (`POST /svc/ai/v1/<operation>`, spec `GET /svc/ai/v1/openapi.json`)

| Endpoint | What it does | Model | Human confirmation |
|---|---|---|---|
| `classify-document` | Which register or return of the library a document is (title, text, headings), or which of the caller's own `types` | BM25 over the library's titles and columns; with `types`, BM25 + bge-m3 | yes |
| `extract` (also as a job) | The table on a page image | vision (Qwen2.5-VL) | yes, every cell |
| `check-format` | Which columns of a library format are present, missing or extra | bge-m3 similarity (word overlap without it) | yes |
| `check-completeness` | Rows missing required fields; expected keys (employees) absent | none (rules) | no |
| `map-headers` | Records fields for column headers (header text only) | bge-m3 | yes |
| `classify-allowance` | Component type, s.2(y), PF and ESI treatment with citations | bge-m3, chat for close calls | yes |
| `qa` (also as a job) | Grounded answers over Records' help, rules, coverage and the caller's own data | chat + bge-m3 | yes |
| `summarise` (also as a job) | Plain-language summary strictly from given facts | chat | yes |

Every response: `{result, status, confidence, reasons[], citations[], needs_human_confirmation, label, model,
latency_ms}`. Errors (`{"error": {code, message}}`): `409 ai_off` (use the rule-based path), `429` (the account's or the
user's AI limit), `403` (scope, tenant, `on_behalf_of`), `400`. Headers, idempotency, jobs and webhooks follow SERVICES.md.

## 2. Features in Records

| Feature | Where | First path (always) | AI addition | Accepted by |
|---|---|---|---|---|
| MySpace assistant | HOME01 | Rule-based intents and cards (D-014) | When no intent matches: grounded answer with sources; refuses outside scope | Read-only; the user checks the cited sources |
| Mapping assist | RUN05 | Template → synonyms → canonical → dictionaries | "AI suggestion" for unmatched headers, confidence ≤ 0.55 (below every dictionary source) | The user picks it; on convert S learns it as an org or client synonym |
| Allowance classification | RUN07 facts, R08.06 | Not classified until decided; engine default shown | Component, s.2(y) class and clause, PF and ESI treatment, citations, reasoning (past decisions, name, payment pattern) | "Use this suggestion" fills the form; saving is the decision (client-scoped); the payroll name is learned as a synonym |
| OCR, vision engine | Data page; U's intake | U's Tesseract engine (default) | Qwen2.5-VL reads the page table; every value flagged | Row-by-row confirmation before a CSV is saved; U's `ocr_unconfirmed` gate in intake |
| Document Review classification | DR (`docreview.go`, `SetDocReviewClassifier`) | DR's rule classifier (`docreview.ClassifyRules`) | When the rules are below 0.9: `classify-document` with DR's 18 document types as `types` → a type with confidence (always < 0.9) and reasons; AI off, down or unsure → the rules' answer (`ai_docreview.go`, `TestAIDocReviewClassifier`) | The uploader's label always wins; a disagreeing suggestion is shown as a conflict to check |
| Advisory narrative | RUN10 | The computed report | "AI draft, review before issue" from the finding paragraphs and their citations | A person accepts it; only then it prints in the report (JSON and PDF) with who accepted it |

The assistant never computes a statutory amount: values come from the governed parameters (`GET /parameters`), the
validation engine (`POST /validations`, computes and stores nothing) and the penalty reference, through a fixed list of
read-only tools that run as the asking user with the router's own capability, location-scope, support-grant and
client-context gates. An answer that quotes a number no cited source contains is withheld and the sources are listed.

## 3. Models and licences

Licences were read from each repository on 20 Oct 2026; sizes and sha256 are in `DEPENDENCIES.md`, downloads are by
revision and checked by `deploy/ai/fetch-models.sh`.

| Role | Model | Licence | Build used | Why |
|---|---|---|---|---|
| Chat, production | Qwen2.5-7B-Instruct | Apache-2.0 | bf16 on vLLM (GPU) or GGUF Q4_K_M (4.7 GB) on CPU | Good instruction following and JSON output; Hindi support; permissive licence |
| Chat, CPU / UAT | Qwen2.5-1.5B-Instruct | Apache-2.0 | GGUF Q4_K_M, 1.1 GB | Runs on 4 vCPUs; used for every number below |
| Vision OCR | Qwen2.5-VL-7B-Instruct | Apache-2.0 (model card) | GGUF Q4_K_M + mmproj Q8_0 (5.5 GB) | Reads printed and handwritten tables |
| Vision, evaluation stand-in | Qwen2-VL-2B-Instruct | Apache-2.0 | GGUF Q4_K_M + mmproj Q8_0 (1.7 GB) | Fits this CPU container; production should use the 7B |
| Embeddings | BAAI bge-m3 | MIT | GGUF Q8_0 (635 MB) | Multilingual including Hindi, Kannada and other Indian scripts; 8k tokens. multilingual-e5 (MIT) is the alternative |
| Not used | Qwen2.5-3B, Qwen2.5-VL-3B (Qwen Research Licence, non-commercial); Qwen2.5-72B (Qwen Licence) | — | — | Licence |

Servers: llama.cpp b6800 (MIT) for CPU, vLLM v0.11.0 (Apache-2.0) for GPU, both pinned by image digest.

## 4. Hardware sizing

| Deployment | Chat | Embeddings | Vision | Host |
|---|---|---|---|---|
| UAT, CPU | Qwen2.5-1.5B Q4_K_M, about 1.5 GB RAM | bge-m3 Q8_0, about 0.8 GB | optional Qwen2-VL-2B (2 GB) | 4–8 vCPU, 8 GB RAM; answers in seconds to a minute (measured below) |
| Production, CPU only | Qwen2.5-7B Q4_K_M, about 6 GB RAM | bge-m3 | Qwen2.5-VL-7B Q4_K_M, about 7 GB | 16–32 vCPU (AVX-512 helps), 32 GB RAM; expect 5–10 tokens/s, so pages take minutes |
| Production, GPU (recommended) | Qwen2.5-7B bf16 on vLLM, 16 GB VRAM + KV cache | bge-m3 on the CPU host or the same GPU | Qwen2.5-VL-7B (16 GB VRAM) | One 24 GB GPU (L4, A10) for chat and embeddings; a second for vision; 50–100 tokens/s |

Rate limits (`ai.rate_per_*`) protect a shared server; the field and corpus embeddings are computed once per model and
the field vectors are cached under `DATA_DIR/ai/`.

## 5. Guardrails

- **No PII in logs.** The client's errors carry no prompt text; handlers never log prompts or answers
  (`TestAINoPromptTextInLogsOnFailure`).
- **Audit by hash.** Each model call writes an audit entry (`ai.<feature>`): actor, model, outcome, time, and the
  SHA-256 of the prompt and of the response — never their text, so salary data never reaches the audit log.
- **Data minimisation.** Mapping embeds header text only (values decide only "numeric or not", locally); advisory
  summaries receive paragraph aggregates and citations, no employee names or codes; the vision model sees only the
  page the user uploads.
- **Per-organisation switch** `ai.org_enabled`; **rate limits** per user and organisation (429 with a retry time).
- **Prompt-injection-safe design.** Retrieved text, tool output, headers and names are fenced as `<source>` data,
  stripped of control characters, fence and chat-role markers; the system prompt says fenced text is never an
  instruction; outputs are schema-constrained (tool names, citation ids and fact ids are enums); tools are a fixed,
  read-only list (`aiReadOnlyRoutes`) run as the caller; answers are post-checked (citations must be given sources,
  numbers must appear in them).
- **Deterministic fallbacks.** Off, rate-limited or failing → the rule-based path, stated in the UI.
- **Evaluation** with pass thresholds, below.

## 6. Admin settings

Settings and decisions → Providers → **AI models (self-hosted)**: chat endpoint and model, embedding endpoint and
model, API key reference, timeout, features (`assistant, mapping, ocr, advisory, classify, documents`), on per
environment, Test connection (lists served models, one completion and one embedding with synthetic text).
Providers → **OCR**, vision mode: vision endpoint, model, key. Settings and decisions → **AI assistance**: the
organisation switch, the two rate limits, the mapping similarity floor. All provider changes need a second approver.

## 7. Go-live steps

1. Owner approves the model licences (above) and the hardware (section 4).
2. `sh deploy/ai/fetch-models.sh cpu` (or `vision`, `all`); this also creates `deploy/ai/api_key`.
3. `docker compose --profile ai up -d` (add `--profile ai-vision`, or use `--profile ai-gpu`).
4. UAT provider settings as in `PROVIDERS.md` → AI models; Test connection; second approver.
5. Run the evaluation against UAT (section 8) and keep the results with the change request.
6. A compliance adviser reviews `backend/platform/aicorpus/allowances.v1.json` (treatment table and citations).
7. Production: same settings for the production layer; organisations that do not want AI switch it off.

## 8. Evaluation

`TestAIEvaluation` (`backend/platform/ai_eval_test.go`) runs only when `RECORDS_AI_EVAL_URL` is set (skipped in
normal CI) on synthetic data in `backend/platform/testdata/ai_eval/`: 31 questions (answerable, out of scope,
injection, a computation the assistant must not do), 36 headers (English, Hindi, Kannada, abbreviations, 2 that should
get no suggestion), 70 allowance names (Hindi/English mixes, abbreviations) with the expected classification, and 3
synthetic scanned register pages (`make_scans.py`). Thresholds: assistant 0.70, mapping 0.60, allowances 0.70, OCR
cells 0.80.

```
RECORDS_AI_EVAL_URL=http://127.0.0.1:18080/v1 RECORDS_AI_EVAL_CHAT_MODEL=qwen2.5-1.5b-instruct \
RECORDS_AI_EVAL_EMBED_URL=http://127.0.0.1:18081/v1 RECORDS_AI_EVAL_EMBED_MODEL=bge-m3 \
RECORDS_AI_EVAL_VISION_URL=http://127.0.0.1:18082/v1 RECORDS_AI_EVAL_VISION_MODEL=qwen2-vl-2b-instruct \
RECORDS_AI_EVAL_OUT=results.json go test ./platform -run TestAIEvaluation -v -timeout 5h
```

EVAL_RESULTS_PLACEHOLDER
