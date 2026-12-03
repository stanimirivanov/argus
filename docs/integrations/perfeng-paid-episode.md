# Enroll a Perfeng catalog control

## TL;DR

- Continue collecting the original provider window while the Argus route is under review.
- Freeze the exact OCI pair and full trusted discovery in private storage. Sign the original enrollment and independently retain the closed ledger digest before any control runs.
- Run the paired control on the reviewed workflow and worker. Retain every attempt and reconcile the CI owner's original receipt through Release Verification.
- The local rehearsal uses synthetic runs and the pilot cohort. A prospective paid episode requires an approved production OCI route, protected workflow, billing account and restricted evidence store.

## Prerequisites

Use Python 3.11 or newer, OpenSSH and an absolute executable path to a reviewed
`rv` build. The local regression uses the merged
[Release Verification revision](https://github.com/stanimirivanov/release-verification/tree/3b71af73a4314fabcb0c441a0e73d399ef4db8dc).
Use the reviewed [PR #61 revision](https://github.com/stanimirivanov/release-verification/pull/61)
for the restricted intake handoff.

The Perfeng owner and custodian authorize the cursor, original event exporter,
CI policy and restricted storage using the
[provider handoff guide](https://github.com/stanimirivanov/perfeng-control-plane/blob/main/docs/development/argus-intake.md).
Run the provider's verified handoff first. Keep collecting distinct revisions
and observed gaps during registration and runner setup. Select the first eligible
revision with approved, verified evidence. The source export closes on the original
delivery that identifies that revision. The corresponding ledger row may retain
an earlier eligible delivery for the same base and head. Keep all other ledger
rows through the closing delivery, including exclusions and build and enrollment gaps.

The registry operator applies the
[protected registration procedure](perfeng-catalog.md#register-the-continuation-assertion-for-release-verification)
and provides an authenticated export of the registry's complete `index.json`
from the agreed instance. Keep the export and acknowledgement receipts in an
operator-controlled private, immutable location. Argus makes an isolated copy
for discovery and control. Restrict write access to the evidence operator and
keep the copy and store outside the provider build's sandbox.

Use the proposed continuation assertion and any other required and optional Argus
checks in that target. The owner reviews the exact current registration receipts,
published document digests, source revision, executable digests, required flags,
criticality, prerequisite graph, seed, scenario and environment. A changed Argus
source or executable pin requires renewed owner approval and protected publication.
The published pilot digest from #332 uses a disposable provider test executable.
The production archive exposes the provider application and requires a fresh
reviewed PostgreSQL state, Kubernetes workloads, object store, fixture registry
and a scoped catalog-read principal. The producer's OCI receipt alone supplies
none of that configuration. Establish and review the production route before
paid activation.

## Freeze the enrollment

Stage original evidence as owner-only regular files named with lowercase
SHA-256 hex, in an owner-only directory. Records refer to these files as
`sha256:<hex>`. Include the provider handoff, source export, policy, event,
original build receipts and run responses, normalized pair receipt and OCI
archives. Review the handoff's archive, manifest, config and exact checkout
identities against the original provider files. Keep the backing artifact
coordinates in the restricted custody index.

Stage an inputs JSON object with the following fields.

| Field | Reviewed value |
| --- | --- |
| `handoff` | Digest of the output from the provider's original verified handoff. |
| `target` | The approved Release Verification target. |
| `workflow`, `workerClass` | An exact Argus workflow identity, `stanimirivanov/argus/.github/workflows/<file>.yml@<commit>`, and one reviewed paid worker class. |
| `eligible` | One entry for each discovered obligation, including optional and unrouted ones. |
| `routes` | Digest of the Argus operator's reviewed route array. |
| `maxProviderObservationAgeSeconds` | Required for paid capture. A positive integer approved by the owner that limits how old the provider-open observation can be when a route starts. |
| `enrollmentGaps` | For each omitted eligible revision with a verified build pair, the reviewed `sequence`, original `event` digest, specific `reason` and `evidence` digest of the original record supporting the reason. Omit the array when there are no such revisions. |

Each eligibility entry uses the Release Verification archive check fields
`registrationIdentity`, `required`, `criticality`, `prerequisites`, `seed`,
`environment` and `scenario` and adds `registrationRevision` from the receipt.
The seed and environment are staged digest references. The scenario defines
`configuration` and `startingConditions` string maps. Each route entry has
`owner`, `consumer`, `runner` and `command` as in Release Verification, and
`executable` (the `sha256:`-prefixed executable digest) and `providerFormat`
(`oci-archive/v1` for the paid route, `fixture/v1` for the local rehearsal).
Use a fixed absolute route executable, with the same digest in both registered
revision fields. An absent, fixture or superseded route remains a gap in the
frozen population and blocks paid execution.

Use a new private episode directory. Run this command from the reviewed Argus checkout.

```sh
umask 077
python3 tools/perfeng-episode/episode.py prepare \
  --mode paid --objects "$OBJECTS" --episode "$EPISODE" --rv "$RV" \
  --registry "$REVIEWED_REGISTRY_EXPORT" --inputs "$INPUTS_SHA256" --sequence "$LEDGER_SEQUENCE"
```

The operator reviews `prepared.json`, along with the exact `frozen-enrollment.json`,
original discovery, route array and `ledger.json` it pins. Review the original
source and profile with the producer and resolve distinct input errors in a
fresh episode directory. A skipped eligible revision with a verified build
pair requires a specific, owner-reviewed enrollment gap supported by retained
original evidence. The intake stream carries that reason and evidence digest.
Producer-reported build gaps stay in the ledger window. Keep an incomplete
closure and resume from the saved cursor if the original revision moves or
merges before enrollment. Continue the
cumulative provider collection according to its original rules.

## Retain approval and custody

Establish the allowed-signers file with role-specific keys obtained over their
approved channels. For each attestation sign the original JSON bytes with
OpenSSH `ssh-keygen -Y sign` in the `argus-perfeng-episode-v1` namespace. Stage
the original and signature and reference them in a JSON envelope
`{"document":"sha256:…","signature":"sha256:…"}`. Keep the signing keys outside
the worker and evidence store. The custodian independently retains the
original closed ledger bytes and the digest outside the episode directory before
the intake operator opens outcomes.

| Signer principal | Required signed fields |
| --- | --- |
| `argus-perfeng-owner` | `prepared` and `enrollment` digest references, the original ledger `event` and `buildReceipt`, `approvedAt`, `providerState`, and `providerObservedAt`. The state is the original authenticated GitHub PR response observed at or after approval, while the exact PR base and head are open. |
| `argus-perfeng-custodian` | `prepared`, independently retained `ledger` and `sourceExport` digest references, `throughSequence` from the original **source** export, and `closedAt`. |
| `argus-perfeng-worker` | `prepared`, `authorization`, `workflow`, `workerClass` and `runAttempt` (the immutable GitHub Actions `/attempts/<n>` URL). The paid attempt also pins `run` (original authenticated active GitHub Actions run-attempt response), `providerState` (fresh original authenticated GitHub PR response for this run), and `providerObservedAt`. |
| `argus-perfeng-worker` (completion) | `prepared`, `authorization`, the `reports` digest from final review, and trusted `completedAt` after the last retained attempt. |
| `argus-perfeng-billing` | The original normalized Release Verification paid cost export. `source` pins the separate original CI billing or metering receipt bytes. |

The authorization object has `owner` and `custodian` envelope objects. Obtain
the custodian's attestation and digest through the separate custody channel.
Times are original RFC 3339 observations. The owner-approved collector and
signers establish the evidence's authority. Digest and chronology checks establish
the consistency of the retained records.

## Capture on the approved worker

Install the invocation below in the dedicated Argus-owned protected
`workflow_dispatch` workflow on `main`, using its exact reviewed checkout and
the reviewed metered Linux x86-64 worker. Restrict workflow authorization,
deployment environment, billing account and immutable stage inputs before
dispatch. Deliver private inputs through the approved worker bootstrap. Set
`ARGUS_PERFENG_WORKER_CLASS` from the reviewed worker configuration. The
worker attestation ties the route authorization to that running Actions attempt
and a fresh provider-open observation made after it started and after custody.
The capture checks those originals against the Actions runtime and the
approved enrollment. The original run attempt must identify the reviewed
workflow file, with an optional `@main` or `@refs/heads/main` suffix. The
worker checks the owner-approved observation age immediately before starting
each route. If that age limit expires, retain the attempt and obtain a fresh
observation for a newly authorized run attempt. It has no scheduler, update
token or registry publisher.

```sh
umask 077
python3 tools/perfeng-episode/episode.py capture \
  --objects "$OBJECTS" --episode "$EPISODE" --rv "$RV" \
  --prepared "$PREPARED_SHA256" --authorization "$AUTHORIZATION_SHA256" \
  --signers "$ALLOWED_SIGNERS" --worker "$WORKER_ENVELOPE_SHA256"
```

The operator-owned route receives the normal `rv live` request and artifact
paths via `ARGUS_PERFENG_BUILD_RECEIPT`, `ARGUS_PERFENG_BASELINE_ARCHIVE`,
`ARGUS_PERFENG_CANDIDATE_ARCHIVE`, `ARGUS_PERFENG_SEED`,
`ARGUS_PERFENG_ENVIRONMENT` and `ARGUS_PERFENG_RUN_ATTEMPT`. The capture
verifies the approved file digests and passes private, read-only stage copies
of the receipt, archives, seed and environment. Verify the archive
and manifest digests, inspect that each loaded Linux AMD64 image's config
identity matches the receipt, and establish the reviewed starting conditions
independently for each execution. Run the exact registered assertion and return
the standard attempts to `rv live`. Use the receipt manifest SHA-256 without
its prefix as each attempt's provider pin. Retain the runtime's original load
and inspect records. Write an `images` array to the path in
`ARGUS_PERFENG_IMAGE_EVIDENCE`, with entries containing `producer`,
`attemptID`, `side`, `artifact`, `manifest`, `config`, `os` and
`architecture`. Completed attempts require matching image evidence. Use fresh,
equivalent state and a bounded route that fits the existing two-minute
Release Verification call. Keep untrusted provider processes isolated from
evidence, signing keys, metering credentials and trusted worker state.

Capture uses the frozen registry and the same private Release Verification
evidence directory for every attempt. It publishes the run record with its
attempt directory before dispatch and publishes completed report files
atomically. Interrupted runs keep their committed records and any reports
already published. A hidden pending path from a crash before publication is
outside the attempt history. Release Verification stdout has a 64 MiB limit
per invocation and stderr is discarded. A retry gets a new immutable workflow run
attempt and worker approval and keeps the original enrollment, snapshot, routes
and custody. Preserve raw reports, interrupted deliveries and inspection records
from each run. Keep contents and paid costs out of workflow summaries, public
artifacts and console logs. Changed configuration, discovery or pins require a
new review.

## Reconcile and hand off

Run `finish` to a new private output directory using the same prepared and
authorization references. The command publishes the directory together with
its complete output files, so it can be rerun at the same path after a crash
before publication. Review `reports.json` and the archival output with
the worker and billing owners. Have the worker sign completion only after a
complete paired control. Use the
[paid cost import guide](https://github.com/stanimirivanov/release-verification/blob/3b71af73a4314fabcb0c441a0e73d399ef4db8dc/docs/benchmark-archive.md#import-paid-costs-from-the-paired-control-workflow)
to reconcile the CI owner's original records for attempts, retries, setup and
selectors. Keep unknown charges and their source references visible. A measured
zero requires owner evidence. Provide the signed completion envelope and signed
normalized export envelope in a subsequent run.

```sh
umask 077
python3 tools/perfeng-episode/episode.py finish \
  --objects "$OBJECTS" --episode "$EPISODE" --rv "$RV" \
  --prepared "$PREPARED_SHA256" --authorization "$AUTHORIZATION_SHA256" \
  --signers "$ALLOWED_SIGNERS" --output "$NEW_OUTPUT" \
  --completion "$COMPLETION_ENVELOPE_SHA256" --billing "$BILLING_ENVELOPE_SHA256"
```

Omit either optional argument while the associated evidence is missing.
`archive.json` retains the original costless M2 archive. With a reviewed
billing export the operator gets `cost-import.json` with recorded gaps.
Restricted `intake-stream.json` from a paid enrollment can be placed in the
`streams` array in the #61 owner intake manifest after original evidence
review. It carries the closed ledger bytes, every revision through the custody
boundary, the original enrollment and any available reports, plus the separate
normalized export. Send the authorized Release Verification operator restricted
references to these records, the original meter receipt, immutable source
receipts and separate custody digest. Keep incomplete evidence explicit.
Rehearsal output stays in the pilot cohort and has no owner intake stream.

Run `make perfeng-episode-check RV=/absolute/path/to/rv` for the local synthetic
exercise of the complete freeze, guarded execution, retained retry and cost
import. Set `RV_INTAKE` to the reviewed #61 executable to additionally pass the
synthetic paid stream through native intake. For recovery from a partial run, inspect its private evidence before
authorizing a new attempt. Preserve the original attempt record even when it
contains a gap. Stop paid execution by withholding further worker authorization.
