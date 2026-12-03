#!/usr/bin/env bash
# Exercise the protected publisher's commands against a disposable registry.
set -euo pipefail
umask 077
if [[ $# != 1 ]]; then
  echo 'usage: check-perfeng-catalog-registration.sh RV' >&2
  exit 2
fi
rv=$(realpath -- "$1")
source_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(git -C "$source_dir" rev-parse --show-toplevel)
read_proposal="$source_dir/read-perfeng-catalog-registration.sh"
# shellcheck source=scripts/perfeng-catalog-registration-runner.sh
source "$source_dir/perfeng-catalog-registration-runner.sh"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
sha() { sha256sum -- "$1" | cut -d ' ' -f 1; }

git clone -q --shared --no-hardlinks -- "$repo" "$work/publisher"
cd "$work/publisher"
git config user.name 'Registration verification'
git config user.email 'registration-verification@example.com'

document=docs/integrations/perfeng-catalog-registration.json
policy=docs/integrations/perfeng-catalog-registration-policy.json
cp -- "$repo/$document" "$document"
cp -- "$repo/$policy" "$policy"
git add -- "$document" "$policy"
git commit --allow-empty -qm 'Review the fixture proposal'
revision=$(git rev-parse HEAD)
digest=$(sha "$document")
policy_digest=$(sha "$policy")
cp -- "$document" "$work/approved.json"

# The same reader used by the protected job must serve Git blob bytes.
printf 'working tree bytes are not the reviewed proposal\n' > "$document"
bash "$read_proposal" "$revision" "$digest" "$policy_digest" "$work/reviewed"
cmp -- "$work/approved.json" "$work/reviewed/registration.json"
cmp -- "$policy" "$work/reviewed/eligibility.json"
archive_perfeng_catalog_runner "$work/reviewed" "$work/runner-source"
verify_perfeng_catalog_runner "$work/reviewed" "$work/runner-source" "$work/argus-catalog"

reject() {
  if "$@" > "$work/rejected.json" 2> "$work/rejected.err"; then
    echo "Unexpected acceptance from $1" >&2
    exit 1
  fi
  test ! -s "$work/rejected.json"
}
bad_digest=$(printf '%064d' 0)
reject bash "$read_proposal" "$revision" "$bad_digest" "$policy_digest" "$work/rejected"
reject bash "$read_proposal" "$revision" "$digest" "$bad_digest" "$work/rejected"
jq '.provider = "fixture/other-provider"' "$work/approved.json" > "$document"
git commit -qam 'Try an out-of-scope proposal'
reject bash "$read_proposal" "$(git rev-parse HEAD)" "$(sha "$document")" "$policy_digest" "$work/rejected"

cd "$work"
publisher="$source_dir/sign-perfeng-catalog-registration.sh"
"$rv" registration preview < reviewed/registration.json > preview.json
jq -e --slurpfile approved approved.json --arg digest "$digest" '
  .preview == {registration:$approved[0], registrationRevision:$digest}
' preview.json >/dev/null

ssh-keygen -q -t ed25519 -N '' -f argus-fixture
ssh-keygen -q -t ed25519 -N '' -f peer-fixture
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=disposable registry' \
  -keyout recipient.key -out recipient.pem 2>/dev/null
workflow_revision=$(git -C "$repo" rev-parse HEAD)
run=https://github.com/stanimirivanov/argus/actions/runs/42/attempts/1
jq -n --arg revision "$revision" --arg digest "$digest" --arg policy "$policy_digest" \
  --arg workflow "$workflow_revision" --arg run "$run" '
  {revision:$revision,documentSHA256:$digest,policySHA256:$policy,workflowRevision:$workflow,run:$run}
' > reviewed/publisher.json
PUBLISHER_KEY=$(cat peer-fixture) reject bash "$publisher" reviewed argus-fixture.pub recipient.pem wrong-key.cms
test ! -e wrong-key.cms
PUBLISHER_KEY=$(cat argus-fixture) bash "$publisher" reviewed argus-fixture.pub recipient.pem handoff.cms
openssl cms -decrypt -binary -inform DER -recip recipient.pem -inkey recipient.key \
  -in handoff.cms -out handoff.tar
mkdir decrypted
for record in eligibility.json publisher.json publisher.sig registration.json registration.sig registration-envelope.json; do
  tar -xOf handoff.tar "$record" > "decrypted/$record"
done
for file in registration.json eligibility.json publisher.json; do
  cmp -- "reviewed/$file" "decrypted/$file"
done
jq -j '.document' decrypted/registration-envelope.json | cmp -- approved.json -
jq -j '.signature' decrypted/registration-envelope.json | cmp -- decrypted/registration.sig -

printf 'stanimirivanov/stanimirivanov/argus %s\nfixture-peer/fixture/consumer %s\n' \
  "$(cat argus-fixture.pub)" "$(cat peer-fixture.pub)" > allowed_signers
verify_review=(ssh-keygen -Y verify -f allowed_signers -I stanimirivanov/stanimirivanov/argus
  -n argus-registration-review-v1 -s decrypted/publisher.sig)
"${verify_review[@]}" < decrypted/publisher.json >/dev/null
jq --arg digest "$bad_digest" '.policySHA256 = $digest' decrypted/publisher.json > changed-review.json
if "${verify_review[@]}" < changed-review.json >/dev/null 2>&1; then
  echo 'Unexpected signature verification for changed eligibility provenance' >&2
  exit 1
fi
target=$(jq -er .target approved.json)
verify_handoff="$source_dir/verify-perfeng-catalog-registration-handoff.sh"
approvals=("$revision" "$digest" "$policy_digest" "$workflow_revision" "$run" "$target")
bash "$verify_handoff" decrypted allowed_signers "${approvals[@]}"

# The signer can issue valid evidence for another approval. Review checks still have to reject it.
cp -R decrypted other-review
for change in '.run = "https://github.com/stanimirivanov/argus/actions/runs/42/attempts/2"' \
              '.workflowRevision = "1111111111111111111111111111111111111111"'; do
  jq "$change" decrypted/publisher.json > other-review/publisher.json
  ssh-keygen -Y sign -q -f argus-fixture -n argus-registration-review-v1 \
    < other-review/publisher.json > other-review/publisher.sig
  reject bash "$verify_handoff" other-review "$work/allowed_signers" "${approvals[@]}"
  grep -Fq 'The signed publisher metadata does not match' rejected.err
done

publish=("$rv" registration publish --store state --signers allowed_signers)
discover=("$rv" registration discover --store state --provider stanimirivanov/perfeng-control-plane \
  --target "$target")
printf '{"number":42,"head":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}\n' > pr.json

# A separate obligation in the same scope must survive publication and unfiltered discovery.
jq '.owner="fixture-peer" | .consumer="fixture/consumer" | .id="peer-check" | .runner="peer-ci"' \
  approved.json > peer.json
envelope() {
  ssh-keygen -Y sign -q -f "$1" -n rv-registration-v1 < "$2" > signature
  jq -n --rawfile document "$2" --rawfile signature signature '{document:$document,signature:$signature}'
}
cp -R decrypted other-scope
jq --arg target "$target-other" '.target = $target' approved.json > other-scope/registration.json
envelope argus-fixture other-scope/registration.json > other-scope/registration-envelope.json
other_digest=$(sha other-scope/registration.json)
jq --arg digest "$other_digest" '.documentSHA256 = $digest' decrypted/publisher.json > other-scope/publisher.json
ssh-keygen -Y sign -q -f argus-fixture -n argus-registration-review-v1 \
  < other-scope/publisher.json > other-scope/publisher.sig
reject bash "$verify_handoff" other-scope "$work/allowed_signers" \
  "$revision" "$other_digest" "$policy_digest" "$workflow_revision" "$run" "$target"
grep -Fq 'The signed registration target does not match' rejected.err

envelope peer-fixture peer.json | "${publish[@]}" > peer-receipt.json
jq --arg target "$target-other" '.id="other-target" | .target=$target' peer.json > other-target.json
envelope peer-fixture other-target.json | "${publish[@]}" > other-target-receipt.json
"${discover[@]}" < pr.json > before.json

# The peer key is trusted only for its own principal. The Argus signature authenticates exact bytes.
envelope peer-fixture approved.json > wrong-principal.json
reject "${publish[@]}" < wrong-principal.json
grep -Fq 'publisher verification for stanimirivanov/stanimirivanov/argus' rejected.err
jq '.document += " "' decrypted/registration-envelope.json > modified.json
reject "${publish[@]}" < modified.json
grep -Fq 'publisher verification for stanimirivanov/stanimirivanov/argus' rejected.err
"${discover[@]}" < pr.json | cmp -- before.json -

"${publish[@]}" < decrypted/registration-envelope.json > receipt.json
"${discover[@]}" < pr.json > snapshot.json
jq -e --arg digest "$digest" --arg target "$target" --slurpfile approved approved.json \
  --slurpfile receipt receipt.json --slurpfile peer peer-receipt.json --slurpfile request pr.json '
  .provider == "stanimirivanov/perfeng-control-plane" and .target == $target and
  (.snapshotRevision | test("^[0-9a-f]{64}$")) and .pullRequest == $request[0] and
  $receipt[0] == {registration:$approved[0],registrationRevision:$digest} and
  .obligations == ([$peer[0], $receipt[0]] | map(. + {status:"unverified"}))
' snapshot.json >/dev/null
printf 'Registration %s matches discovery snapshot %s (two obligations).\n' \
  "$digest" "$(jq -r .snapshotRevision snapshot.json)"
