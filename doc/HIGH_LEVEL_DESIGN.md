# High-Level Design: Similar Cases Finder (MVP)

**Product codename:** Legal-similar-cases-mvp  
**Platform:** SaaS (web, subscription) — responsive browser experience on desktop and mobile  
**Backend API:** **Go** — HTTP/JSON service for auth, matters, search orchestration, integrations (CourtListener, embeddings, LLM), and webhooks (e.g. billing).  
**Application database:** **PostgreSQL 16** — stores operational data (accounts, matters, match results, etc.) accessed through the API (**§13**); dev and deploy wiring in **§21**.  
**Positioning:** Describe a landlord-tenant problem in plain English and get similar cases, legal risk flags, defenses, and state-specific next steps.

This document describes an **information and workflow** product. It is **not** legal advice.

---

## 1. Product concept

A subscription SaaS web app lets a landlord, small property manager, or tenant describe a housing-related legal situation in plain English and receive:

- Similar court cases  
- A short risk summary  
- State-specific procedural guidance  
- A checklist of documents and next steps  

The value is triage, relevance, and procedural guidance—not outcome prediction or automated representation.

---

## 2. Dual-sided wedge (not generic)

The product is **two-sided from day one**: same retrieval engine and corpus, **not** identical UX for every feature.

### 2.1 First-step role selection

One early question shapes checklists, warnings, and framing:

- **I am a landlord or property manager**  
- **I am a tenant**

Use the **same case set** for both; **different outputs** from shared retrieval.

| Mode | Emphasis |
|------|----------|
| **Landlord / property manager** | Compliance, notice sufficiency, filing risk, documentation gaps, retaliation and fair housing exposure |
| **Tenant** | Possible defenses, rights, deadlines, evidence preservation, legal-aid escalation |

Do not try to make landlord and tenant experiences symmetric in every screen. One backend, one corpus, one product—two useful experiences.

### 2.2 Initial vertical: narrow, repeatable, high-risk workflows

Target landlord-tenant dispute types:

- Eviction  
- Nonpayment  
- Lease violation  
- Habitability complaints  
- Retaliation risk  
- Security deposit disputes  

**Marketing** can still start with one narrow story (e.g. eviction, repairs/habitability, retaliation, or security deposits) while the product supports the broader wedge.

### 2.3 Initial geography: three states (MVP scope)

Start with:

- **Texas**  
- **Florida**  
- **California**  

**Rationale:** High rental volume, heavy dispute volume, recurring fact patterns on **both** sides, and enough interstate legal variation to prove state-filtering matters.

**Implementation (Phase 1):** The indexed corpus and product flow cover **Texas, Florida, and California** (`TX` / `FL` / `CA`): ingest filters CourtListener courts to those states, `corpus_opinions.us_state` scopes search to the matter’s state, and the API accepts only those three state codes for matters.

---

## 3. Target customers

**Primary**

- Independent landlords (roughly 1–50 units)  
- Small property managers  
- Tenants facing eviction, repairs, deposits, or retaliation  

**Secondary**

- Property management assistants  
- Leasing managers  
- Tenant advocates  
- Eviction support services  

---

## 4. Core user problem

Today, landlords and tenants often:

- Search the web randomly  
- Involve a lawyer too late  
- Use generic AI chatbots  
- Rely on incomplete local knowledge  

That leads to poor notice handling, documentation mistakes, avoidable retaliation or fair housing exposure, missed defenses or rights, wasted legal spend, and bad escalation.

---

## 5. MVP promise

From a plain-English description, users get:

- The closest **similar cases**  
- Whether those cases are **binding or persuasive** in context  
- **Major legal risks** suggested by the facts  
- **Procedural items** to verify before acting  
- A **plain-language action checklist**  
- **Likely arguments or defenses** each side might raise (framed by role)  

**Explicitly out of scope for v1:** Win/loss probability and outcome prediction (see section 9).

---

## 6. Example input

> Tenant has not paid rent in 2 months. We posted a notice. Tenant says the unit has mold and says the nonpayment is because we ignored repairs. We are in Texas and want to know whether filing eviction now creates retaliation risk.

---

## 7. Example output (illustrative)

### Similar cases

- **Case A** — Texas appellate court, 2021: Similar because tenant raised habitability complaints before eviction filing.  
- **Case B** — Texas appellate matter, 2018: Similar because landlord relied on notice and rent ledger but repairs were disputed.  
- **Case C** — Persuasive only, another state: Similar fact pattern but not binding in Texas.  

### Risk flags

**Landlord-oriented view**

- Retaliation defense risk: medium  
- Documentation gap: high  
- Notice sufficiency: needs review  

**Tenant-oriented view**

- Possible retaliation defense: medium  
- Evidence gap on repair requests: high  
- Rent withholding risk: needs state-law review  

### What matters most

Date of complaint vs. date of notice; written repair requests; inspection records; rent ledger accuracy; lease clauses; photos, messages, and timelines.

### Suggested next steps (non-advice checklist)

**Landlord mode:** Confirm applicable notice period in Texas; gather written maintenance history; confirm whether repair requests were formally received; avoid messages that imply punishment for complaining; consider local counsel before filing if repair records are weak.

**Tenant mode:** Gather written repair requests and photos; preserve texts, emails, and notices; verify whether state law allows rent-withholding or repair remedies; document timeline of complaint and notice; seek legal aid or tenant-defense help before court deadlines.

---

## 8. MVP feature set

### A. Narrative intake

- Role: landlord/property manager or tenant  
- State  
- Property type  
- Dispute type  
- Free-text description  
- Optional uploads: **later**, not v1  

### B. Similar-case retrieval

Return **3–7** cases ranked using factors including:

- Same state  
- Same issue category  
- Factual overlap  
- Court level  
- Recency  
- Precedential weight  

### C. Plain-language explanation (per case)

- Short summary (about 2–4 sentences)  
- Why it matched  
- What differs  
- Binding vs. persuasive label  

### D. Risk panel

Structured indicators, e.g.:

- Eviction risk  
- Retaliation risk  
- Documentation weakness  
- Procedural uncertainty  
- Fair housing sensitivity  
- Defense-strength style indicators where appropriate for tenant-facing flows  

### E. Action checklist

Practical tasks—not legal advice:

- Documents to gather  
- Timing issues to verify  
- Lawyer or legal-aid escalation triggers  
- Communication cautions  
- Role-specific next steps  

### F. Saved matters

Save a situation and revisit it.

---

## 9. Out of scope for v1

- Outcome prediction  
- Automated legal advice (beyond informational summaries)  
- Full legal memo generation  
- Document filing  
- Court-form automation  
- All 50 states  
- Lawyer marketplace  
- OCR-heavy intake  
- Native iOS/Android apps (v1 is responsive web)  
- Negotiation bots that communicate with the other party  

---

## 10. Data strategy

| Source | Role |
|--------|------|
| **CourtListener bulk files** | **Phase 1 (shipped):** only source for indexing and search — no CourtListener REST API in the MVP pipeline |
| **CAP (Caselaw Access Project) bulk data** | Broader corpus and reduced long-term platform dependency in later phases |

Local reference downloads (schema, loader scripts, doc snapshots, CAP sample XML) and canonical URLs are listed in `data/sources/manifest.txt`.

### 10.1 CourtListener bulk files (MVP minimum)

Bulk data lives under `bulk-data/` on [CourtListener storage](https://storage.courtlistener.com/bulk-data/) (same bucket prefix as in `manifest.txt`). Use **one snapshot date** `YYYY-MM-DD` for every file so joins stay consistent.

**Required for a minimal indexed corpus** (matches §12 `Case` fields: opinion text, court, dates via cluster, etc.):

| File | Role |
|------|------|
| `opinions-YYYY-MM-DD.csv.bz2` | Opinion text, ids; primary search payload |
| `opinion-clusters-YYYY-MM-DD.csv.bz2` | Cluster metadata; join opinions → clusters → dockets |
| `courts-YYYY-MM-DD.csv.bz2` | Court ids → short names and TX / FL / CA filter |
| `dockets-YYYY-MM-DD.csv.bz2` | Join cluster → `court_id` for geographic filtering (required for the three-state subset in the implemented ingest) |

**Optional (same date):**

| File | Role |
|------|------|
| `citations-YYYY-MM-DD.csv.bz2` | Citation edges for authority/ranking signals |
| `citation-map-YYYY-MM-DD.csv.bz2` | Large; only if the pipeline needs the map layer |
| `schema-YYYY-MM-DD.sql` | PostgreSQL DDL matching that snapshot’s CSV columns |
| `load-bulk-data-YYYY-MM-DD.sh` | Upstream reference loader script |

**Out of scope for MVP indexing:** `oral-arguments-*`, `people-db-*`, financial disclosures, FJC, `parentheticals-*`, etc.

**Ingest notes:** The opinion dump is national; **subset at ingest** (TX / FL / CA courts via `courts` + `dockets` join) rather than expecting a pre-split file. **Ingest streams** `.csv.bz2` files (streaming bzip2 decompress + CSV row-by-row) so large archives are not fully decompressed in memory. The **`cmd/ingest`** CLI logs each phase and periodic row/batch progress to **stderr**, including **compressed** bytes read versus the on-disk `.bz2` size (SIGINT cancels between row intervals). **Project** CSV columns to what the indexer stores. **Opinion body** for `corpus_opinions.plain_text` uses the CSV `plain_text` column when it is non-empty after trim; otherwise ingest **derives** plain text from markup in fixed order: `html_with_citations`, `html`, `html_columbia`, `html_lawbox`, `html_anon_2020`, then `xml_harvard` (HTML and XML are reduced to visible text for indexing). **Rows with no usable body** after that chain are **skipped** (not upserted), since Phase 1 FTS only indexes `plain_text`. In public listings, **`court-appeals-to-*.csv.bz2`** has often been a minimal/placeholder object; do not rely on it for appellate graphs until validated for your snapshot.

**Merge vs replace:** By default, ingest **upserts** each opinion row (`INSERT … ON CONFLICT (id) DO UPDATE`), recording **`source_snapshot`** (from the `opinions-YYYY-MM-DD.csv.bz2` filename) and **`ingested_at`**. A second snapshot run can **add** new ids and **refresh** overlapping rows without deleting unrelated opinions already loaded. **`--replace-all`** truncates `corpus_opinions` and `match_results` first (full replace for a clean slate or re-ingesting the same dump).

**Corpus:** After schema migration, `corpus_opinions` is **empty** until **bulk ingest** loads the Texas / Florida / California CourtListener subset (default: merge/upsert; optional truncate when using **`--replace-all`**). Each row stores **`plain_text`** (source column or derived from HTML/XML as above) and **`us_state`** (`TX`, `FL`, or `CA`) for retrieval scoped to the user’s matter state.

### 10.2 Starting test dataset (canonical snapshot)

The **canonical starting test dataset** for local ingest and integration testing is the CourtListener bulk snapshot **`2026-03-31`**. Use this date for all required §10.1 files so joins and schema references stay aligned.

**Files for snapshot `2026-03-31` (names only; same as §10.1 with the date filled in):**

| File |
|------|
| `opinions-2026-03-31.csv.bz2` |
| `opinion-clusters-2026-03-31.csv.bz2` |
| `courts-2026-03-31.csv.bz2` |
| `dockets-2026-03-31.csv.bz2` |

**Optional for the same snapshot:** `citations-2026-03-31.csv.bz2`, `schema-2026-03-31.sql`, `load-bulk-data-2026-03-31.sh` (and `citation-map-2026-03-31.csv.bz2` only if needed).

**Local layout:** Large bulk files are **not committed** (see repository `.gitignore`). Place downloads under `data/sources/courtlistener/` or `data/corpus/` per `data/sources/manifest.txt`. The repo may keep small reference artifacts (e.g. `schema-2026-03-31.sql`, loader shell) under `data/sources/courtlistener/` while multi-GB archives stay local-only.

---

## 11. Retrieval architecture

**Phase 1 (implemented):** **Postgres full-text search (FTS)** over the ingested corpus plus **OpenAI (ChatGPT)** for query-term expansion before FTS and for risk/checklist/case blurbs — **no vector embeddings** in Phase 1 (optional later).

Later phases may add hybrid lexical + dense retrieval and citation-graph boosts; the product still avoids outcome prediction.

### 11.1 Pipeline (conceptual)

1. User enters narrative.  
2. System uses matter metadata (state, issue type, role) and optional factor extraction.  
3. **OpenAI** expands the narrative into search terms (deterministic fallback when no API key); **Postgres FTS** retrieves candidates using **tiered queries** — full `websearch_to_tsquery`, an OR-style rewrite of significant words (so long narratives are not treated as one giant AND), `issue_type`, then a broad landlord–tenant OR query, then `plainto_tsquery` fallbacks — so sparse corpora still return hits when possible. **Reranking** re-sorts FTS hits with a small **recency** boost and **keyword-stem overlap** between the matter and opinion text (details in **§11.3**). **Binding vs persuasive** labels for the UI and LLM are computed **after** sort from precedential metadata and court tier — they do **not** change rerank order today.  
4. **OpenAI** produces summaries, risk panel, and checklist (with guardrails).  

### 11.2 OpenAI integration: flow and payloads

**Where it lives (implementation):** `services/api/internal/llm` (`openai.go`, `schema_enriched.go`); orchestration in `services/api/internal/search` (`RunSearch`).

**Configuration:** `OPENAI_API_KEY` enables live calls. `OPENAI_MODEL` selects the chat model (default **`gpt-4o-mini`** if unset). Without a key, query expansion uses a **local lexical fallback** (`FallbackTerms`); enrichment returns **placeholder** risk text and per-match blurbs so the API and UI still work.

**Transport:** Both features use the **OpenAI Chat Completions** API with **`response_format`: JSON Schema (strict structured outputs)** — not tool/function calling. Requests set a generous **`max_completion_tokens`** (8192) so reasoning-style models do not return empty content under a tight cap.

#### End-to-end order inside a search run

1. Load the **matter** (narrative, issue type, state, role, etc.).
2. **First model call — query expansion:** send **issue type** and **narrative**; receive a single `search_terms` string. The service **truncates** expanded terms to **800 characters** before FTS.
3. **Postgres FTS** (tiered queries as in §11.1), **rerank** (§11.3), keep top **7** opinions, persist `match_results`, build **candidate rows** for the second call.
4. **Second model call — enrichment** (skipped when there are zero FTS hits; the API still returns a static informational panel): send **narrative**, **matter role**, and one **candidate** object per retained opinion. Each candidate includes: **opinion id**, **case name**, **court** (short name), **date**, **citation**, a **plain-text excerpt** (trimmed to ~600 characters for the prompt), and a **binding hint** label derived from precedential status / court tier (informational for the model only).
5. Parse the structured reply; **merge** `match_summaries` into match rows and **UPDATE** `match_results.generated_summary` where present.

#### First call: search-term expansion

| Role | Content |
|------|---------|
| **system** | Short instruction to fill `search_terms` for the schema. |
| **user** | Template text: issue type, user description, and instructions to produce landlord–tenant-oriented FTS keywords (~40 words), **no invented facts**. |

**Response schema name:** `expand_search_terms`. **Shape:** `{"search_terms": "<single line, space-separated keywords/phrases>"}`.

#### Second call: risk panel and per-opinion blurbs

| Role | Content |
|------|---------|
| **system** | Legal-**information** assistant framing: not legal advice; fill the schema from the user JSON; **one** `match_summaries` array entry per input candidate; neutral language; no outcome predictions. |
| **user** | **JSON object** (stringified) with: **`narrative`**, **`role`** (string enum from the matter), **`candidates`** (array of the fields above). |

**Response schema name:** `enriched_search`. **Shape:** `risk_summary` (string), `checklist` (string array), `disclaimers` (string array), `match_summaries` (array of `{ "opinion_id": "<decimal string matching input>", "summary": "..." }`). The API maps that array into a keyed object for the HTTP response. **Why an array:** strict JSON Schema mode does not allow open-ended map keys; an array of `{opinion_id, summary}` preserves one row per candidate.

**Data not sent to OpenAI in these calls:** full opinion text from the database (only the **short excerpt** per candidate), user account data (Phase 1 matters are anonymous UUIDs), and API keys (auth is client-side only on the server).

### 11.3 Reranking (Phase 1 implementation)

**Where it lives:** `services/api/internal/search` — `rerank` in `service.go`, invoked from `RunSearch` after the first non-empty FTS result set and **before** truncating to the final shortlist.

**Candidate pool:** Postgres returns up to **100** rows per successful FTS attempt (`maxCandidatesFTS`). There is **no** cross-query fusion across failed/successful tries — reranking runs on the rows from the **single** query variant that first returned hits.

**Score (higher is better):** For each row, start from **`FTSScore`**, the `ts_rank_cd` value produced by the winning query (lexical relevance from the search vector).

Add two **additive** boosts (same units as rank; not normalized to 100%):

| Boost | Rule |
|-------|------|
| **Recency** | If `opinion_date` is present: add `0.05 × exp(−years_since_opinion / 15)` so newer opinions get a modest lift that decays over roughly a decade and a half. Future-dated rows are clamped to zero years. |
| **Keyword overlap** | Lowercase **narrative + issue_type** and the first **2000** characters of the opinion **`plain_text`**. For each of a fixed stem list — `evict`, `retaliat`, `mold`, `repair`, `habit`, `rent`, `notice`, `deposit` — if **both** sides contain that substring, add **0.02**. Multiple stems can stack. |

Sort **descending** by this total score. Then keep only the top **`topK` = 7** rows for persistence, LLM enrichment, and the API response.

**Out of scope for this reranker:** explicit jurisdiction-weighting beyond what FTS already encodes, embedding similarity, citation-graph features, or learning-to-rank. **§11.4** is a **roadmap** weight mix — those percentages are **not** applied in code today.

### 11.4 Ranking mix (roadmap / not encoded numerically)

The table below is **product guidance** for a richer ranker later (jurisdiction, authority, citations). Phase 1 uses **§11.3** only.

| Factor | Weight |
|--------|--------|
| Jurisdiction match | 30% |
| Issue match | 20% |
| Factual similarity | 20% |
| Court level / precedential strength | 15% |
| Recency | 5% |
| Citation strength / authority signal | 10% |

Tune when implementing a second-stage ranker; these are MVP guidance numbers, not current `rerank` weights.

---

## 12. Minimal data model

The following is the **logical** model implemented in **PostgreSQL** in the Go service. **DDL** is versioned under **`migrations/sql/`** at the repository root; apply with **`./migrate.sh`** (or your own `psql` runner), which records basenames in **`schema_migrations`**.

**Case**

- `case_id`  
- `case_name`  
- `court`  
- `state`  
- `date`  
- `citation`  
- `opinion_text`  
- `precedential_level`  
- `issue_tags`  
- `summary`  

**QueryMatter**

- `matter_id`  
- `user_id`  
- `state`  
- `property_type`  
- `issue_type`  
- `narrative`  
- `extracted_facts_json`  
- `created_at`  

**MatchResult**

- `matter_id`  
- `case_id` (Phase 1: CourtListener opinion id as string)  
- `similarity_score`  
- `match_reasons`  
- `binding_status`  
- `generated_summary`  
- Optional joined corpus fields for the UI: `case_name`, `court`, `court_id`, `date`, `citation`, `precedential_level`, `opinion_excerpt`, `state`  

---

## 13. Backend API (Go)

The **MVP backend is implemented in Go**: a single service (or small set of Go services) exposing REST-style **HTTP + JSON** consumed by the responsive web app.

**Responsibilities**

- **Phase 1 auth:** anonymous matters only (UUID `matter_id`; no accounts or sessions). Later: authentication and session (or token) handling.  
- Create and read `QueryMatter`; persist `MatchResult` rows per search; **saved matters in the web UI** use **browser `localStorage` only** (not server-side accounts).  
- **Persistence:** PostgreSQL via `DATABASE_URL` (see **§21** for dev/deploy wiring).  
- Orchestration of the retrieval pipeline (section 11): OpenAI query expansion, Postgres FTS, reranking (**§11.3**), OpenAI summaries and checklists (request shape and call order: **§11.2**).  
- **External clients (Phase 1):** **OpenAI** API only for LLM features — **no** CourtListener HTTP API, **no** embedding API in Phase 1; async jobs if needed for long-running search  

**Implementation notes**

- Keep retrieval, ranking, and LLM prompting behind clear package boundaries for testing and tuning; treat **§11.2** as the contract summary for what the backend sends to OpenAI.  
- The web UI does not embed business rules that belong in the API; role and state are sent explicitly and enforced server-side where it affects results.  

**Phase 1 HTTP surface (JSON)**

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/health` | Liveness |
| POST | `/v1/matters` | Create matter (`state` must be `TX` in Phase 1) |
| GET | `/v1/matters/{matterID}` | Load matter |
| POST | `/v1/search` | Run search pipeline for a matter (`{ "matter_id": "uuid" }`) |
| GET | `/v1/matters/{matterID}/matches` | List persisted match rows joined to corpus (for results reload / case list without re-running LLM) |
| GET | `/v1/opinions/{opinionID}` | Single corpus opinion excerpt and metadata (numeric opinion id) |

**Repository layout**

- At the **repository root**, all **backend / service code** lives under **`/services/`** (for example `services/api/cmd/api` for the HTTP API and `services/api/cmd/ingest` for streaming bulk ingest; workers or other deployables as sibling directories under `services/` when needed).  

---

## 14. Web app user flow (SaaS)

Primary views (responsive layout; same flows on phone and desktop):

**Phase 1 SPA routes (React Router):**

| Route | Contents |
|-------|----------|
| `/` | Home: start a new search; list **saved matters** (localStorage); compact API status |
| `/describe` | Role; issue type; narrative; submit → creates matter, runs `POST /v1/search`, stores snapshot in localStorage, navigates to results |
| `/matter/:matterId/results` | Risk banner (when present); expanded terms; checklist; disclaimers; **similar-case cards** (metadata + summary + link); reload uses localStorage snapshot or `GET /v1/matters/{id}` + `GET /v1/matters/{id}/matches` (LLM-only fields may be absent) |
| `/matter/:matterId/case/:opinionId` | Case detail: corpus excerpt, citation/court/date, binding vs persuasive, optional “why matched” from stored results, short landlord vs tenant framing (non-advice) |

**Later (full SaaS):** subscription status, billing, sign-in, server-side saved workspace — not in Phase 1.

**Account model (typical for SaaS):** Sign up / sign in; organization or individual workspace optional later; API keys only if a future B2B API is offered (not required for MVP).

---

## 15. Monetization

**Model:** Subscription (not one-off purchase). Consumer-friendly pricing given tenant inclusion.

| Tier | Suggested price | Notes |
|------|-----------------|--------|
| **Free trial** | — | e.g. 3 searches |
| **Basic** | ~$12/month | Limited monthly searches; saved matters; standard results; tenant or landlord mode |
| **Pro** | ~$29/month | More searches; priority ranking; expanded explanations; side-by-side issue framing; export summary PDF (later) |

---

## 16. Trust and safety language

Every results experience should clearly communicate:

- Informational only; not legal advice  
- Laws vary by jurisdiction  
- Consult a licensed attorney for decisions or filings  

**Product rules for v1**

- Clear distinction between binding and persuasive cases  
- Visible explanation of **why** a case matched  
- No win/loss probability  

---

## 17. Success metrics

**Product**

- First search completion rate  
- Time to first useful result  
- Save rate  
- Repeat weekly usage  
- Paid conversion after trial  

**Quality**

- User-rated relevance of returned cases  
- % of searches with at least one high-relevance match  
- False-confidence reports  
- Periodic lawyer-review agreement on sampled outputs  

---

## 18. MVP build plan

| Phase | Duration (indicative) | Scope |
|-------|------------------------|--------|
| **Phase 1** | 4–6 weeks | Web SaaS MVP; **Go** HTTP API + frontend; **three states** (TX, FL, CA); one issue family: eviction + retaliation + habitability overlap; CourtListener-backed retrieval; manual prompt/ranking tuning |
| **Phase 2** | 4–6 weeks | Add two more states (FL, CA); ingest CAP-derived corpus into own index; saved matters; subscription paywall; improved reranking |
| **Phase 3** | TBD | Landlord-specific templates; document upload/extraction; lawyer escalation/referral workflow; exports and reporting |

---

## 19. Why this MVP is viable

- Narrow enough to ship  
- Clear paying user and recurring use case  
- Accessible from any device via browser (responsive UI)  
- Avoids the hardest promise: predicting outcomes  
- Delivers value through triage, relevance, and procedural guidance  

---

## 20. One-line positioning

Describe a landlord-tenant problem in plain English and get similar cases, legal risk flags, defenses, and state-specific next steps.

---

## 21. Docker Compose (dev and deploy)

The repo includes two Compose files at the **repository root**:

| File | Purpose |
|------|---------|
| `docker-compose.dev.yaml` | **Development:** **PostgreSQL 16** (host port **5432**, volume `postgres_data`), bind-mounted `services/api` (Go `go run`) and `web` (Vite on port 5173). The Vite dev server proxies `/v1` and `/health` to the API container (`VITE_DEV_API_ORIGIN=http://api:8080`). API is also on host port **8080**. The API receives `DATABASE_URL` pointing at the `db` service. |
| `docker-compose.deploy.yaml` | **Deploy:** production images — **PostgreSQL 16** (internal only, volume `postgres_data`), API (`services/api/Dockerfile`, distroless) and static UI behind nginx (`web/Dockerfile`). Nginx proxies `/v1` and `/health` to the API on the Compose network so the browser uses a **single origin** on port **80**. The API and Postgres are not published to the host by default (only `expose`). The API receives `DATABASE_URL` pointing at the `db` service. |

Supporting files: `services/api/Dockerfile`, `services/api/Dockerfile.dev`, `web/Dockerfile`, `web/nginx.conf`.

**Commands:** `docker compose -f docker-compose.dev.yaml up --build` and `docker compose -f docker-compose.deploy.yaml up --build -d`.

---

## Document control

- **Audience:** Founders, product, engineering, legal/compliance review  
- **Status:** MVP design baseline; weights, phases, and pricing are planning assumptions until validated  
