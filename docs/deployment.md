# Deployment

How to run oagent for real: the Compose stack, the database roles, the queue, OIDC sign-in, MCP
OAuth and checking a release. Every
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
  instances needs the queue and Redis: see [Queue (NATS)](#queue-nats).
- **Backups.** Back up the `postgres` volume and `.env`. Without `.env`, the stored secrets cannot
  be read.

## Postgres roles

Every install needs Postgres 17 or newer with pgvector 0.8 or newer. `scripts/db/provision.sh`
creates the database and three roles on any Postgres (self-hosted, RDS, Neon and others). It is
safe to re-run, and a re-run sets the passwords you pass. It also creates the `vector` extension in
`public`, which every install needs.

| Role              | Purpose                                                                                       |
| ----------------- | --------------------------------------------------------------------------------------------- |
| `oagent_owner`    | owns the schema, tables and lookup functions; `BYPASSRLS`; nobody logs in as it               |
| `oagent_migrator` | runs migrations as the owner                                                                  |
| `oagent_service`  | used by the running app; reads and writes rows only, under row-level security (`NOBYPASSRLS`) |

```sh
ADMIN_URL='postgres://admin:...@db.example.com:5432?sslmode=require' \
MIG_PW=gen SVC_PW=gen scripts/db/provision.sh
```

- Run it without the variables to be asked for each value.
- `gen` creates a password and writes it to `oagent-db-credentials.env` (mode 0600). Passwords are
  never printed.
- The script prints the matching `postgres.dsn`, `postgres.migrator.dsn`, `postgres.migrator.role`,
  `postgres.schema` and `postgres.tablePrefix` settings, then checks the roles and privileges with
  `scripts/db/verify.template.sql` and fails on drift.
- The app checks the same at boot and refuses to start when it can bypass row-level security.

## Queue (NATS)

The queue is off unless `queue.enabled` is true; `queue.driver` picks what carries it (`nats`, the
only driver). `nats.*` is only the connection, and oagent opens it only when a feature uses it.
oagent connects as user `oagent` in its own account, `OAGENT`, as on the shared Altalune NATS
([altalune-id/nats](https://github.com/altalune-id/nats)). Every app uses the same stream names, so
the account is what keeps apps apart: never share one between apps.

```sh
OAGENT_QUEUE_ENABLED=true
OAGENT_NATS_URL=nats://nats.internal:4222
OAGENT_NATS_USER=oagent
OAGENT_NATS_PASSWORD=...   # the server's OAGENT_NATS_PASSWORD, at least 16 characters
```

The credentials may also go in the URL (`nats://oagent:<password>@host:4222`). `nats.token` is for
a NATS server without accounts; set it or the user and password, not both. Deploy the server on
private networking only, with a volume at `/data` (see the shared server's README). For local NATS,
see [CONTRIBUTING.md](../CONTRIBUTING.md#dev-setup).

## Sign in through an OIDC provider

Set `oidc.issuer` to let people sign in through one OpenID Connect provider. Cloud mode requires
it, and with `auth.password.enabled: false` it is the only way in.

```sh
OAGENT_HTTP_BASE_URL=https://oagent.example.com
OAGENT_OIDC_ISSUER=https://idp.example.com          # exactly as the provider names itself, trailing "/" included
OAGENT_OIDC_CLIENT_ID=...
OAGENT_OIDC_CLIENT_SECRET=...
OAGENT_OIDC_BUTTON_LABEL="Continue with Acme ID"   # default "Continue with SSO"
OAGENT_OIDC_ACCOUNT_URL=https://idp.example.com/account/   # optional: "Your account" in the user menu
OAGENT_OIDC_INTEGRATIONS_CLIENT_ID=...              # optional: own client for Integrations connects, default the client above
OAGENT_OIDC_INTEGRATIONS_CLIENT_SECRET=...          # optional: set with the id; default the secret above
```

The integrations client is a web client with redirect URI `<http.baseURL>/integrations/oauth/callback`, the same
flow and client authentication as below, and refresh tokens on. Setting its id ends every live grant, because grants
are bound to the client that made them: disconnect each integration and channel first, then reconnect after.

At the provider, register a web client with:

- redirect URI `<http.baseURL>/oauth/callback` (`https://oagent.example.com/oauth/callback`);
- post-logout redirect URI `<http.baseURL>/login`;
- the authorization code flow with PKCE `S256` (the discovery document must list `S256`);
- client authentication `client_secret_basic`, or none for a public client without
  `oidc.clientSecret`;
- the `openid` and `email` scopes (`oidc.scopes` must include both; `profile` adds the name).

With passwords off, `/install` asks only for the first owner's email (headless:
`auth.genesis.email` alone); that person becomes the owner by signing in through the provider with
that email.

`/login` remembers the last person who signed in on the browser and offers "Continue as <email>",
plus "Use another account", which opens the provider's account picker. Set
`auth.rememberLastUser: false` (`OAGENT_AUTH_REMEMBER_LAST_USER=false`) to turn this off, for
example on shared computers.

The provider must send `email` and `email_verified` in the ID token. oagent links a person by the
provider's `sub`; a first sign-in links the existing account with the same verified email, once.
oagent trusts that email, so configure only a provider you trust to verify it. Every link stores
`oidc.issuer` (without a trailing `/`): changing the issuer locks out every linked person, whose
next sign-in is refused with `AUT007`.

## Sign in to MCP with OAuth

With `oidc.issuer` set and `mcp.enabled: true`, an MCP client given only `<http.baseURL>/mcp` signs
a person in through the same provider and calls tools as that person. API keys keep working on
`/mcp`, and in selfhosted mode `/mcp` serves API keys alone when `oidc.issuer` is unset.
`oagent mcp` (stdio) needs no sign-in: see [docs/howto/mcp-tool.md](howto/mcp-tool.md#stdio).

```sh
OAGENT_MCP_ENABLED=true
OAGENT_MCP_AUDIENCE=https://oagent.example.com/mcp   # optional; default <http.baseURL><http.basePath>/mcp
OAGENT_MCP_AUDIENCE_OVERRIDE=true                    # only when a proxy serves /mcp at another public URL
```

At the provider, register a resource server (API) with:

- identifier `mcp.audience` (`https://oagent.example.com/mcp`); the provider puts it in each
  token's `aud`, and oagent refuses a token for any other resource;
- the scopes listed in `scopes_supported` of
  `https://oagent.example.com/.well-known/oauth-protected-resource/mcp` (a scope only the console
  may hold, such as `apikey:write`, is never offered);
- JWT access tokens (RFC 9068).

Then let MCP clients sign in to it: a client that publishes a Client ID Metadata Document (CIMD),
such as Claude Code, needs no registration when the provider accepts CIMD clients; otherwise
register the client and give it its client id. The client finds everything else itself: `/mcp`
answers 401 with `WWW-Authenticate: Bearer resource_metadata="…"`, and the document names the
provider.

What a token can do:

- it acts as the person who signed in to the website through the provider at least once (matched
  by the provider's `sub`); anyone else gets 401;
- it acts in the person's only organization and its first project; someone in several
  organizations reaches nothing;
- it holds the scopes the person granted, limited by their role in that organization, and never an
  operator's;
- it can draft an invite (`member_invite`) and discard a draft, but never send one: a person sends
  it from the console;
- a tool whose scope the token was never granted answers 403 with `error="insufficient_scope"`, so
  the client asks for it; a provider or database outage answers 503 with `GEN009` and no challenge,
  so the client keeps its token.

At startup oagent logs `boot: mcp oauth on` with the audience and the document's path. When every
token gets 401, compare that audience with the resource's identifier at the provider.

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
