#!/usr/bin/env bash
# Read exact proposal bytes from a commit in the current publisher checkout.
set -euo pipefail
umask 077
if [[ $# != 4 || ! $1 =~ ^[0-9a-f]{40}$ || ! $2 =~ ^[0-9a-f]{64}$ || ! $3 =~ ^[0-9a-f]{64}$ ]]; then
  echo 'usage: read-perfeng-catalog-registration.sh COMMIT DOCUMENT_SHA256 POLICY_SHA256 NEW_OUT' >&2
  exit 2
fi
revision=$1
if [[ $(git cat-file -t "$revision" 2>/dev/null) != commit ]] || ! git merge-base --is-ancestor "$revision" HEAD; then
  echo 'The registration commit must be in the publisher checkout history' >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
document="$work/registration.json"
policy="$work/eligibility.json"
git cat-file blob "$revision:docs/integrations/perfeng-catalog-registration.json" > "$document"
git cat-file blob "$revision:docs/integrations/perfeng-catalog-registration-policy.json" > "$policy"
if [[ $(sha256sum < "$document" | cut -d ' ' -f 1) != "$2" ||
      $(sha256sum < "$policy" | cut -d ' ' -f 1) != "$3" ]]; then
  echo 'The proposal does not match the reviewed document and policy digests' >&2
  exit 1
fi
iconv -f UTF-8 -t UTF-8 "$document" >/dev/null
iconv -f UTF-8 -t UTF-8 "$policy" >/dev/null

jq -se 'length == 1 and (.[0] |
  keys == ["assertion", "assertionRevision", "consumer", "consumerRevision", "disclosure",
           "id", "owner", "provider", "runner", "target"] and
  .owner == "stanimirivanov" and .consumer == "stanimirivanov/argus" and
  .id == "continuation" and .runner == "argus-catalog-ci" and
  .provider == "stanimirivanov/perfeng-control-plane" and
  (.target | type == "string" and test("^[a-zA-Z0-9][a-zA-Z0-9_.-]*$")) and
  (.assertion | type == "string" and test("\\S")) and
  (.consumerRevision | type == "string" and test("^[0-9a-f]{64}$")) and
  .assertionRevision == .consumerRevision and
  .disclosure == {audience:["benchmark-reviewers"], fields:["outcome"]})' "$document" >/dev/null
source_revision=$(jq -ser 'if length == 1 and (.[0] |
  keys == ["argusRevision", "criticality", "required", "route"] and
  (.argusRevision | type == "string" and test("^[0-9a-f]{40}$")) and
  (.required | type == "boolean") and
  (.criticality | IN("critical", "non-critical", "unknown")) and
  .route == {owner:"stanimirivanov", consumer:"stanimirivanov/argus", runner:"argus-catalog-ci"})
  then .[0].argusRevision else error("invalid Argus eligibility policy") end' "$policy")
if [[ $(git cat-file -t "$source_revision" 2>/dev/null) != commit ]] ||
   ! git merge-base --is-ancestor "$source_revision" "$revision"; then
  echo 'The runner source must be a commit in the reviewed proposal history' >&2
  exit 1
fi

mkdir -- "$4"
cp -- "$document" "$policy" "$4/"
