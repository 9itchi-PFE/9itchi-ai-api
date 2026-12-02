# 9itchi AI API
Stateless internal LLM gateway: CV parse, rewrite, ATS score, email draft, job match, offer and PFE-book extraction. Port 8083. No database, no RabbitMQ, no quotas (callers count them).

## Conventions (shared by every 9itchi Go service)
- `handlers/` thin (validate, authorize, call service, JSON) -> `services/` all logic, returns `(T, *models.ApiError)`. `repositories/` holds only in-memory state here. Error body `{"error": "..."}`.
- Auth: every route is internal, `x-api-key` (`INTERNAL_API_KEY`), blocked by nginx.
- Env only, validated in `utils/config.go`. Common: `PORT`, `ENVIRONMENT`, `ITCHI_SECRET_KEY`, `ITCHI_ENCRYPTION_KEY`, `INTERNAL_API_KEY`, `INTERNAL_API_KEY_REQUIRED`. Never log tokens, CV text or images.
- Tests: `{resource}_test.go`, testify, func-field fakes (no testify/mock), success + error paths. No integration tests.
- Check: `gofmt -l .; go build ./... && go vet ./... && go test ./...`; `golangci-lint run`.

## Routes (all `POST`, internal)
- `/ai/resume/parse`, `/ai/resume/rewrite` (resume-api); `/ai/resume/ats-score` (deterministic skill match, no LLM).
- `/ai/emails/draft`, `/ai/jobs/match` (email-api).
- `/ai/jobs/extract`, `/ai/books/extract` (job-api).
- `/ai/logos/locate` (cover page -> `{found, box [x0,y0,x1,y1] 0-1000}`, box >60% or empty = not found), `/ai/logos/check` (`{match}`) (job-api, vision).
- `GET /internal/health/ai` (the watch, `9itchi-deployment` Gatus): `consecutive_failures` since the last provider call that worked (no provider = every call fails), `last_success_at`, `last_failure_at`; in memory, per instance.

## Providers
- `core.ProviderFactory` = `map[string]func(ProviderConfig) LLMProvider`: `gemini`, `openai`, `groq`. `LLMProvider` = `Name` + `Complete` only; `VisionProvider` (`CompleteImage`) and `Embedder` (`Embed`) are optional, and `Chain` routes each call only to providers that have the capability (no stubs). Provider joins the `Chain` only if its key is set; order = `AI_PROVIDERS` (default `groq,gemini,openai`). `Chain`: `Complete`, `CompleteImage` (vision), `Embed`.
- `groq` (`core/groq.go`): wraps the OpenAI-compatible client (not embedded, so not a `VisionProvider`: gpt-oss reads text only, photos go to Gemini); defaults `https://api.groq.com/openai/v1`, `openai/gpt-oss-120b`, `reasoning_effort: low` (`off` = not sent), always `response_format: json_object` (every prompt asks for one JSON object). `ProviderConfig.JSONMode` / `ReasoningEffort` are the OpenAI-compatible options; `openai` sends neither.
- `core/llamaindex.go`: LlamaIndex Extract is the last resort for CV parse (if `LLAMA_CLOUD_API_KEY` or an admin key), after the chain: it bills per document.
- CV parse (`services/parse.go`): `cvReaders` in order (model chain 2 tries, Groq first per `AI_PROVIDERS`; then LlamaIndex 1 try); a reply counts only when it decodes and holds CV content (`hasCVContent`), else asked again then next reader; a failed call is not repeated (the chain already falls back); a 400 (blank text, bad picture) stops at once; an empty picture is not asked again (not a CV). Errors: 400, 503, 502 (provider or unreadable reply), 422 `no CV content found`. Both readers share `cvContentRules` (`parseSystem`, `llamaSystem`): "- " lines (resume-api writes the CV's markers so) are the bullets, labels and subtitles are not.
- Errors: 503 `AI unavailable` (no provider) or `AI cannot read images`; 502 `AI provider error` (all failed).
- Env: `AI_PROVIDERS`, `GEMINI_API_KEY|MODEL|BASE_URL`, `OPENAI_API_KEY|MODEL|BASE_URL`, `GROQ_API_KEY|MODEL|BASE_URL|REASONING_EFFORT`, `LLAMA_CLOUD_API_KEY|BASE_URL`, `LLAMA_EXTRACT_TIER` (default `cost_effective`), `STATISTICS_API_URL` (empty = tracker off). No key needed at boot.
- Credit tracker: with `STATISTICS_API_URL` set, each successful call reports its tokens (Gemini `totalTokenCount`, OpenAI `total_tokens`) or 1 document (LlamaIndex) to statistics-api `/internal/integrations/:provider/usage` as `{amount, key, hint}` (key = `statistics.Fingerprint`: first 16 hex of sha256 of the key used, hint = `••••`+last 4 when 12+ chars; never the key; async, never fails a call), and the token an admin set there (enabled admin keys joined by ",") overrides the env key (`pkg/statistics`, cached 1 min). Keys (admin and env, pooled, each once) may be comma lists: round robin per call, a key answering 401/402/403/429 rests 1 h and the next is tried (`core/keys.go`; one key per LlamaIndex extraction). A provider without any key is skipped per call (`ErrNoKey`); only keyless providers = 503.

## Domain rules
- Replies sanitized to downstream limits: `cleanContent` (resume-api), which also drops list markers at the start of description lines (`cleanBullets`), `cleanOffer`, `cleanBook` (job-api). First JSON object decoded, tolerating fences and prose.
- CV content rules (`services/content_rules.go`, `contentRules`, run after `cleanContent`; add one there): `dropKindLabelLines` (a "Stage d'été :" label left in the bullets fills an empty `kind`), `restoreSkills` (a source line of >=3 short items with >=2 already-parsed skills gives back its missing items, to `skills` and the group holding most of the line; a "- " line needs a "Label :"; prose words reject a line), `restoreDates` (a bare-year experience/education date gets its month from the 3 lines after the company/school line, same year only, fr/en month names and `MM/YYYY`). Text CVs only (a picture has no source).
- Images: base64, size cap (413 `image too large`), content must match declared type.
- Email draft: `draftEmailSystem` fixes the letter: greeting without name, purpose + chosen keywords, credentials (school, labels, years; nationality/permit only if in the CV), one figure-backed proof, 15-min call ask, closing + name; subject `Candidature [spontanée] <contrat> – <rôle> (<école>, <label>)`; 140-200 words. Optional `keywords` (<=10, <=40, `cleanKeywords`) used only where the CV backs them. Optional `goal` (Recruiter Radar, max 500) written around, never pasted; `kind: follow_up` (+ `previous_email`, `days_since`) uses `followUpSystem`: 60-110 words, polite, no new facts, works without a first email.
- Job match: level derived locally from score; out-of-range score or empty answer = error, never a guess.
- Job match response adds `keywords: {matched, missing}` (offer order) and `keyword_coverage` 0-100 (matched/total, 0 without keywords). Same LLM call returns up to 15 offer terms (`cleanKeywords`: trim, dedupe ignoring case/accents, drop >40 chars); matching is deterministic Go (`services/keywords.go`: accents folded, whole-term with symbol-safe boundaries, trailing s/x tolerated, non-Latin = substring). Score stays the model's.
- Rewrite response always carries `warnings` (never blocks): `new_numbers` (digits absent from the original), `too_long` (>1.8x words, original >=5 words). Prompt forbids invented skills, metrics, titles, seniority.
- Rewrite `goal: "quantify"` (CV check rule `quantified_results`): prompt demands a figure or `[NOMBRE]`/`[NUMBER]` in each suggestion; suggestions without one are dropped unless none has one (then all kept).
- Rewrite: the three suggestions open with different verbs; quantify picks the kind of figure from the line (users only when the line is about users; `notUsers` drops "[NOMBRE] utilisateurs" suggestions on a line that never names users or clients, unless all are such); optional `avoid_verbs` / `avoid_measures` (<=80, <=60 chars each, first 40 used) are added to the prompt so a CV fixed line by line varies.
- Stipend guard (`services/stipend.go` `stipendInTND`): a `stipend_tnd` the text never writes (made up from « Rémunéré »), or writes in another currency (€, EUR, $, £…) and never in DT/TND, is dropped (offers: the offer text; books: the pages of the run); an amount written without a currency is kept.
- Book extraction: topics citing pages the model was not given are dropped; caller splits long books; capped by `maxBookTopics`.

## Quality evaluation
- `eval/` (checks, pure, unit-tested) + `cmd/eval` (`make eval`): 22 synthetic cases in `eval/cases/*.json` (match, draft, follow_up, parse, book); real CVs only in `eval/cases/private/` (gitignored), report `eval/report.md` (gitignored). Add a case when a prompt changes.

## Gotchas
- `pkg/resume` and `pkg/job` clients are unused stubs.
- Real-model quality (match score, book import) still to judge after deployment.
