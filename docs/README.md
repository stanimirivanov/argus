# Argus documentation map

## TL;DR

- Start with [CONTRIBUTING.md](../CONTRIBUTING.md) for workflow policy, then
  use this page to load only the sources relevant to the task.
- Product behavior belongs in the product definition; durable technical choices
  belong in ADRs; current structure belongs in the architecture overview.
- Development guides describe how to work in a particular area. They do not
  override product policy or accepted decisions.
- Update this map when a canonical document moves, a new documentation area is
  introduced, or a recurring task needs an explicit route.

## Purpose and authority

This page is the progressive-disclosure entry point for contributors and
coding agents. It routes readers to canonical sources; it is not another copy
of their policy. [CONTRIBUTING.md](../CONTRIBUTING.md) defines source priority,
technical requirements, escalation, and verification.
[AGENTS.md](../AGENTS.md) defines the primary skills workflow.

Read the rows that match the work. Do not bulk-read every guide or ADR unless
the change actually spans those concerns. When a change affects product
behavior or a dependency boundary, the product definition and architecture
overview are always relevant.

Read the [root glossary](../GLOSSARY.md) for domain terminology.

## Route by task

| Task or changed area | Read before changing it | Verify or consult as needed |
|:--|:--|:--|
| Product scope, test taxonomy, decision outcomes, or safety | [Product definition](product/product-definition.md) | [Research landscape](research/landscape.md), relevant [ADRs](adr/README.md) |
| Capability ownership, dependency direction, deployment boundary, or cross-product reuse | [Architecture overview](architecture/overview.md), [engineering standards](development/engineering-standards.md) | [ADR index](adr/README.md), `make architecture-check` |
| Go or TypeScript implementation and tests | [Engineering standards](development/engineering-standards.md) | Relevant capability documentation and `make verify` |
| Effect Schema, generated JSON Schema, wire contracts, or compatibility fixtures | [Contract workspace](../contracts/README.md), [ADR-0003](adr/0003-use-effect-schema-at-contract-boundaries.md) | Relevant integration guide, `make check` |
| Effect 4 / TypeScript 7 or DBOS 1.6 dependency migration | [ADR-0029](adr/0029-migrate-stable-contract-toolchain-without-wire-changes.md), [dependency policy](development/dependency-policy.md) | Shared fixtures, `make validate`, `make dbos-evaluate` |
| PostgreSQL schema, queries, migrations, or persisted meaning | [SQL migration criteria](development/sql-migrations.md), [PostgreSQL guide](development/postgresql.md), [ADR-0004](adr/0004-use-postgresql-and-embedded-forward-migrations.md) | Relevant evidence ADR, `make db-validate` |
| GitHub change ingestion or OpenAPI impact | [Architecture overview](architecture/overview.md), [ADR-0007](adr/0007-ingest-github-changes-as-bounded-immutable-evidence.md), [ADR-0008](adr/0008-derive-capability-impact-from-openapi-operations.md) | [Security policy](../SECURITY.md), capability tests |
| Opt-in durable change-workflow evaluation | [ADR-0028](adr/0028-evaluate-embedded-dbos-workflows-for-change-processing.md), [PostgreSQL guide](development/postgresql.md) | [Local start](development/local-start.md), `go test -tags=dbose2e -count=1 -timeout=10m ./cmd/control-plane` |
| DBOS evaluation rollout, compatibility, cost, or adoption | [Verdict and reproducible evaluation](development/dbos-evaluation-verdict.md), [rollout guide](development/dbos-rollout-evaluation.md), [completion plan](development/plans/dbos-evaluation-completion.md) | [ADR-0028](adr/0028-evaluate-embedded-dbos-workflows-for-change-processing.md), `make dbos-evaluate` |
| Test selection and execution planning | [ADR-0009](adr/0009-start-functional-api-selection-with-deterministic-safe-fallbacks.md), [ADR-0012](adr/0012-plan-execution-from-reviewed-repository-bindings.md), [ADR-0013](adr/0013-evaluate-selection-across-complete-execution-plans.md) | [GitHub Actions integration](integrations/github-actions-functional-api.md) |
| Functional UI capability selection | [ADR-0025](adr/0025-select-browser-tests-only-for-fully-covered-api-changes.md), [Architecture overview](architecture/overview.md) | [Functional UI guide](integrations/functional-ui-selection.md), M07 roadmap |
| Functional UI component-root selection | [ADR-0027](adr/0027-opt-in-browser-selection-from-declared-component-roots.md), [Architecture overview](architecture/overview.md) | [Functional UI guide](integrations/functional-ui-selection.md), M07 roadmap |
| Playwright UI catalog conformance | [ADR-0026](adr/0026-check-playwright-inventory-against-declared-tests.md), [Product definition](product/product-definition.md) | [Functional UI guide](integrations/functional-ui-selection.md), M07 roadmap |
| Functional API adapter execution | [Adapter protocol](integrations/functional-api-adapters.md), [ADR-0010](adr/0010-use-a-bounded-process-protocol-for-functional-api-execution.md) | [Playwright reference integration](integrations/reference-playwright-api.md), [GitHub Actions integration](integrations/github-actions-functional-api.md), adapter conformance tests |
| M08 predictive observation capture | [Observation guide](integrations/predictive-observations.md), [ADR-0039](adr/0039-capture-explicit-predictive-observations.md) | `make verify`, original CI input retention |
| M08 chronological dataset and replay | [Replay guide](integrations/predictive-replay.md), [ADR-0040](adr/0040-replay-predictive-evidence-with-a-fixed-temporal-cutoff.md) | `make verify`, archived observation index and source-plan audit |
| M08 deterministic baseline comparison | [Baseline guide](integrations/predictive-baselines.md), [ADR-0041](adr/0041-compare-predictive-baselines-with-training-only-signals.md) | `make verify`, held-out-label independence tests |
| M08 interpretable ranking baseline | [Ranking guide](integrations/predictive-ranking.md), [ADR-0042](adr/0042-train-a-causal-interpretable-ranking-baseline.md) | `make verify`, causal-history and held-out-label independence tests |
| M08 probability calibration | [Calibration guide](integrations/predictive-calibration.md), [ADR-0043](adr/0043-calibrate-predictive-risk-by-repository-and-family.md) | `make verify`, temporal split, sparse-cohort fallback, and held-out-label independence tests |
| M08 predictive abstention | [Abstention guide](integrations/predictive-abstention.md), [ADR-0044](adr/0044-abstain-on-weak-predictive-evidence.md) | `make verify`, full-control fallback and held-out-label independence tests |
| M08 stage cost and reviewed constraints | [Cost guide](integrations/predictive-cost.md), [ADR-0045](adr/0045-estimate-stage-cost-from-reviewed-constraints.md) | `make verify`, chronology, review binding, resource and dependency graph tests |
| M08 portfolio selection and serial scheduling | [Portfolio guide](integrations/predictive-portfolio.md), [ADR-0046](adr/0046-schedule-diverse-budgeted-portfolios.md) | Budget, diversity, dependency, fallback and portable schedule tests |
| M08 supplied benchmark orders and decision-only evidence | [Benchmark guide](integrations/predictive-benchmark.md), [ADR-0101](adr/0101-replay-externally-ranked-predictive-schedules.md) | Required closure, ordered admission, unlabeled decisions and input provenance |
| M08 shared staged-execution invariants | [Staged-execution guide](integrations/staged-execution.md), [ADR-0047](adr/0047-define-shared-staged-execution-invariants.md) | Execution partition/correlation tests, architecture gate, strict v1 compatibility |
| M08 functional API staged execution | [Staged API guide](integrations/functional-api-staged.md), [ADR-0048](adr/0048-opt-in-functional-api-staged-execution.md) | Exact-stage CLI/contract tests, `make api-validate`, `make db-validate`, `make validate` |
| M08 browser staged execution | [Staged browser guide](integrations/browser-staged.md), [ADR-0049](adr/0049-opt-in-browser-staged-execution.md) | Exact discovery/project/environment tests, `make ui-validate`, `make db-validate`, `make validate` |
| M08 staged safety and cost | [Safety report guide](integrations/predictive-safety.md), [ADR-0050](adr/0050-report-explicit-staged-safety-observations.md) | `make predictive-validate`, real API/browser campaigns, `make validate` |
| M08 owner-policy promotion | [Promotion guide](integrations/predictive-promotion.md), [ADR-0051](adr/0051-gate-staged-promotion-by-owner-policy.md) | `make predictive-validate`, API/browser planner authority and fallback tests, `make validate` |
| Repair proposal, validation, publication, or review evidence | [Adaptation protocol](integrations/functional-api-adaptation.md), relevant ADRs 0014 through 0019 and 0032 through 0033 in the [ADR index](adr/README.md) | [Security policy](../SECURITY.md), adaptation fixtures and tests |
| Build, CI, repository policy, agent guidance, or developer experience | [Harness guide](development/harness.md), [developer quickstart](development/developer-quickstart.md) | [Dependency policy](development/dependency-policy.md), `make docs-check`, `make verify`, `make validate` |
| Host-managed task scope or recorded agent verification | [Agent harness runner](../tools/agent-harness/README.md), [harness guide](development/harness.md) | `go test ./tools/agent-harness`, host isolation follow-up |
| Start the local control plane or prepare the DBOS evaluation | [Local start](development/local-start.md), [developer quickstart](development/developer-quickstart.md) | [PostgreSQL guide](development/postgresql.md), [ADR-0028](adr/0028-evaluate-embedded-dbos-workflows-for-change-processing.md) |
| Dependency admission, upgrades, licensing, or vulnerability response | [Dependency policy](development/dependency-policy.md) | [Security policy](../SECURITY.md), `make supply-chain` |
| M09 Perfeng catalog synchronization and publication | [Catalog integration](integrations/perfeng-catalog.md), [ADR-0052](adr/0052-pin-perfeng-catalog-validation.md), [ADR-0053](adr/0053-fetch-authorized-catalogs-for-inspection.md), [ADR-0054](adr/0054-publish-immutable-performance-catalogs-atomically.md) | Pinned artifact, HTTP/CLI, complete-snapshot and atomic persistence tests, `make validate`, `make db-validate` |
| M09 reviewed performance selection | [Reviewed selection and operator CLI](integrations/performance-selection.md), [ADR-0055](adr/0055-select-reviewed-performance-workload-targets.md), [PR5 delivery plan](development/plans/m09-pr5-performance-selection.md) | Codec/binding conformance, selector, pinned evidence, scoped CLI and command smoke tests, `make generate-contracts`, `make validate` |
| M09 request intent and provider messages | [Request contract boundary](integrations/perfeng-requests.md), [ADR-0056](adr/0056-pin-perfeng-integration-messages.md), [PR7 delivery plan](development/plans/m09-pr7-performance-requests.md), [PR8 delivery plan](development/plans/m09-pr8-performance-dispatch.md), [PR9 delivery plan](development/plans/m09-pr9-performance-lifecycle.md) | Pinned exchange, HTTP correlation/recovery, lifecycle ordering/conflicts, rejection, ownership and architecture tests; `make validate` |
| M09 analysis artifacts and publication claims | [Analysis integration](integrations/perfeng-analysis.md), [ADR-0082](adr/0082-validate-native-analysis-with-independent-outcomes.md), [ADR-0083](adr/0083-pin-request-linked-analysis-publications.md) | Pinned bytes, independent outcomes, closed-family/context/native consistency and owned offline codec tests; `make validate` |
| M09 publication admission correlation | [Admission binding](integrations/perfeng-analysis.md#publication-admission-binding), [ADR-0084](adr/0084-bind-publications-to-frozen-admission.md) | Full frozen context/scope/public Run, rejected/forged settlement, timing and exact byte ownership tests; `make validate` |
| M09 frozen native policy claims | [Native policy boundary](integrations/perfeng-analysis.md#native-policy-claims), [ADR-0085](adr/0085-validate-frozen-native-policy-claims.md) | Pinned bytes, exact optional thresholds, ambiguous rule/bound, version and bounded JSON tests; `make validate` |
| M09 protected native review inputs | [Protected review bundle](integrations/perfeng-analysis.md#protected-native-review-bundle), [ADR-0086](adr/0086-load-protected-native-review-bundles.md) | Request/admission/native/policy pins, reviewer/provenance, ownership, malformed file, bounded read and cancellation tests; `make validate` |
| M09 reviewed report conformance | [Report verifier](integrations/perfeng-analysis.md#reviewed-report-conformance), [ADR-0087](adr/0087-verify-reviewed-analysis-conformance.md) | Exact bytes, native/provenance, rule/section/baseline, timing, ownership and cancellation tests; `make validate` |
| M09 authenticated publication reads | [Publication lookup](integrations/perfeng-analysis.md#authenticated-publication-lookup), [ADR-0088](adr/0088-fetch-authenticated-analysis-publications.md) | Pinned API, admission preflight, exact bytes/scope, limits, status/retry hints, redirects/cookies and cancellation; `make validate` |
| M09 scoped S3 report retrieval | [Report retrieval](integrations/perfeng-analysis.md#scoped-s3-report-retrieval), [ADR-0089](adr/0089-retrieve-reviewed-reports-through-scoped-s3-access.md) | Signed exact-object reads, allowlist/review preflight, byte/time bounds, conformance and safe failure tests; `make validate` |
| M09 inward analysis evidence | [Owned analysis evidence](integrations/perfeng-analysis.md#inward-reviewed-analysis-evidence), [ADR-0090](adr/0090-preserve-inward-reviewed-analysis-evidence.md) | Exact byte ownership/digests, deterministic metadata pins, bounds, conversion/conformance and cancellation; `make validate` |
| M09 analysis retention schema | [Retention boundary](integrations/perfeng-analysis.md#analysis-retention-schema), [ADR-0091](adr/0091-guard-append-only-analysis-retention.md) | Upgrade, direct SQL bindings/digests, cross-family uniqueness, run consistency, capacity, precision and immutability; `make validate`, `make db-validate` |
| M09 atomic analysis storage | [Append/read boundary](integrations/perfeng-analysis.md#atomic-analysis-append-and-exact-reads), [ADR-0092](adr/0092-append-and-read-scoped-analysis-evidence-atomically.md) | Replay/conflict, scope, authoritative revalidation, rollback, capacity, corruption and reopen; `make validate`, `make db-validate` |
| M09 public performance decision projection | [Public metadata contract](integrations/performance-decision-projection.md), [ADR-0098](adr/0098-define-public-performance-decision-projection.md) | Closed Effect/generated schema, independent outcomes and disclosure bounds; [protected exporter](integrations/performance-evidence-export.md) and disposable read-only database tests |
| M09 bounded analysis projection | [Scoped projection](integrations/perfeng-analysis.md#scoped-independent-analysis-projection), [ADR-0093](adr/0093-project-bounded-scoped-analysis-history.md) | Independent outcomes, conflict/ownership/budget, scoped snapshot concurrency and zero partial failure; `make validate`, `make db-validate` |
| M09 protected analysis resources | [Linux resource preparation](integrations/perfeng-analysis-resources.md) | No-link private-file checks, CA-backed TLS and disabled preparation |
| M09 analysis runtime configuration | [Protected configuration](integrations/perfeng-analysis.md#protected-analysis-configuration-validation), [ADR-0097](adr/0097-validate-protected-analysis-configuration.md) | Disabled getter isolation, explicit scope/credentials, resource syntax and bounded policy; no activation |
| M09 analysis artifact validation | [Analysis boundary](integrations/perfeng-analysis.md), [ADR-0082](adr/0082-validate-native-analysis-with-independent-outcomes.md) | Published schema/fixture checksums, independent outcomes, malformed/contradictory evidence; `make validate` |
| Argus-to-SRE change-evidence handoff | [ADR-0100](adr/0100-publish-artifact-first-change-evidence.md), [incident-intelligence boundary](architecture/overview.md#incident-intelligence-boundary) | Producer scope and replay requirements |
| Milestone or issue planning | [Milestones](roadmap/milestones.md), [CONTRIBUTING.md](../CONTRIBUTING.md) | [M01–M07 completion plan](development/plans/m01-m07-implementation-completion.md), relevant product and architecture sources |
| Research or competitive claims | [Research landscape](research/landscape.md) | Primary sources recorded with the claim |
| Vulnerability reporting or security-sensitive behavior | [Security policy](../SECURITY.md) | Product safety rules, relevant ADRs and integration guides |
| M09 cancellation and explicit reruns | [Request integration](integrations/perfeng-requests.md), [ADR-0070](adr/0070-bind-cancellation-http-to-frozen-request-context.md), [PR10 delivery plan](development/plans/m09-pr10-cancellation-reruns.md) | Cancellation correlation, status/state, late delivery, terminal races and fresh-identity review; `make validate` |

## Canonical collections

- [Product](product/product-definition.md) defines supported outcomes, test
  taxonomy, adaptation classes, safety gates, and non-goals.
- [Architecture](architecture/overview.md) describes current capabilities,
  information flow, trust boundaries, and cross-product relationships.
- [Development](development/) contains the engineering, environment,
  dependency, database, migration, and harness guides.
- [Integrations](integrations/) contains executable protocols and CI-facing
  workflows for external adapters.
- [Decisions](adr/README.md) records durable choices and their lifecycle.
- [Roadmap](roadmap/milestones.md) groups delivery into outcome milestones and
  coherent pull-request slices.
- [Research](research/landscape.md) records evidence, alternatives, and open
  questions; it is not normative product policy.
- [Security](../SECURITY.md) defines vulnerability reporting and contribution
  expectations. [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md) defines community
  behavior.
- [Proposal decomposition](proposal.md) is a provenance record. Follow its
  canonical destination links instead of treating it as current policy.

## Keeping the map useful

A change MUST update this page when it adds, renames, moves, or removes a
canonical source or creates a recurring task that lacks a clear route. Avoid
listing implementation details that will drift quickly. `make docs-check`
checks documentation structure and repository-local links; semantic ownership
and stale guidance still require review.
