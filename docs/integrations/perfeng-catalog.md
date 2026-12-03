# Perfeng catalog synchronization and publication

## TL;DR

- M09-PR4a validates the complete public `performance-catalog/v1` projection offline.
- Supply trusted provider, principal, producer version and observation time separately.
- Validation establishes consistency, never authentication or launch permission.
- M09-PR4b adds authenticated fetching and read-only operator inspection.
- M09-PR4c adds opt-in atomic PostgreSQL publication and stored-current inspection.
- Apply migrations before publication; stored evidence grants no execution authority.
- Review the [Release Verification proposal](#register-the-continuation-assertion-for-release-verification)
  before activating the protected Argus publisher.

## Pinned boundary

The consumer-owned adapter is
[`internal/performance/adapters/perfeng`](../../internal/performance/adapters/perfeng).
It embeds the published JSON schema from
[`perfeng-contracts` commit 041273947703542f7fe22eab838c176df5517974](https://github.com/stanimirivanov/perfeng-contracts/tree/041273947703542f7fe22eab838c176df5517974),
bundle 0.24.0. The provider reference implementation is
[`perfeng-control-plane` commit c1893b30d6a03eac346463d667b020f4430c74b1](https://github.com/stanimirivanov/perfeng-control-plane/tree/c1893b30d6a03eac346463d667b020f4430c74b1).
No provider implementation or TypeScript sources are imported. Existing
`jsonschema/v6` validates the schema locally; no dependency is added.

Copied schema and fixture bytes live in the adapter's `snapshot/` directory.
`TestPublishedArtifactsRemainPinned` checks upstream SHA-256 values; updates require
reviewing the upstream contract and updating provenance and conformance tests together.
The upstream Apache-2.0 license accompanies those artifacts. This is an external
contract pin, not an Argus Effect Schema source or generated test-catalog contract.

## Validation and caller responsibilities

`Validate` accepts an ordered set of raw JSON pages, independent `Expectations`
and a nonzero observation instant. It checks schema and unknown fields, unambiguous
JSON and Unicode, matching snapshot metadata, cursor continuity, page/item counts,
canonical ordered-resource SHA-256, issuer/principal/producer scope, freshness,
unique current identities, exact reference closure, reciprocal workload/profile
membership, active dependencies and approved baseline context. Resource identity
includes kind and issuer; names never authorize a mapping.

The provider contract permits at most 1,000 pages and 100 resources/page. Argus
additionally limits input to 2 MiB/page, 64 MiB/snapshot and 32 JSON nesting levels.
Complete empty snapshots and explicit retirement history are valid. A null baseline
is explicit absence, not implicit approval. Errors omit provider-controlled values.

The caller owns immutable page bytes during validation. Successful validation
publishes no state and grants no execution eligibility. Authentication must establish
the independently configured principal scope; the digest proves consistency rather
than external artifact provenance. Recheck freshness at eventual publication/use.
Expiry is exclusive, generation inclusive. Fixtures use the frozen upstream instant
2026-10-22T12:00:00Z; production callers must supply their actual trusted clock.

## Authenticated operator inspection

Inject `ARGUS_PERFENG_TOKEN` through the operator's secret environment. The provider
must explicitly grant that credential `catalog:read`. Credentials are never CLI
arguments. Independently review the endpoint, provider issuer, principal issuer/ID,
producer ID and accepted version; do not derive them from a fetched page.

```sh
go run ./cmd/performance-catalog -endpoint https://perfeng.example/v1/performance-catalog -issuer https://provider.example/identity -principal-issuer https://auth.example/tenant -principal-id argus-service -producer-version 1.0.0
```

`-producer-id` defaults to `perfeng-control-plane`; other scope/version options are
required. The endpoint is the full reviewed URL, including any deployment prefix.
It must use HTTPS; development HTTP accepts literal loopback IPs only, not DNS
names. Embedded credentials, queries and fragments are rejected. TLS uses the
normal trusted roots; the CLI provides no TLS verification bypass.

The command writes a JSON array of complete validated pages to stdout after success.
Help/version work without credentials. Exit codes are 0 for success, 1 for fetch,
validation or output failures, and 2 for invalid command syntax. Failed fetches
write no snapshot bytes. Default inspection opens no database connection. There is
no background refresh or workload launch. Shell output redirection is not atomic
publication; do not use an existing evidence file as the direct redirection target.

All redirects are rejected, including same-origin redirects. Cookies are disabled;
every page uses the same bearer credential and configured endpoint, with the opaque
cursor safely encoded as its only query parameter. Enumeration is limited to 1,000
pages/attempt, 2 MiB/response body, 64 MiB across attempts, 10 seconds/request and 30
seconds overall. Cancellation covers the operation and response reads. Freshness
is checked with the actual clock after fetching the complete view and again after
validation, before returning pages.

One HTTP 410 restarts enumeration from the initial endpoint and discards all prior
pages; a second 410 fails. Provider caches are process-local, so deployments need
instance affinity during pagination that does not depend on cookies, such as a
reviewed endpoint routed to one instance. HTTP 401/403 requires credential/scope review;
404 requires endpoint/publication configuration review. HTTP 429/503 is reported
without automatic retry: retry later according to deployment policy. Timeouts,
malformed, mixed, partial or stale responses produce errors without exposing remote
bodies, credentials or cursor URLs. Failures never represent an empty catalog.

## Atomic publication and stored inspection

Set `ARGUS_DATABASE_URL` through the deployment secret environment and apply
`go run ./cmd/migrate` with migration credentials before using database modes.
Then use the ordinary restricted runtime role. Roles require schema USAGE,
SELECT/INSERT on performance snapshots/resources, SELECT/INSERT/UPDATE on current,
and function execution. Do not grant runtime schema ownership, DDL or TRUNCATE.

```sh
go run ./cmd/performance-catalog -publish -endpoint https://perfeng.example/v1/performance-catalog -issuer https://provider.example/identity -principal-issuer https://auth.example/tenant -principal-id argus-service -producer-version 1.0.0
go run ./cmd/performance-catalog -stored -issuer https://provider.example/identity -principal-issuer https://auth.example/tenant -principal-id argus-service
```

`-publish` fetches all pages, revalidates them, then atomically stores immutable
evidence, relational resource identities/lifecycle and the scoped current pointer.
Output is `{"created":true,"pages":[...]}` from durable readback. Exact replay
returns `created:false` and never repoints current. The store also accepts exact
historical/expired replays; live fetching/import still requires fresh source pages.
A snapshot ID is immutable within provider/principal scope: changes to
revision, metadata, content or schema pin conflict. A new ID must be fresh at the
database clock and have a strictly newer generation instant; equal/older generations
are rejected. Scope serializes concurrent writers, with freshness rechecked at commit.

Failed fetching, validation or transactions retain the prior view and all history.
An empty complete refresh advances current to empty membership; removed resources
cease current membership while their evidence remains. Explicit retirement is
preserved. No selection, eligibility or execution is inferred from stored references.
Identity fields cannot contain NUL; labels remain opaque source evidence. Source
pages are canonical UTF-8 bytes, with relational keys stored separately. Fingerprints
are versioned; timestamps use UTC microsecond database precision.

`-stored` emits the current page array without contacting Perfeng or requiring its
token, endpoint or producer version. It is mutually exclusive with `-publish`.
Current means last published: expired evidence remains inspectable and its original
expiry is retained. A missing scope returns an error, never an empty success.
Database credentials confer trusted service authority; scope filters and composite
keys are not tenant authentication. Deployment owns role restrictions and clocks.

Cancellation/deadlines propagate, lock waits are bounded to five seconds and each
database operation to fifteen seconds. Errors exclude SQL details and credentials.
Commit can succeed before readback/stdout fails: inspect stored current and retry
the same source snapshot to resolve ambiguity. Do not assume an output failure
rolled back publication. Rollback disables `-publish` and retains additive tables;
there is no destructive down migration or automatic startup DDL.

## Verification

Run `go test -vet=off ./internal/performance/... ./internal/architecture`
and `make validate`. Executable metadata/exit smoke tests cover the inspection
command. HTTP tests exercise loopback authentication, opaque cursors, bounded
restart, redirects, cancellation, stale/wrong scope and invalid/oversized responses.
Run `make db-validate` with a disposable loopback PostgreSQL 17.11 server through
`ARGUS_TEST_POSTGRES_URL`. Tests cover full HTTP-to-publication flow, retained views
on failure, replay/conflict, concurrent writers, rollback, empty/retired membership
and immutable resource guards, as well as the complete migration/upgrade chain.
See [ADR-0052](../adr/0052-pin-perfeng-catalog-validation.md) and
[ADR-0053](../adr/0053-fetch-authorized-catalogs-for-inspection.md) and
[ADR-0054](../adr/0054-publish-immutable-performance-catalogs-atomically.md).

## Release Verification compatibility pilot

The Argus-owned `cmd/performance-catalog-pilot` reads disposable build pins from
the authorized request and runs the same `cataloghttp.Source.Fetch` used by
`performance-catalog`. The two-page scenario requires the pinned checkout smoke
profile and approved baseline on the final page. The single-page control
requires the same profile and baseline in one complete page. An observed
premature final page counts as an assertion failure only if the real reader
rejects the incomplete snapshot and returns no pages. Authorization refusals
and unavailable responses leave the check unverified.

The runner uses Perfeng's public contract example and test-only provider
binaries. A replay case carries synthetic response bodies and normalized cursor
queries. No headers, bearer credentials or live endpoint origins enter the
case. Offline execution feeds that request sequence through the same HTTP
reader using a closed transport and a fixed fixture clock. It exercises the
reader's publication precondition. Durable store behavior is covered separately
by the `performance-catalog` integration tests.

Build the runner on Linux amd64 with the Go version in `go.mod` and
`CGO_ENABLED=0 go build -trimpath -buildvcs=false ./cmd/performance-catalog-pilot`.
Dispatch **Replay performance catalog finding** from the corresponding Argus
revision with the published provider detail URL and the reviewed Release
Verification commit. The provider detail pins the exact runner binary and
capture digest. The offline result preserves the linked live finding even
when the capture cannot be replayed.

## Register the continuation assertion for Release Verification

The [registration proposal](perfeng-catalog-registration.json) and
[eligibility proposal](perfeng-catalog-registration-policy.json) are review
inputs for [Argus #332](https://github.com/stanimirivanov/argus/issues/332).
They propose the `performance-catalog` target, the `continuation` assertion, a
required check with criticality `unknown`, and the `argus-catalog-ci` route.
Activation needs approval of these exact pins and policy fields by the Argus
owner, agreement on the live target, and a scoped grant from the operator of
the approved Release Verification registry.

The eligibility proposal pins the Argus source commit. The publisher preview
and local rehearsal build the Linux AMD64 runner from a Git archive of that
commit with the exact Go version in its `go.mod` and the locked modules. They
check the built executable's SHA-256 against both `consumerRevision` and
`assertionRevision`. Required status, criticality and the route tuple belong to
enrollment policy. Release Verification's registration schema carries the
runner identity and the two digest fields. The proposed trust boundary is
described in [ADR-0101](../adr/0101-protect-perfeng-catalog-registration.md).

### Exercise the proposal locally

Build `rv` from the reviewed
[Release Verification source](https://github.com/stanimirivanov/release-verification/tree/3b71af73a4314fabcb0c441a0e73d399ef4db8dc)
using its Go toolchain and `go build -o rv ./cmd/rv`. With Git, Bash, jq,
OpenSSH, OpenSSL, GNU coreutils and the exact Argus Go version available as
`go` on PATH, run the disposable verification.

```sh
bash scripts/check-perfeng-catalog-registration.sh /path/to/rv
```

The check uses temporary keys and a temporary registry. It verifies the
reproduced runner digest, registration preview, byte-for-byte handoff and
discovery of every obligation in the target. It rejects changed review inputs,
signed evidence for another run attempt, workflow commit or target, a
different publisher key, an altered envelope, and a key approved only for a
different consumer principal. The check leaves the registry unchanged after
failed publications.

### Configure the protected publisher

After the owner and operator agree on the live instance and pins, pin the
dedicated Argus publisher's Ed25519 public key at
`docs/integrations/perfeng-catalog-registration-publisher.pub`. Pin the
operator's RSA encryption certificate in PEM format at
`docs/integrations/perfeng-catalog-registry-recipient.pem`. Verify both
fingerprints with their owners over the approved trust channel. The registry
operator keeps the recipient's private key on the restricted side of the
handoff. Configure both public files on `main` through owner review.

Configure the GitHub environment `perfeng-registration-publisher` to allow
deployments only from `main`, require the Argus owner to review deployments,
prevent self-review, and disable administrative bypass. Store the dedicated
signing key as the environment secret `RV_ARGUS_REGISTRATION_SIGNING_KEY`.
The signing job verifies it against the pinned public key. The preview
workflow can run without this secret. Keep it scoped to the protected
environment.

Prepare the owner-review record from the exact proposal commit on `main`.
Compute SHA-256 over each Git blob without changing its bytes, including
the final newline. The owner requests review for the proposal commit and
both digests.

```sh
gh workflow run perfeng-catalog-registration.yml --repo stanimirivanov/argus --ref main \
  -f revision="$PROPOSAL_COMMIT" -f document_sha256="$DOCUMENT_SHA256" -f policy_sha256="$POLICY_SHA256"
```

The request starts a separate run as GitHub Actions so that the owner can
review it with self-review blocked. Approve the protected job after reviewing
its publisher workflow commit, the proposal commit, the reproduced runner
digest, the Release Verification preview, and the eligibility and route
proposal. Retain the immutable publisher run attempt URL, including
`/attempts/<attempt>`, and the full publisher workflow commit in the approval.
A changed pin or another attempt requires a fresh review.

The job signs the exact registration under the `rv-registration-v1`
namespace. Its separate signature over `publisher.json` in the
`argus-registration-review-v1` namespace binds both proposal digests,
the proposal commit, the workflow commit and the immutable run attempt URL.
The public repository's Actions artifact contains only the CMS-encrypted
bundle for the operator. Keep the approval and the decrypted records in the
authorized evidence store.

### Acknowledge and discover on the approved instance

The registry operator grants the dedicated public key the exact Release
Verification principal `stanimirivanov/stanimirivanov/argus` through the
operator-controlled allowed-signers file. Release Verification checks this
owner and consumer scope. Argus's publisher additionally restricts the
provider, assertion ID, runner and disclosure. The operator checks the
agreed target before publication.

Open the sealed artifact in the restricted evidence store. Set
`PROPOSAL_COMMIT`, `DOCUMENT_SHA256`, `POLICY_SHA256`,
`APPROVED_WORKFLOW_REVISION` and `APPROVED_PUBLISHER_RUN` from the retained
owner approval. Set `APPROVED_TARGET` from the operator's approved live scope
and use the independently approved `ALLOWED_SIGNERS` file. Set
`APPROVED_ARGUS_CHECKOUT` to an operator-controlled Argus checkout containing
the approved workflow commit. The verifier from that commit checks the review
signature, the approved commits and run attempt, both file digests, the exact
envelope bytes and the approved target before Release Verification checks the
registration signature and publishes the registration.

```sh
set -euo pipefail
umask 077
mkdir opened
openssl cms -decrypt -binary -inform DER -recip registry-recipient.pem \
  -inkey "$RECIPIENT_PRIVATE_KEY" -in argus-registration.cms -out registration.tar
for record in eligibility.json publisher.json publisher.sig registration.json registration.sig registration-envelope.json; do
  tar -xOf registration.tar "$record" > "opened/$record"
done
git -C "$APPROVED_ARGUS_CHECKOUT" cat-file blob \
  "$APPROVED_WORKFLOW_REVISION:scripts/verify-perfeng-catalog-registration-handoff.sh" |
  bash -s -- opened "$ALLOWED_SIGNERS" "$PROPOSAL_COMMIT" "$DOCUMENT_SHA256" "$POLICY_SHA256" \
    "$APPROVED_WORKFLOW_REVISION" "$APPROVED_PUBLISHER_RUN" "$APPROVED_TARGET"
rv registration publish --store "$REGISTRY_STORE" --signers "$ALLOWED_SIGNERS" \
  < opened/registration-envelope.json > receipt.json
jq '{number, head: .pull_request.head.sha}' "$PROVIDER_EVENT" |
  rv registration discover --store "$REGISTRY_STORE" \
    --provider stanimirivanov/perfeng-control-plane --target "$APPROVED_TARGET" > snapshot.json
jq -e --arg digest "$DOCUMENT_SHA256" --slurpfile receipt receipt.json '
  $receipt[0].registrationRevision == $digest and any(.obligations[];
    del(.status) == $receipt[0])' snapshot.json
```

The receipt's `registrationRevision` must equal the reviewed document
SHA-256. The full response must contain that same receipt in the matching
provider and target scope. Run discovery without a capability filter, and
retain the complete trusted response for the exact provider PR head.
Reconcile every obligation with the enrollment policy, including optional
checks, prerequisites, seed, environment and scenario. For this assertion,
the authorized route uses the pinned executable with the verified disposable
baseline and candidate builds and approved `--seed` file. Omit
`--single-page`. The catalog runner reports `single-page=false` and identifies
the seed by its digest.

Use the [paid episode procedure](perfeng-paid-episode.md) to enroll an exact
production OCI pair once its distinct runner route is approved.

Verify the altered-document and wrong-principal rejection cases through the
approved instance under the operator's authorization. Verify that neither
rejected submission issues a receipt or alters discovery. Retain restricted
references to the owner approval, publisher run, signed bytes, publication
receipt, full discovery and rejection evidence. Use the operator's
[registration lifecycle](https://github.com/stanimirivanov/release-verification/blob/3b71af73a4314fabcb0c441a0e73d399ef4db8dc/docs/registration.md#update-retire-and-restore)
procedure for any later replacement or retirement.
