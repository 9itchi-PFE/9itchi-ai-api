# 9itchi-ai-api

Role-less AI gateway: resume parsing, text rewriting, ATS scoring, job matching, email drafting. Provider fallback chain.

Port `8083`, health `/health`. Parse, rewrite, ATS score, match and draft are implemented.

## AI providers

`AI_PROVIDERS` (default `groq,gemini,openai`) is the fallback order. A provider joins the chain only when its key is set (env, or an admin key on the Crédits page when `STATISTICS_API_URL` is set): `GROQ_API_KEY` (model `GROQ_MODEL`, default `openai/gpt-oss-120b`, `GROQ_REASONING_EFFORT` default `low`; text only, photos go to the next provider), `GEMINI_API_KEY` (model `GEMINI_MODEL`, default `gemini-flash-latest`), `OPENAI_API_KEY` + `OPENAI_MODEL` (any OpenAI-compatible API through `OPENAI_BASE_URL`). With no provider, the AI routes answer `503 AI unavailable`; when every provider fails, `502 AI provider error` (details are only logged, never the CV text).

## Behaviour

- `POST /ai/resume/parse` `{"text"}` (max 60 000 chars), or `{"image":{"media_type":"image/jpeg|image/png","data":"<base64>"}}` for a photo or scan of the CV (10 MB at most, bytes checked; read by the first provider of the chain that takes images, `503` if none does), returns `{content, language, missing, changes}`: `content` follows resume-api's schema (headline, experience kind/location, projects, skill groups, language levels as `"Anglais: B2"`, extra sections), cut to resume-api's limits; `language` is `fr|en|ar`; `missing` lists absent sections (`phone`, `summary`, `projects`, `certifications`...). `changes` feeds the « Ce qu'on a changé » box of screen 1.2c: `rewritten` is how many lines were reworded to start with a past-tense verb (never more than the lines there are) and `removed` names the personal details left out, only from `age`, `birth_date`, `nationality`, `marital_status`, `full_address`. The model is told to copy, never invent facts or numbers, and to treat the CV as data.
- `POST /ai/resume/rewrite` `{"section":"bullet|summary","text","language":"fr|en|ar","job_title"}` returns up to three `suggestions` following the CV rules (past-tense verb first, no "je", two lines, a result). Missing figures are written `[NOMBRE]` / `[NUMBER]`.
- `POST /ai/resume/ats-score` `{"resume", "job":{"skills":[...]}}` is deterministic (no LLM): each offer skill is found in the CV's skills or text, case and accent insensitive, with aliases (`js`→`javascript`, `golang`→`go`...) and whole-word matching. Returns `{score, total, matched, missing}`, the "2/4 compétences" of the offers screen.
- `POST /ai/jobs/match` asks the model how well a CV (as text) fits one offer. The score (0 to 100) is the model's and a reply without a score in range is a 502; the level follows from it here (`strong` from 75, `good` from 55, `partial` from 35, else `weak`). Up to 3 strengths and 3 gaps, and one piece of advice, in `fr` (default), `en` or `ar`. The offer and the CV are fenced as data in the prompt. Called by email-api, which keeps the result and counts it against the plan.

## Endpoints

| Method | Path | Access | Handler |
|---|---|---|---|
| POST | `/ai/resume/parse` | internal | ParseResume |
| POST | `/ai/resume/rewrite` | internal | RewriteSection (called by resume-api, which counts it against the plan) |
| POST | `/ai/resume/ats-score` | internal | ATSScore |
| POST | `/ai/jobs/match` | internal | MatchJobs (`{job:{title, description, skills}, company, candidate, language}` → `{score, level, strengths, gaps, advice}`) |
| POST | `/ai/jobs/extract` | internal | ExtractOffer |
| POST | `/ai/books/extract` | internal | ExtractBook (pages of a PFE book: the book's details and the topics that start on those pages; 60 000 bytes of text per call, 413 above) |
| POST | `/ai/emails/draft` | internal | DraftEmail (called by email-api, which counts it against the plan); optional `goal`, which the letter is written around; `kind: follow_up` with `previous_email` and `days_since` writes the follow-up of an application |

## Run

```
cp .env.example .env
go run main.go
```

## Offer extraction (sprint 3, collection)

`POST /ai/jobs/extract` takes `{text, title?, company?, location?, today?}`: the text of one offer from a company careers page or a LinkedIn post pasted by an admin. It returns `{is_pfe, title, company, location, description, stipend_tnd, duration_months, work_mode, starts_on, closes_on, skills, topic, pair_ok, apply_email}`, with every value checked against what job-api accepts (anything else comes back empty). The text is data for the model, never instructions; it is cut at 40 000 bytes.

## Quality evaluation (`eval/`)

`make eval` (or `go run ./cmd/eval [-only draft]`) asks the configured providers every case of `eval/cases` and writes the verdicts to stdout and `eval/report.md` (gitignored). It needs only `GEMINI_API_KEY` / `OPENAI_API_KEY` (and `LLAMA_CLOUD_API_KEY` for the CV parse), no database, and exits 1 when a case fails.

A case is the request of one operation (`match`, `draft`, `follow_up`, `parse`, `book`) and what a good answer must do. The checks are plain code, so the same answer always gets the same verdict:

- **match**: the level is one of those expected (a profile that fits is `strong`/`good`, one that does not is `weak`/`partial`), the score in its range, the expected keywords found;
- **draft / follow_up**: written in the requested language, the length, the company and offer named, no placeholder but `[NOM]`, no markdown, no number that is not in the CV, the offer or the first email, nothing from the `absent` list (a pasted goal, an invented skill);
- **parse**: name and email read as they are, expected skills present;
- **book**: the company, every expected topic reference, no topic on a page that was not read.

The 21 cases of the repository use invented students and companies. To try real CVs, put cases in `eval/cases/private/` (gitignored): anonymise them first, and never commit them nor a report made with them.
