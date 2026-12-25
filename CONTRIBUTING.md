# Contributing

Read [AGENTS.md](AGENTS.md) first: the rules and the gates every change follows.

## Dev setup

Requirements:

- Go 1.26.12
- Node 24.15 or newer
- pnpm 10 (`corepack enable` picks the version pinned in `package.json`)
- Docker, for local dependencies and the integration tests

Steps:

1. Clone the repo and install the JavaScript dependencies. This also installs the git hooks.

   ```sh
   git clone https://github.com/altalune-id/oagent.git && cd oagent
   corepack enable
   pnpm install
   ```

2. Turn on signed commits and the commit template. Pushes with unsigned commits are refused (see
   [.husky/README.md](.husky/README.md)).

   ```sh
   git config commit.gpgsign true
   git config commit.template .gitmessage.txt
   ```

3. Start Postgres, Redis, NATS and Mailpit.

   ```sh
   docker compose -f compose.dev.yaml up -d
   ```

   To start over with an empty database: `docker compose -f compose.dev.yaml rm -sf postgres && docker volume rm oagent-dev_postgres`,
   then `docker compose -f compose.dev.yaml up -d` provisions the roles again on first start.

4. Create your config. The example DSNs log in as the roles the dev Postgres creates on its first
   start (`oagent_service` for the app, `oagent_migrator` as `oagent_owner` for migrations; see
   [Postgres roles](docs/deployment.md#postgres-roles)); the app refuses to start as a superuser
   or the schema owner. Generate the two secrets with `openssl rand -hex 32`.

   ```sh
   cp config.example.yml config.yml
   ```

   Every key can also be set from the environment: see `.env.example` and the full list in
   `config.reference.yml`.

5. Build the embedded UI (console, MCP views, sign-in page assets; the console and sign-in assets
   also get brotli and gzip copies), then run the server.

   ```sh
   make ui
   make run
   ```

6. Open the one-time install link printed in the log, create the first owner account, and you land
   in the console at `http://localhost:5150/console/`.

The dev NATS runs with the accounts in `docker/nats/nats-server.conf` (`OAGENT` and `OTHER`, dev
passwords of 16 characters or more). To use the queue from the host: `OAGENT_QUEUE_ENABLED=true`,
`OAGENT_NATS_URL=nats://localhost:4222`, `OAGENT_NATS_USER=oagent` and
`OAGENT_NATS_PASSWORD=oagent-dev-nats-password` (the compose default). See
[Queue (NATS)](docs/deployment.md#queue-nats).

To run the whole stack in containers: `docker compose -f compose.dev.yaml --profile app up -d --build`.
To build the image alone: `docker build -t oagent .`. It runs `serve` by default; pass any other
command after the image name, for example `docker run --rm oagent version`.

### Everyday commands

| Command                      | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `make check`                 | vet, every linter, unit tests                                        |
| `make cover`                 | unit + integration tests; fails when a package is under 85% coverage |
| `make ui-test`               | UI tests                                                             |
| `make generate`              | regenerate protos, MCP tools, scopes, error codes and templ views    |
| `make fmt` / `pnpm lint:fix` | format Go / fix JS, TS, Vue, JSON, Markdown and CSS                  |
| `make help`                  | every target                                                         |

## Releasing

Two workflows publish:

- `.github/workflows/dev.yml`: every push to `main` builds the images and pushes `oagent:edge` and
  `oagent-runtime:edge` to GHCR.
- `.github/workflows/release.yml`: a `v*.*.*` tag runs GoReleaser. It builds the console (`make ui`),
  linux and darwin binaries for amd64 and arm64, tar.gz archives, `checksums.txt` with a cosign
  bundle, SBOMs and a provenance attestation. It builds two images, `oagent` from the binaries
  (`Dockerfile.release`) and `oagent-runtime` from `apps/runtime/Dockerfile`, pushes `:<version>`,
  `:<major>.<minor>` and `:latest` for each, and signs them. It attaches the Compose install files:
  `compose.yaml`, `compose.env.example` with `OAGENT_VERSION` pinned to the release's minor line
  (the exact version for a prerelease), `oagent-db.tar.gz` (`scripts/db`, which the Compose
  Postgres runs on first start) and `docs/install-with-ai.md`.

CI runs `goreleaser check` and a snapshot release on every PR, and the `compose-quickstart` job:
it builds both images and runs `scripts/verify-compose-quickstart.sh`, the README quick start, until
`/healthz` answers and the first owner is installed. To run it locally, build the images first:

```bash
docker build -t ghcr.io/altalune-id/oagent:quickstart .
docker build -f apps/runtime/Dockerfile -t ghcr.io/altalune-id/oagent-runtime:quickstart .
QUICKSTART_PORT=5150 scripts/verify-compose-quickstart.sh quickstart
```

Releases come from release-please (`.github/workflows/release-please.yml`,
`release-please-config.json`, `.release-please-manifest.json`):

1. Every push to `main` or a `release/*` branch updates one release PR, "chore(<branch>): release
   X.Y.Z". It holds the next version from the Conventional Commits since the last release (`fix`
   gives a patch; `feat` and breaking changes give a minor before 1.0), the `CHANGELOG.md` entry,
   and the bumps of `version/VERSION` and `apps/runtime/package.json`.
2. Merging that PR releases. release-please, as the `altalune-release` GitHub App, creates the tag
   `vX.Y.Z` and a draft release with the changelog.
3. The tag runs `release.yml`. GoReleaser fills the draft and publishes it.

Before merging a release PR:

```bash
go mod tidy -diff && make check && make cover
make vulncheck
```

To force a version, put `Release-As: X.Y.Z` in a commit body on the target branch. A hand-pushed
`vX.Y.Z` tag still releases, without the release PR's changelog. To build an existing tag again, run
`release.yml` by hand with its `tag` input.

Only the newest release line moves `:latest`, marks the GitHub release as latest, and deploys. A
fix for an older line goes to a `release/X.Y` branch cut from its last tag; release-please opens
that branch's own release PR.

Prereleases (`v0.2.0-rc.1`) are marked by `prerelease: auto` and get no `:latest` or
`:<major>.<minor>` tag. Never re-tag or delete a published version. Ship a fix in a new version.

### Deploy

After a release of the newest line (not a prerelease), the `deploy` job in `release.yml` points both
services at `:<version>`: the runtime first, then the app. A runtime must accept a contract version
before Go sends it (see [runtime-contract](docs/howto/runtime-contract.md)). It waits until each
deployment succeeds, for up to 15 minutes on Railway. The job runs in the
GitHub environment `prod` and does nothing until that environment sets `DEPLOY_TARGET`.
`scripts/deploy/deploy.sh <service> <image:tag>` runs the matching adapter, so it also works by hand.

| `DEPLOY_TARGET` | Environment variables                                                                    | Environment secrets |
| --------------- | ---------------------------------------------------------------------------------------- | ------------------- |
| `railway`       | `DEPLOY_SERVICE` (default `oagent`), `DEPLOY_RUNTIME_SERVICE` (default `oagent-runtime`) | `RAILWAY_TOKEN`     |
| `ecs`           | `AWS_ROLE_ARN`, `AWS_REGION`, `ECS_CLUSTER`, `DEPLOY_SERVICE`, `DEPLOY_RUNTIME_SERVICE`  | none                |

`RAILWAY_TOKEN` is a Railway project token for the target project and environment. The ECS role
trusts GitHub OIDC for this repository and may describe and update the services and register task
definitions. The deploy changes only the image: variables and secrets stay with the platform.

After the app deploy, and only when `SCRIPTS_S3_BUCKET` is set too, the job uploads the widget's
`loader.js` and `inline.<hash>.js` to `oagent/widget/v1/` in an S3-compatible bucket, then checks
both public addresses (`scripts/deploy/widget-scripts.sh`).

| Variables                                                      | Secrets                                                                           |
| -------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| `SCRIPTS_S3_BUCKET`, `SCRIPTS_S3_REGION`, `SCRIPTS_PUBLIC_URL` | `SCRIPTS_S3_ENDPOINT`, `SCRIPTS_S3_ACCESS_KEY_ID`, `SCRIPTS_S3_SECRET_ACCESS_KEY` |

If the upload fails, use "Re-run failed jobs" on the workflow run, within 7 days. Do not start the
workflow again for the same tag: it would rebuild a published release.

### Owner setup

1. Install the `altalune-release` GitHub App on this repository.
2. Give the repository access to the organization variable `RELEASE_APP_ID` and the organization
   secret `RELEASE_APP_PRIVATE_KEY`.
3. Add the `release-tags` ruleset, with bypass for Repository admin and the App
   (id 6056024).
4. Create the `prod` environment with the variable `DEPLOY_TARGET` and the secret `RAILWAY_TOKEN`.
   Set `DEPLOY_SERVICE` and `DEPLOY_RUNTIME_SERVICE` when the service names differ from `oagent` and
   `oagent-runtime`.
5. To serve the widget script from a public bucket, set the variables and secrets listed under
   [Deploy](#deploy). `SCRIPTS_PUBLIC_URL` is the bucket's public address, such as
   `https://scripts.example.com`. The bucket must allow `GET` from any origin (CORS).
