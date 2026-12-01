package predictive

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/stanimirivanov/argus/internal/selection"
)

// DecisionCandidate includes only fields available at a decision cutoff.
type DecisionCandidate struct {
	ID, RepositoryKey, Family, Environment string
	Decision                               selection.Outcome
}

// DecisionEpisode identifies one unlabeled manifest and its complete candidate set.
type DecisionEpisode struct {
	ID, SourcePullKey string
	FeatureCutoffAt   time.Time
	Candidates        []DecisionCandidate
}

// DecisionReport records cost, abstention, and the prior controls that supplied the evidence.
type DecisionReport struct {
	Training   Replay
	Costs      StageCostReport
	Abstention AbstentionReport
}

// EvaluateDecisions estimates unlabeled targets from one frozen set of prior
// complete controls and reviewed constraints. It does not evaluate quality.
func EvaluateDecisions(training []Episode, archive map[string][]EvaluationTest, targets []DecisionEpisode,
	constraints StageConstraints, start, end time.Time,
) (DecisionReport, error) {
	replay, err := decisionTrainingReplay(training, start, end)
	if err != nil {
		return DecisionReport{}, err
	}
	if replay.TrainCount != len(training) || len(archive) != len(training) ||
		len(targets) < 1 || len(targets) > 1000 || constraints.APIVersion != StageConstraintsVersion ||
		len(constraints.Episodes) != len(targets) {
		return DecisionReport{}, fmt.Errorf("%w: decision training or targets", ErrInvalid)
	}
	if err := validateEvaluationArchive(replay, archive); err != nil {
		return DecisionReport{}, err
	}
	history := make([]string, 0, replay.TrainCount)
	ids, pulls := map[string]bool{}, map[string]bool{}
	for _, episode := range training {
		ids[episode.ID], pulls[episode.SourcePullKey] = true, true
	}
	for _, episode := range replay.Episodes {
		history = append(history, episode.ID)
	}
	reviews := make(map[string]StageReview, len(constraints.Episodes))
	for _, review := range constraints.Episodes {
		reviews[review.EpisodeID] = review
	}
	decisionReplay := replay
	decisionReplay.HoldoutCount = len(targets)
	decisionReplay.Episodes = slices.Clone(replay.Episodes)
	combined := maps.Clone(archive)
	for _, target := range targets {
		review, reviewed := reviews[target.ID]
		if target.ID == "" || ids[target.ID] || target.SourcePullKey == "" || pulls[target.SourcePullKey] ||
			target.FeatureCutoffAt.Before(start) || !target.FeatureCutoffAt.Before(end) || !reviewed {
			return DecisionReport{}, fmt.Errorf("%w: decision target identity, cutoff, source pull or review", ErrInvalid)
		}
		ids[target.ID] = true
		tests, err := convertDecisionCandidates(target.Candidates, review.ManifestSHA256)
		if err != nil {
			return DecisionReport{}, err
		}
		combined[target.ID] = tests
		decisionReplay.Episodes = append(decisionReplay.Episodes, ReplayEpisode{ID: target.ID, Split: "holdout",
			FeatureCutoffAt: target.FeatureCutoffAt, History: history})
	}
	slices.SortFunc(decisionReplay.Episodes[replay.TrainCount:], func(a, b ReplayEpisode) int {
		if order := a.FeatureCutoffAt.Compare(b.FeatureCutoffAt); order != 0 {
			return order
		}

		return compare(a.ID, b.ID)
	})
	costs, err := estimateStageCost(decisionReplay, combined, constraints)
	if err != nil {
		return DecisionReport{}, err
	}
	gate, err := assessAbstention(decisionReplay, combined)
	if err != nil {
		return DecisionReport{}, err
	}

	return DecisionReport{Training: replay, Costs: costs, Abstention: gate}, nil
}

// Only decision targets admit cold start. Ordinary replay still requires a dataset.
func decisionTrainingReplay(training []Episode, start, end time.Time) (Replay, error) {
	if len(training) > 0 {
		return BuildReplay(training, start, end)
	}
	if start.IsZero() || !end.After(start) {
		return Replay{}, fmt.Errorf("%w: decision training window", ErrInvalid)
	}

	return Replay{APIVersion: ReplayVersion, HoldoutStart: start.UTC(), HoldoutEnd: end.UTC(), Episodes: []ReplayEpisode{}}, nil
}

func convertDecisionCandidates(candidates []DecisionCandidate, manifest string) ([]EvaluationTest, error) {
	if len(candidates) < 1 || len(candidates) > 10000 {
		return nil, fmt.Errorf("%w: decision candidate count", ErrInvalid)
	}
	seen := make(map[string]bool, len(candidates))
	tests := make([]EvaluationTest, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.ID == "" || seen[candidate.ID] || (candidate.Decision != selection.OutcomeRunRequired &&
			candidate.Decision != selection.OutcomeSkipForNow) {
			return nil, fmt.Errorf("%w: invalid decision candidate", ErrInvalid)
		}
		seen[candidate.ID] = true
		tests = append(tests, EvaluationTest{ID: candidate.ID, RepositoryKey: candidate.RepositoryKey,
			Family: candidate.Family, Environment: candidate.Environment, ManifestSHA256: manifest, Decision: candidate.Decision})
	}

	return tests, nil
}
