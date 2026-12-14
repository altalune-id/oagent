<div align="center">

<img src="internal/web/static/oagent-mark.svg" width="72" alt="OAgent logo">

# OAgent

[![CI](https://github.com/altalune-id/oagent/actions/workflows/ci.yml/badge.svg)](https://github.com/altalune-id/oagent/actions/workflows/ci.yml)
[![CodeQL](https://github.com/altalune-id/oagent/actions/workflows/codeql.yml/badge.svg)](https://github.com/altalune-id/oagent/actions/workflows/codeql.yml)
[![Release](https://img.shields.io/github/v/release/altalune-id/oagent?sort=semver)](https://github.com/altalune-id/oagent/releases/latest)
[![Image](https://img.shields.io/badge/image-ghcr.io%2Faltalune--id%2Foagent-2496ED?logo=docker&logoColor=white)](https://github.com/altalune-id/oagent/pkgs/container/oagent)
[![Go](https://img.shields.io/github/go-mod/go-version/altalune-id/oagent)](go.mod)
[![License](https://img.shields.io/github/license/altalune-id/oagent)](LICENSE)

Build an AI support agent in plain words, teach it your website and files, and publish it to
WhatsApp. Approvals and spend caps built in.

[Website](https://altalune.id/oagent) · [Releases](https://github.com/altalune-id/oagent/releases) · [Docs](docs/README.md)

</div>

## Features

- **Agents in plain words**: write instructions, try a draft in the console, then publish a
  version.
- **Knowledge**: the agent searches your website and uploaded files before it answers.
- **Approvals and cost caps**: actions you mark wait for a person's yes, and each run stops at
  its cost limit.
- **WhatsApp**: link a number through [GOpenWA](https://github.com/altalune-id/openwa).
- **Your model**: bring your own key for Anthropic or any OpenAI-compatible provider.
- **Tools and memory**: web search, MCP servers you connect, and memory of each customer.
- **Orgs and projects**: members, roles, API keys and signed webhooks.
- **API, MCP and CLI**: a Connect RPC API, a data-plane API that streams agent turns, an MCP
  server and the `oagent` CLI.

## Quick start

Needs Docker with Compose v2, `openssl`, and an SMTP server or a Resend API key for outgoing
mail.

```bash
mkdir -p oagent && cd oagent
base=https://github.com/altalune-id/oagent/releases/latest/download
curl -fsSLO "$base/compose.yaml"
curl -fsSL "$base/oagent-db.tar.gz" | tar -xzf -
test -e .env || {
  curl -fsSL -o .env "$base/compose.env.example"
  for key in OAGENT_HTTP_STATE_SECRET OAGENT_SECRETS_ENCRYPTION_KEY OAGENT_RUNTIME_TOKEN \
    POSTGRES_PASSWORD DB_MIGRATOR_PASSWORD DB_SERVICE_PASSWORD; do
    echo "$key=$(openssl rand -hex 32)" >> .env
  done
}
```

Open `.env`, set `OAGENT_AUTH_GENESIS_EMAIL` and `OAGENT_AUTH_GENESIS_PASSWORD` (at least 12
characters), and fill the `OAGENT_MAIL_*` lines. Then start it:

```bash
docker compose up -d
```

The first start creates the database roles and the owner from `.env`. Sign in at
<http://localhost:5150/console/> with that email and password, then add a model provider and your
first agent.

Keep `.env` safe, and never change the encryption key or the database passwords in it except as
[deployment](docs/deployment.md#compose-stack) describes. OAgent listens on localhost only; to
reach it from other machines, put an HTTPS reverse proxy in front and set `OAGENT_HTTP_BASE_URL`.

### Set up with an AI agent

Paste this into Claude Code, Codex, Cursor or another coding agent:

```text
Set up OAgent on this machine with Docker Compose.
Fetch and follow https://github.com/altalune-id/oagent/releases/latest/download/install-with-ai.md
Ask me before installing software, changing ports or writing files outside ./oagent.
Generate the secrets locally, never print them, and never overwrite an existing .env.
Finish by showing `docker compose ps`, the health check result and the URL to open.
```

## Use with an AI agent (MCP)

OAgent serves its tools over the Model Context Protocol in two ways.

**HTTP, with an API key.** Set `OAGENT_MCP_ENABLED=true` in `.env`, then run
`docker compose up -d`. In the console, create an API key with the scopes the agent needs, such
as `agent:read` and `agent:write`. Keep the key in an environment variable, such as
`OAGENT_MCP_KEY`, and never on a command line: a shell expands
`--header "Authorization: Bearer $KEY"` and the agent stores the literal key in its config. In
`.mcp.json` the agent expands the variable when it connects:

```json
{
  "mcpServers": {
    "oagent": {
      "type": "http",
      "url": "http://localhost:5150/mcp",
      "headers": { "Authorization": "Bearer ${OAGENT_MCP_KEY}" }
    }
  }
}
```

Without `OAGENT_OIDC_ISSUER`, `/mcp` accepts API keys only; with it, MCP clients can also sign in
through the provider (see [deployment](docs/deployment.md#sign-in-to-mcp-with-oauth)). To use it
from another machine, put the HTTPS reverse proxy from Quick start in front, set
`OAGENT_HTTP_BASE_URL` and use its URL: a key sent over plain HTTP can be read on the wire.

**Stdio, inside the container.** No key and no `OAGENT_MCP_ENABLED` needed:

```bash
docker compose exec -T oagent /oagent mcp
```

`-T` is required: a TTY corrupts the JSON-RPC stream. Stdio acts for one org, the only one or the
one `--org-id` names, with every setup and read tool and no scope checks. It leaves out tools that
send, publish, spend model budget or return a secret. Give it only to an agent you trust like an
org admin. With the binary, run `oagent mcp` with the same environment as `serve`.

Anything the agent runs puts its output into the model's context, including any secret it prints.

## Other ways to run

**Docker image, your own Postgres.** Needs Postgres 17 or newer with pgvector 0.8 or newer. Create
the roles with `scripts/db/provision.sh` (see [deployment](docs/deployment.md#postgres-roles)),
and run the `ghcr.io/altalune-id/oagent-runtime` image beside it for agent turns:

```bash
docker run -d --name oagent -p 127.0.0.1:5150:5150 --env-file oagent.env \
  ghcr.io/altalune-id/oagent:latest
```

`oagent.env` holds the settings that [`compose.yaml`](compose.yaml) sets for the `oagent`
service: the database DSNs and migrator role, the secrets, the first owner, mail, and
`OAGENT_RUNTIME_URL` with `OAGENT_RUNTIME_TOKEN`.

**Binary.** Download the archive for your OS (Linux or macOS, amd64 or arm64) from
[Releases](https://github.com/altalune-id/oagent/releases/latest), then run `./oagent serve` with
the same settings. To check a download, see
[verify a release](docs/deployment.md#verify-a-release).

**From source.** Needs Go, Node and pnpm. Run `make ui`, then `make run`; the full steps are in
[CONTRIBUTING.md](CONTRIBUTING.md#dev-setup).

## Upgrade

Set `OAGENT_VERSION` in `.env` to `latest`, a minor line (`0.1`) or an exact release (`0.1.0`),
then:

```bash
docker compose pull && docker compose up -d
```

Migrations run on start. Back up the `postgres` volume first. Before 1.0, a release may change
config: read the [release notes](https://github.com/altalune-id/oagent/releases).

## Configuration

Add any setting to `.env`, then run `docker compose up -d` again.

| Setting                   | Keys                                                                             |
| ------------------------- | -------------------------------------------------------------------------------- |
| Image tag                 | `OAGENT_VERSION`                                                                 |
| Host address and port     | `OAGENT_PORT` (default `127.0.0.1:5150`)                                         |
| Public URL behind a proxy | `OAGENT_HTTP_BASE_URL`                                                           |
| Email over SMTP           | `OAGENT_MAIL_DRIVER=smtp`, `OAGENT_MAIL_FROM` and `OAGENT_MAIL_SMTP_*`           |
| Email over Resend         | `OAGENT_MAIL_DRIVER=resend`, `OAGENT_MAIL_FROM` and `OAGENT_MAIL_RESEND_API_KEY` |
| MCP server                | `OAGENT_MCP_ENABLED`                                                             |
| Knowledge search          | `OAGENT_KNOWLEDGE_PGVECTOR_ENABLED`                                              |
| File uploads              | `OAGENT_STORAGE_DRIVER=s3` and `OAGENT_S3_*`                                     |
| Sign-in through OIDC      | `OAGENT_OIDC_ISSUER`, `OAGENT_OIDC_CLIENT_ID`, `OAGENT_OIDC_CLIENT_SECRET`       |

Every key and its default: [`.env.reference`](.env.reference). The stack, the database roles, the
queue, OIDC and MCP OAuth: [deployment](docs/deployment.md).

## Contributing

Dev setup, tests and releases: [CONTRIBUTING.md](CONTRIBUTING.md). Rules for contributors and AI
coding agents: [AGENTS.md](AGENTS.md). Architecture and how-to recipes: [docs](docs/README.md).

## License

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).
