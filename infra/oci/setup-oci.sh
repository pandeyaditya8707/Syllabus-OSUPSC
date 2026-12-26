#!/usr/bin/env bash
set -euo pipefail

# SyllabusOS Oracle Cloud (OCI) Always Free ARM Ubuntu Bootstrap Script
# Run inside the cloned repo on your OCI Ubuntu VM:
#   chmod +x infra/oci/setup-oci.sh && ./infra/oci/setup-oci.sh

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
OCI_DIR="${REPO_ROOT}/infra/oci"
cd "${OCI_DIR}"

echo "==> 1. Installing Docker & Compose plugin (if missing)..."
if ! command -v docker >/dev/null 2>&1; then
  sudo apt-get update -y
  sudo apt-get install -y ca-certificates curl gnupg iptables-persistent openssl
  curl -fsSL https://get.docker.com | sudo sh
  sudo usermod -aG docker "$USER" || true
fi

echo "==> 2. Opening TCP 80 and 443 in OS firewall (OCI Ubuntu blocks them by default)..."
if command -v iptables >/dev/null 2>&1; then
  sudo iptables -C INPUT -p tcp --dport 80 -j ACCEPT 2>/dev/null || sudo iptables -I INPUT 6 -m state --state NEW -p tcp --dport 80 -j ACCEPT
  sudo iptables -C INPUT -p tcp --dport 443 -j ACCEPT 2>/dev/null || sudo iptables -I INPUT 6 -m state --state NEW -p tcp --dport 443 -j ACCEPT
  if command -v netfilter-persistent >/dev/null 2>&1; then
    sudo netfilter-persistent save || true
  fi
fi

echo "==> 3. Preparing infra/oci/.env..."
if [ ! -f ".env" ]; then
  PUB_IP="$(curl -fsSL https://api.ipify.org || echo "127.0.0.1")"
  JWT_VAL="$(openssl rand -hex 32)"
  cat > .env <<EOF
SITE_ADDRESS=:80
PUBLIC_URL=http://${PUB_IP}
JWT_SECRET=${JWT_VAL}
AI_ENABLED=true
OLLAMA_BASE_URL=http://ollama:11434
OLLAMA_API_KEY=
OLLAMA_MODEL=gemma3:4b
OLLAMA_TIMEOUT_SECONDS=120
OLLAMA_NUM_GPU=0
AI_EVAL_INTERVAL_MINUTES=15
EOF
  echo "Created infra/oci/.env with PUBLIC_URL=http://${PUB_IP} and generated JWT_SECRET."
else
  echo "Using existing infra/oci/.env"
fi

echo "==> 4. Building & starting SyllabusOS stack (Caddy + Frontend + Backend + Ollama)..."
sudo docker compose -f docker-compose.oci.yml --env-file .env up -d --build

echo "==> 5. Installing daily online SQLite backup cron (03:00 UTC)..."
CRON_CMD="0 3 * * * docker compose -f ${OCI_DIR}/docker-compose.oci.yml exec -T backend /app/server --backup /var/data/backups/syllabusos_\$(date +\\%Y\\%m\\%d).db >> /var/log/syllabusos-backup.log 2>&1"
(sudo crontab -l 2>/dev/null | grep -v "syllabusos_" || true; echo "${CRON_CMD}") | sudo crontab -

PUB_URL="$(grep '^PUBLIC_URL=' .env | cut -d= -f2-)"
echo ""
echo "SyllabusOS deployed!"
echo "  App URL:      ${PUB_URL}"
echo "  Health check: ${PUB_URL}/health"
echo "  Ready check:  ${PUB_URL}/ready"
echo "  Note: First model pull (gemma3:4b) runs in the 'ollama-pull' container."
echo "        Watch progress: sudo docker compose -f infra/oci/docker-compose.oci.yml logs -f ollama-pull"
