# 9itchi-ai-api

Role-less AI gateway: resume parsing, text rewriting, ATS scoring, job matching, email drafting. Provider fallback chain.

Port `8083`, health `/health`. Parse, rewrite and ATS score are implemented; match and draft still return `501`.

## AI providers

`AI_PROVIDERS` (default `anthropic,openai`) is the fallback order. A provider joins the chain only when its key is set: `ANTHROPIC_API_KEY` (model `ANTHROPIC_MODEL`, default `claude-sonnet-5-5`), `OPENAI_API_KEY` + `OPENAI_MODEL` (any OpenAI-compatible API through `OPENAI_BASE_URL`). With no provider, the AI routes answer `503 AI unavailable`; when every provider fails, `502 AI provider error` (details are only logged, never the CV text).

## Behaviour

- `POST /ai/resume/parse` `{"text"}` (max 60 000 chars) returns `{content, language, missing}`: `content` follows resume-api's schema plus `certifications[{name,issuer,year}]`, cut to resume-api's limits; `language` is `fr|en|ar`; `missing` lists absent sections (`phone`, `summary`, `certifications`...). The model is told to copy, never invent, and to treat the CV as data.
- `POST /ai/resume/rewrite` `{"section":"bullet|summary","text","language":"fr|en|ar","job_title"}` returns up to three `suggestions` following the CV rules (past-tense verb first, no "je", two lines, a result). Missing figures are written `[NOMBRE]` / `[NUMBER]`.
- `POST /ai/resume/ats-score` `{"resume", "job":{"skills":[...]}}` is deterministic (no LLM): each offer skill is found in the CV's skills or text, case and accent insensitive, with aliases (`js`→`javascript`, `golang`→`go`...) and whole-word matching. Returns `{score, total, matched, missing}`, the "2/4 compétences" of the offers screen.

## Endpoints

| Method | Path | Access | Handler |
|---|---|---|---|
| POST | `/ai/resume/parse` | internal | ParseResume |
| POST | `/ai/resume/rewrite` | user | RewriteSection |
| POST | `/ai/resume/ats-score` | internal | ATSScore |
| POST | `/ai/jobs/match` | internal | MatchJobs |
| POST | `/ai/emails/draft` | user | DraftEmail |

## Run

```
cp .env.example .env
go run main.go
```
