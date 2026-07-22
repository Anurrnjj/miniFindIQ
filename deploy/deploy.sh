#!/usr/bin/env bash
# deploy.sh — runs ON the EC2 instance. CodeBuild triggers it via SSM with the
# git sha to deploy: `sudo bash /opt/mini-findiq/deploy.sh <git-sha>`
#
# This implements Stage 3 of the CI/CD plan for each service:
#   pull new image -> stop old -> run new -> health check (retry) -> rollback on failure
#
# Rollback strategy: before deploying, we remember the currently-running sha in a
# state file. If the health check fails, we redeploy that previous sha. This is
# the "keep the last known-good image and redeploy it" approach from your plan.
set -euo pipefail

GIT_SHA="${1:?usage: deploy.sh <git-sha>}"

# ---- Configuration -----------------------------------------------------------
AWS_REGION="${AWS_REGION:-ap-south-1}"
ACCOUNT_ID="$(aws sts get-caller-identity --query Account --output text)"
ECR="${ACCOUNT_ID}.dkr.ecr.${AWS_REGION}.amazonaws.com"
BASE="/opt/mini-findiq"
ENV_DIR="$BASE/env"
STATE_DIR="$BASE/state"
mkdir -p "$STATE_DIR"

# service -> host port. The frontend also needs the two *_SERVICE_URL env vars,
# which live in its env file (frontend.env).
declare -A PORTS=(
  ["auth-service"]=8001
  ["company-service"]=8002
  ["chatbot-service"]=8010
  ["frontend"]=3000
)

# ---- Log in to ECR so `docker pull` works -----------------------------------
aws ecr get-login-password --region "$AWS_REGION" \
  | docker login --username AWS --password-stdin "$ECR"

# health_check <name> <port>: returns 0 if healthy within 5 tries (10s apart).
health_check() {
  local name="$1" port="$2"
  for attempt in $(seq 1 5); do
    if curl -fsS "http://localhost:${port}/health" >/dev/null 2>&1; then
      echo "  [$name] healthy (attempt $attempt)"
      return 0
    fi
    # The frontend has no /health route; treat a 200 on / as healthy.
    if [ "$name" = "frontend" ] && curl -fsS "http://localhost:${port}/" >/dev/null 2>&1; then
      echo "  [$name] healthy (attempt $attempt)"
      return 0
    fi
    echo "  [$name] not healthy yet (attempt $attempt/5), waiting 10s..."
    sleep 10
  done
  return 1
}

# run_container <name> <port> <sha>: (re)creates the container at a given image sha.
#
# We use --network host so that on this single UAT box every service reaches the
# others (and Postgres) over localhost:<port> — the addresses in the .env files.
# (With the default bridge network, `docker run` containers can't resolve each
#  other by name, and localhost points at the container itself, not its neighbours.
#  Host networking is the simplest correct choice for one host; a multi-host setup
#  would use a user-defined network or service discovery instead.)
run_container() {
  local name="$1" port="$2" sha="$3"
  local image="${ECR}/mini-findiq/${name}:${sha}"
  echo "  [$name] pulling $image"
  docker pull "$image"
  docker stop "$name" >/dev/null 2>&1 || true
  docker rm "$name"   >/dev/null 2>&1 || true
  docker run -d \
    --name "$name" \
    --restart unless-stopped \
    --network host \
    --env-file "${ENV_DIR}/${name}.env" \
    "$image"
}

# ---- Deploy each service -----------------------------------------------------
for name in "${!PORTS[@]}"; do
  port="${PORTS[$name]}"
  state_file="${STATE_DIR}/${name}.sha"
  previous_sha="$(cat "$state_file" 2>/dev/null || echo "")"

  echo "=== Deploying $name -> $GIT_SHA (previous: ${previous_sha:-none}) ==="
  run_container "$name" "$port" "$GIT_SHA"

  if health_check "$name" "$port"; then
    echo "$GIT_SHA" > "$state_file"     # record new known-good version
    echo "=== $name deployed OK ==="
  else
    echo "!!! $name health check FAILED — rolling back !!!"
    if [ -n "$previous_sha" ]; then
      run_container "$name" "$port" "$previous_sha"
      if health_check "$name" "$port"; then
        echo "=== $name rolled back to $previous_sha ==="
      else
        echo "XXX $name is DOWN even after rollback — manual intervention needed XXX"
        exit 1
      fi
    else
      echo "XXX No previous version to roll back to — $name is DOWN XXX"
      exit 1
    fi
  fi
done

echo "All services processed for $GIT_SHA."
