#!/usr/bin/env bash
# Drive the independent pair through the public registration and assessment CLIs.
# This uses a fresh, fixture-only signer and never writes to GitHub.
set -euo pipefail
umask 077
if [[ $# != 9 ]]; then
  echo 'usage: verify-perfeng-catalog-pilot.sh RV RUNNER BASELINE CANDIDATE SEED PR BASE_SHA HEAD_SHA OUT' >&2
  exit 2
fi
rv=$(realpath "$1") runner=$(realpath "$2") baseline=$(realpath "$3") candidate=$(realpath "$4") seed=$(realpath "$5")
pr=$6 base=$7 head=$8
mkdir -p "$9"
out=$(realpath "$9")
provider=stanimirivanov/perfeng-control-plane
consumer=stanimirivanov/argus
target=performance-catalog-pilot
owner=argus-pilot
sha() { sha256sum "$1" | cut -d' ' -f1; }
runner_sha=$(sha "$runner")
cd "$out"
if [[ ! -f signers ]]; then
  ssh-keygen -q -t ed25519 -N '' -f fixture-key
  printf '%s/%s %s\n' "$owner" "$consumer" "$(cat fixture-key.pub)" > signers
fi
for check in continuation single-page unavailable; do
  if [[ ! -f $check.receipt.json ]]; then
    jq -n --arg p "$provider" --arg c "$consumer" --arg t "$target" --arg id "$check" --arg sha "$runner_sha" --arg owner "$owner" '
      {owner:$owner,consumer:$c,consumerRevision:$sha,id:$id,assertion:$id,assertionRevision:$sha,
       runner:(if $id=="single-page" then "argus-catalog-ci-single" elif $id=="unavailable" then "argus-catalog-ci-unavailable" else "argus-catalog-ci" end),provider:$p,target:$t,
       disclosure:{audience:[("github:"+$p)],fields:["outcome","consumer","owner","assertion","revisions","output.catalog","output.pages","output.profile","output.approvedBaseline"] +
         (if $id=="continuation" then ["replay"] else [] end)}}' > "$check.registration.json"
    ssh-keygen -q -Y sign -n rv-registration-v1 -f fixture-key < "$check.registration.json" > "$check.sig"
    jq -n --rawfile document "$check.registration.json" --rawfile signature "$check.sig" '{document:$document,signature:$signature}' |
      "$rv" registration publish --store state --signers signers > "$check.receipt.json"
  fi
done
jq -n --arg base "$base" --arg head "$head" --arg left "$(sha "$baseline")" --arg right "$(sha "$candidate")" --argjson pr "$pr" '
  {pullRequest:{number:$pr,head:$head},base:$base,baselineSHA256:$left,candidateSHA256:$right}' > "request-$head.json"
jq -n --arg owner "$owner" --arg consumer "$consumer" --arg runner "$runner" --arg left "$baseline" --arg right "$candidate" --arg seed "$seed" --arg capture "$out/continuation.capture.json" --arg control "$out/control.capture.json" '
  [{owner:$owner,consumer:$consumer,runner:"argus-catalog-ci",
    command:[$runner,"--baseline",$left,"--candidate",$right,"--seed",$seed,"--capture",$capture]},
   {owner:$owner,consumer:$consumer,runner:"argus-catalog-ci-single",
    command:[$runner,"--baseline",$left,"--candidate",$right,"--seed",$seed,"--single-page","--capture",$control]}]' > "routes-$head.json"
args=(--store state --provider "$provider" --target "$target" --routes "routes-$head.json" --evidence live)
for check in continuation single-page unavailable; do
  jq --arg identity "$owner/$consumer/$check" '.registrationIdentity=$identity' "request-$head.json" |
    "$rv" live "${args[@]}" > "$check-$head.json"
  jq -c '{finding,observations:[.attempts[].output]}' "$check-$head.json"
done
jq --slurpfile control control.capture.json '.control=$control[0]' continuation.capture.json > replay-case.json
