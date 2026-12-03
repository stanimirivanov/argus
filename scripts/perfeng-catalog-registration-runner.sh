#!/usr/bin/env bash
# Shared by the publisher preview and the local rehearsal. Call from a Bash
# shell with errexit and pipefail enabled. Paths passed by callers are absolute.

archive_perfeng_catalog_runner() {
  local reviewed=$1 source=$2 argus_revision
  argus_revision=$(jq -er .argusRevision "$reviewed/eligibility.json") || return 1
  mkdir -- "$source" || return 1
  git archive "$argus_revision" | tar -xf - -C "$source"
}

verify_perfeng_catalog_runner() (
  local reviewed=$1 source=$2 runner=$3 go_version runner_sha
  export GOENV=off GOWORK=off GOFLAGS='' GOTOOLCHAIN=local
  export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1
  go_version=$(go -C "$source" mod edit -json | jq -er .Go) || return 1
  if [[ $(go env GOVERSION) != "go$go_version" ]]; then
    echo "The pinned Argus source requires Go $go_version" >&2
    return 1
  fi

  go -C "$source" build -mod=readonly -trimpath -buildvcs=false -o "$runner" ./cmd/performance-catalog-pilot || return 1
  runner_sha=$(sha256sum < "$runner" | cut -d ' ' -f 1) || return 1
  if ! jq -e --arg sha "$runner_sha" '.assertionRevision == $sha and .consumerRevision == $sha' \
      "$reviewed/registration.json" >/dev/null; then
    echo "The reproduced Argus runner SHA-256 ($runner_sha) does not match both reviewed executable pins" >&2
    return 1
  fi
)
