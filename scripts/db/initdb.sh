#!/usr/bin/env bash
# Runs once, on the compose Postgres's first start: provisions the oagent roles with the passwords the compose file passes.
set -euo pipefail

ADMIN_URL="postgresql://${POSTGRES_USER}@/?host=/var/run/postgresql" \
  DB_NAME="${POSTGRES_DB}" PREFIX=oagent SCHEMA=public \
  MIG_PW="${DB_MIGRATOR_PASSWORD:?set DB_MIGRATOR_PASSWORD}" \
  SVC_PW="${DB_SERVICE_PASSWORD:?set DB_SERVICE_PASSWORD}" \
  bash /oagent/scripts/db/provision.sh
