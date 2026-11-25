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

## Providers
- `core.ProviderFactory` = `map[string]func(ProviderConfig) LLMProvider`: `gemini`, `openai`. Provider joins the `Chain` only if its key is set; order = `AI_PROVIDERS` (default `gemini,openai`). `Chain`: `Complete`, `CompleteImage` (vision), `Embed`.
- `core/llamaindex.go`: LlamaIndex Extract tried first for CV parse (if `LLAMA_CLOUD_API_KEY`), chain as fallback.
- Errors: 503 `AI unavailable` (no provider) or `AI cannot read images`; 502 `AI provider error` (all failed).
- Env: `AI_PROVIDERS`, `GEMINI_API_KEY|MODEL|BASE_URL`, `OPENAI_API_KEY|MODEL|BASE_URL`, `LLAMA_CLOUD_API_KEY|BASE_URL`, `LLAMA_EXTRACT_TIER` (default `cost_effective`). No key needed at boot.

## Domain rules
- Replies sanitized to downstream limits: `cleanContent` (resume-api), `cleanOffer`, `cleanBook` (job-api). First JSON object decoded, tolerating fences and prose.
- Images: base64, size cap (413 `image too large`), content must match declared type.
- Job match: level derived locally from score; out-of-range score or empty answer = error, never a guess.
- Book extraction: topics citing pages the model was not given are dropped; caller splits long books; capped by `maxBookTopics`.

## Gotchas
- `pkg/resume` and `pkg/job` clients are unused stubs.
- Real-model quality (match score, book import) still to judge after deployment.
