# Produce offline predictive benchmark evidence

## TL;DR

- Run `predictive-decisions` with a frozen index of prior completed controls, reviewed constraints and unlabeled candidate metadata.
- Feed each benchmark order to `predictive-ordered-schedule` with the same candidates, costs, setup and budget.
- Pin the Argus producer revision and interface versions, and retain the requests, responses and input digests.

## Decision evidence

Run this command from an Argus checkout:

```sh
go run ./cmd/predictive-decisions -training-index training.json -constraints constraints.json < candidates.json
```

The [decision training index](../../contracts/generated/predictive-decisions-training-index/v1/predictive-decisions-training-index.schema.json) names only prior complete control observations. An explicit empty `episodes` array requests reviewed cold-start costs and full-control abstention. All indexed feature cutoffs and control completions must precede `holdoutStart`. Targets must have a cutoff in `[holdoutStart, holdoutEnd)` and cannot share an episode ID or source pull request with any indexed observation. Every candidate must appear in the [reviewed constraints](predictive-cost.md) under the same episode and environment. The review supplies the target manifest digest and cold-start estimates.

| Request field | Value |
|:--|:--|
| `apiVersion` | `argus.dev/predictive-decisions-request/v1` |
| `episodes` | Array of `{id, featureCutoffAt, sourcePullKey, candidates}` objects |
| `candidates` | Array of `{id, repositoryKey, family, environment, decision}` objects |
| `decision` | `RUN_REQUIRED` or `SKIP_FOR_NOW` from the target decision |
| `featureCutoffAt` | RFC3339 timestamp matching the reviewed feature cutoff |

Use the same lowercase SHA-256 identities as predictive replay. Hash compact UTF-8 JSON with these property names and field order:

- `sourcePullKey` uses `{Provider, Host, ProviderRepositoryID, Number}` from the source pull request.
- `repositoryKey` uses `{Provider, Host, ProviderRepositoryID}` from the test repository.
- Candidate `id` uses `{Provider, Host, ProviderRepositoryID, Family, Adapter, Project, Environment, SuiteKey, TestKey}` from the test coordinates. Use JSON `null` for an absent project or environment coordinate. The candidate's required `environment` field identifies its reviewed scheduling environment.

The [decisions request](../../contracts/generated/predictive-decisions-request/v1/predictive-decisions-request.schema.json) and [response](../../contracts/generated/predictive-decisions/v1/predictive-decisions.schema.json) have separate portable schemas. The response version is `argus.dev/predictive-decisions/v1`. Its `costs` and `abstention` fields are the existing [stage cost](predictive-cost.md) and [abstention](predictive-abstention.md) artifacts. Costs use the prior controls' p90 test durations or the reviewed cold-start estimates. Calibrated probability and support use the existing chronological fit and calibration split. Unavailable calibration requires full control. Target outcomes and actual durations have no fields in the request, and the command rejects unknown fields.

`requestSha256`, `trainingIndexSha256`, and `costs.constraintsSha256` hash the exact candidate request, index, and review bytes. `trainingReplaySha256` hashes the compact nested `trainingReplay` object. It records the window, each training episode’s source repository, pull request, base, head, and cutoff, and each validated observation’s digest, group coordinates, control attempt, start, and completion. Retain the index, observations, candidate request and review for independent verification. Authenticate the completeness and scope of those inputs in the consuming workflow.

## Supplied-order schedule

```sh
go run ./cmd/predictive-ordered-schedule < schedule.json
```

```json
{
  "apiVersion": "argus.dev/predictive-ordered-schedule-request/v1",
  "budgetMs": 1000,
  "overheadMs": 50,
  "forceFullControl": false,
  "environments": [{"id": "worker", "setupMs": 100}],
  "checks": [
    {"id": "api", "environment": "worker", "durationMs": 600, "required": true, "prerequisites": []},
    {"id": "browser", "environment": "worker", "durationMs": 300, "required": false, "prerequisites": ["api"]}
  ],
  "order": ["browser", "api"]
}
```

The complete order contains each check ID exactly once, including required checks. Required roots are admitted in stable ID order, with prerequisites before dependents. Optional roots follow the supplied order. A closure whose marginal serial cost exceeds the remaining budget is deferred while subsequent candidates are still considered. Overhead is charged once from stage start, and setup is charged once before the environment's first selected check. A nonempty required closure that overruns the budget is retained in `required-over-budget` mode. If selector overhead alone exceeds the budget with an empty required closure, `overhead-over-budget` mode reports the charge and omits the optional checks.

The [schedule request](../../contracts/generated/predictive-ordered-schedule-request/v1/predictive-ordered-schedule-request.schema.json) and [response](../../contracts/generated/predictive-ordered-schedule/v1/predictive-ordered-schedule.schema.json) have separate portable schemas. The response version is `argus.dev/predictive-ordered-schedule/v1`. The response records the supplied `order`, `mode`, optional `fallbackReason`, sorted `requiredIds` and `omittedIds`, `estimatedDurationMs`, `overBudget` and `selected` in execution order. Each selected entry has `id`, `reason`, `startMs` and `endMs`. Reasons are `required`, `dependency`, `ranked` and `fallback`. Explicit full control sets `fallbackReason` to `abstention`, retains all candidates in `requiredIds` and schedules the mandatory prefix before remaining checks in the supplied order. Exhaustion of the existing portfolio work bound uses `optimizer-limit` and the same full-control coverage.

Budgets, overhead and setup are nonnegative integer milliseconds. Check durations are positive integers. Setup and check durations each have a maximum of 86,400,000 ms. The command accepts up to 100 environments, 10,000 checks and 100 prerequisites per check. Invalid references, cycles and incomplete orders fail before output.

## Compatibility

Both interfaces are additive, offline and bounded to 16 MiB per standard input or output document. They write one JSON result after validation and return an error for invalid input. The [existing portfolio command](predictive-portfolio.md) retains its diversity and ranking behavior. Release Verification owns its corpus, order construction, paired outcome scoring and comparison evidence. See [ADR-0101](../adr/0101-replay-externally-ranked-predictive-schedules.md).
