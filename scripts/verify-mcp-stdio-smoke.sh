#!/usr/bin/env bash
# Runs `oagent mcp` over stdio on a throwaway pgvector Postgres and asserts the org pin, the allowlist and a JSON-RPC-only stdout.
#
# Env:
#   ADMIN_URL          admin URL of a throwaway Postgres 17+ with pgvector, no /<db>; when unset a container is started
#   CONTAINER_RUNTIME  container CLI used when ADMIN_URL is unset (default docker)
set -uo pipefail

cd "$(dirname -- "$0")/.." || exit

for tool in go jq psql; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "verify-mcp-stdio-smoke: ${tool} is required but not on PATH" >&2
        exit 1
    fi
done

tmpdir=$(mktemp -d -t oagent-mcp-stdio-smoke.XXXXXX)
runtime="${CONTAINER_RUNTIME:-docker}"
container=""

cleanup() {
    exec 3>&- 2>/dev/null || true
    if [ -n "${MCP_PID:-}" ] && kill -0 "$MCP_PID" 2>/dev/null; then
        kill -TERM "$MCP_PID" 2>/dev/null || true
        wait "$MCP_PID" 2>/dev/null || true
    fi
    if [ -n "$container" ]; then
        "$runtime" rm -f -v "$container" >/dev/null 2>&1 || true
    fi
    rm -rf "$tmpdir"
}
trap cleanup EXIT

stdout="${tmpdir}/stdout"
stderr="${tmpdir}/stderr"

fail() {
    for f in "$stdout" "$stderr"; do
        if [ -s "$f" ]; then
            echo "--- ${f##*/} ---" >&2
            cat "$f" >&2
        fi
    done
    echo "verify-mcp-stdio-smoke: $*" >&2
    exit 1
}

BIN="${tmpdir}/oagent"
go build -o "$BIN" ./cmd/oagent || fail "go build ./cmd/oagent failed"

if [ -z "${ADMIN_URL:-}" ]; then
    container=$("$runtime" run -d -e POSTGRES_PASSWORD=smoke-admin-password -p 127.0.0.1::5432 pgvector/pgvector:0.8.7-pg17) ||
        fail "could not start Postgres with ${runtime}; set ADMIN_URL or CONTAINER_RUNTIME"
    port=$("$runtime" port "$container" 5432/tcp | head -n1 | sed 's/.*://')
    ADMIN_URL="postgres://postgres:smoke-admin-password@127.0.0.1:${port}?sslmode=disable"
    ready=0
    for _ in $(seq 1 120); do
        if psql "postgres://postgres:smoke-admin-password@127.0.0.1:${port}/postgres?sslmode=disable" -Atqc 'select 1' >/dev/null 2>&1; then
            ready=1
            break
        fi
        sleep 0.5
    done
    [ "$ready" -eq 1 ] || fail "Postgres did not become ready"
fi

prefix=oagent_smoke
db=oagent_smoke
mig_pw=smoke-migrator-password
svc_pw=smoke-service-password
ADMIN_URL="$ADMIN_URL" DB_NAME="$db" PREFIX="$prefix" MIG_PW="$mig_pw" SVC_PW="$svc_pw" \
    CREDENTIALS_FILE="${tmpdir}/credentials.env" bash scripts/db/provision.sh >"${tmpdir}/provision.log" 2>&1 </dev/null ||
    { cat "${tmpdir}/provision.log" >&2; fail "provisioning failed"; }

base="${ADMIN_URL%%\?*}"
hostport="${base#*@}"
export OAGENT_ENV=development
export OAGENT_POSTGRES_DSN="postgres://${prefix}_service:${svc_pw}@${hostport}/${db}?sslmode=disable"
export OAGENT_POSTGRES_MIGRATOR_DSN="postgres://${prefix}_migrator:${mig_pw}@${hostport}/${db}?sslmode=disable"
export OAGENT_POSTGRES_MIGRATOR_ROLE="${prefix}_owner"
export OAGENT_DB_AUTO_MIGRATE=true
export OAGENT_HTTP_STATE_SECRET="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export OAGENT_SECRETS_ENCRYPTION_KEY="fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
export OAGENT_MAIL_DRIVER=console
export OAGENT_MCP_ENABLED=false

expect_exit() {
    local want=$1
    shift
    "$BIN" mcp "$@" </dev/null >"$stdout" 2>"$stderr"
    local got=$?
    [ "$got" -eq "$want" ] || fail "oagent mcp $* exited ${got}, want ${want}"
    [ ! -s "$stdout" ] || fail "oagent mcp $* wrote to stdout before serving"
}

expect_exit 6
grep -q "INS002" "$stderr" || fail "no org did not report INS002"

export OAGENT_AUTH_GENESIS_EMAIL=admin@oagent.local
export OAGENT_AUTH_GENESIS_PASSWORD=smoke-genesis-password-1
expect_exit 3 --org-id org_nope

mkfifo "${tmpdir}/stdin"
"$BIN" mcp <"${tmpdir}/stdin" >"$stdout" 2>"$stderr" &
MCP_PID=$!
exec 3>"${tmpdir}/stdin"

await() {
    local id=$1
    for _ in $(seq 1 120); do
        if jq -e --argjson id "$id" 'select(.id == $id)' "$stdout" >/dev/null 2>&1; then
            jq -c --argjson id "$id" 'select(.id == $id)' "$stdout"
            return 0
        fi
        kill -0 "$MCP_PID" 2>/dev/null || fail "oagent mcp exited before answering id ${id}"
        sleep 0.25
    done
    fail "no answer for id ${id}"
}

send() { printf '%s\n' "$1" >&3; }

send '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"stdio-smoke","version":"0"}}}'
await 1 >/dev/null
send '{"jsonrpc":"2.0","method":"notifications/initialized"}'

send '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
tools=$(await 2 | jq -c '[.result.tools[].name] | sort')
want='["agent_create","agent_get","agent_list","agent_update","agent_update_draft","agent_version_list","approval_get","approval_list","auth_whoami","channel_connection_get","channel_connection_list","end_user_get","end_user_list","knowledge_source_get","knowledge_source_list","mcp_server_get","mcp_server_list","member_list","memory_list","memory_store_create","memory_store_get","memory_store_list","model_provider_get","model_provider_list","org_get","org_list","project_create","project_get","project_list","run_get","run_list","thread_get","thread_list","thread_messages","webhook_deliveries","webhook_list","widget_get","widget_usage"]'
[ "$tools" = "$want" ] || fail "tools/list = ${tools}, want ${want}"

send '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"auth_whoami","arguments":{}}}'
await 3 | jq -e '.result.isError != true and .result.structuredContent.source == "system" and (.result.structuredContent.operator | not)' >/dev/null ||
    fail "auth_whoami is not the non-operator system principal"

send '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"org_list","arguments":{}}}'
org_id=$(await 4 | jq -r 'select(.result.isError != true) | .result.structuredContent.orgs | select(length == 1) | .[0].id')
[ -n "$org_id" ] || fail "org_list did not list exactly the pinned org"

send "{\"jsonrpc\":\"2.0\",\"id\":5,\"method\":\"tools/call\",\"params\":{\"name\":\"project_create\",\"arguments\":{\"orgId\":\"${org_id}\",\"name\":\"Smoke\"}}}"
await 5 | jq -e '.result.isError != true' >/dev/null || fail "project_create failed"

send "{\"jsonrpc\":\"2.0\",\"id\":6,\"method\":\"tools/call\",\"params\":{\"name\":\"project_list\",\"arguments\":{\"orgId\":\"${org_id}\"}}}"
await 6 | jq -e '[.result.structuredContent.projects[].name] | index("Smoke") != null' >/dev/null || fail "the created project is not listed"

send '{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"webhook_create","arguments":{}}}'
await 7 | jq -e '.result.isError == true or .error != null' >/dev/null || fail "webhook_create is callable over stdio"

exec 3>&-
exited=0
for _ in $(seq 1 40); do
    if ! kill -0 "$MCP_PID" 2>/dev/null; then
        exited=1
        break
    fi
    sleep 0.25
done
[ "$exited" -eq 1 ] || fail "oagent mcp did not exit within 10s of stdin EOF"
wait "$MCP_PID"
status=$?
MCP_PID=
[ "$status" -eq 0 ] || fail "oagent mcp exited ${status} on stdin EOF"

while IFS= read -r line; do
    printf '%s' "$line" | jq -e '.jsonrpc == "2.0"' >/dev/null 2>&1 || fail "stdout carried a non-JSON-RPC line: ${line}"
done <"$stdout"

grep -q "mcp: stdio serving as system" "$stderr" || fail "no start line on stderr"

echo "verify-mcp-stdio-smoke: ok"
