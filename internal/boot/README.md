# boot

`boot` is the composition root. It turns `config.Config` into a running app:
it opens the database, builds every domain service, wires the surfaces onto
them and starts the workers. No other package wires domains together.

Keep this file in step with the code. When a domain, surface or worker is
added or removed, update the diagrams and the tables below in the same commit.

## Boot order

`Boot` (`boot.go`) runs these steps in order. Any error stops the boot.

```mermaid
flowchart TD
    A[setupTelemetry] --> B["openDB: db.driver postgres opens the writer and the optional reader"]
    B --> C{db.autoMigrate?}
    C -- yes --> D[migrate]
    C -- no --> GR
    D --> GR["guardRLS: refuse a writer or reader pool that row-level security would not hold"]
    GR --> E[kernel: log, pool, tracer, meter, reporter]
    E --> NA["buildNATS: opens NATS only when a feature selects it"]
    NA --> Q["buildQueue: queue.driver picks the driver, Disabled when queue.enabled is false"]
    Q --> RD["buildRedis: opens Redis only when a feature selects it"]
    RD --> F[buildServices: every domain service, the mail queue]
    F --> M[buildMailer: mail.driver picks mailer/console, mailer/smtp or mailer/resend]
    M --> R["buildLimiters: one limiter per rate limit group, Disabled unless switched on (memory or Redis store)"]
    R --> RN["buildRun: run store, snapshot store, runtime client (only with runtime.url), run service, run-turns runner, kicker; then Declare the queue jobs"]
    RN --> G[buildAuthSecrets: state secret, setup token]
    G --> H[firstBoot: basic system org / env genesis / log install URL]
    H --> I[installRequired: is the install gate shut?]
    I --> J[build surfaces: API, data plane, console, MCP, web routes]
    J --> K[supervisor: register workers]
    K --> L[App]
```

`App.Run` starts the supervisor (`serve`). `App.RunMCP` serves the stdio allowlist
over stdio instead (`oagent mcp`, `mcp_stdio.go`), with console mail sent to stderr. `App.SetPassword` (`oagent user set-password`) and
`App.AddMember` (`oagent member add`) are operator actions, booted with the
install URL, scheduler and consumer off.
`BootRemote` (`remote.go`) is the CLI side: config, a logger and a Connect
client (`internal/apiclient`) to a running server, with no database.

## Request flow

Each surface goes through its own chain, then reaches the same domain
service. Every service writes through its own store.

```mermaid
flowchart TD
    CLI["oagent CLI"] -- Connect client --> API
    CLI -- "auth login / logout" --> WEB
    API["/api"] --> G1[InstallGate] --> C1[CrossOrigin] --> B1["BasicChallenge (basic mode)"] --> I1["RequestID, OTel, Wrap"] --> I2["authn + permission"] --> I3[tenantFromPrincipal] --> V1["validate (proto rules)"] --> DC
    WEB["web routes"] --> G2[InstallGate] --> C2[CrossOrigin] --> S2[Session] --> W2[WelcomeGate] --> DW
    CON["/console"] --> G3[InstallGate] --> S3[Session] --> W3[WelcomeGate] --> CG3["ConsoleGate: /login redirect or Basic challenge"] --> SPA[console SPA]
    SPA -. calls .-> API
    MCPH["/mcp HTTP"] --> G4[InstallGate] --> A4["mcp.Authenticate: key, provider token or Basic, no cookie"] --> T4["tool scope check"] --> V4["validate (proto rules)"] --> DC
    MCPS["oagent mcp stdio"] --> SYS["session.System(org) Principal, stdioTools() allowlist"] --> T4
    DP["/api/v1 data plane"] --> G5[InstallGate] --> L5["per-IP limit, bearer API key, per-key limit"] --> R5["agent reach + run scope (OpenAI routes name the agent in the body)"] --> RUN["run store, runner (RunHeld), Service.Cancel"]
    TRY["/console/agents/{agent}/try"] --> C6["CrossOriginProtection, Session, WelcomeGate"] --> L6["per-IP limit, signed-in person, per-person limit"] --> R6["agent reach + run scope, draft pin"] --> RUN
    LB["/healthz, /readyz"] --> HW["health web.go (no gate, session or CSRF)"] --> HS["health service.go"] --> DBH["db-health monitor"]
    HS -. "when Redis is used" .-> RDH["redis-health monitor"]
    HS -. "when NATS is used" .-> NAH["nats-health monitor"]

    DC["domain controlplane.go"] --> SVC["domain service.go"]
    DW["domain web.go"] --> SVC
    SVC --> ST["domain store.go, pg*.go"] --> PG[(Postgres)]
```

- **Public ids:** every id on a surface (Connect, MCP, CLI, console calls, `/login`'s JSON, webhook bodies and headers) is the 21-character `public_id`; UUIDs never leave the server and slugs appear only in URL paths. Each `controlplane.go` turns an incoming public id into its id once, through the `publicIDs` adapter (`publicids.go`, passed as `controlplane.Services.Refs` and to the MCP tools), and maps every outgoing id back. A malformed or UUID-shaped id is refused by the request rules (`GEN004`, `invalid_format`) before any lookup; an unknown or another org's well-formed id answers the same not-found. Members are named by the user's public id; API keys have none and are named by their hint within the org. `publicid_integration_test.go` fails if any RPC answers with a UUID.
- **Reach:** after the permission check, each `controlplane.go` checks that the caller reaches the org, project or resource (`kernel/authz.Reach*`). Out of reach answers 404.
- **MCP:** tools are generated from the same Connect services, so MCP and `/api` share one handler per RPC.
- **Data plane:** `buildDataPlane` (`dataplane.go`) mounts `internal/dataplane` at `{basePath}/api/v1/` (`ServerOpts.DataPlane`): `POST /agents/{agent}/runs` streams one turn as AG-UI SSE, `GET /agents/{agent}/runs/{run}`, `POST /agents/{agent}/runs/{run}/cancel` and `GET /agents/{agent}/threads/{thread}/messages`. A bearer API key only, never a cookie, so there is no session, CSRF or CORS layer; reach and the `run:create`/`run:read` scopes are checked in the handler. Its adapters: the key authenticator (`Services.KeyAuthn`), agent `Resolve`, a person named by their public id (`dataPlaneNames`; a key's own default actor is `key:<key id>`, never its hint, which a revoke can free for a new key), `api_user` end users (`dataPlaneEndUsers`: upsert on POST, lookup only on reads), the run store, the `run-turns` runner (`Reserve`, `RunHeld`) and `run.Service.Cancel`. Without `runtime.url` (`Services.RuntimeReady` false) a POST answers 503 `RUN003` before writing. A held stream lives only on the instance that took the POST; a disconnect never stops the turn, and a reload reads the stored messages.
- **Website widget routes:** the same handler also mounts `{basePath}/api/v1/widget/{widget}/` for a browser and `POST {basePath}/api/v1/widget-tokens` for a backend, when `Services.Widgets` is set. The widget prefix allows any origin without credentials and takes a short-lived session token, never a cookie or an API key; it is limited per client IP, per widget and per visitor in the shared limiter, always on, with the numbers in `internal/widget/defaults.go`. The token route takes a project or org API key with `widget:mint`, and has no CORS. Session tokens are signed with keys derived from `http.stateSecret`; without a usable secret every session is refused.
- **Widget pages:** `GET {basePath}/widget/` serves the embedded loader and bundle (`ServerOpts.Widget`, `internal/web/widgetui`), and `GET {basePath}/embed/{key}` the iframe page (`ServerOpts.Embed`, `buildEmbed`), both outside the session and CSRF layers; the page is mounted only with `Services.Widgets`, sends its own CSP and is limited per client IP. With `widget.embedHost` set (`ServerOpts.EmbedHost`), that host answers only `/embed/`, `/widget/` and `/api/v1/widget/`, and `/embed/` answers on no other host. `widget.scriptURL` changes no route: boot hands it to the widget service (`widgetServer`) for the console's snippets.
- **Approvals on the data plane:** `dataPlaneApprovals` (`dataplane.go`) reads a thread's pending approval and decides a `resume[]` as the caller (via `api` for a key, `console` for a member) with no kick: the POST holds the lease and streams the resumed run. A POST without `resume` on a waiting thread gets `409 APR001`.
- **Console Try it:** `buildConsoleTry` (`dataplane.go`) mounts the same handler's `TryRoutes` under `{basePath}/console` (`ServerOpts.ConsoleRoutes`): `POST /agents/{agent}/try/runs`, `POST /agents/{agent}/try/runs/{run}/cancel` and `GET /agents/{agent}/try/threads/{thread}/messages`, each behind `CrossOriginProtection`, the session and `WelcomeGate`. The signed-in person needs `run:create` (reads `run:read`) and agent reach, speaks as `person:<user public id>` on a `try` thread, and `dataPlaneDrafts` pins the draft through `agent.Service.DraftVersion`, which refuses with the publish errors before anything is written. The run core pins a `try` thread's run to that draft (`runAgents.Draft`) and sends no webhook for it; a draft refused like a publish comes back as `run.ErrDraftRefused`, an expected error, and the message waits.
- **Ingest:** `buildIngest` (`channel.go`) mounts `internal/ingest` at `{basePath}/hooks/` (`ServerOpts.Ingest`) with the `openwa` provider (`channel.NewIngest(...).Binding()`), outside the session, CSRF and install gates. Every POST first counts per client IP (`rateLimit.ingest.perIPPerMinute`, keyed on the IP only); then the connection is resolved by one `SECURITY DEFINER` lookup, and an unknown, unsecured or disabled one answers the same 401 with no write; then the signature is checked, the per-connection limit applied (`perConnectionPerMinute`, `burst`), the delivery deduplicated and the message stored in the run inbox, and the thread kicked. Its adapters: the channel service and store, the GOpenWA provider (`Services.ChannelProvider`, private hosts outside production or with `channel.allowPrivateHosts`), the enduser service, the run store (inbox) and the run kicker.
- **Request validation:** requests are validated against their proto rules (`buf.validate`, shared rules in `api/oagent/v1/rules.proto`) before handlers run, on `/api` and MCP. `Boot` builds one `controlplane.Validator` (`Services.Validator`); the `/api` interceptor runs it after authn, the permission check and the tenant, and every generated MCP tool runs it right after decoding its input. A refusal is `GEN004` with the first field in `meta` and every field in `violations` (field, reason, param), never the value. The rules check shape only; services still enforce every domain rule. Slugs (`oagent.slug`) and the new password's length repeat the domain's limits so clients see them first; the domain still checks them, plus reserved slugs, uniqueness and the rest of the password policy. A permission check that depends on the request itself (the key kind on `CreateAPIKey`, org-wide webhook events, membership of the org a request names) runs in the handler, after validation, so a caller who lacks it and sends a malformed request sees which fields are malformed (the public request shape, no data) before the 403.
- **Credentials required:** `requireCredentials` (`http.go`) makes `/api` and `/mcp` answer 401 and the console redirect to `/login?return_to=…` (local) or send a Basic challenge (basic mode) when no credential is sent. `/login`, `/login/oidc`, `/oauth/callback`, `/logout`, `/forgot-password`, `/reset-password`, `/install`, `/invite`, `/welcome`, `/terms`, `/privacy`, `/static`, `/widget`, `/embed`, `/healthz` and `/readyz` stay open, and so does the MCP resource document (`/.well-known/oauth-protected-resource<http.basePath>/mcp`, with MCP OAuth only). A request with no Principal reaches nothing (`kernel/authz`).
- **Security headers:** every response except `/mcp` gets `X-Frame-Options: DENY`, `Content-Security-Policy: frame-ancestors 'none'`, `X-Content-Type-Options: nosniff` and `Referrer-Policy: strict-origin-when-cross-origin` (`web.NewServer`, `middleware.SecurityHeaders`); a handler may override one (token pages send `no-referrer`, the API docs page its own CSP). Every server-rendered route (the pre-sign-in pages and the unknown-path fallback) also gets `Cache-Control: no-store` (`middleware.NoStore`). `/mcp` is left alone because MCP hosts frame its views. HSTS is not set by oagent: set it at the TLS edge (Cloudflare, nginx).
- **Unknown pages:** a path no server-rendered route claims gets the branded `layout.Error` not-found page with a link to the console (`ServerOpts.NotFound`, `notFoundPage` in `http.go`). Only the routes mux's own 404 is replaced, so a wrong method on a real route keeps its 405 and `Allow` header. `GET {basePath}/favicon.ico` answers 302 to `{basePath}/static/favicon.ico`.
- **Embedded assets:** the console (`/console`, `internal/web/console`) and the sign-in assets (`/static`, `internal/web/static.go`) are served from memory by `internal/web/assets`. Every file has a strong `ETag` (a hash of its bytes, computed once at startup) and `If-None-Match` answers `304`. Console files under `_nuxt/` have hashed names and get `Cache-Control: public, max-age=31536000, immutable`, except the build manifest `_nuxt/builds/latest.json` (`no-cache`); other console files get `public, max-age=3600`. A `/static` file gets `public, max-age=31536000, immutable` when its `?v=` equals its content hash (`web.StaticVersion`, which boot passes to `layout.Kit`, so every templ page links its assets with it), and `no-cache` otherwise. `index.html`, also served for every client route, is rebased once per handler (base path, `apiUrl`, `appVersion`, and `accountUrl` from `oidc.accountURL` for the user menu's account link), sent `no-cache` with the `ETag` of the rebased bytes, and gzipped in memory once. `make ui` writes `.br` and `.gz` next to each text asset (`ui/scripts/compress.mts`); a request whose `Accept-Encoding` allows it gets brotli, else gzip, with `Vary: Accept-Encoding` and an `ETag` per encoding. A `Range` request or a client without `Accept-Encoding` gets the plain file, a `.br` or `.gz` name answers 404, and a directory falls back to `index.html` (console) or 404 (`/static`).
- **Permissions:** `internal/permission` is the one table of the permissions each RPC needs (all of them; a missing or empty entry is denied). `authz.AnyAuthenticated` admits any signed-in caller; `authz.PersonOnly` admits only a signed-in person (profile, password, sign out everywhere, leave org), so a key is refused before its request is validated; `authz.StaffOnly` admits only a person signed in on the web who is staff on this request (every `AdminService` call), else `SUP004`. A scope's `holder` in `scope/scopes.json` says who may hold it at all (`scope.Holds`, checked by `authz.Admits` and `authz.Allowed` before the operator flag): left out, any credential; `person`, never an API key; `console`, only a person signed in on the web. The `/api` interceptor reads it, and every generated MCP tool takes its RPC's entry (`permission.For` in `mcp.go`). `authz.NoToken` refuses an OAuth access token whatever it was granted (account, invite send, publish, key RPCs).
- **App-only tools:** a tool marked `app_only` carries `_meta.ui.visibility: ["app"]`, so a host that honours MCP Apps offers it to the MCP view, not the model; with `mcp.appsUI` off it is not registered at all. A drafted invite is sent only through one (`member_invite_confirm`) or the console; on a host that ignores the visibility the model can call it too. A provider token never sends one: `ConfirmDraftInvite` carries `authz.NoToken`, so the `@notoken` denial refuses a token before the handler runs; a token drafts and discards, and a person sends from the console.
- **MCP scopes:** `tools/list` and `tools/call` both check every one of the tool's permissions against those the caller holds (`mcpinternal.ScopesFromContext`). No Principal holds none.
- **MCP sign-in (OAuth):** with `mcp.enabled` and `oidc.issuer`, `/mcp` also takes the provider's access tokens (`mcp.OAuth`, `Services.MCPTokens`, `auth.TokenAuthenticator` in `mcpChain`). The verifier (`kernel/tokens`, over `oauthrs`) is pinned to `mcp.audience` (default `http.baseURL + http.basePath + /mcp`; another value needs `mcp.audienceOverride`), so a token for another resource is refused; `mcp.clockSkew` (default 60s) is the leeway on its times. `auth.Service.Token` finds the person only by an existing provider link (issuer, subject); an unknown subject is the same 401. In each of the person's orgs the token holds those granted ∩ the role there ∩ what a token may hold (`holder`, `Principal.Orgs`); its default org is the first membership and that org's first project, and someone in no org reaches nothing. The gate (`tools/list`, the tool scope check) admits a permission any of those orgs grants (`authz.Admits`). `tools/call` puts the tool's permissions on `ctx` (`mcp.WithCallContext(authz.WithRequired)`), so a reach check admits an org, the default one included, only when that org's grant covers them, and a handler's `authz.Allowed(ctx, …)` reads the grant of the org it scoped to. A token is never an operator. The stdio MCP stays key-free (system). Without `oidc.issuer` (selfhosted only: cloud refuses to start without it) `/mcp` takes API keys and Basic alone and serves no RFC 9728 document. `buildMCPResource` (`mcp.go`) serves the RFC 9728 document (`web.ServerOpts.ResourceMetadata`, outside the session and CSRF gates) naming `oidc.issuer` and the tools' scopes a token may hold, and logs `boot: mcp oauth on` once with the audience, the document's path and the issuer. `mcp.Authenticate` answers a missing credential with `Bearer resource_metadata="…"`, a refused one with `error="invalid_token"`, a `tools/call` whose scope the token was never granted (and consent can grant) with 403 `error="insufficient_scope"`, and an outage with 503 `GEN009` and no challenge.
- **API sign-in (OAuth):** with `oidc.issuer`, `/api` also takes the provider's access tokens, independent of `mcp.enabled` (`Services.APITokens`, `buildAPITokens`, `auth.TokenAuthenticator` in `apiChain` after the session authenticator and before basic). The verifier is pinned to `api.audience` (default `http.baseURL + http.basePath + /api`; another value needs `api.audienceOverride`), so a token minted for `/mcp` is refused on `/api` and an `/api` token on `/mcp`; `mcp.clockSkew` is the leeway. `authz.NoToken` still refuses a token on the account, invite, publish and key RPCs. `buildAPIResource` (`http.go`) serves the RFC 9728 document at `/.well-known/oauth-protected-resource<http.basePath>/api` (`resourceDocs`, outside the session and CSRF gates) naming `oidc.issuer`, the scopes a token may hold (`apiScopes`) and `cli_client_id` when `oidc.cliClientID` is set, and logs `boot: api oauth on` once with `audience`, `metadata`, `issuer` and `cli_client` (a bool, never the id). `/api` 401 bodies carry no `WWW-Authenticate` challenge.
- **stdio:** `oagent mcp` runs as `session.System(org)`, never as "no Principal": pinned to one org (`--org-id`, else the only org), holding what an org-wide key may hold (`authz` maps the system source to `scope.HolderAny`), never an operator. It serves the `stdioTools()` allowlist and needs no `mcp.enabled`. A stored session naming the system source never loads (`session.SystemSessionError`).
- **Dev egress:** any `env` other than `production` lets model providers and MCP servers use `http://` URLs and private hosts, so never run a shared or internet-facing deploy as `development`.
- **MCP behind a same-host proxy:** the MCP SDK refuses, as DNS rebinding, a request on a loopback address whose `Host` is not loopback; `buildMCPServer` allows `http.baseURL`'s host there too (`mcp.WithAllowedHosts`, `mcpPublicHost`), so Caddy or nginx on the same host can proxy `/mcp` to `127.0.0.1` with the public `Host`. Every other public `Host` on a loopback connection still gets 403.
- **Who calls services directly:** any signed-in surface (Connect, MCP, a signed-in web page) calls the `controlplane` handlers, never a service, because the handlers hold the permission and reach checks; services check domain rules only. Only pre-sign-in pages (login, install, invite landing), operator commands that boot the `App`, and workers call services directly. `reach_integration_test.go` calls every RPC from another org, and with a key limited to another project of the same org (only `GetOrg`, `ListOrgs` and `ListProjects` answer; the list holds only what the key reaches).

## Domains and their surfaces

| Domain          | Service deps (ports)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Connect + CLI                                                                                                                                                                                                                             | MCP tools                                                                                                                                                                  | Web routes                                                                                                                                                                     |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `org`           | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | ✓                                                                                                                                                                                                                                         | ✓                                                                                                                                                                          | —                                                                                                                                                                              |
| `org/invite`    | member (actor, add from invite), user (create, by email, accept terms), org (name, slug), user (contact, public id), mail queue, webhook (`invite.created`, `member.added` to every project's subscribers, in the same transaction); auth (sign-in, sessions, the auth rate limiter) on the web side; auth claims an invite through `oidcInvites` (landing, accept, the live email-only owner seat) and lists and accepts a person's own invites through `myInvites`; install invites the first owner by email (passwords off); org (public id → id, `publicIDs`) for the API                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | ✓ (writes: people and the operator only); CLI `invite create/list/resend/revoke`                                                                                                                                                          | `member_invite` (drafts only); `member_invite_confirm` (never with a token), `member_invite_discard` (app-only)                                                            | `/invite/{token}`, `/invite`, `POST /invite/join`, `/invite/accept`, `/invite/switch` (local login only)                                                                       |
| `org/member`    | effects: sessions, apikey (personal keys), user (contact), org (name), mail queue                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | ✓ (role changes and removal: people and the operator only; leave: the signed-in person); CLI `member add` (operator, boots the `App`)                                                                                                     | `member_list`                                                                                                                                                              | —                                                                                                                                                                              |
| `org/role`      | limits (`org.custom_roles`), audit, system org (`systemOrgID`, refused in the cloud system org), member (actors: the permissions a person holds, `PermissionsIn`); member reads it back through `customRoles` for `PermissionsOf`; public ids through `publicIDs.RoleID` (`resolve_role_by_public_id`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | ✓ `RoleService` (list `member:read`; create, update, delete `role:write`, owner-only by default; people and the operator only)                                                                                                            | —                                                                                                                                                                          | —                                                                                                                                                                              |
| `project`       | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | ✓                                                                                                                                                                                                                                         | ✓                                                                                                                                                                          | —                                                                                                                                                                              |
| `agent`         | webhook (publisher, same transaction), project (org of project); user (public id of a version's publisher); modelprovider (models and prices, `grantProviders`), mcpserver (server name, `grantServers`) and both stores (share locks at publish, `grantLocker`), webtool (`grantWebSearch`: a usable search provider at publish); gone or foreign references answer AGT007                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | ✓                                                                                                                                                                                                                                         | ✓                                                                                                                                                                          | —                                                                                                                                                                              |
| `modelprovider` | sealer (API keys), agent usage (`providerUsage`, latest published versions), project (org of project); http base URLs outside production only                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | ✓                                                                                                                                                                                                                                         | `model_provider_get`, `model_provider_list`, `model_provider_delete` (no create or update: a key never travels over MCP)                                                   | —                                                                                                                                                                              |
| `webtool`       | sealer (search keys, HTTP secret values), agent (`webSearchUsers`: who searches with the provider)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `widget`        | its store (`widget.NewStore`), agent (`widgetAgents`: resolve, public id, cost limit per run of the latest published version), audit, `config.StateSecretUsable` (switching a widget on needs a signing secret that is not a published sample)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `mcpserver`     | sealer (credentials), probe client (`mcpserver.NewProbeClient`: private hosts and http only outside production), logger (probe failures, credential redacted), agent usage (`serverUsage`), project (org of project); oauthgrant (`WithGrants`: the access token of an OAuth server, asked only in `credential`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | ✓                                                                                                                                                                                                                                         | `mcp_server_get`, `mcp_server_list`, `mcp_server_delete`, `mcp_server_tools` (no create or update)                                                                         | —                                                                                                                                                                              |
| `oauthgrant`    | its own store (pending connects, grants); sealer (verifier, refresh and access tokens); member (`grantAccess`: permissions, locked and unlocked), user (`grantIdentity`: the linked IdP account); outbox (revoke jobs, in the same transaction); the `oidc.*` client (`oidc.integrationsClientID` and `oidc.integrationsClientSecret` when set, else `oidc.clientID` and `oidc.clientSecret`), `httpclient` for the issuer and the resource metadata; finisher per target kind (`integration` for `mcp_server`, `channel` for `channel_connection`), releaser per target kind (`channel` for `channel_connection`); built only with `oidc.issuer`, otherwise nil and every port keeps an untyped nil                                                                                                                                                                                                                                                                                                                                                                                                             | —                                                                                                                                                                                                                                         | —                                                                                                                                                                          | `GET /integrations/oauth/callback` (console session only; a support session is sent to `/login`)                                                                               |
| `integration`   | catalog (`integrationCatalog`: `integrations.yasaku.url`, default `https://yasaku.altalune.id/mcp`, empty without `oidc.issuer`); mcpserver (list, `ConnectCatalog`); oauthgrant (begin, find, revoke); `publicIDs` (project); user (`integrationPeople`: name of who connected)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | ✓ `IntegrationService` (`ListIntegrations` needs `mcpserver:read`, `DisconnectIntegration` `mcpserver:write` and the whole project; tokens never leave the server)                                                                        | —                                                                                                                                                                          | `POST /integrations/{catalog}/connect` (console session only; a support session is sent to `/login`)                                                                           |
| `knowledge`     | file storage (`kernel/storage`: presigned uploads, verify, sweep), modelprovider (`embeddingModels`: model, flag, input price and opened key), agent usage (`knowledgeBindings`: in use and used by), project (org of project), the pgvector retriever, the `extract` child process (the binary itself)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | ✓ `KnowledgeService`                                                                                                                                                                                                                      | `knowledge_source_list`, `knowledge_source_get`, `knowledge_source_create_url`, `knowledge_source_refresh`, `knowledge_source_delete`, `knowledge_test_search` (no upload) | —                                                                                                                                                                              |
| `channel`       | its store (connections, inbound delivery ids), sealer (signing secrets and device key), webhook (publisher, `channel.connection.*` in the same transaction), `publicIDs` (project and agent); private hosts and http for GOpenWA outside production or with `channel.allowPrivateHosts`; the API reports `webhook_url` (`<public base>/hooks/openwa/<id>`), `channel.defaultOpenwaBaseURL` and `channel.maxMessageAge`; a token connection adds oauthgrant (`WithGrants`: the access token of a signed-in connection, asked only in `deviceKey`; finisher and releaser), the GOpenWA provider as registrar (picker lists, webhook create, reuse and delete) and user (`integrationPeople`: name of who signed in)                                                                                                                                                                                                                                                                                                                                                                                                | ✓ `ChannelService` (`channel:read`, `channel:write`; `CreateTokenConnection`, `ListOpenwaOrgs`, `ListOpenwaProjects`, `ListOpenwaDevices` and `BindConnection` need `channel:write`, none is an MCP tool); CLI `channel list` only        | `channel_connection_get`, `channel_connection_list`, `channel_connection_delete` (no create, update or rotate: secrets never travel over MCP)                              | `POST /channels/{connection}/connect` (console session only; a support session is sent to `/login`; the callback is the grant service's)                                       |
| `apikey`        | project (ids), member (owner permissions: a personal key is capped by its owner's current role; an org or project key by its creator's, at member once the creator leaves, or by the admin set without `member:write`, `apikey:write` and `role:write` when it has no creator)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | ✓                                                                                                                                                                                                                                         | —                                                                                                                                                                          | —                                                                                                                                                                              |
| `webhook`       | project + org (refs), project (org of project), outbox                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | ✓ (org events `invite.created`, `member.added`: only a caller who reaches the whole org and holds `member:read` subscribes or reads their payloads)                                                                                       | ✓                                                                                                                                                                          | —                                                                                                                                                                              |
| `enduser`       | its own store (end users and their identities, one per project, kind and value); logger (identity conflicts, kinds only); key hints (`keyHints`); conversation reads from the run store (`endUserActivity`: last seen, thread count, the person's threads). Deleting a person runs its forgetters in one transaction: memory (`memory.Service.ForgetEndUser`: clear in every store of the project) and runs (`run.Service.ForgetEndUser`: owned threads deleted, group messages blanked, every touched thread's snapshot dropped through the snapshot store; refused with `RUN007` while a touched thread has a live turn). One label rule (`enduser.Name`: display name, else a masked hint, never a value) also names thread end users and speakers (`runPeople`)                                                                                                                                                                                                                                                                                                                                              | ✓ `EndUserService` (reads need `thread:read`, `DeleteEndUser` needs `enduser:write`, held by admins; whole-project reach)                                                                                                                 | `end_user_list`, `end_user_get`, `end_user_delete` (destructive)                                                                                                           | —                                                                                                                                                                              |
| `memory`        | its drivers by backend: `memory/native` (Postgres `memory_facts`, full-text recall), always built so stored facts stay erasable with `memory.native.enabled` off; stores (`memory.NewPostgresStore`); end users (`memoryEndUsers`: resolve, reach), agents (`memoryAgents`: resolve, public ids), runs (`memoryRuns`: public ids), bindings (`memoryBindings`: agents whose latest published version uses a store); agent (`grantMemory`: store usable, share lock); run (`runMemory`: extracts, recall and record dispatched by the store's backend; `runRememberers`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | ✓ `MemoryService` (`ListMemoryStores`, `GetMemoryStore`, `ListMemories` need `memory:read`; `CreateMemoryStore`, `DeleteMemoryStore`, `DeleteMemory`, `ClearMemories` need `memory:write`; members hold `memory:read`, admins `memory:*`) | `memory_store_create`, `memory_store_list`, `memory_store_get`, `memory_store_delete` (destructive), `memory_list`, `memory_delete`, `memory_clear` (destructive)          |                                                                                                                                                                                |
| `approval`      | its own store (approvals, one pending per thread, single-use decide); webhook (publisher, inside the create and decide transaction); run kicker (`approvalKicker`); public ids with thread and run ids from the run store (`approvalRefs`); labels (`approvalNames`: end-user label rule, member name, key hint)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | ✓ `ApprovalService` (reads `thread:read`, decide `approval:decide`; reach on the approval's agent; an API conversation's approval is refused, APR006)                                                                                     | `approval_list`, `approval_get`, `approval_decide` (not destructive)                                                                                                       | `oagent approval list`                                                                                                                                                         |
| `run`           | its store (threads, inbox, leases, runs, checkpoints), snapshot store (`snapshot.driver`), runtime (`runtime.*`, the HTTP driver), agent (`runAgents`: pinned, latest and draft version), modelprovider (`runProviders`: model and opened key; a transcription model's per-minute price; `runTranscriber`: one speech-to-text call per voice note through `run/transcribe`), mcpserver (`runServers`: opened credential), webtool (`runWebKeys`: opened search key and per-call price, HTTP secrets for the version's hosts), webhook (publisher, inside the settle transaction), rate limit (shared limiter, `run.maxPerMinutePerProject`); enduser (`Label`, kind plus a masked tail) for the thread viewer; approval (`runApprovals`: raise in the settle, latest for a resume, the WhatsApp word list and decision, expiry with an unresumable run, rejection by the canceller); memory (`runMemory`, `runRememberers`: recall, record and who is a person, in the agent version's memory store; a gone store or a disabled backend gives no memory); the API key prefix (`WithKeyPrefix`) the runtime masks | ✓ `ThreadService` (reads need `thread:read` or `run:read`; `CancelRun` needs `run:create` and takes the data plane's cancel path)                                                                                                         | `thread_list`, `thread_get`, `thread_messages`, `run_list`, `run_get`, `run_cancel` (not destructive)                                                                      | `/api/v1/` data plane (`internal/dataplane`)                                                                                                                                   |
| `user`          | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | CLI `user set-password` (operator, boots the `App`)                                                                                                                                                                                       | —                                                                                                                                                                          | —                                                                                                                                                                              |
| `admin`         | limits (`kernel/limits`), audit (system org, `systemOrgID`), public ids (`adminRefs`: org, user, project both ways; a project id is named by trying each org); support: sessions, auth (ends a visit), member, org, mail queue; portal: the admin definers, project, user, member (staff, owners), audit                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | ✓ `AdminService` (staff only); CLI `admin limits list/set/unset` (operator, boots the `App`, as the system actor)                                                                                                                         | —                                                                                                                                                                          | —                                                                                                                                                                              |
| `auth`          | user, member, org (create own org), project, sessions, passwords, identities (OIDC links), invites (claim one, or the email-only owner seat, through `oidcInvites`; list and accept a person's own through `myInvites`); password resets (its own store, user, sessions, mail queue); the auth rate limiter on the web side                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | whoami; `UpdateProfile`, `ChangePassword`, `SignOutEverywhere`, `SetActiveOrg`, `CreateOwnOrg`, `ListMyInvites`, `AcceptMyInvite` (people only; not MCP tools); CLI `auth login/logout/whoami` (profiles through `CLIProfiles`)           | `auth_whoami`                                                                                                                                                              | `/login`, `/logout`; `/login/oidc`, `/oauth/callback` (with `oidc.issuer`); `/forgot-password`, `/reset-password/{token}`, `/reset-password` (passwords on) (local login only) |
| `install`       | user (create, accept terms), org, member, project, invite (email-only owner, passwords off); auth (sign-in)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | —                                                                                                                                                                                                                                         | —                                                                                                                                                                          | `/install` (terms and privacy consent, `layout.Consent`) + `InstallGate`                                                                                                       |
| `legal`         | user (accept terms), auth (rotate session); its own store (document snapshots, acceptance history)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | —                                                                                                                                                                                                                                         | —                                                                                                                                                                          | `/terms`, `/privacy`, `/welcome` + `WelcomeGate` (asks again when the terms changed after the person accepted them)                                                            |
| `health`        | readiness checks (db-health monitor; redis-health and nats-health monitors when Redis or NATS is used)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | —                                                                                                                                                                                                                                         | —                                                                                                                                                                          | `/healthz`, `/readyz` (probes slot, root-anchored)                                                                                                                             |

Every domain follows the same file layout: `<domain>.go`, `errors.go`,
`ports.go`, `store.go` + `pg*.go`, `service.go`, then one file per surface
(`controlplane.go`, `cli.go`, `web.go`), with templ in `<domain>/views`.

`internal/cli` is only the CLI shell: the root command, flags, config, and the
URL, token, profile and session-file resolution. Each domain's command tree is
its `cli.go` (`NewCmd`). Domains never import `internal/cli`, `internal/boot`,
`internal/controlplane` or `internal/web` (only `internal/web/layout`); the CLI's
Connect client lives in `internal/apiclient`, which imports no domain.

## Service wiring

`buildServices` (`services.go`) builds each service once and passes it to
whoever needs it. An arrow means "depends on". Small adapters in `services.go`
(`projectIDs`, `projectOrgs`, `ownerRoles`, `refResolver`, `memberPeople`, `memberDirectory`,
`memberOrgs`, `systemOrgID`) fit one service to another domain's port; `memberPeople` and `memberOrgs`
(name and slug) serve `invite` too. The agent grant adapters in `agentgrants.go` (`grantProviders`,
`grantServers`, `grantLocker`, `providerUsage`, `serverUsage`, `grantKnowledge`, `knowledgeBindings`) join the agent domain
and the model provider, MCP server and knowledge domains both ways; `providerUsage` also names the project's embedding model. `publicIDs` (`publicids.go`) turns org, project, user,
resource (agent or webhook endpoint), model provider, MCP server and knowledge source public ids into ids and back for every
surface handler; the channel service takes it as its `Refs`, so it is built last in `buildServices`.
`buildOAuthGrants` (`oauthgrant.go`) builds the OAuth grant service after the members, users and outbox exist and before
`member.Effects`, so its adapters `grantAccess` and `grantIdentity` and the `integration` service fit it to those domains;
`wireGrants` then sets `mcpserver.WithGrants`, `role.WithGrants`, `channel.WithGrants`, the `mcp_server` and `channel_connection` finishers and the `channel_connection` releaser (`channel.NewReleaser`, which deletes a token connection's GOpenWA webhook with a fresh access token before the `oauthgrant:revoke` job revokes the refresh token), and `memberEffects` sets
`Effects.Grants`. Without `oidc.issuer` the service is nil, nothing is set, and every port keeps an untyped nil. `buildServices` gives the channel service its registrar (the GOpenWA provider) beside its store; the grants port is set only in `wireGrants`.

```mermaid
flowchart TD
    subgraph Flows["sign-in flows"]
        install
        legal
        auth
        invite
    end
    subgraph Ops
        health
    end
    subgraph Resources
        agent
        modelprovider
        webtool
        widget
        mcpserver
        oauthgrant
        integration
        knowledge
        files[(file storage)]
        channel
        webhook
        apikey
        keyAuthn["apikey.Authenticator"]
    end
    subgraph Runs
        run
        enduser
        approval
        snapshots[(snapshot store)]
    end
    subgraph Core
        org
        project
        member
        role
        user
        sessions[(session store)]
        mailqueue[(mail queue)]
    end

    install --> auth
    legal --> auth
    install --> user & org & member & project & legal & invite
    legal --> user
    invite --> member & user & org & mailqueue & webhook & legal
    invite -. web .-> auth & sessions
    auth --> user & member & org & project & sessions & mailqueue

    agent --> webhook
    agent --> project
    agent --> modelprovider & mcpserver
    modelprovider -. usage .-> agent
    mcpserver -. usage .-> agent
    mcpserver -. token .-> oauthgrant
    integration --> mcpserver & oauthgrant
    oauthgrant -. finish .-> integration
    oauthgrant -. access .-> member
    member -. revoke lost access .-> oauthgrant
    role -. revoke lost access .-> oauthgrant
    agent --> knowledge
    knowledge -. usage .-> agent
    knowledge --> files & modelprovider & project
    modelprovider -. embedding model .-> knowledge
    webhook --> project & org
    apikey --> project & member
    keyAuthn --> member
    member -. effects .-> sessions & apikey & user & org & mailqueue
    member --> role
    role -. actors .-> member
    run --> agent & modelprovider & mcpserver & enduser & webhook & knowledge & webtool
    agent --> webtool
    webtool -. used by .-> agent
    widget --> agent
    agent -. voice note caps .-> run
    channel --> webhook & project & agent
    approval --> webhook & enduser & user & apikey
    approval -. kick .-> run
    run --> approval
    channel -. prompt .-> approval
    run -. snapshot .-> snapshots
    health --> dbh[(db-health monitor)]

    org --> project
```

**Unit of work:** a use case owns its transaction; stores never begin one. `buildServices` makes one
`db.NewTransactor(k.Pool)` and hands it to every service that writes more than one row (`org`,
`project`, `agent`, `org/member`, `org/invite`, `install`, `legal`, the password resets in `auth`). A store joins the transaction on `ctx`
(`db.Read`, `db.ReadPrimary`, `db.Write`, `db.InTx`) or runs in its own; a nested `RunInTx` joins the outer one.
Every transaction starts with the tenant scope of `ctx` (`app.current_org_id` and
`app.current_user_id`, transaction-local). The Connect interceptor and MCP authentication put the principal's
org, project and user on `ctx`; a service method that takes an org id scopes to it first (`tenant.WithOrg`).
`kernel/db`'s guard tests fail if any other package begins a transaction, touches the pool handles or sets session state.

`org → project` is the after-create hook that adds the default project, in the org's unit of work:
if it fails, the org is not created. The same hook first runs `ownNewOrg` when the org has a creator (a
person's `CreateOrg` or `CreateOwnOrg`; an operator's org has none) and adds them as owner. `org.Service.Create` scopes
that unit of work to the new org and the creator.

**Limits:** `buildServices` makes one `limits.Service` (`kernel/limits`, `Services.Limits`; `limitsConfig` maps the mode
and `compliance.contactEmail`) and hands it to every service whose create a limit counts. Each check runs in the
create's unit of work: lock the subject rows (user, then org, then project), count, `Check`, insert. `org.Service.Create`
checks `user.orgs_created` (the `count_orgs_created_by` definer); staff, through `member.Service.IsStaff`
(`WithStaffLookup`), are exempt. Every membership insert in `member.Service` (`Add`, `AddExisting`, `AddFromInvite`, so
org create, invite accept and OIDC join) checks `user.orgs_joined` (the `list_memberships_of_user` definer, the system
org neither counted nor checked, staff exempt) and `org.members`; `systemOrgID` fits `org.Service.System` to
`member.SystemOrg`. Sending an invite (`invite.Service.Create`, `ConfirmDraft`; not `Resend`) checks `org.members`
against members plus pending invites to other emails. `project.Service.Create` (the org's default project included)
checks `org.projects`, and `agent.Service.Create` checks `project.agents` in the same unit of work as its save and
`agent.created` event. A refusal is `LIM001`.

**Audit:** `buildServices` makes one `audit.Writer` (`kernel/audit`, `Services.Audit`) and hands it to `member`, `invite`,
`org` and `org`'s `ListOrgActivity` handler, to `apikey` with the transactor, and to `admin` with the transactor and
`systemOrgID`. Each change and its `audit_events` row commit in one unit of work; the writer refuses a call with no unit
of work and one for another org. `member` records `member.added` (`AddExisting`, `AddFromInvite`), `member.role_changed`,
`member.removed` and `member.left`, naming the person through `memberDirectory`; `invite` records `invite.sent`
(`Create`, `ConfirmDraft`), `invite.resent` and `invite.revoked`; `apikey` records `apikey.created` and `apikey.revoked`;
`org.Service.Update` records `org.updated`; `admin` runs each limit edit in a unit of work scoped to the system org and
records `limit.set` or `limit.cleared` there (the CLI path too, as the `system` actor).
`org → member` (`orgMemberRoles`) fills each listed org's `role` for a person. An agent's save and its `agent.created`/`agent.updated` event
commit together; a failed enqueue fails the request.
`member → …` (dotted) are the effects set by `memberEffects` after every service exists
(`apikey` already depends on `member`). A removal ends the person's sessions, revokes their
personal keys in that org and queues a notice; a role change queues a notice and, when it lowers
the role, ends their sessions; leaving revokes their personal keys. All of it runs in the
membership change's transaction. Notice links start at `publicBase(cfg.HTTP)` (also used for
the install URL). A person follows their role in the orgs they belong to and holds nothing
elsewhere. No one acts on or grants more permissions than they hold, so only owners touch
owners. Basic auth and the CLI `App` keep full operator power; a person is never an operator,
and the stdio System principal is no operator.
`auth` gets `WithStaff(caps.Staff)` (on in cloud, off in selfhosted): a person holding the built-in
`owner` or `admin` role in the system org is staff (`member.IsStaff`, `Principal.Staff`), checked on every
refresh and never stored. Outside a support session staff are a normal member. `auth` also gets
`WithSupport(audit writer, publicIDs)` to record the end of a support session, and `Deps.Contact`
(`compliance.contactEmail`), named in the suspended refusal; the key authenticator gets the same contact.
**Support sessions (cloud):** `admin.Service.WithSupport` (sessions, `auth.Service` as the ender, member,
org, mail queue) opens a read-only visit to one org on the staff member's browser session: the session row
(`Principal.Support`, sealed in the payload), `support.entered` in the target org and one notice per owner
commit in one unit of work scoped to that org; an open visit to another org ends first in its own unit of
work (`support.exited`, cause `replaced`). `auth.Service.RefreshSession` (the session authenticator and the
console session middleware) applies a live visit (active org = target, first project, every read scope),
and when it expired or the person lost staff, it locks the session row (`LoadForUpdate`), writes
`support.exited` once as the stored staff user and stores the session without it. The `/api` tenant
interceptor, given the permission table, runs `@staff` calls unmarked, refuses `@authenticated` and
`@person` calls but `Whoami` with `SUP001`, and marks every other call `db.WithReadOnly`; the console
session middleware marks it too. A permission a support principal lacks answers `SUP001`.
**Admin portal (cloud):** `admin.Service.WithPlatform` reads every org and user through the
`admin_list_orgs` and `admin_list_users` definers (`admin.NewDirectory`), an org's projects and owners under its
scope (`member`), platform activity from the system org, and suspends a person (`user.Service.Suspend`, every session
ended, `user.suspended` with the reason under the system org; staff cannot be suspended). `AdminService` serves it, every
procedure `@staff`. A suspended person is refused with `AUT008` at local and OIDC sign-in, on session
refresh, on a provider token (`/mcp` answers 403, no challenge) and on their personal keys; org keys keep working.
`WithDirectory(memberDirectory{…})` lets `member add --org-id` find the user by email and the org by
its public id.
`auth.Service` also changes a person's own account for the console profile page: `ChangePassword` checks
the current password, sets the new one, ends every other session (the `/api` interceptor and the web
session middleware put the request's session id on `ctx`, `session.SIDFrom`) and queues a "your
password was changed" email, in one unit of work; `SignOutEverywhere` ends every session.
Sign-in through an OIDC provider is on when `oidc.issuer` is set: `buildOIDCProvider` (`oidcrp.go`) builds
one relying party (`Services.OIDC`, code + PKCE S256, `client_secret_basic` or a public client; it gets
`oidc.issuer` unchanged, as the provider names itself) with the
redirect URI `<http.baseURL>/oauth/callback`, and `consoleWeb` adds `/login/oidc` and `/oauth/callback`.
`auth.Service.LoginOIDC` finds the account linked to `(issuer, sub)`, else links the unlinked account
with the same verified email, once; a link is never moved, and a clash is `AUT007`. An unverified email
is `AUT005`. Selfhosted signs in only existing members, or a new person through their own invite: the
invite page's button carries the invite's public id to `/login/oidc`, and `LoginOIDC` claims it (through
the `oidcInvites` adapter over `invite.Service`) only for a verified email equal to the invite's, creating
the account and the membership in one unit of work; a sign-in for another email lands back on the invite.
Cloud (`OpenSignup`, which starts only with `oidc.issuer`) creates the account; a person with no org lands
on the console's onboarding page, which calls `CreateOwnOrg` (person only; whoami's `org_creation` says
whether this deployment allows it). A person in several orgs switches with `SetActiveOrg` (person only; an org
they do not belong to is not found): it rewrites their session row in place (`session.Store.Update`, same sid),
so the next request runs in the new org. `ListOrgs` lists every org a person belongs to, and the console's
`active-org` middleware switches before an org's pages load. Every
link is stored under the normalized `oidc.issuer` (no trailing `/`), so changing the issuer locks out every
linked person (`AUT007`). The provider must list `S256` in its discovery document and send `email` and `email_verified` in
the ID token, and email linking trusts the one configured provider. With `auth.rememberLastUser` (default on) the
callback keeps the verified email in an `oagent_last_user` cookie (90 days, unsigned, a hint only); `/login` then
offers "Continue as …" with that `login_hint`, "Use another account" sends `prompt=select_account` and clears it,
a start with no hint sends `prompt=select_account` so the provider never signs in silently to whichever session is
live, and sign-out keeps it. Off, the cookie is never set or read and an old one is cleared. Sign-out ends the local session, then
sends a person who signed in through the provider to its `end_session_endpoint` when it has one (with the
ID token as `id_token_hint` while the provider still publishes its key), back to `/login`.
Password sign-in follows `Caps.Passwords` (`auth.password.enabled`, on by default in selfhosted, off and
refused on in cloud). Off, `consoleWeb` (`http.go`) mounts no `POST /login` and no reset pages, the
login page has no password form, `inviteMethods` offers no password join (with a provider it offers
`invite.MethodOIDC`), and whoami's `passwords` is
false, so the console hides "Change password". Off, `install.Service` gets `WithoutPasswords(invites)`:
`/install` (or `auth.genesis.email` alone) creates the ownerless system org and its default project and an
owner invite marked `email_only` (`invite.InviteOwner`: no inviter, no email sent; any invite someone sends clears the mark), and `Required` stays false
while it is pending. With no invite in the sign-in, `LoginOIDC` claims that seat (`oidcInvites.OwnerSeat`)
for the first verified sign-in with its email, by a new or an existing account.
`auth.Resets` (`Services.Resets`) is password reset by email, wired only with local login and passwords on. A request
answers the same for every email and queues a link only for a person with a password and no
unused link younger than two minutes (a new link replaces older unused ones); the link
(`/reset-password/{token}`, valid one hour, stored as a SHA-256) moves the reset's public id into a
signed cookie (`session.SignedCookie`) and leaves the URL. Setting the password is one unit of
work: the link is used by a conditional UPDATE, the password is set, every session of the person
ends and a "your password was changed" email is queued. The `WelcomeGate` skips `/forgot-password`
and `/reset-password`, so a token is never copied into `/welcome?return_to=…`.
`install → auth` and `legal → auth` exist only on the web side, wired in
`http.go`. `buildLegal` builds `Services.Legal`. With local login, `firstBoot` publishes the built-in
documents: each `updated` value is a version, stored once with its text in `legal_documents`
(a stored version whose text changed stops the boot). Every acceptance (install, join,
`/welcome`) appends a `terms_acceptances` row naming both versions, in the same transaction as
`users.terms_accepted_at`. The `WelcomeGate` asks again when a person accepted before the current
versions were first published. With `compliance.termsURL` or `compliance.privacyURL` set, nothing
is snapshotted and no history is kept (a known limit); the gate then uses
`compliance.termsUpdatedAt`, which may not be in the future. The built-in pages name `compliance.contactEmail`
wherever their text holds `%CONTACT%` and drop those lines when it is unset; `mode: cloud` refuses
to boot without it while either built-in page is served.

## Postgres

`db.driver` (`postgres`, the default and only driver) is the feature: the stores, the outbox, the
mail queue and the sessions keep their tables there. `postgres.*` is the connection.

- **Config:** `postgres.dsn` (secret, required), `postgres.role` (the role the DSN must log in as;
  empty skips the check), `postgres.schema` (default `public`) and `postgres.tablePrefix` (both bootstrap: the
  stores and the templated migrations use them), the pool (`postgres.maxOpenConns`,
  `postgres.maxIdleConns`, `postgres.connMaxLifetime`, `postgres.connMaxIdleTime`), the connect
  retry (`postgres.connectTimeout` 5s, `postgres.connectBackoff` 250ms), `postgres.reader.*` (a
  replica; empty `postgres.reader.dsn` reads from the writer), `postgres.migrator.{dsn,role}` (the
  credential migrations run on; empty uses `postgres.dsn`) and `postgres.health.{interval,timeout}`
  (30s, 2s). `db.autoMigrate` (default true) migrates at start. Env: `OAGENT_POSTGRES_DSN`,
  `OAGENT_POSTGRES_MIGRATOR_DSN`, `OAGENT_DB_DRIVER`, `OAGENT_DB_AUTO_MIGRATE`, …
- **Connection:** the root package `pg` (`pg.Open`) opens a `*sql.DB`, retries the ping with backoff
  within `postgres.connectTimeout`, applies the pool, and fails with `pg.LoginRoleError` when
  `session_user` is not `postgres.role` (a `SET ROLE` does not survive a transaction-mode pooler). No error or log carries
  a password. `db.go` here maps `postgres.*` to one `pg.Config` for the writer and one for the
  reader, and builds `db.Pool{W, R}`; the reader aliases the writer when it has no DSN.
- **Migrations:** `migrate` opens `postgres.migrator.dsn` (or `postgres.dsn`) with
  `postgres.migrator.role` and runs every migration under the advisory lock
  `migrate:<postgres.tablePrefix>` (`pg.RunWithAdvisoryLock`), so concurrent instances migrate once.
- **Row-level security:** the app logs in as the service role (`scripts/db/provision.sh`). After
  migrating, `guardRLS` (`db.go`) probes the writer and a distinct reader (`pg.ProbeRLS`) and
  `db.CheckRLS` refuses to start when the login can bypass RLS (superuser, `BYPASSRLS`, schema or
  table owner, or a member of one), `row_security` is off, an org-owned table lacks `ENABLE`,
  `FORCE` or a policy that reads the scope and covers writes, any populated org-owned table shows rows
  to a scope no tenant owns (`db.ProbeLeaks`, run only when the login cannot bypass RLS), or a definer is not
  owned by the schema owner or is executable by `PUBLIC`. `db.rls.allowBypass: true` turns only the role check
  into a WARN, in development; config refuses it in production and cloud mode (`RLSBypassError`).
  Every unit of work carries the tenant scope of `ctx` (see Service wiring); cross-org reads go
  through the lookup functions in `schema/README.md`.
- **Shutdown and readiness:** the kernel closes the pool on shutdown. The `db-health` monitor
  (`pg.HealthMonitor`) pings the writer and a distinct reader once at boot, then only when `/readyz` asks and its
  last result is older than `postgres.health.interval`; while one does not answer, `/readyz` answers 503.

## Redis

oagent has one Redis connection, `redis.*`, and opens it **only when a feature selects it**. Each
feature picks its driver in its own block; today only `rateLimit.driver: redis` does (with a rate
limit group on). With the default config oagent never connects to Redis; a `redis.url` that no
feature uses is ignored with one INFO line.

- **Config:** `redis.url` (secret; `redis://[user:password@]host:port[/db]`, or `rediss://` for
  TLS), `redis.keyPrefix` (default `oagent:`), `redis.maxConnections` (10),
  `redis.minIdleConnections` (0), `redis.maxIdleTime` (5m), `redis.connectTimeout` (5s),
  `redis.readTimeout` (3s), `redis.writeTimeout` (3s). Env: `OAGENT_REDIS_URL`,
  `OAGENT_REDIS_KEY_PREFIX`, … A feature on `redis` with no `redis.url`, or a URL that is not
  `redis://` or `rediss://`, is a config error. Single-node URLs only. Needs Redis 5 or newer
  (tested on 7): the rate-limit script reads `TIME` before it writes.
- **Connection:** the root package `redis` (`redis.Open`) parses the URL, sets the pool and
  timeouts, adds tracing (`redisotel`, without command text) and pings once within
  `redis.connectTimeout`. A Redis that can't be reached fails boot with
  `redis: cannot connect to <host> (redis.url): …`; no error carries the password. `redis.go` here
  only decides whether to open it (`RedisFeatures`), maps `redis.*` to `redis.Config`, registers the
  closer and the health check; `readiness.go` adds that check to `/readyz`. Drivers take the plain go-redis `redis.UniversalClient` and their key
  prefix. Every process that boots the `App` (server, workers, operator commands) gets it here;
  remote CLI commands never touch Redis.
- **Shutdown and readiness:** the kernel closes the connection on shutdown (and a failed boot
  closes it). The `redis-health` worker pings every 5 s; while Redis does not answer, `/readyz`
  answers 503. It never stops the process.
- **Key prefix (shared Redis):** every key starts with `redis.keyPrefix` (letters, digits and
  `. _ : -`, 1-64 characters; a trailing `:` is added), then a namespace per feature (`rl:` for
  rate limits, `cache:` later). On a Redis shared by several deployments or environments, give
  each its own prefix (`oagent:prod:`, `oagent:staging:`) or its own database number in the URL
  (`redis://host:6379/2`). Never share a prefix between deployments that should not share limits.
  oagent never runs `FLUSHDB`, `KEYS` or `SCAN` over the instance.
- **Cache (later):** a cache gets its own `cache.*` block with `cache.store: memory | redis`,
  reuses this connection and puts its keys under `<prefix>cache:`.

## NATS

oagent has one NATS connection, `nats.*`, and opens it **only when a feature selects it**. Today
only the queue does (`queue.enabled: true` with `queue.driver: nats`, the default driver). With the
default config oagent never connects to NATS; a `nats.url` that no feature uses is ignored with one
INFO line.

- **Config:** `nats.url` (secret; `nats://[user:password@]host:4222`, several comma-separated, or
  `tls://`, `ws://`, `wss://`), `nats.user` and `nats.password` (secret, at least 16 characters) for
  one account, or `nats.token` (secret) for a server without accounts, not both; `nats.name` (the
  client name in NATS monitoring, default `oagent`), `nats.connectTimeout` (10s). Env:
  `OAGENT_NATS_URL`, `OAGENT_NATS_USER`, `OAGENT_NATS_PASSWORD`, … The rules apply only while a
  feature uses NATS; then a missing `nats.url` or one that is not a NATS URL is a config error.
- **Connection:** the root package `nats` (`nats.Open`) dials until `nats.connectTimeout` (backoff
  250 ms to 2 s, 2 s per dial) and reconnects forever after that. Everything it reports goes to
  the app log, never stderr: each disconnect (WARN) and reconnect (INFO), asynchronous errors such
  as a slow consumer or a permissions violation (WARN, with the subject when there is one), and
  failed reconnect attempts (the first of an outage at WARN, the rest at DEBUG until it
  reconnects). A server that can't be reached fails boot with
  `nats: cannot connect to <host> (nats.url) …`; no error or log line carries the URL's
  credentials, the token or the password. `nats.go` here only decides whether to open it
  (`NATSFeatures`), maps `nats.*` to `nats.Config`, registers the draining closer and the health
  check. Drivers take the plain `*nats.Conn`.
- **Shutdown and readiness:** the kernel drains and closes the connection on shutdown (a failed
  boot closes it); the closer drains once, and a second `Close` returns the first result. The `nats-health` worker checks the connection every 5 s; while it is not
  connected (reconnecting or closed), `/readyz` answers 503. It never stops the process.
- **Shared server:** one NATS server can serve every app, with one account per app (the
  `OAGENT` account, user `oagent`, as on `github.com/altalune-id/nats`). Accounts isolate apps,
  since every app uses the same stream names; never share an account between apps.

## Runs

`buildRun` (`run.go`) wires the agent runtime path. A deployment without `runtime.url` boots, and its messages wait pending until a runtime is configured.

- **Store:** `run.NewStore` with `run.maxConcurrentPerProject` (default 4, checked under a per-project advisory lock in `Claim`).
- **Snapshots:** `snapshot.driver: postgres` (`run/snapshotstore`). `Settle` and the snapshot `Save` commit in one transaction.
- **Runtime:** `runtime.driver: http` (`internal/kernel/runtime/http`) at `runtime.url` with the bearer `runtime.token`. `wireProvider` (`run.go`) maps a provider's kind to the runtime's `Provider` field (OpenAI-compatible leaves it empty, Anthropic sends `anthropic`).
- **Service:** the adapters `runAgents`, `runProviders` and `runServers`, the webhook publisher, `run.turnTimeout` and `run.maxAttempts`, and the rate cap (`run.maxPerMinutePerProject`). The rate cap is always counted: in the configured rate limit store when a group is on, else in an in-process memory store with its `ratelimit.janitor`.
- **No runtime:** with `runtime.url` empty, boot logs a warning; a kicked thread is released before any run starts, its messages stay pending (a Warn per thread at most every 10 minutes), and they run once a runtime is configured. `/readyz` stays ready.
- **Runner:** the `run-turns` worker, with `run.maxConcurrentPerInstance`, `run.leaseTTL`, `run.heartbeat`, `run.drainTimeout` and `run.turnTimeout`. The HTTP worker waits `http.shutdownGrace` (default 30 s, refused unless above `run.drainTimeout`) for open requests on shutdown, so a live data-plane stream ends with its drained turn.
- **Cancel:** `Service.Cancel` saves the thread's cancel flag, stops the turn when this instance runs it, and emits `run.cancel` for the others. It works with the queue off. The runner's heartbeat reads the flag as the fallback for a lost broadcast.
- **Kicker:** submits the `run.turn` job when `queue.enabled`, else hands the kick straight to the local runner.
- **Channels:** the store skips channel messages older than `channel.maxMessageAge` (default 30 m). The service names group speakers through the enduser service (`endUserNames`) and fills photos, voice note audio and read receipts through `channel.Media`. `runTranscriber` turns a voice note into text at run start for an agent version with a transcription model; its endpoint may be a private host under the same rule as embeddings (`knowledge.allowPrivateHosts` in production). The runner holds a channel thread for its connection's quiet window (`WithWindows`, the run store) and sends a settled run's reply right after the settle (`WithReplies`, `Services.ChannelReplier`).
- **Jobs:** `run-sweep`, `run-reconcile` and `approval-expire` (expires pending approvals past their expiry on the database clock and kicks the thread, so the run resumes with the expiry reject), per tenant, every `run.sweepEvery`; `ingest-prune` (per tenant, hourly: delivery ids older than 48 h); `thread-prune` (per tenant, daily at 03:00 UTC: in batches, `openai` and anonymous widget threads idle for 30 days unless a lease is live, then anonymous end users more than a day old with no thread, then a visitor revocation once no end user of that hash is left). The `channel-reply` worker (per tenant, each org under a 15 s limit) sends due replies the runner's send missed: at start (which covers replies a crash left), at the earliest retry it knows of, and every `channel.replyIdlePoll` (at least 15 s); it gives up 10 minutes after the run ends.

## Queue

`queue.enabled` (default false) turns the job queue on and `queue.driver` picks what carries it.
`Kernel.Queue` is the driver-agnostic `queue.Queue` (`internal/kernel/queue`: jobs, broadcasts,
handlers, listeners, `Declare`, `Submit`, `Emit`, `Consumer`, `Listener`); it imports no driver.
`buildQueue` (`queue.go`) picks the driver:

- **off:** `queue.Disabled`: Submit and Emit do nothing, and no consumer or listener runs.
- **`nats`** (the only driver): `internal/kernel/queue/nats` on the shared NATS connection. It
  creates the streams `WORK`, `DLQ` and `BROADCAST` (subjects `jobs.>`, `dlq.jobs.>`,
  `broadcast.>`) and one durable consumer per job. The names are the same in every Altalune app;
  the NATS account keeps apps apart.

Jobs: `run.turn` (v1), declared in `Boot` from `queueJobs` (`consumers.go`) and handled by the `run-turns` runner's `Handler`. The handler only hands the kick to the runner and acks.

Broadcasts: `run.cancel` (v1), declared in `Boot` from `queueBroadcasts` and heard by the run service's `Listeners` (`consumers.go`). It carries the org and run ids only. An instance acts only when it runs that turn: it re-reads the run and its cancel flag under that org, and stops the turn when the flag is set.

A new driver is one more `case` in `buildQueue` and one more package under `internal/kernel/queue/`.
`Boot` builds the consumer (`k.Queue.Consumer`) unless the consumer is off, and the broadcast
listener (`k.Queue.Listener`, which starts at the stream's next message) whenever the queue is on.

## Rate limits

oagent's own rate limiter has one switch per group, and all groups share one store. The groups are
`auth` (`rateLimit.auth.enabled`), **on by default** with the `memory` driver, so a default deploy limits the
sign-in, password reset and invite forms, `dataPlane` (`rateLimit.dataPlane.enabled`, also **on by default**), `ingest` (`rateLimit.ingest.enabled`, also **on by default**: `/hooks` deliveries per client IP and per channel connection) and `api` (`rateLimit.api.enabled`, also **on by default**: `/api` and `/mcp` credentials per client IP and calls per principal). A deployment that limits at the edge (a CDN, nginx, an API gateway)
may turn it off. Behind a reverse proxy, set `http.trustedProxyHops`, or every visitor shares the proxy's IP
bucket. With every group off, no store and no janitor exist and every
group gets `ratelimit.Disabled()`, which allows every call.

- **Driver:** `rateLimit.driver` picks the store: `memory` (default, per server) or `redis` (shared by
  every server). The memory store runs GCRA over a map of at most
  `rateLimit.maxKeys` keys (default 100 000), and the `ratelimit.janitor` worker drops refilled
  keys every minute. When it is full, a new key first drops refilled keys (at most once a second),
  then is refused (429) if the store is still full, so a flood of unique IPs or emails can lock out
  new visitors until keys refill. Size `maxKeys` above the distinct IPs and emails you expect in 15
  minutes; each key costs roughly 100 bytes, so the default is about 10 MB. `rateLimit.maxKeys`
  applies to `memory` only.
- **Redis store:** `internal/kernel/ratelimit/redis` runs the same GCRA in one Lua script, so every server counts
  against one limit and gives the same answers as `memory`. Each key is
  `<redis.keyPrefix>rl:<rule>:<subject>` and holds the next allowed time in ms; it expires by itself
  once fully refilled (no janitor). Time comes from Redis `TIME`, so servers with drifting clocks
  still agree. It uses the shared connection (see Redis above); a Redis error or timeout fails closed
  (503), and `/readyz` reports not ready while Redis does not answer.
- **Per instance:** the memory store counts on one replica only. With several replicas, limit at the
  edge or use `driver: redis` to share the limits across servers.
- **Where (auth group):** `buildRoutes` hands one `auth.Limits` (the auth limiter and
  `http.trustedProxyHops`) to the login page and the invite pages. `POST /login` counts every attempt per
  client IP (60 per 15 minutes) and failed attempts per email hash (10 per 15 minutes, 5 at once; a
  success clears it). The invite link and page count 60 an hour per IP; invite join and accept, 20
  an hour per IP. A refused form answers 429 with `Retry-After` and a generic message (JSON
  `AUT003` for `/login` with `Accept: application/json`); a failing store answers 503 (fail
  closed). Known and unknown emails get the same answer, limiter on or off.
  `POST /forgot-password` counts 20 an hour per IP and 3 an hour per email; opening a reset link,
  its form and setting the password count 20 an hour per IP.
- **Where (dataPlane group):** every `/api/v1/` call counts per client IP before the key is checked, so
  bad keys count too (`rateLimit.dataPlane.perIPPerMinute`, default 600), then per API key
  (`perKeyPerMinute`, default 600). A refusal answers 429 `RUN002` with `Retry-After`; a failing store
  answers 503 (fail closed). Separately, every `POST …/runs` that would start a turn pays the project's
  `run.maxPerMinutePerProject` once, in the shared store whether or not the group is on; the held run it
  starts is not charged again. An idempotent retry of a stored message is not charged. A POST refused after the charge (no free slot, the project at its concurrency cap, or the runner refusing the held turn) still uses one quota unit. An unpublished agent (409 `AGT006`), a missing runtime, the project cap and a full runner are all refused before the end user or thread is written; a retried `Idempotency-Key` is looked up read-only first, so it needs no slot, runtime or quota.
- **Where (api group):** `guardCredentials` charges every `/api` (Connect) and `/mcp` request that carries a
  credential (an `Authorization` header or a session cookie) to `api-auth-fail-ip` (20 a minute, 60 at once,
  per client IP) before any key lookup, token verification or database work. Each request gets its
  token back when it ends, unless authentication noted a failed credential or the client hung up, so only
  failed and in-flight checks stay counted. Then `api-principal`
  (600 a minute, 120 at once, per API key or person) counts each authenticated call; a refused principal keeps
  its IP charge. A refusal answers 429: Connect `resource_exhausted`, MCP `AUT003` with `Retry-After`. A failing
  store answers 503 (fail closed).
- **Request deadline:** every Connect call and every `/mcp` request is cut after 10 s (`requestDeadline`):
  Connect answers `deadline_exceeded`, MCP answers 503 `DEADLINE_EXCEEDED`. Calls that wait on a third party
  run without it: `PingWebhook`, `ListMcpServerTools`, `TestSearch`, `CompleteUpload` and the MCP tools
  `knowledge_test_search` and `mcp_server_tools`. `/api/v1/` runs, SSE and the console try routes are separate
  surfaces and have no deadline.
- **Client IP header:** when `http.clientIPHeader` (env `OAGENT_HTTP_CLIENT_IP_HEADER`) names a header
  and the request carries an IP in it, `layout.ClientIP` keys on that IP first (`X-Real-Ip` on Railway).
  Set it only when the edge overwrites that header on every request; otherwise the rules below apply.
- **Client IP:** `layout.ClientIP` keys on `RemoteAddr`, or, when `http.trustedProxyHops` (env
  `OAGENT_HTTP_TRUSTED_PROXY_HOPS`) is n >= 1, on the n-th `X-Forwarded-For` entry counted from the
  right. Each trusted proxy appends the address it saw, so entries further left are whatever the
  client sent. IPv6 is keyed by its /64. If the header has fewer than n entries, or that entry is
  not an IP, `RemoteAddr` is used, never an entry further left.
  - `0` (default): no proxy, oagent faces the internet.
  - `1`: one proxy, e.g. Cloudflare only, or nginx only (`proxy_add_x_forwarded_for`).
  - `2`: two proxies, e.g. Cloudflare in front of nginx.

  **The origin must accept traffic only from the trusted proxies** (a firewall, or Cloudflare's
  IP ranges only); a client that reaches oagent directly can write any `X-Forwarded-For` it likes.
  With the setting too low behind proxies, every client shares a proxy IP, so the per-IP limits
  (60 sign-ins per 15 minutes) apply to the whole site.

## Knowledge

- **Storage:** `storage.driver` picks `s3` (any S3-compatible bucket; `s3.*` is opened only then) or `memory` (tests and development; refused in production). With no driver, uploads answer KNW009 and URL sources still work. Files are private under `private/<storage.app>/projects/<project public id>/knowledge/`; the browser PUTs to a presigned URL (`storage.upload.urlTTL`), and app HTTP never carries file bytes.
- **Backends:** `knowledge.pgvector.enabled` turns on the built-in store; with no backend on, sources can't be created and the knowledge workers don't run. The database needs the `vector` extension (pgvector 0.8 or newer); boot fails when it is older.
- **Private hosts:** an embeddings server on a private network is allowed outside production, and in production only with `knowledge.allowPrivateHosts`, which is for single-tenant installs only (any project's provider URL can then reach private hosts; boot logs a WARN). The crawler reaches private hosts only outside production; no setting opens it, because tenants pick the seed URLs.
- **Runs:** `runKnowledge` gives the run service a version's bound sources, dropping gone ones and any outside the version's project; runs search through the pgvector retriever and price query embeddings at the project's embedding model.
- **Jobs:** `storage-sweep` (per tenant, every 5 minutes) deletes files marked deleting and uploads left pending past `storage.upload.pendingTTL`, failing the waiting document with KNW004 `expired`.

## Background workers

The supervisor runs these next to the HTTP server.

| Worker                    | What it does                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | When it runs                                                     |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------- |
| `http`                    | the HTTP server (all surfaces above)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | always                                                           |
| `redis-health`            | pings Redis every 5 s; `health` reads it for `/readyz`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | when a feature uses Redis                                        |
| `nats-health`             | checks the NATS connection every 5 s; `health` reads it for `/readyz`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | when a feature uses NATS                                         |
| `outbox`                  | per org (`list_org_ids`, then scoped): claims due outbox entries, delivers signed webhooks and, through `outboxRouter`, revokes queued OAuth refresh tokens at the issuer (entries with target `oauthgrant:revoke`; a revoke retries with backoff) (never follows a redirect; reaches private addresses only outside production or with `outbox.allowPrivateHosts`, refused in cloud); each org drains on its own, so one org's failed delivery never blocks another; sweeps at start, after an enqueue or requeue commits (`db.AfterCommit`), at its earliest retry and every `outbox.idlePoll` | always                                                           |
| `mailqueue.send`          | claims due queued mail, sends it through the mailer, erases the sealed payload once sent or failed; sweeps at start, after an enqueue commits (`db.AfterCommit`), at its earliest retry and every `mail.idlePoll`                                                                                                                                                                                                                                                                                                                                                                                | always                                                           |
| `channel-reply`           | per org (`list_org_ids`, then scoped): sends due channel replies the runner's send missed; sweeps at start, at its earliest retry and every `channel.replyIdlePoll`; gives up 10 minutes after the run ends                                                                                                                                                                                                                                                                                                                                                                                      | when channels are built and the scheduler runs                   |
| `apikey-usage`            | batches `last_used_at` writes every 30 s (`kernel/usage`), one batch per org under that org's scope                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | always                                                           |
| `run-turns`               | runs agent turns: claims a thread lease, runs up to 5 turns, heartbeats the lease and reads cancel, drains then interrupts on shutdown (`run.maxConcurrentPerInstance` turns at once)                                                                                                                                                                                                                                                                                                                                                                                                            |
| `ratelimit.janitor`       | drops rate limit keys that have fully refilled, every minute                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | when a rate limit group is on and `rateLimit.driver` is `memory` |
| `knowledge-ingest`        | per org (`list_org_ids`, then scoped): claims pending and lease-expired documents (at most 2 per project, 4 at once per instance, never waiting on one org), extracts, chunks, embeds and replaces their chunks; on every tick, after an upload completes and after a crawl                                                                                                                                                                                                                                                                                                                      | when a `knowledge.*` backend is enabled                          |
| `knowledge-crawl`         | per org: claims one crawling URL source whose lease is free or ran out (4 at once per instance), crawls it, stores its pages as pending documents and drops vanished ones                                                                                                                                                                                                                                                                                                                                                                                                                        | when a `knowledge.*` backend is enabled                          |
| `s3-health`               | checks the bucket every 30 s and logs each change; not a `/readyz` check, because uploads are optional                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | when `storage.driver` is `s3`                                    |
| `scheduler`               | cron jobs (expired-session sweep; per tenant: `run-sweep` reclaims expired leases and orphan running runs, `run-reconcile` kicks threads with pending messages, `approval-expire` expires overdue approvals and kicks their threads, `ingest-prune` drops delivery ids older than 48 h, `thread-prune` deletes idle openai and anonymous widget threads and the visitors they leave behind, `storage-sweep` deletes deleting files and expired uploads and fails the document that waited on an expired one)                                                                                     |
| queue consumer / listener | handlers (`run.turn`: hand the kick to `run-turns`); listeners (`run.cancel`: stop a live turn)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |

## Files

| File                                                     | Builds                                                                                                                                                                                                                                                                |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `boot.go`                                                | `Boot`: the order above                                                                                                                                                                                                                                               |
| `services.go`                                            | `Services` and every domain service, plus the port adapters                                                                                                                                                                                                           |
| `publicids.go`                                           | `publicIDs`: public id ↔ id for the surface handlers                                                                                                                                                                                                                  |
| `agentgrants.go`                                         | the agent grant adapters (providers, servers, share locks, usage) and the dev-only options of the model provider and MCP server services                                                                                                                              |
| `widgets.go`                                             | the widget agent adapter (`widgetAgents`) and signing secret (`widgetSecret`)                                                                                                                                                                                         |
| `channel.go`                                             | the `/hooks` ingest handler (`buildIngest`) and the enduser name adapter (`endUserNames`)                                                                                                                                                                             |
| `approval.go`                                            | the approval adapters: `approvalRefs` (thread and run public ids), `approvalNames` (labels), `approvalKicker` (run kicker), `runApprovals` (the run's approval port), `approvalPrompts` (the channel replier's prompt and its sent id)                                |
| `auth.go`                                                | secrets, session store, first boot, install state                                                                                                                                                                                                                     |
| `http.go`                                                | API and MCP handlers and their authn chains, web routes, session middleware, CSRF, the HTTP handler                                                                                                                                                                   |
| `mcp.go`                                                 | MCP server and its tools                                                                                                                                                                                                                                              |
| `knowledge.go`                                           | file storage (the driver from `storage.driver`, S3 opened only for `s3`), the knowledge service, its ingest and crawl workers, the pgvector retriever, and its hooks into agents and model providers                                                                  |
| `console.go`                                             | console SPA handler                                                                                                                                                                                                                                                   |
| `oauthgrant.go`                                          | `buildOAuthGrants`, the integration service and catalog, `wireGrants`, and the adapters `grantAccess`, `grantIdentity` and `integrationPeople`                                                                                                                        |
| `outbox.go`, `schedulers.go`, `consumers.go`, `queue.go` | workers                                                                                                                                                                                                                                                               |
| `mail.go`                                                | the mailer driver (`mailer/console`, `mailer/smtp` or `mailer/resend`, picked by `mail.driver`), the sealed mail queue (`Services.MailQueue`) and its send worker                                                                                                     |
| `run.go`                                                 | the run path (`buildRun`): run store, snapshot store, runtime client, run service and its adapters, runner and kicker                                                                                                                                                 |
| `ratelimit.go`                                           | the rate limit store (`internal/kernel/ratelimit/memory` or `internal/kernel/ratelimit/redis` on the shared connection, picked by `rateLimit.driver`) and one `ratelimit.Limiter` per group (`Services.AuthLimiter`); a group that is off gets `ratelimit.Disabled()` |
| `redis.go`                                               | the shared Redis connection (root `redis`, only when a feature selects it), its closer and its `redis-health` readiness worker                                                                                                                                        |
| `nats.go`                                                | the shared NATS connection (root `nats`, only when a feature selects it), its draining closer and its `nats-health` readiness worker                                                                                                                                  |
| `readiness.go`                                           | the `/readyz` checks: the `db-health` monitor, plus `redis-health` and `nats-health` when those connections are open                                                                                                                                                  |
| `db.go`, `sealer.go`, `telemetry.go`                     | the `db.Pool` from `pg.Open` (writer, optional reader), migrations, the `db-health` monitor, sealer, telemetry                                                                                                                                                        |
| `options.go`, `app.go`, `remote.go`                      | boot options, the running `App` and its operator actions, the CLI graph                                                                                                                                                                                               |
| `export_e2e.go`                                          | integration builds only (`//go:build integration`): thin exported wrappers over the builders (`BuildServices`, `BuildLimiters`, `BuildRun`, `BuildIngest`, `BuildDataPlane`, and the run adapters) for `e2etest`. Production builds never compile it                  |

The runtime-container end-to-end tests live in `e2etest`, so they get their own `-timeout` budget and run in parallel with this package. They reach the builders only through `export_e2e.go`.

## Add a domain

1. Create `internal/<domain>` with the files above. Put its consumed interfaces in `ports.go`.
2. In `services.go`, add the store and service to `Services` and build them in `buildServices`.
3. For each surface it has:
   - **Connect:** `controlplane.Services` + `server.go`, and every RPC in `internal/permission`.
   - **CLI:** `<domain>/cli.go` (`NewCmd`), added in `internal/cli/root.go`.
   - **MCP:** `mcp.go`.
   - **Web:** `buildRoutes` in `http.go`.
   - **Readiness:** pass its check to `health.NewService` in `boot.go`.
4. Add a worker or scheduler job in `boot.go` / `schedulers.go` if it needs one.
5. Update this README: both diagrams, the domains table and the workers table.

The full checklists for this and every other kind of change are in [docs/howto](../../docs/howto/README.md), starting with [module](../../docs/howto/module.md).
