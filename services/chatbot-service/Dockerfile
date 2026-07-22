# ---- Stage 1: install dependencies into a wheel cache ----
FROM python:3.11-slim AS builder
WORKDIR /app
COPY requirements.txt .
# Build wheels so the runtime stage installs fast and needs no compilers.
RUN pip wheel --no-cache-dir --wheel-dir /wheels -r requirements.txt

# ---- Stage 2: slim runtime ----
FROM python:3.11-slim
# curl is used by the HEALTHCHECK.
RUN apt-get update && apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/*

# Non-root user, matching the real repo's security posture.
RUN useradd -m -u 10001 appuser
WORKDIR /app

COPY --from=builder /wheels /wheels
COPY requirements.txt .
RUN pip install --no-cache-dir --no-index --find-links=/wheels -r requirements.txt \
    && rm -rf /wheels

COPY . .
USER appuser

EXPOSE 8010

HEALTHCHECK --interval=15s --timeout=3s --retries=5 \
  CMD curl -fsS http://localhost:8010/health || exit 1

CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8010"]
