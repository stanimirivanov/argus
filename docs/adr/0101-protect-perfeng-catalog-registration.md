# ADR-0101: Protect Perfeng catalog registration

- Status: Proposed
- Date: 2026-12-03
- Milestone: M09 - Perfeng integration
- Deciders: Argus owner and Release Verification registry operator
- Supersedes: None
- Superseded by: None

## TL;DR

- The Argus owner approves exact proposal bytes and the publisher run attempt.
- The protected publisher signs the registration and separate review provenance.
- The registry operator opens the encrypted handoff and checks independent
  approvals before publication to the agreed target.

## Context

Argus owns the continuation assertion for Perfeng's catalog. Release
Verification owns registration trust, publication and discovery. Registration
v1 authenticates the exact registration document and scopes the signer to the
owner and consumer. Argus also needs an auditable approval for the eligibility
and route policy, the runner source, and the workflow that signed the proposal.

## Decision

The Argus owner reviews both proposal blobs at an immutable commit and the
preview that reproduces the pinned runner. The dedicated Ed25519 key lives in
a GitHub environment restricted to `main`, with owner review, self-review
prevention and administrative bypass disabled.

Sign the registration bytes under `rv-registration-v1` and a separate
`publisher.json` under `argus-registration-review-v1`. The latter binds the
proposal commit, the two blob digests, the workflow commit and the exact run
attempt URL. Encrypt the handoff to the operator's pinned RSA recipient
certificate before uploading it to public repository Actions.

The registry operator controls the recipient private key and the allowed-signers
entry for `stanimirivanov/stanimirivanov/argus`. Before publication the operator
checks the signed provenance and exact registration bytes against the retained
owner approval and verifies the target against the agreed live scope.

## Alternatives and consequences

Extending the registration payload to carry review evidence would require a
change to the Release Verification contract and its consumers. Separate
signatures preserve that contract and require the operator to retain and
verify both records.

## Compatibility, security and rollout

The existing registry commands handle signature verification, receipts and
discovery. The owner and operator verify the signer and recipient fingerprints
through their approved channel before configuring the publisher. Keep approvals
and decrypted evidence in the authorized evidence store. The
[integration runbook](../integrations/perfeng-catalog.md#register-the-continuation-assertion-for-release-verification)
defines activation and later lifecycle steps.

## Validation

Rehearse reproduction of the runner digest and publication to a disposable
registry. Check that the operator rejects signed evidence for a different
attempt, workflow commit or target, and that registry rejections leave
discovery unchanged. Live publication requires owner and operator approval.
