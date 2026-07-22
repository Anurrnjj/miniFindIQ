# mini-FindIQ — Beginner's Start-to-Finish CI/CD Guide

You are going to take a small app and build the **exact same pipeline** you'll
build for the real FindITQ UAT deployment:

```
push to `uat` branch  →  CodePipeline  →  CodeBuild (build + docker image)
   →  Amazon ECR (store images)  →  deploy to EC2 (via SSM)
   →  containers restart  →  health check  →  success OR rollback
```

Work through it **in order**. Each part explains the concept, then the exact
commands. Don't skip Part 1–3 — that's where Docker "clicks".

> 💡 **Golden rule you'll practice throughout:** secrets never go in Git and never
> get baked into an image. They're injected at **runtime**.

---

## Part 0 — What you need

- The `mini-findiq/` folder (this project).
- **Docker** installed and running (`docker --version`).
- A **GitHub** account.
- An **AWS account** (free tier is fine). You'll use: IAM, ECR, EC2, CodeBuild,
  CodePipeline, SSM, and CloudWatch — all have free-tier room for this.
- Basic terminal + git (you have this).

> ⚠️ **Cost safety:** everything here fits AWS free tier if you **stop/terminate
> the EC2 instance and delete resources when done** (Part 11). Set a billing alert
> now: AWS Console → Billing → Budgets → create a $1 budget alert.

---

## Part 1 — The concepts in 3 minutes

- **Image** = a frozen, shippable snapshot of your app + its runtime (built from a
  `Dockerfile`). Like a class.
- **Container** = a running instance of an image. Like an object.
- **Registry** = where images are stored/shared. On AWS that's **ECR**.
- **CI (Continuous Integration)** = automatically build + test on every push.
- **CD (Continuous Deployment)** = automatically ship the built image to a server.
- **Health check** = a URL (`/health`) the pipeline hits to confirm the new
  container actually works before calling the deploy a success.
- **Rollback** = if the new version is unhealthy, put the last known-good version
  back automatically.

The whole job of a pipeline: **turn a git push into a running, healthy container —
safely.**

---

## Part 2 — Run the whole app locally (learn Docker first)

Never practice on the cloud what you haven't run locally.

```bash
cd mini-findiq
docker compose up --build
```

This builds 4 images and starts 5 containers (frontend, auth, company, chatbot,
postgres). Wait until they become healthy, then in another terminal:

```bash
curl localhost:8001/health      # auth-service
curl localhost:8002/health      # company-service
curl localhost:8010/health      # chatbot-service
curl -X POST localhost:8001/api/v1/login \
  -H 'Content-Type: application/json' -d '{"email":"me@findiq.test"}'

# See a real service-to-service call: company-service asks auth-service
# whether each company's owner is a registered user.
curl localhost:8002/api/v1/companies/enriched
```

Open **http://localhost:3000** — log in and send a chat message. The browser talks
to the Next.js **API routes**, which proxy to the Go and Python services — the same
pattern the real frontend uses.

Useful commands to learn now:

```bash
docker compose ps                 # what's running + health
docker compose logs -f auth-service
docker compose down               # stop & remove containers
docker compose down -v            # also wipe the database volume
docker images                     # list images you've built
```

✅ **Checkpoint:** all three `/health` endpoints return `healthy` and the web page
works. You now understand containers.

---

## Part 3 — Understand the Dockerfiles (don't cargo-cult)

Open each one and notice the shared pattern — it's the same one the real repo uses:

- **`services/auth-service/Dockerfile`** — *multi-stage*: stage 1 (`golang`) compiles
  a static binary; stage 2 (`alpine`) ships only the binary. Runs as a **non-root**
  user. Has a `HEALTHCHECK`.
- **`services/company-service/Dockerfile`** — same Go pattern; the service itself
  calls auth-service over HTTP (see `main.go`) — your first taste of inter-service
  communication.
- **`services/chatbot-service/Dockerfile`** — same idea for Python: build wheels,
  then a slim runtime, non-root, healthcheck.
- **`frontend/Dockerfile`** — builds the Next.js `standalone` output, ships a tiny
  Node server.

Why multi-stage? The build tools (Go compiler, pip wheels) are huge and are **not**
needed to *run* the app — leaving them out makes images small and safer.

Try rebuilding just one:

```bash
docker build -t mini-findiq/auth-service:test ./services/auth-service
```

✅ **Checkpoint:** you can explain "why two `FROM` lines" and "why non-root".

---

## Part 4 — Put the code on GitHub with the right branches

Your plan's branching strategy is: `feature branch → PR → uat → auto-deploy`.
We'll set that up so a push to **`uat`** is what triggers the pipeline.

```bash
cd mini-findiq
git init
git add .
git commit -m "mini-findiq: app + docker + pipeline files"

# create an EMPTY repo on github.com first, then:
git remote add origin git@github.com:<you>/mini-findiq.git
git branch -M main
git push -u origin main

# create the deployment branch
git checkout -b uat
git push -u origin uat
```

> Later, protect `uat`: GitHub → repo Settings → Branches → add rule for `uat`
> (require PRs). That mirrors "Enable branch protection on uat" from your plan.

✅ **Checkpoint:** `main` and `uat` branches exist on GitHub.

---

## Part 5 — AWS setup (one-time)

You'll do these in the AWS Console. Pick **one region** and use it everywhere
(e.g. `ap-south-1` Mumbai). Write it down.

### 5.1 Create the ECR repositories (image storage)

ECR → Create repository, **Private**, one per service. Names must match `buildspec.yml`:

- `mini-findiq/auth-service`
- `mini-findiq/company-service`
- `mini-findiq/chatbot-service`
- `mini-findiq/frontend`

> Set each repo's tag mutability to *mutable* (so the moving `:uat` tag works), and
> optionally add a lifecycle rule "keep last 5 images" — that's your plan's retention rule.

### 5.2 Launch the EC2 UAT server

EC2 → Launch instance:
- **Amazon Linux 2023**, **t3.micro** (free-tier eligible).
- Create/download a key pair (backup access).
- Security group inbound: allow **22** (SSH, your IP only), **3000**, **8001**,
  **8002**, **8010** (from your IP for testing). In real life a reverse proxy
  fronts these.
- **IAM instance profile** — attach a role (create in 5.3).

### 5.3 IAM roles (permissions — no hardcoded keys, per your plan)

Create **two** roles:

**A) EC2 instance role** (`mini-findiq-ec2-role`) — lets the server pull images and
be driven by SSM. Attach AWS-managed policies:
- `AmazonEC2ContainerRegistryReadOnly` (pull from ECR)
- `AmazonSSMManagedInstanceCore` (lets SSM run commands on it)
- `SecretsManagerReadWrite` *(or a scoped read policy — see Part 10)*

Attach this role to the instance (5.2).

**B) CodeBuild service role** — created for you when you make the CodeBuild project
(5.6); you'll add permissions to it there.

✅ **Checkpoint:** 3 ECR repos exist; EC2 is running with the instance role; you can
find the instance in **Systems Manager → Fleet Manager** (proves SSM works).

---

## Part 6 — Prepare the EC2 server

SSH in (or use **SSM → Session Manager**, no key needed):

```bash
# copy the setup script up, or paste its contents — then:
sudo bash ec2-setup.sh          # installs docker, aws cli, ssm; makes /opt/mini-findiq
```

Put the deploy script and env files on the box:

```bash
sudo cp deploy/deploy.sh /opt/mini-findiq/deploy.sh

# create the runtime env files (these are the "secrets" — NOT in git)
sudo cp deploy/env-examples/*.env /opt/mini-findiq/env/
sudo nano /opt/mini-findiq/env/auth-service.env    # fill in real values
# ...repeat for chatbot-service.env and frontend.env
```

You need a Postgres for UAT. Two easy options:
- **Quick:** run one on the EC2 box:
  ```bash
  docker run -d --name pg --restart unless-stopped \
    -e POSTGRES_USER=findiq -e POSTGRES_PASSWORD=findiq -e POSTGRES_DB=postgres \
    -p 5432:5432 postgres:15-alpine
  docker exec -it pg psql -U findiq -c "CREATE DATABASE auth_db;"
  docker exec -it pg psql -U findiq -c "CREATE DATABASE chatbot_db;"
  ```
  Then in the env files use `host=localhost ... sslmode=disable` (Go) and
  `postgresql://findiq:findiq@localhost:5432/chatbot_db` (Python).
- **Realistic:** an **RDS** Postgres instance (closer to production; free-tier db.t3.micro).

✅ **Checkpoint:** `ls /opt/mini-findiq` shows `deploy.sh`, `env/`, `state/`, and the
env files have real values.

---

## Part 7 — CodeBuild (the Build stage)

CodeBuild → Create build project:
- **Source:** GitHub → your `mini-findiq` repo (authorize GitHub).
- **Environment:** Managed image, Amazon Linux, Standard runtime, **Privileged: ON**
  (required to build Docker images), and let it create a **service role**.
- **Buildspec:** "Use a buildspec file" (it reads `buildspec.yml` from the repo).
- **Environment variables** (Additional configuration):
  - `AWS_ACCOUNT_ID` = your 12-digit account id
  - `AWS_DEFAULT_REGION` = your region
  - `EC2_INSTANCE_ID` = the `i-...` id of your UAT instance

Now give the CodeBuild **service role** permission to push to ECR and run SSM. Add
this inline policy to that role (IAM → Roles → the codebuild role):

```json
{
  "Version": "2012-10-17",
  "Statement": [
    { "Effect": "Allow", "Action": ["ecr:GetAuthorizationToken"], "Resource": "*" },
    { "Effect": "Allow",
      "Action": ["ecr:BatchCheckLayerAvailability","ecr:CompleteLayerUpload",
                 "ecr:InitiateLayerUpload","ecr:PutImage","ecr:UploadLayerPart",
                 "ecr:BatchGetImage","ecr:GetDownloadUrlForLayer"],
      "Resource": "arn:aws:ecr:*:*:repository/mini-findiq/*" },
    { "Effect": "Allow", "Action": ["ssm:SendCommand"], "Resource": "*" },
    { "Effect": "Allow", "Action": ["sts:GetCallerIdentity"], "Resource": "*" }
  ]
}
```

Read `buildspec.yml` alongside this — it logs into ECR, builds each image with two
tags (`:<git-sha>` immutable + `:uat` moving), pushes them, then sends the SSM
command that runs `deploy.sh` on EC2.

✅ **Checkpoint:** click **Start build** once manually. It should build, push 3
images to ECR, and send the SSM command. Check ECR — you'll see images appear.

---

## Part 8 — CodePipeline (wire push → build → deploy)

CodePipeline → Create pipeline:
- **Source stage:** GitHub (version 2 / CodeStar connection) → repo `mini-findiq`,
  branch **`uat`**. This is your plan's trigger: *push to `uat`*.
- **Build stage:** CodeBuild → select the project from Part 7.
- **Deploy stage:** *skip it* — our deploy happens inside the build via SSM (simple
  and matches the plan). (Later you can split deploy into its own stage.)

Save. CodePipeline now watches the `uat` branch.

✅ **Checkpoint:** the pipeline shows Source ✓ and Build ✓ after its first run.

---

## Part 9 — The real thing: ship a change through the pipeline

This is the moment you're practicing for.

```bash
git checkout -b feature/change-greeting
# edit services/chatbot-service/main.py — change the reply text
git commit -am "chatbot: friendlier reply"
git push -u origin feature/change-greeting
# open a PR into uat on GitHub, then merge it
```

Merging into `uat` triggers CodePipeline automatically:
1. **Source** pulls the new commit.
2. **Build** builds + pushes images tagged with the new git sha.
3. **SSM** runs `deploy.sh <sha>` on EC2 → pulls images → restarts containers →
   **health-checks each** (5 tries, 10s apart).

Watch it: CodePipeline console, then on EC2 `docker ps` and:

```bash
curl http://<EC2_PUBLIC_IP>:8001/health
curl http://<EC2_PUBLIC_IP>:8010/api/v1/chat -X POST \
  -H 'Content-Type: application/json' -d '{"message":"hi"}'   # your new reply!
```

✅ **Checkpoint:** your code change is live on EC2, deployed entirely by the pipeline.
**You've done the core of the real task.**

---

## Part 10 — Practice a rollback (the safety net)

Break a service on purpose and watch `deploy.sh` save you.

Make the chatbot fail its health check — e.g. edit `main.py` so `/health` returns a
500 or crash on boot, commit to a feature branch, merge to `uat`. When the new
container is unhealthy after 5 tries, `deploy.sh` automatically redeploys the
**previous git-sha** (stored in `/opt/mini-findiq/state/chatbot-service.sha`) and
health-checks again.

On EC2 you'll see:
```
!!! chatbot-service health check FAILED — rolling back !!!
=== chatbot-service rolled back to <previous-sha> ===
```

✅ **Checkpoint:** a bad deploy did **not** take the service down — it rolled back.
Now fix the code and re-deploy to go green again.

---

## Part 11 — Level up: real Secrets Manager (matches plan §6)

Right now secrets sit in `/opt/mini-findiq/env/*.env`. To mirror the real plan,
store them in **AWS Secrets Manager** and write the env file at deploy time:

1. Secrets Manager → store a secret, e.g. `mini-findiq/auth-service`, as key/value
   (`DATABASE_URL`, `JWT_SECRET`, `PORT`).
2. In `deploy.sh`, before `run_container`, fetch it:
   ```bash
   aws secretsmanager get-secret-value --secret-id "mini-findiq/${name}" \
     --query SecretString --output text \
     | python3 -c 'import sys,json;[print(f"{k}={v}") for k,v in json.load(sys.stdin).items()]' \
     > "${ENV_DIR}/${name}.env"
   ```
   (The EC2 role already has Secrets Manager read from Part 5.3.)

This is exactly your plan's "inject at runtime only" rule.

---

## Part 12 — Logs & monitoring (matches plan §9)

- **Container logs:** `docker logs -f <service>` on EC2.
- **Ship to CloudWatch:** run containers with the awslogs driver, e.g. add
  `--log-driver=awslogs --log-opt awslogs-group=/mini-findiq/<service>` in
  `run_container` (needs `logs:CreateLogStream`/`PutLogEvents` on the EC2 role).
- **Build/deploy visibility:** CodeBuild and CodePipeline already stream logs to
  CloudWatch — check them when a run goes red.

---

## Part 13 — CLEAN UP (do this to avoid charges!)

When you're done practicing for the day:

```bash
# on EC2: stop containers (or just stop the instance)
```
Then in the console:
- **EC2 → Stop** the instance (stops compute charges) or **Terminate** if fully done.
- **ECR:** delete images you don't need (storage cost).
- **CodePipeline / CodeBuild:** delete the pipeline/project if finished.
- **Secrets Manager / RDS:** delete if created.
- Check **Billing → Cost Explorer** the next day.

> Stopping the EC2 instance is the single most important cost action.

---

## Part 14 — How this maps to your REAL FindITQ task

You've now rehearsed every moving part. For the real job, the differences are
**scale and specifics**, not concepts:

| You practiced (mini) | Real FindITQ |
|---|---|
| 4 services (2 Go, 1 Python, 1 Next), one `buildspec` builds all | 11 services — add **path-filtered** builds so only changed services rebuild |
| `company-service` calls `auth-service` via `AUTH_SERVICE_URL` | every service talks to others via `*_SERVICE_URL` — bring them up as a working set |
| 1 EC2, ports exposed directly | nginx reverse-proxy + per-service HTTPS subdomains |
| local JWT with `JWT_SECRET` | **Clerk** (needs a prod Clerk instance for prod) |
| `deploy.sh` restart-in-place | consider blue-green / traffic-switch (plan §4.3.3) |
| env files / Secrets Manager | Secrets Manager for `DATABASE_URL`, `CLERK_*`, `JWT_SECRET`, `ENCRYPTION_KEY`, S3, SMTP, `OPENROUTER_API_KEY` |
| single Postgres, 2 DBs | database-per-service (8+ DBs), likely RDS |
| — | `notification-service` holds WebSockets in memory → needs sticky sessions / Redis to scale |

**Pre-flight checklist for the real UAT deploy:**
- [ ] `.env.uat` values collected for **every** service (confirm with the team)
- [ ] Confirm where the UAT VM lives (provider/region/size) — it's not in the repo
- [ ] ECR repo per service + "keep last 5" lifecycle rule
- [ ] EC2 instance role: ECR pull + SSM + Secrets read
- [ ] `/health` reachable for all services (they already expose it)
- [ ] Path-filtered pipeline so a one-service change doesn't rebuild all 11
- [ ] Branch protection on `uat`
- [ ] Rollback tested at least once in UAT before you rely on it
- [ ] Deploy/rollback CloudWatch alerts wired (plan §9.2)

---

## Troubleshooting quick table

| Symptom | Likely cause / fix |
|---|---|
| CodeBuild: `Cannot connect to Docker daemon` | Turn **Privileged mode ON** in the project. |
| `denied: not authorized` on push | CodeBuild role missing ECR push policy (Part 7). |
| SSM command never runs | EC2 missing `AmazonSSMManagedInstanceCore` or instance not showing in Fleet Manager. |
| Health check always fails | Wrong port, or DB URL wrong in the `.env` on EC2. `docker logs <svc>`. |
| Frontend can't reach services | `AUTH_SERVICE_URL`/`CHATBOT_SERVICE_URL` wrong in `frontend.env`. |
| Go build fails on `go mod tidy` | Toolchain version — builder image must be `golang:1.25-alpine`. |

---

You now have the whole loop in your hands: **code → git push → build → registry →
deploy → health check → rollback**, with real containers and real AWS services.
Do it once end-to-end here, and the real FindITQ UAT deployment becomes "the same,
but more services." Good luck. 🚀
