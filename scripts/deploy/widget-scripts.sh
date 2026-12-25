#!/usr/bin/env bash
# Uploads the chat widget's two scripts to an S3-compatible bucket and checks the public copies: widget-scripts.sh <dir with loader.js and inline.js>
set -euo pipefail

dir=${1:?usage: widget-scripts.sh <dir with loader.js and inline.js>}
for name in SCRIPTS_S3_ENDPOINT SCRIPTS_S3_REGION SCRIPTS_S3_BUCKET SCRIPTS_S3_ACCESS_KEY_ID SCRIPTS_S3_SECRET_ACCESS_KEY SCRIPTS_PUBLIC_URL; do
  if [[ -z "${!name:-}" ]]; then
    echo "widget-scripts: $name is not set" >&2
    exit 1
  fi
done
for file in loader.js inline.js; do
  if [[ ! -s "$dir/$file" ]]; then
    echo "widget-scripts: $dir/$file is missing or empty" >&2
    exit 1
  fi
done

prefix=oagent/widget/v1
if command -v sha256sum >/dev/null; then
  sum=$(sha256sum "$dir/inline.js")
else
  sum=$(shasum -a 256 "$dir/inline.js")
fi
bundle=inline.${sum:0:16}.js

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if ! grep -qF 'inline.js?v=__INLINE_VERSION__' "$dir/loader.js"; then
  echo "widget-scripts: $dir/loader.js does not name inline.js?v=__INLINE_VERSION__" >&2
  exit 1
fi
sed "s/inline\.js?v=__INLINE_VERSION__/$bundle/g" "$dir/loader.js" >"$work/loader.js"
if grep -qF __INLINE_VERSION__ "$work/loader.js"; then
  echo "widget-scripts: __INLINE_VERSION__ is still in the loader" >&2
  exit 1
fi
cp "$dir/inline.js" "$work/$bundle"

export AWS_ACCESS_KEY_ID="$SCRIPTS_S3_ACCESS_KEY_ID"
export AWS_SECRET_ACCESS_KEY="$SCRIPTS_S3_SECRET_ACCESS_KEY"
export AWS_REQUEST_CHECKSUM_CALCULATION=when_required
unset AWS_SESSION_TOKEN

bundle_cache='public, max-age=31536000, immutable'
loader_cache='public, max-age=300'

put() {
  aws s3 cp "$work/$1" "s3://$SCRIPTS_S3_BUCKET/$prefix/$1" \
    --endpoint-url "$SCRIPTS_S3_ENDPOINT" --region "$SCRIPTS_S3_REGION" \
    --content-type 'text/javascript; charset=utf-8' --cache-control "$2" --only-show-errors
}

origin=https://widget-check.example.com

header() {
  tr -d '\r' <"$work/headers" | awk -v name="$1:" 'tolower($1) == name { sub(/^[^:]*:[ \t]*/, ""); print }'
}

fetch() {
  local url="${SCRIPTS_PUBLIC_URL%/}/$prefix/$1" allowed
  curl -fsS --max-time 30 -H "Origin: $origin" -D "$work/headers" -o "$work/body" \
    "$url?check=$$-$RANDOM-$3" || return 1
  if ! cmp -s "$work/$1" "$work/body"; then
    echo "widget-scripts: $url does not serve the uploaded content" >&2
    return 1
  fi
  if [[ "$(header cache-control)" != "$2" ]]; then
    echo "widget-scripts: $url has cache-control '$(header cache-control)', want '$2'" >&2
    return 1
  fi
  allowed=$(header access-control-allow-origin)
  if [[ "$allowed" != '*' && "$allowed" != "$origin" ]]; then
    echo "widget-scripts: $url does not allow other origins (access-control-allow-origin)" >&2
    return 1
  fi
}

check() {
  local attempt
  for attempt in 1 2 3 4 5; do
    if fetch "$1" "$2" "$attempt"; then
      return 0
    fi
    sleep "${SCRIPTS_CHECK_SECONDS:-5}"
  done
  return 1
}

put "$bundle" "$bundle_cache"
check "$bundle" "$bundle_cache"
put loader.js "$loader_cache"
check loader.js "$loader_cache"

echo "widget-scripts: ${SCRIPTS_PUBLIC_URL%/}/$prefix/loader.js loads $bundle"
