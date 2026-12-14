# Deployment

How to run oagent for real: the Compose stack, the database roles and checking a release. Every
config key and its default: [`.env.reference`](../.env.reference) and
[`config.reference.yml`](../config.reference.yml).

## Compose stack

`compose.yaml` runs the self-hosted install from the [README quick start](../README.md#quick-start).

| Service    | Image                                | Role                                                                        |
| ---------- | ------------------------------------ | --------------------------------------------------------------------------- |
| `oagent`   | `ghcr.io/altalune-id/oagent`         | the app, `mode: selfhosted`, `env: production`; the only published port     |
| `runtime`  | `ghcr.io/altalune-id/oagent-runtime` | runs agent turns; reachable only from `oagent`, with `OAGENT_RUNTIME_TOKEN` |
| `postgres` | `pgvector/pgvector`                  | the database, with the `postgres` volume                                    |

Both oagent images use `OAGENT_VERSION`, so the app and the runtime always run the same release.

- **Database roles.** On its first start Postgres runs `db/initdb.sh`, which runs
  `db/provision.sh` (from `oagent-db.tar.gz`) and creates `oagent_owner`, `oagent_migrator` and
  `oagent_service` with the passwords in `.env`. The app connects as `oagent_service` and migrates
  as `oagent_migrator`, never as the superuser. The scripts run only on an empty volume. To change
  `DB_MIGRATOR_PASSWORD` or `DB_SERVICE_PASSWORD` later, edit `.env`, run `docker compose up -d`,
  then `docker compose exec postgres bash /docker-entrypoint-initdb.d/initdb.sh` and
  `docker compose restart oagent`.
- **First owner.** `OAGENT_AUTH_GENESIS_EMAIL` and `OAGENT_AUTH_GENESIS_PASSWORD` install the first
  owner on the first start, with no `/install` page. Later starts leave the owner alone.
- **Mail.** `env: production` refuses the console mail driver, so the stack needs SMTP or Resend.
- **Left out.** The queue (NATS) is off, so agent turns run inside the `oagent` process; rate
  limits are kept in memory, not Redis. Both are enough for one instance. Running several `oagent`
  instances needs the queue and Redis: see [Queue (NATS)](../README.md#queue-nats).
- **Backups.** Back up the `postgres` volume and `.env`. Without `.env`, the stored secrets cannot
  be read.

## Verify a release

Each release has `checksums.txt` with a cosign bundle, SBOMs, a build provenance attestation and
signed images:

```bash
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity 'https://github.com/altalune-id/oagent/.github/workflows/release.yml@refs/tags/v0.1.0' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
sha256sum --check --ignore-missing checksums.txt
gh attestation verify oagent_0.1.0_linux_amd64.tar.gz -R altalune-id/oagent
for image in oagent oagent-runtime; do
  cosign verify "ghcr.io/altalune-id/$image:0.1.0" \
    --certificate-identity 'https://github.com/altalune-id/oagent/.github/workflows/release.yml@refs/tags/v0.1.0' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com
done
```
