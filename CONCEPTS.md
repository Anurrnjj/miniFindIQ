# mini-FindIQ — Concepts Deep Dive

Read this **after** you've run the project and pushed a change through the
pipeline (GUIDE.md). Now that the moving parts are familiar, this file explains
*why* each one exists and how the pieces fit into the bigger picture of modern
deployment. Every section points back to a file you already touched.

Contents:
1. Containers — what they actually are
2. Images, layers, and the build cache
3. The Dockerfile, instruction by instruction
4. Registries, tags, and digests
5. CI vs CD vs Continuous Delivery
6. The AWS pipeline pieces and how they hand off
7. IAM: identity, roles, and least privilege
8. Deployment strategies (and which one you built)
9. Health checks: liveness vs readiness
10. Rollback, and why immutable tags matter
11. Secrets & configuration (the 12-factor idea)
12. Networking: bridge, host, DNS, and reverse proxies
13. Databases per service & migrations
14. Stateless vs stateful, and scaling
15. Observability: logs, metrics, health
16. Security posture, end to end
17. Git branching and how a push becomes a deploy
18. Glossary

---

## 1. Containers — what they actually are

A container is **not** a lightweight virtual machine. A VM virtualizes hardware and
runs a whole guest OS kernel. A container shares the **host's kernel** and is just a
normal Linux process that has been *isolated* using two kernel features:

- **namespaces** — give the process its own view of the world: its own PID list,
  network interfaces, mounts, hostname. Inside the container, your app thinks it's
  PID 1 on its own machine.
- **cgroups** (control groups) — limit and account for resources: CPU, memory, I/O.

That's why containers start in milliseconds and are tiny compared to VMs: there's no
second kernel to boot. When you ran `docker compose up`, you started five isolated
processes that *look* like five separate machines but share one kernel.

**Why it matters for deployment:** "works on my machine" stops being a problem,
because the container carries its own filesystem (libraries, runtime, your binary).
The host only needs Docker — not Go, not Python, not Node. You proved this: your EC2
host in the guide installs Docker and nothing else, yet runs Go, Python, and Node
apps.

---

## 2. Images, layers, and the build cache

An **image** is a stack of read-only **layers**, each layer a filesystem diff. When a
container runs, Docker adds a thin writable layer on top. Layers are content-addressed
(identified by a hash), which gives you two superpowers:

- **Sharing:** if two images share a base layer (e.g. `alpine:3.20`), it's stored
  once. Pulls and pushes only transfer layers you don't already have.
- **Caching:** each Dockerfile instruction produces a layer. If the instruction and
  its inputs haven't changed, Docker reuses the cached layer instead of re-running it.

This is why Dockerfile *ordering* matters. Look at `frontend/Dockerfile`:

```dockerfile
COPY package.json package-lock.json* ./
RUN npm install          # cached unless package.json changes
COPY . .                 # changes on every code edit
RUN npm run build
```

Dependencies are copied and installed *before* the source. Edit a React component and
the `npm install` layer is still cached — only the build re-runs. Put `COPY . .`
first and every code change would reinstall all of npm. Small ordering, big speed
difference.

**Multi-stage builds** (every Dockerfile here) take this further. Look at
`services/auth-service/Dockerfile`: stage 1 uses `golang:1.25-alpine` (huge — a full
compiler toolchain) to produce a single static binary; stage 2 (`alpine:3.20`) copies
*just that binary*. The final image doesn't contain Go at all. Result: a ~15 MB image
instead of ~400 MB, with a smaller attack surface. The Python and Node images do the
same trick (build wheels / build `.next`, ship only the runtime).

---

## 3. The Dockerfile, instruction by instruction

Using `services/auth-service/Dockerfile` as the reference:

- `FROM golang:1.25-alpine AS builder` — base image + a *named* stage. `alpine` is a
  ~5 MB minimal Linux, so images built on it are small.
- `WORKDIR /app` — sets the working directory (and creates it).
- `COPY . .` then `RUN go mod tidy` — resolve and lock dependencies. (In a bigger
  project you'd split module files out first for caching, as the frontend does.)
- `RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main .` — the important flags:
  - `CGO_ENABLED=0` → build a **fully static** binary with no libc dependency, so it
    runs on the bare `alpine` runtime with nothing else installed.
  - `GOOS/GOARCH` → cross-compile for Linux/amd64, the platform EC2 runs.
- `FROM alpine:3.20` — the second, clean runtime stage.
- `RUN adduser -D -u 10001 appuser` + `USER appuser` — **run as non-root.** If an
  attacker ever breaks into the process, they're an unprivileged user, not root. This
  is a baseline security control the real FindITQ repo also follows.
- `EXPOSE 8001` — documentation of the listening port (doesn't actually publish it).
- `HEALTHCHECK ... CMD wget -qO- http://localhost:8001/health` — Docker periodically
  runs this; the container is marked `healthy`/`unhealthy`. Your `docker compose ps`
  and your `deploy.sh` both rely on this signal.
- `CMD ["./main"]` — the default process. `CMD` uses *exec form* (a JSON array) so the
  binary is PID 1 and receives signals directly (important for clean shutdown).

> `CMD` vs `ENTRYPOINT`: `CMD` is the default command/args and is easy to override at
> `docker run`; `ENTRYPOINT` is the fixed executable. For simple services, `CMD` alone
> is fine.

---

## 4. Registries, tags, and digests

A **registry** stores images; a **repository** is one image's history of versions;
a **tag** is a human label pointing at a version. Amazon **ECR** is a private
registry. Your `buildspec.yml` pushes each service to
`…/mini-findiq/<service>` with **two tags**:

- `:<git-sha>` — the exact commit. This is **immutable by intent**: a given sha always
  means the same code. This is what makes rollback trustworthy.
- `:uat` — a **moving** tag that always points at "whatever's currently on UAT". Handy
  for humans, useless for rollback (it moves).

Under the hood, a tag resolves to a **digest** (`sha256:…`) — the true, content-based
identity of an image. Two tags can point at the same digest. When you deploy by sha,
you're effectively pinning a digest, which is why "deploy exactly this commit" works.

**Retention:** images cost storage. Your plan's "keep last 5" ECR lifecycle rule
(and the mention in GUIDE Part 5.1) automatically deletes old images so you don't pay
for hundreds of stale builds — while keeping enough history to roll back.

---

## 5. CI vs CD vs Continuous Delivery

- **Continuous Integration (CI):** every push is automatically built and tested, so
  integration problems surface in minutes, not at a big scary merge. Your build stage
  (`go build`, `npm run build`, image build) is CI.
- **Continuous Delivery:** every change that passes CI is *automatically prepared* for
  release (image built and pushed to ECR), but a human clicks "deploy".
- **Continuous Deployment:** passing CI *automatically ships to the environment* with
  no human gate. Your pipeline, as built, is continuous deployment **to UAT** — a
  merge to `uat` goes live by itself. That's appropriate for UAT; production usually
  keeps a manual approval gate (Delivery).

The mental model: a pipeline is a conveyor belt that converts **a git commit** into
**a running, verified deployment**, failing loudly at the first broken step.

---

## 6. The AWS pipeline pieces and how they hand off

Four services, four jobs:

- **CodePipeline** = the **orchestrator**. It watches the `uat` branch and moves an
  artifact through ordered *stages* (Source → Build). It doesn't build anything
  itself; it calls others and stops if a stage fails.
- **CodeBuild** = the **worker**. A throwaway container that clones your repo and runs
  `buildspec.yml`. This is where Docker images are built and pushed. It needs
  **privileged mode** because building images means running a Docker daemon inside the
  build container ("Docker-in-Docker").
- **ECR** = the **registry** the images land in.
- **SSM (Systems Manager)** = **remote command execution** without SSH. Your
  `buildspec.yml` ends with `aws ssm send-command …`, which tells the EC2 instance to
  run `deploy.sh`. SSM is preferred over SSH because there are no keys to manage or
  ports to open — access is entirely governed by IAM.

The hand-off chain: *push* → CodePipeline notices → runs CodeBuild → CodeBuild pushes
to ECR and sends an SSM command → EC2 runs `deploy.sh` → containers roll with health
checks. Each arrow is an integration point where permissions must line up (Part 7 of
the guide is entirely about making those permissions line up).

---

## 7. IAM: identity, roles, and least privilege

IAM (Identity and Access Management) answers "who can do what". The key idea you used:
**roles**, not long-lived keys.

- A **role** is a set of permissions that an AWS service can *assume* temporarily. No
  password, no access key sitting in a file.
- An **instance profile** attaches a role to an EC2 instance. Your EC2's role grants
  "pull from ECR", "be managed by SSM", "read Secrets Manager". The AWS CLI on the box
  gets **temporary, auto-rotating credentials** from instance metadata — you never
  typed an access key. That's why `deploy.sh` can call `aws ecr get-login-password`
  with no configured credentials.
- CodeBuild has its **own** service role with exactly the permissions its job needs
  (push to ECR, send SSM command).

**Least privilege** = grant the minimum. Notice the ECR push policy in GUIDE Part 7 is
scoped to `repository/mini-findiq/*`, not all of ECR. In production you'd tighten
`ssm:SendCommand` to specific instances too. The guiding rule from your plan — "use
IAM roles, no hardcoded credentials" — is exactly this section.

---

## 8. Deployment strategies (and which one you built)

How you replace v1 with v2:

- **Recreate (stop-then-start):** kill old, start new. Simple, but there's a **downtime
  gap**. This is essentially what `deploy.sh` does per service (stop → run → health
  check). Fine for UAT.
- **Rolling:** replace instances a few at a time so some old ones keep serving. No
  downtime, but old and new run simultaneously (your code and DB must tolerate that).
- **Blue-green:** run the full new version ("green") alongside the old ("blue"), health
  check green, then flip the router (nginx / load balancer) to green in one move.
  Instant switch, instant rollback (flip back). Your plan's §4.3.3 "traffic switching"
  is exactly this — run new on a different port, health check, switch nginx, remove old.
- **Canary:** send 1–5% of traffic to the new version, watch metrics, then ramp up.

You built **recreate with a health gate and automatic rollback** — the right level of
sophistication for a single-host UAT. The upgrade path (blue-green) is a router change,
not an app change, which is why the design keeps deploy logic in `deploy.sh` and out of
the services.

---

## 9. Health checks: liveness vs readiness

A health endpoint answers "should traffic go here?". Two distinct questions the
industry separates:

- **Liveness:** is the process alive? If not, restart it.
- **Readiness:** is it ready to serve *right now*? (Dependencies up, DB reachable,
  warm-up done.) If not, keep it running but send no traffic yet.

Your `/health` endpoints are effectively **readiness** checks — look at
`auth-service/main.go`: it pings the database and only returns `healthy` if the DB
answers. That's deliberate. A service that's "up" but can't reach its database
shouldn't receive traffic. This is why `deploy.sh` waits and **retries** (5 × 10s):
a fresh container may need a moment before its DB connection and migrations are ready.
Marking it failed on the first try would cause false rollbacks.

The retry loop encodes an important truth: **startup is not instant, and "not ready
yet" is not the same as "broken".**

---

## 10. Rollback, and why immutable tags matter

Rollback = "put the last known-good version back, fast". Your `deploy.sh` implements
it with a tiny **state file**: before deploying, it reads the previously-deployed sha
from `/opt/mini-findiq/state/<service>.sha`; on a failed health check it redeploys
that sha and health-checks again.

This only works because the `:<git-sha>` tag is **immutable** — "the previous sha"
always means the exact same image. If you tried to roll back using a moving tag like
`:uat`, it would have already moved to the broken version. **Immutable, per-commit
image tags are the foundation of trustworthy rollback.** (Section 4 and this section
are two halves of one idea.)

**The hard part rollback can't fix: databases.** Code rolls back cleanly; schema
changes often don't. Both this project and real FindITQ use **auto-migrate** (GORM
`AutoMigrate`, SQLAlchemy `create_all`) which is **additive** — it adds tables/columns
but never drops them. Additive migrations are *forward-and-backward compatible*: old
code ignores a new column, so rolling the code back is safe. The moment you do a
*destructive* migration (drop/rename a column), rollback stops being automatic — which
is why your plan flags destructive DB changes as "manual/reviewed". Rule of thumb:
**expand, migrate, contract** — add the new thing, move to it, and only remove the old
thing much later once nothing references it.

---

## 11. Secrets & configuration (the 12-factor idea)

The "**12-Factor App**" principle here: **store config in the environment**, not in
code. Concretely:

- **Config** (things that differ per environment — DB URLs, service URLs, feature
  flags) lives in env vars. Every service here reads `os.Getenv` / `os.environ`.
- **Secrets** (passwords, API keys, JWT signing keys) are config that's sensitive.
  Same mechanism, higher care.

Three rules from your plan, and *why*:

1. **Never in Git.** Git history is forever; a leaked key in an old commit is still
   leaked. That's why `.env` is in `.gitignore` and only `.env.example` (placeholders)
   is committed.
2. **Never baked into the image.** Anyone who can pull the image can `docker history`
   and read baked-in values. Images get pushed to registries and shared widely.
3. **Inject at runtime.** `deploy.sh` passes `--env-file` at `docker run`; the secret
   lives only in the container's environment on the box. GUIDE Part 11 upgrades this to
   AWS Secrets Manager fetched at deploy time — same principle, better storage.

**The one big exception you must remember:** `NEXT_PUBLIC_*` variables in the frontend
are **baked in at build time** (that's how the browser can read them). So per-
environment frontend behavior means per-environment *builds*, and you must **never**
put a real secret in a `NEXT_PUBLIC_*` var — it ships to every user's browser. This is
called out in the real FindITQ architecture doc, and it's a classic beginner trap.

---

## 12. Networking: bridge, host, DNS, and reverse proxies

You met three networking situations:

- **Compose (bridge network with DNS):** in `docker-compose.yml`, services reach each
  other by **service name** — `AUTH_SERVICE_URL: http://auth-service:8001`. Compose
  creates a private network and a small DNS server so `auth-service` resolves to that
  container. This is the clean, multi-service way.
- **Plain `docker run` on the default bridge:** containers get IPs but **no name-based
  DNS**, and `localhost` inside a container means *that container*, not its neighbours.
  This is exactly the gotcha `deploy.sh` had to solve.
- **Host networking (`--network host`):** the container shares the host's network
  stack directly, so `localhost:8001` reaches a sibling on the same box. `deploy.sh`
  uses this — the simplest correct choice for one UAT host. (`-p` port mapping is
  ignored under host networking, which is why `deploy.sh` drops it.)

**Reverse proxy / nginx:** real FindITQ puts nginx in front, terminating HTTPS and
routing `auth.finditq.serperp.com` → the auth container, etc. That gives you one TLS
setup, clean URLs, and a **traffic-switch point** for blue-green deploys. Your mini
version exposes ports directly to keep the guide short; adding nginx is the natural
next step (and where blue-green would plug in).

**Service discovery** is the general name for "how does service A find service B?".
Here it's just env vars (`*_SERVICE_URL`) — simple and explicit. Bigger systems use
DNS-based discovery, a service mesh, or an API gateway. You saw the real thing in
`company-service/main.go`: it reads `AUTH_SERVICE_URL` and makes an HTTP call. Change
the env var per environment and the same binary talks to local, UAT, or prod auth.

---

## 13. Databases per service & migrations

**Database-per-service** means each service owns its schema and no other service reads
its tables directly (they call its API instead). You created `auth_db`, `company_db`,
`chatbot_db` in `postgres/init.sql`. Benefits: services can evolve their schema
independently and a bad query in one can't lock another's tables. Cost: no
cross-service SQL joins — you *compose* data over HTTP instead, exactly what
`company-service` does when it asks auth-service about owners.

**Migrations** evolve a schema over time. Two philosophies:

- **Auto-migrate at startup** (what this project and FindITQ use): the service inspects
  the DB and adds anything missing on boot. Zero ceremony, but *no review step* and
  additive-only (see §10).
- **Versioned migration files** (Alembic, golang-migrate): each change is a reviewed,
  ordered, reversible script run as a deliberate pipeline step. More control, safer for
  destructive changes — the direction a maturing platform moves toward.

**Connection strings** encode host, credentials, database, and options. Note
`sslmode=require` in the UAT examples vs `sslmode=disable` locally: real databases
should force TLS; your laptop Postgres doesn't need it. Same code, different config —
§11 again.

---

## 14. Stateless vs stateful, and scaling

A **stateless** service keeps no important in-memory state between requests — every
request carries what it needs (e.g. a JWT). You can run 1 or 20 copies behind a load
balancer and it just works. `auth-service`, `company-service`, and the chatbot are
stateless: scaling them is "run more containers".

A **stateful** service holds state in memory that would be lost or fragmented if you
ran multiple copies. The real FindITQ `notification-service` holds **WebSocket
connections** in memory — user A's live socket lives in one instance. Add a second
instance and user B (connected to the other instance) won't receive a message that
instance A tried to broadcast. Fixes: **sticky sessions** (pin a user to one instance)
or, better, a **Redis pub/sub backplane** so all instances share the broadcast. This
is why the architecture doc flags notification-service as the one service you can't
naively scale — a crucial thing to know *before* you try to run two of it in prod.

---

## 15. Observability: logs, metrics, health

Three complementary signals:

- **Logs** — the narrative ("request came in, DB call failed"). Your services log to
  **stdout**; Docker captures it (`docker logs`). The next step (GUIDE Part 12) is
  *aggregation*: ship stdout to CloudWatch so you can search across containers after
  they're gone. Real FindITQ supports **structured JSON logs** (`LOG_FORMAT=json`) so
  machines can filter them.
- **Metrics** — numbers over time (request rate, error rate, latency, memory). Not in
  this project; production adds Prometheus/CloudWatch metrics and dashboards.
- **Health** — the binary "serving or not" you already built. It's the cheapest,
  most important signal, and it's what gates your deploys.

A useful maturity ladder: **health checks → log aggregation → metrics + alerts →
tracing**. You've built rung one and know where rung two plugs in.

---

## 16. Security posture, end to end

Pulling the security threads together — notice these are defense *in depth*, many small
layers:

- **Non-root containers** — limits blast radius if a process is compromised.
- **Minimal base images** (alpine/slim) — fewer packages, fewer CVEs.
- **Static binaries / multi-stage** — no compilers or shells you didn't need shipped
  to prod.
- **IAM roles, no static keys** (§7) — credentials are temporary and auto-rotated.
- **SSM over SSH** — no open port 22, no key sprawl; access is IAM-audited.
- **Secrets injected at runtime** (§11) — never in Git or images.
- **Branch protection on `uat`** — code can't reach the deploy branch without a PR.
- **Image scanning** — ECR can scan images for known vulnerabilities on push (worth
  enabling as a next step).
- **TLS everywhere** (`sslmode=require`, HTTPS via nginx) — data encrypted in transit.

No single control is enough; the stack of them is what "secure enough to deploy" means.

---

## 17. Git branching and how a push becomes a deploy

Your flow is **`feature → PR → uat → (later) main`**. Why a dedicated `uat` branch?
Because "what's on the UAT server" needs to be a **specific, protected line of code**,
not "whatever anyone pushed". The branch *is* the deploy trigger.

- **Feature branches** isolate work in progress.
- **Pull Requests** are the review + gate (and where CI runs before merge).
- **Branch protection** on `uat` enforces "no direct pushes, PR required" — so every
  deploy went through review.
- The **merge to `uat`** is the single event CodePipeline watches. One branch, one
  environment, one trigger — easy to reason about.

Alternatives you'll hear about: **trunk-based development** (everyone commits to `main`
behind feature flags, deploy from `main`) and **GitFlow** (heavier, with release/
hotfix branches). FindITQ's env-branch model (`uat`, later prod) is a common, simple
middle ground. The important property is the same everywhere: **a deploy corresponds to
an identifiable, reviewed commit**, which ties straight back to immutable image tags
(§4) and rollback (§10).

---

## 18. Glossary

- **Image / container** — the frozen app / a running instance of it.
- **Layer** — a cached filesystem diff that makes up an image.
- **Multi-stage build** — build in a fat image, ship from a thin one.
- **Registry / repository / tag / digest** — where images live / one image's history /
  a label / the content-hash identity.
- **CI / CD** — auto build+test / auto ship.
- **CodePipeline / CodeBuild / ECR / SSM** — orchestrator / build worker / registry /
  keyless remote command runner.
- **IAM role / instance profile** — assumable permissions / a role attached to EC2.
- **Least privilege** — grant the minimum permissions needed.
- **Recreate / rolling / blue-green / canary** — deployment strategies from simplest to
  safest.
- **Liveness / readiness** — "is it alive?" / "is it ready for traffic?".
- **Rollback** — redeploy the last known-good immutable image.
- **Additive migration** — schema change that only adds, so rollback stays safe.
- **12-Factor config** — config (incl. secrets) lives in the environment, not code.
- **Bridge / host network** — Docker's default per-container net / sharing the host's.
- **Reverse proxy** — nginx in front, routing + TLS + traffic switching.
- **Service discovery** — how services find each other (here: `*_SERVICE_URL` env vars).
- **Database-per-service** — each service owns its schema; others use its API.
- **Stateless / stateful** — no in-memory state to lose / holds state (e.g. WebSockets).
- **Observability** — logs + metrics + health that tell you what's happening.

---

You've now got both the *how* (GUIDE.md) and the *why* (this file). Re-read a section
whenever a real-FindITQ decision feels arbitrary — chances are it's one of these
principles applied at larger scale.
