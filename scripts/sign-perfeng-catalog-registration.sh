#!/usr/bin/env bash
# Sign reviewed bytes and encrypt the handoff for the pinned registry recipient.
set -euo pipefail
umask 077
if [[ $# != 4 || -z ${PUBLISHER_KEY:-} ]]; then
  echo 'usage: sign-perfeng-catalog-registration.sh REVIEWED_DIR SIGNER_PUB RECIPIENT_PEM NEW_CMS (PUBLISHER_KEY required)' >&2
  exit 2
fi
key_contents=$PUBLISHER_KEY
unset PUBLISHER_KEY
reviewed=$1
publisher="$reviewed/publisher.json"
document="$reviewed/registration.json"
policy="$reviewed/eligibility.json"
if [[ $(sha256sum < "$document" | cut -d ' ' -f 1) != "$(jq -er .documentSHA256 "$publisher")" ||
      $(sha256sum < "$policy" | cut -d ' ' -f 1) != "$(jq -er .policySHA256 "$publisher")" ]]; then
  echo 'The handoff does not match the reviewed document and policy digests' >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
printf '%s\n' "$key_contents" > "$work/key"
unset key_contents
read -r key_type pinned_key _ < "$2"
actual_key=$(ssh-keygen -y -P '' -f "$work/key" | cut -d ' ' -f 1,2)
if [[ $key_type != ssh-ed25519 || $actual_key != "$key_type $pinned_key" ]]; then
  echo 'The environment signer does not match the pinned Ed25519 public key' >&2
  exit 1
fi

ssh-keygen -Y sign -q -f "$work/key" -n rv-registration-v1 < "$document" > "$work/registration.sig"
ssh-keygen -Y sign -q -f "$work/key" -n argus-registration-review-v1 < "$publisher" > "$work/publisher.sig"
rm -- "$work/key"
jq -n --rawfile document "$document" --rawfile signature "$work/registration.sig" \
  '{document:$document,signature:$signature}' > "$work/registration-envelope.json"
tar -cf - -C "$reviewed" registration.json eligibility.json publisher.json \
  -C "$work" publisher.sig registration.sig registration-envelope.json |
  openssl cms -encrypt -binary -aes-256-gcm -outform DER -recip "$3" -out "$work/handoff.cms"
set -o noclobber
cat -- "$work/handoff.cms" > "$4"
