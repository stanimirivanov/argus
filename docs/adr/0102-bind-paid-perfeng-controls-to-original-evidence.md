# ADR-0102: Bind paid Perfeng controls to original evidence

- Status: Proposed
- Date: 2026-12-03
- Milestone: M09 - Perfeng integration
- Deciders: Argus owner, CI owner and evidence custodian
- Supersedes: None
- Superseded by: None
- Related: [ADR-0101](0101-protect-perfeng-catalog-registration.md),
  [Argus #333](https://github.com/stanimirivanov/argus/issues/333) and
  [Release Verification #57](https://github.com/stanimirivanov/release-verification/issues/57)

## TL;DR

- Bind the exact provider event, OCI pair, full discovery and reviewed policy before any paid control.
- Require distinct owner approval, ledger custody, worker and billing attestations.
- Reuse the provider handoff, Release Verification's live comparison, archive and paid-cost import.

## Context

The qualification runner exercises a disposable provider executable. The
prospective holdout uses OCI archives from actual baseline and candidate
builds. Registry changes, later reconstructions of enrollment and unreviewed
worker or billing substitutions would make a paid pair unsuitable for intake.

## Decision

Use an operator-driven offline preparation command and a guarded invocation
from a reviewed Argus-owned paid workflow. Freeze a private registry export
and all of its applicable checks before control. Pin the exact producer ledger
and retain its digest separately with the ledger custodian. Require the owner's
signature on the prepared evidence, plus original authenticated observations
showing the exact PR revision open at approval and on the authorized worker
attempt. Use the existing Release Verification commands and keep interrupted
attempts in the retained evidence. Verify original billing bytes against the
billing owner's separate export and retain unknown costs.

Accept OCI controls only from reviewed routes that bind their observations to
the loaded manifest and config. Require the OCI route owner to reproduce the
reviewed seed and run both images under equivalent fresh conditions on the
authorized worker class. Keep credentials and unreleased outcomes in restricted
storage. Local fixtures remain in the pilot cohort.

## Consequences

The native intake accepts the original ledger, enrollment and cost export
without changing the Release Verification schema. Owners can retain evidence
gaps before infrastructure exists. Live activation requires the production
catalog environment, scoped authentication, immutable registry registration,
owner approvals, controlled workflow and attributable metering described in
the [operator procedure](../integrations/perfeng-paid-episode.md).
