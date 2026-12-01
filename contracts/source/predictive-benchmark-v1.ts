import { Schema } from "effect";
import { PredictiveAbstentionV1 } from "./predictive-abstention-v1.js";
import { PredictiveStageCostV1 } from "./predictive-cost-v1.js";
import { LocalKey } from "./repository-descriptor-v1.js";
import { Timestamp } from "./timestamp.js";

const Digest = Schema.String.check(Schema.isPattern(/^[0-9a-f]{64}$/u));
const GitRevision = Schema.String.check(Schema.isPattern(/^(?:[0-9a-f]{40}|[0-9a-f]{64})$/u));
const Nonempty = Schema.String.check(Schema.isMinLength(1));
const Count = Schema.Int.check(Schema.isGreaterThanOrEqualTo(0));
const Positive = Schema.Int.check(Schema.isGreaterThan(0));
const Duration = Count.check(Schema.isLessThanOrEqualTo(86400000));
const IDs = Schema.Array(Nonempty).check(Schema.isMaxLength(10000));

export const PredictiveDecisionsRequestV1 = Schema.Struct({
  apiVersion: Schema.Literals(["argus.dev/predictive-decisions-request/v1"]),
  episodes: Schema.Array(
    Schema.Struct({
      id: LocalKey,
      featureCutoffAt: Timestamp,
      sourcePullKey: Digest,
      candidates: Schema.Array(
        Schema.Struct({
          id: Digest,
          repositoryKey: Digest,
          family: Schema.Literals(["functional-api", "functional-ui"]),
          environment: LocalKey,
          decision: Schema.Literals(["RUN_REQUIRED", "SKIP_FOR_NOW"]),
        }),
      ).check(Schema.isMinLength(1), Schema.isMaxLength(10000)),
    }),
  ).check(Schema.isMinLength(1), Schema.isMaxLength(1000)),
}).annotate({
  identifier: "PredictiveDecisionsRequestV1",
  title: "Argus predictive decisions request v1",
});

export const PredictiveDecisionsV1 = Schema.Struct({
  apiVersion: Schema.Literals(["argus.dev/predictive-decisions/v1"]),
  requestSha256: Digest,
  trainingIndexSha256: Digest,
  trainingReplaySha256: Digest,
  trainingReplay: Schema.Struct({
    windowStartAt: Timestamp,
    windowEndAt: Timestamp,
    episodes: Schema.Array(
      Schema.Struct({
        id: LocalKey,
        provider: Nonempty,
        pullRequest: Positive,
        base: GitRevision,
        head: GitRevision,
        featureCutoffAt: Timestamp,
        observations: Schema.Array(
          Schema.Struct({
            sha256: Digest,
            coordinates: Digest,
            controlAttemptId: Nonempty,
            controlStartedAt: Timestamp,
            controlCompletedAt: Timestamp,
          }),
        ).check(Schema.isMinLength(1), Schema.isMaxLength(100)),
      }),
    ).check(Schema.isMaxLength(1000)),
  }),
  costs: PredictiveStageCostV1,
  abstention: PredictiveAbstentionV1,
}).annotate({ identifier: "PredictiveDecisionsV1", title: "Argus predictive decisions v1" });

export const PredictiveOrderedScheduleRequestV1 = Schema.Struct({
  apiVersion: Schema.Literals(["argus.dev/predictive-ordered-schedule-request/v1"]),
  budgetMs: Count,
  overheadMs: Count,
  forceFullControl: Schema.Boolean,
  environments: Schema.Array(Schema.Struct({ id: Nonempty, setupMs: Duration })).check(
    Schema.isMaxLength(100),
  ),
  checks: Schema.Array(
    Schema.Struct({
      id: Nonempty,
      environment: Nonempty,
      durationMs: Duration.check(Schema.isGreaterThan(0)),
      required: Schema.Boolean,
      prerequisites: Schema.Array(Nonempty).check(Schema.isMaxLength(100)),
    }),
  ).check(Schema.isMaxLength(10000)),
  order: IDs,
}).annotate({
  identifier: "PredictiveOrderedScheduleRequestV1",
  title: "Argus predictive ordered schedule request v1",
});

export const PredictiveOrderedScheduleV1 = Schema.Struct({
  apiVersion: Schema.Literals(["argus.dev/predictive-ordered-schedule/v1"]),
  mode: Schema.Literals([
    "portfolio",
    "full-control",
    "required-over-budget",
    "overhead-over-budget",
  ]),
  fallbackReason: Schema.optionalKey(Schema.Literals(["abstention", "optimizer-limit"])),
  order: IDs,
  requiredIds: IDs,
  omittedIds: IDs,
  selected: Schema.Array(
    Schema.Struct({
      id: Nonempty,
      reason: Schema.Literals(["required", "dependency", "ranked", "fallback"]),
      startMs: Count,
      endMs: Count,
    }),
  ).check(Schema.isMaxLength(10000)),
  estimatedDurationMs: Count,
  overBudget: Schema.Boolean,
}).annotate({
  identifier: "PredictiveOrderedScheduleV1",
  title: "Argus predictive ordered schedule v1",
});
