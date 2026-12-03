#!/usr/bin/env bash
# Verify decrypted records against the operator's independently retained approvals.
set -euo pipefail
if [[ $# != 8 || ! $3 =~ ^[0-9a-f]{40}$ || ! $4 =~ ^[0-9a-f]{64}$ ||
      ! $5 =~ ^[0-9a-f]{64}$ || ! $6 =~ ^[0-9a-f]{40}$ ||
      ! $7 =~ ^https://github\.com/stanimirivanov/argus/actions/runs/[1-9][0-9]*/attempts/[1-9][0-9]*$ ||
      -z $8 ]]; then
  echo 'usage: verify-perfeng-catalog-registration-handoff.sh OPENED_DIR ALLOWED_SIGNERS PROPOSAL_COMMIT DOCUMENT_SHA256 POLICY_SHA256 WORKFLOW_COMMIT RUN_ATTEMPT_URL TARGET' >&2
  exit 2
fi

allowed_signers=$(realpath -e -- "$2")
cd -- "$1"
ssh-keygen -Y verify -f "$allowed_signers" -I stanimirivanov/stanimirivanov/argus \
  -n argus-registration-review-v1 -s publisher.sig < publisher.json >&2
if ! jq -se --arg revision "$3" --arg digest "$4" --arg policy "$5" --arg workflow "$6" --arg run "$7" '
  . == [{revision:$revision,documentSHA256:$digest,policySHA256:$policy,workflowRevision:$workflow,run:$run}]
' publisher.json >/dev/null; then
  echo 'The signed publisher metadata does not match the retained approval' >&2
  exit 1
fi

if ! printf '%s  %s\n' "$4" registration.json "$5" eligibility.json | sha256sum --check --status; then
  echo 'The decrypted registration or eligibility digest does not match the retained approval' >&2
  exit 1
fi
jq -sje 'if length == 1 then .[0].document | strings else error("invalid envelope") end' \
  registration-envelope.json | cmp registration.json -
if ! jq -se --arg target "$8" 'length == 1 and .[0].target == $target' registration.json >/dev/null; then
  echo 'The signed registration target does not match the approved target' >&2
  exit 1
fi
