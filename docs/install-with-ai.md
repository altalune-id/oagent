# Install oagent with an AI agent

Steps for a coding agent that sets up oagent with Docker Compose for its user. A person can follow
them too.

## Rules

- Ask the user before installing software, changing a port, or writing outside the `oagent` folder.
- Generate secrets with `openssl rand -hex 32`. Never print them, never commit them.
- Never overwrite or delete an existing `.env`. Never run `docker compose down -v`: it deletes the
  data.
- Never change `OAGENT_SECRETS_ENCRYPTION_KEY` or the database passwords once oagent has started
  with them.

## Steps

1. Check the tools: `docker compose version` (Compose v2), `openssl version`, `curl --version`,
   `tar --version`. If one is missing, tell the user and stop.
2. Ask the user for:
   1. the owner email;
   2. whether to use port 5150;
   3. the outgoing mail settings: an SMTP server (host, port, username, password, from address)
      or a Resend API key. oagent refuses to start without one.

   oagent listens on localhost only; reaching it from other machines needs an HTTPS reverse proxy,
   which this runbook does not set up.

3. If `oagent/.env` already exists, stop and ask the user: it holds the encryption key and the
   database passwords. Otherwise create the folder, download the files and generate the secrets:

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

4. In `.env`:
   1. Set `OAGENT_AUTH_GENESIS_EMAIL` to the user's email.
   2. Ask the user to type the owner password (at least 12 characters) into
      `OAGENT_AUTH_GENESIS_PASSWORD` themselves, or generate one and tell them where it is.
   3. Fill the `OAGENT_MAIL_*` lines. For Resend, set `OAGENT_MAIL_DRIVER=resend`,
      `OAGENT_MAIL_FROM` and `OAGENT_MAIL_RESEND_API_KEY`, and delete the `OAGENT_MAIL_SMTP_*` lines.
   4. Set `OAGENT_PORT=127.0.0.1:<port>` and `OAGENT_HTTP_BASE_URL=http://localhost:<port>` if the
      user picked another port.

5. Start it: `docker compose up -d`.
6. Check it:
   1. `docker compose ps` shows `postgres` and `runtime` as `healthy` and `oagent` as running
      within 2 minutes.
   2. `curl -fsS http://localhost:5150/healthz` succeeds (use the chosen port).
   3. `docker compose logs oagent | grep 'installed the first owner'` finds the line.
   4. If not, read `docker compose logs oagent --tail=50` and fix what the error names. A line
      starting `config:` names the missing key.
7. Report to the user:
   1. the URL `http://localhost:5150/console/`, where they sign in with the owner email and
      password;
   2. where `.env` is, and that it must be backed up;
   3. how to stop (`docker compose down`) and upgrade
      (`docker compose pull && docker compose up -d`).

## Optional settings

Add to `.env`, then run `docker compose up -d`. Keys are listed in
[the README](https://github.com/altalune-id/oagent#configuration) and in full in
[.env.reference](https://github.com/altalune-id/oagent/blob/main/.env.reference).
