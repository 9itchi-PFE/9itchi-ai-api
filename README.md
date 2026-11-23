# 9itchi-ai-api

Role-less AI gateway: resume parsing, text rewriting, ATS scoring, job matching, email drafting. Provider fallback chain.

Port `8083`, health `/health`. Skeleton only: every endpoint returns `501 not implemented` until built.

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
