#!/usr/bin/env bash
# ec2-setup.sh — run ONCE on a fresh Amazon Linux 2023 EC2 instance to prepare it
# as the UAT host. Matches section 7 ("EC2 Setup Requirements") of your plan.
set -euo pipefail

echo "== Installing Docker =="
sudo dnf install -y docker
sudo systemctl enable --now docker
sudo usermod -aG docker ec2-user

echo "== Installing AWS CLI (usually preinstalled on AL2023) =="
command -v aws >/dev/null || sudo dnf install -y awscli

echo "== SSM Agent (preinstalled on AL2023; ensure it's running) =="
sudo systemctl enable --now amazon-ssm-agent || true

echo "== Creating directory structure =="
sudo mkdir -p /opt/mini-findiq/env /opt/mini-findiq/state
sudo chown -R root:root /opt/mini-findiq

echo "== Done =="
echo "Next: copy deploy.sh to /opt/mini-findiq/deploy.sh and create the env files"
echo "in /opt/mini-findiq/env/ (auth-service.env, chatbot-service.env, frontend.env)."
