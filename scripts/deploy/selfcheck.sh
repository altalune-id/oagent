#!/usr/bin/env bash
# Checks widget-scripts.sh and the deploy poll in railway.sh against stubbed aws, curl and Railway.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
failed=0

expect() {
  if [[ "$2" != "$3" ]]; then
    echo "FAIL $1: got '$2', want '$3'" >&2
    failed=1
  fi
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/s3" "$work/railway"

cat > "$work/s3/aws" <<'STUB'
#!/usr/bin/env bash
src=$3 key=${4#s3://bucket/}
shift 4
type="" cache="" endpoint="" region=""
while (($#)); do
  case "$1" in
    --content-type) type=$2 ;;
    --cache-control) cache=$2 ;;
    --endpoint-url) endpoint=$2 ;;
    --region) region=$2 ;;
    *)
      shift
      continue
      ;;
  esac
  shift 2
done
echo "$key|$type|$cache|$endpoint|$region|${AWS_REQUEST_CHECKSUM_CALCULATION:-}|${AWS_SESSION_TOKEN:-none}" >> "$STUB_DIR/puts"
if [[ -n "${STUB_FAIL_PUT:-}" && "$key" == *"$STUB_FAIL_PUT"* ]]; then
  echo "upload failed" >&2
  exit 1
fi
mkdir -p "$(dirname "$STUB_DIR/bucket/$key")"
cp "$src" "$STUB_DIR/bucket/$key"
echo "$cache" > "$STUB_DIR/bucket/$key.cache"
STUB

cat > "$work/s3/curl" <<'STUB'
#!/usr/bin/env bash
headers="" out="" url="" origin=""
while (($#)); do
  case "$1" in
    -D) headers=$2 ;;
    -o) out=$2 ;;
    -H) [[ "$2" == Origin:* ]] && origin=${2#Origin: } ;;
    --max-time) ;;
    -*)
      shift
      continue
      ;;
    *)
      url=$1
      shift
      continue
      ;;
  esac
  shift 2
done
echo "$url" >> "$STUB_DIR/gets"
n=$(wc -l < "$STUB_DIR/gets")
((n <= ${STUB_DOWN:-0})) && exit 22
key=${url#https://scripts.example.com/}
key=${key%%\?*}
cp "$STUB_DIR/bucket/$key" "$out" || exit 22
[[ "${STUB_BAD:-}" == body ]] && echo stale >> "$out"
cache=$(cat "$STUB_DIR/bucket/$key.cache")
[[ "${STUB_BAD:-}" == cache ]] && cache=no-store
printf 'HTTP/2 200\r\nCache-Control: %s\r\n' "$cache" > "$headers"
if [[ -n "$origin" && "${STUB_BAD:-}" != cors ]]; then
  printf 'Access-Control-Allow-Origin: *\r\n' >> "$headers"
fi
STUB
chmod +x "$work/s3/aws" "$work/s3/curl"

mkdir -p "$work/dist"
printf 'load("inline.js?v=__INLINE_VERSION__")\n' > "$work/dist/loader.js"
printf 'chat()\n' > "$work/dist/inline.js"
if command -v sha256sum >/dev/null; then
  sum=$(sha256sum "$work/dist/inline.js")
else
  sum=$(shasum -a 256 "$work/dist/inline.js")
fi
bundle="oagent/widget/v1/inline.${sum:0:16}.js"
loader=oagent/widget/v1/loader.js

upload() {
  local dir=$1
  shift
  rm -rf "$work/bucket" "$work/puts" "$work/gets"
  : > "$work/puts"
  : > "$work/gets"
  if env PATH="$work/s3:$PATH" STUB_DIR="$work" AWS_SESSION_TOKEN=leftover \
    SCRIPTS_S3_ENDPOINT=https://s3.example.com SCRIPTS_S3_REGION=auto SCRIPTS_S3_BUCKET=bucket \
    SCRIPTS_S3_ACCESS_KEY_ID=key-id-value SCRIPTS_S3_SECRET_ACCESS_KEY=secret-key-value \
    SCRIPTS_PUBLIC_URL=https://scripts.example.com SCRIPTS_CHECK_SECONDS=0 "$@" \
    bash "$here/widget-scripts.sh" "$dir" >"$work/out" 2>&1; then
    result=ok
  else
    result=failed
  fi
  cat "$work/out" >> "$work/all"
}
puts() { cut -d'|' -f1 "$work/puts" | tr '\n' ' '; }

upload "$work/dist"
expect "upload succeeds" "$result" ok
expect "bundle goes before loader" "$(puts)" "$bundle $loader "
expect "bundle upload" "$(sed -n 1p "$work/puts")" \
  "$bundle|text/javascript; charset=utf-8|public, max-age=31536000, immutable|https://s3.example.com|auto|when_required|none"
expect "loader upload" "$(sed -n 2p "$work/puts")" \
  "$loader|text/javascript; charset=utf-8|public, max-age=300|https://s3.example.com|auto|when_required|none"
expect "loader names the hashed bundle" "$(cat "$work/bucket/$loader" 2>/dev/null)" "load(\"${bundle##*/}\")"
expect "source loader is untouched" "$(cat "$work/dist/loader.js")" 'load("inline.js?v=__INLINE_VERSION__")'
expect "both public files are fetched" "$(sed 's/?.*//' "$work/gets" | tr '\n' ' ')" \
  "https://scripts.example.com/$bundle https://scripts.example.com/$loader "
expect "each fetch has its own query" "$(grep '?' "$work/gets" | sed 's/.*?//' | sort -u | wc -l | tr -d ' ')" 2

upload "$work/dist" STUB_FAIL_PUT=inline.
expect "a failed bundle upload fails" "$result" failed
expect "a failed bundle upload stops before the loader" "$(puts)" "$bundle "

upload "$work/dist" STUB_FAIL_PUT=loader.js
expect "a failed loader upload fails" "$result" failed

mkdir -p "$work/nomark" "$work/twomarks"
cp "$work/dist/inline.js" "$work/nomark/inline.js"
cp "$work/dist/inline.js" "$work/twomarks/inline.js"
echo 'load("inline.js")' > "$work/nomark/loader.js"
echo 'load("inline.js?v=__INLINE_VERSION__","__INLINE_VERSION__")' > "$work/twomarks/loader.js"
upload "$work/nomark"
expect "a missing mark fails" "$result" failed
expect "a missing mark uploads nothing" "$(puts)" ""
upload "$work/twomarks"
expect "a surviving mark fails" "$result" failed
expect "a surviving mark uploads nothing" "$(puts)" ""

for name in ENDPOINT REGION BUCKET ACCESS_KEY_ID SECRET_ACCESS_KEY; do
  upload "$work/dist" "SCRIPTS_S3_$name="
  expect "missing SCRIPTS_S3_$name is named" "$result $(grep -c "SCRIPTS_S3_$name is not set" "$work/out")" "failed 1"
  expect "missing SCRIPTS_S3_$name uploads nothing" "$(puts)" ""
done
upload "$work/dist" SCRIPTS_PUBLIC_URL=
expect "missing SCRIPTS_PUBLIC_URL is named" "$result $(grep -c "SCRIPTS_PUBLIC_URL is not set" "$work/out")" "failed 1"
expect "missing SCRIPTS_PUBLIC_URL uploads nothing" "$(puts)" ""
upload "$work/s3"
expect "missing bundle files fail" "$result" failed
expect "missing bundle files upload nothing" "$(puts)" ""

for bad in body cache cors; do
  upload "$work/dist" "STUB_BAD=$bad"
  expect "a public $bad mismatch fails" "$result" failed
  expect "a public $bad mismatch stops before the loader" "$(puts)" "$bundle "
done
upload "$work/dist" STUB_DOWN=2
expect "the public check retries" "$result" ok

expect "no key in the output" "$(grep -c -e key-id-value -e secret-key-value "$work/all" || true)" 0

cat > "$work/railway/curl" <<'STUB'
#!/usr/bin/env bash
body="${*: -1}"
case "$body" in
  *projectToken*) echo '{"data":{"projectToken":{"projectId":"p","environmentId":"e"}}}' ;;
  *'project(id'*) echo '{"data":{"project":{"services":{"edges":[{"node":{"id":"s","name":"oagent"}}]}}}}' ;;
  *serviceInstanceUpdate*) echo '{"data":{"serviceInstanceUpdate":true}}' ;;
  *serviceInstanceDeployV2*) echo '{"data":{"serviceInstanceDeployV2":"d"}}' ;;
  *'deployment(id'*)
    n=$(($(cat "$STUB_DIR/n" 2>/dev/null || echo 0) + 1))
    echo "$n" > "$STUB_DIR/n"
    status=$(cut -d' ' -f"$n" <<<"$STUB_STATUSES")
    [[ "$status" == error ]] && exit 22
    echo "{\"data\":{\"deployment\":{\"status\":\"${status:-DEPLOYING}\"}}}"
    ;;
esac
STUB
chmod +x "$work/railway/curl"

deploy() {
  rm -f "$work/n"
  if PATH="$work/railway:$PATH" STUB_DIR="$work" STUB_STATUSES="$1" RAILWAY_TOKEN=t RAILWAY_POLL_SECONDS=0 RAILWAY_POLLS=5 \
    bash "$here/railway.sh" oagent ghcr.io/x/oagent:0.1.0 >/dev/null 2>&1; then
    echo ok
  else
    echo failed
  fi
}

expect "deploy succeeds after building" "$(deploy 'BUILDING DEPLOYING SUCCESS')" ok
expect "deploy survives one failed poll" "$(deploy 'error SUCCESS')" ok
for ended in FAILED CRASHED REMOVED SKIPPED; do
  expect "a $ended deploy fails" "$(deploy "BUILDING $ended SUCCESS")" failed
done
expect "deploy never finishes" "$(deploy 'BUILDING')" failed

[[ "$failed" == 0 ]] && echo "deploy scripts OK"
exit "$failed"
