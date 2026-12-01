# ADR-0101: Replay externally ranked predictive schedules

- Status: Proposed
- Date: 2026-12-01
- Milestone: M08 - Predictive optimization
- Deciders: Argus maintainers
- Supersedes: None
- Superseded by: None

## TL;DR

- Keep serial timing, mandatory closure and fallback in Argus.
- Provide the same scheduler for every benchmark order.
- Freeze Argus decision evidence before the benchmark joins target outcomes.

## Context

Release Verification compares different ranking policies under a single serial budget. The policies need the same cost and dependency accounting. Argus's existing portfolio command chooses its own ordering and applies capability diversity, which can change the order a caller supplied. The older evidence commands consume a labeled replay archive so they can measure historical quality.

## Decision

Publish the two offline interfaces in the [benchmark guide](../integrations/predictive-benchmark.md). Argus accepts a complete preference order and reuses its portfolio scheduling policy for mandatory dependencies, marginal setup, serial offsets and full control. A separate command produces costs and the calibrated abstention gate from completed prior controls, reviewed stage constraints and unlabeled target candidates. It binds the training index and observation digests. The consumer validates its scope and retains the producer revision and input provenance.

Release Verification owns its benchmark orders, outcome corpus and scoring. Argus owns the scheduler and predictive decision semantics.

## Alternatives considered

Copying the scheduler to the consumer would allow offsets and admissions to drift. Giving the consumer a labeled replay input would couple decision generation with outcome-bearing evaluation. Extending the existing portfolio command with order and input mode switches would combine distinct benchmark and portfolio workflows in one compatibility boundary.

## Compatibility and operations

The commands and their wire versions are additive. Existing evidence contracts, metrics and portfolio selection retain their semantics. Operation is local and read-only with no production dispatch, persistence or migration.

## Validation

Test exact order coverage, dependency cycles, shared setup and prerequisites, mandatory overruns and full control. Compare decision-only output with the existing historical decision artifacts for the same coordinates, and reject target outcomes and timings at input. Run the downstream comparison against the built Argus producer.
