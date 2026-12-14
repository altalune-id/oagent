#!/usr/bin/env bash
# Runs the README quick start against local image tags and asserts oagent turns healthy with its first owner installed.
set -euo pipefail

tag="${1:?usage: verify-compose-quickstart.sh <tag already built as ghcr.io/altalune-id/oagent:<tag> and oagent-runtime:<tag>>}"
port="${QUICKSTART_PORT:-5150}"
root="$(cd "$(dirname -- "$0")/.." && pwd)"
dir="$(mktemp -d -t oagent-quickstart.XXXXXX)"
cd "$dir"

compose() { docker compose -p oagent-quickstart "$@"; }
cleanup() {
    compose down -v --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$dir"
}
trap cleanup EXIT

cp "$root/compose.yaml" compose.yaml
tar -czf - -C "$root/scripts" db | tar -xzf -
cp "$root/compose.env.example" .env
{
    echo "OAGENT_HTTP_STATE_SECRET=$(openssl rand -hex 32)"
    echo "OAGENT_SECRETS_ENCRYPTION_KEY=$(openssl rand -hex 32)"
    echo "OAGENT_RUNTIME_TOKEN=$(openssl rand -hex 32)"
    echo "POSTGRES_PASSWORD=$(openssl rand -hex 32)"
    echo "DB_MIGRATOR_PASSWORD=$(openssl rand -hex 32)"
    echo "DB_SERVICE_PASSWORD=$(openssl rand -hex 32)"
} >> .env
perl -pi -e "
    s/^OAGENT_VERSION=.*/OAGENT_VERSION=${tag}/;
    s/^OAGENT_PORT=.*/OAGENT_PORT=127.0.0.1:${port}/;
    s/^OAGENT_AUTH_GENESIS_PASSWORD=\$/OAGENT_AUTH_GENESIS_PASSWORD=quick-start-owner-check/;
    s/^OAGENT_MAIL_FROM=\$/OAGENT_MAIL_FROM=oagent <noreply\@example.com>/;
    s/^OAGENT_MAIL_SMTP_HOST=\$/OAGENT_MAIL_SMTP_HOST=smtp.example.com/;
" .env

fail() {
    compose ps
    compose logs --tail=80
    exit 1
}
compose up -d --pull missing --wait --wait-timeout 300 || fail
for _ in $(seq 60); do
    curl -fsS "http://127.0.0.1:${port}/healthz" >/dev/null 2>&1 && break
    sleep 2
done
curl -fsS "http://127.0.0.1:${port}/healthz" || fail
echo
compose logs oagent | grep -q 'installed the first owner from auth.genesis' || fail
echo "quick start OK"
