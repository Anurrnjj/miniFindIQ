# mini-FindIQ

A tiny but **real** clone of the FindITQ platform, built so you can practice
**Docker + CI/CD on AWS** before doing the real UAT deployment.

It mirrors the real system's shapes with far less to run:

| mini-FindIQ | mirrors real FindITQ |
|---|---|
| `frontend/` — Next.js 15 (standalone) | the real Next.js frontend |
| `services/auth-service/` — Go + Gin + GORM, JWT, `/health` | the 8 Go microservices |
| `services/company-service/` — Go, calls auth-service over HTTP | inter-service calls via `*_SERVICE_URL` |
| `services/chatbot-service/` — Python + FastAPI + SQLAlchemy | the Python chatbot |
| PostgreSQL, **one DB per service** | Postgres, database-per-service |
| runtime secret injection via `--env-file` | Secrets Manager → env at runtime |
| multi-stage, non-root Dockerfiles + `HEALTHCHECK` | identical pattern |
| CodePipeline → CodeBuild → ECR → EC2 (SSM) → health-gated → rollback | your exact CI/CD plan |

## Quick start (local)

```bash
docker compose up --build
# frontend  http://localhost:3000
# auth      http://localhost:8001/health
# company   http://localhost:8002/health
# chatbot   http://localhost:8010/health
```

## The learning path

**Read `GUIDE.md`** — it walks you start-to-finish: run it locally, understand
each Dockerfile, push to GitHub, set up ECR/EC2/CodeBuild/CodePipeline, deploy to
UAT automatically, trigger a rollback, and tear everything down to avoid charges.

**Then read `CONCEPTS.md`** — a deeper "why it works" companion to read *after* you
finish the project: containers, layers, IAM, deploy strategies, health checks,
rollback, secrets, networking, and how each maps to real FindITQ.
