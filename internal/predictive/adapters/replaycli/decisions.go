package replaycli

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/contracts"
	"github.com/stanimirivanov/argus/internal/predictive"
	"github.com/stanimirivanov/argus/internal/selection"
)

const decisionsVersion = "argus.dev/predictive-decisions/v1"

type decisionsRequest struct {
	APIVersion string `json:"apiVersion"`
	Episodes   []struct {
		ID              string `json:"id"`
		FeatureCutoffAt string `json:"featureCutoffAt"`
		SourcePullKey   string `json:"sourcePullKey"`
		Candidates      []struct {
			ID            string `json:"id"`
			RepositoryKey string `json:"repositoryKey"`
			Family        string `json:"family"`
			Environment   string `json:"environment"`
			Decision      string `json:"decision"`
		} `json:"candidates"`
	} `json:"episodes"`
}

type decisionsResponse struct {
	APIVersion           string                           `json:"apiVersion"`
	RequestSHA256        string                           `json:"requestSha256"`
	TrainingIndexSHA256  string                           `json:"trainingIndexSha256"`
	TrainingReplaySHA256 string                           `json:"trainingReplaySha256"`
	TrainingReplay       trainingReplay                   `json:"trainingReplay"`
	Costs                contracts.PredictiveStageCostV1  `json:"costs"`
	Abstention           contracts.PredictiveAbstentionV1 `json:"abstention"`
}

// RunDecisions reads unlabeled candidates and a separate prior-control archive.
func RunDecisions(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("predictive-decisions", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	indexPath := flags.String("training-index", "", "training-only dataset index JSON")
	constraintsPath := flags.String("constraints", "", "reviewed stage constraints JSON")
	if err := commandline.Parse(flags, args); err != nil {
		return err
	}
	if *indexPath == "" || *constraintsPath == "" || flags.NArg() != 0 {
		return commandline.UsageText("usage: predictive-decisions -training-index <path> -constraints <path> < request.json")
	}
	var document decisionsRequest
	request, err := decodeDecisionRequest(stdin, &document, contracts.ValidatePredictiveDecisionsRequestV1)
	if err != nil {
		return err
	}
	targets, err := document.targets()
	if err != nil {
		return err
	}
	response, err := decisionEvidence(*indexPath, *constraintsPath, targets, request)
	if err != nil {
		return err
	}

	return writeDecisionResponse(stdout, response, contracts.ValidatePredictiveDecisionsV1)
}

func (d decisionsRequest) targets() ([]predictive.DecisionEpisode, error) {
	targets := make([]predictive.DecisionEpisode, 0, len(d.Episodes))
	for _, episode := range d.Episodes {
		at, err := time.Parse(time.RFC3339Nano, episode.FeatureCutoffAt)
		if err != nil {
			return nil, fmt.Errorf("invalid decision episode %q cutoff: %w", episode.ID, err)
		}
		target := predictive.DecisionEpisode{ID: episode.ID, SourcePullKey: episode.SourcePullKey, FeatureCutoffAt: at.UTC(),
			Candidates: make([]predictive.DecisionCandidate, 0, len(episode.Candidates))}
		for _, candidate := range episode.Candidates {
			target.Candidates = append(target.Candidates, predictive.DecisionCandidate{ID: candidate.ID,
				RepositoryKey: candidate.RepositoryKey, Family: candidate.Family, Environment: candidate.Environment,
				Decision: selection.Outcome(candidate.Decision)})
		}
		targets = append(targets, target)
	}

	return targets, nil
}

func decisionEvidence(indexPath, constraintsPath string, targets []predictive.DecisionEpisode, request []byte) (decisionsResponse, error) {
	constraintsData, err := readBounded(constraintsPath, maxDecisionDocumentBytes)
	if err != nil {
		return decisionsResponse{}, err
	}
	review, err := contracts.DecodePredictiveStageConstraintsV1(constraintsData)
	if err != nil {
		return decisionsResponse{}, err
	}
	constraints, err := importStageConstraints(review)
	if err != nil {
		return decisionsResponse{}, err
	}
	indexData, err := readBounded(indexPath, maxIndexBytes)
	if err != nil {
		return decisionsResponse{}, err
	}
	index, err := contracts.DecodePredictiveDecisionsTrainingIndexV1(indexData)
	if err != nil {
		return decisionsResponse{}, err
	}
	start, end, err := replayWindow(index)
	if err != nil {
		return decisionsResponse{}, err
	}
	guard, err := priorObservations(index, targets, start, end)
	if err != nil {
		return decisionsResponse{}, err
	}
	changes := make(map[string]contracts.ManifestChangeReference)
	training, archive, err := loadDatasetEpisodes(indexPath, index, true, func(root, name string) (contracts.PredictiveObservationEnvelopeV1, error) {
		envelope, err := guard(root, name)
		if err == nil {
			changes[envelope.SHA256] = envelope.Observation.Change
		}

		return envelope, err
	})
	if err != nil {
		return decisionsResponse{}, err
	}
	report, err := predictive.EvaluateDecisions(training, archive, targets, constraints, start, end)
	if err != nil {
		return decisionsResponse{}, err
	}

	return exportDecisions(report, exportTrainingReplay(report.Training, training, changes), indexData, constraintsData, request)
}

func priorObservations(index contracts.PredictiveDatasetIndexV1, targets []predictive.DecisionEpisode, start, end time.Time) (observationReader, error) {
	targetIDs, targetPulls := map[string]bool{}, map[string]bool{}
	if !end.After(start) {
		return nil, fmt.Errorf("invalid decision training window")
	}
	for _, target := range targets {
		if target.FeatureCutoffAt.Before(start) || !target.FeatureCutoffAt.Before(end) {
			return nil, fmt.Errorf("decision target %q is outside the frozen window", target.ID)
		}
		targetIDs[target.ID], targetPulls[target.SourcePullKey] = true, true
	}
	for _, episode := range index.Episodes {
		if targetIDs[episode.ID] {
			return nil, fmt.Errorf("target %q is declared in the training index", episode.ID)
		}
	}

	return func(root, name string) (contracts.PredictiveObservationEnvelopeV1, error) {
		data, err := readObservationData(root, name)
		if err != nil {
			return contracts.PredictiveObservationEnvelopeV1{}, err
		}
		if err := priorObservation(data, targetPulls, start); err != nil {
			return contracts.PredictiveObservationEnvelopeV1{}, err
		}

		return contracts.DecodePredictiveObservationEnvelopeV1(data)
	}, nil
}

// Check the observation's decision and completion coordinates before decoding
// its labels. Full schema and envelope digest validation follow this guard.
func priorObservation(data []byte, targetPulls map[string]bool, start time.Time) error {
	var coordinates struct {
		Observation struct {
			Change             contracts.ManifestChangeReference `json:"change"`
			FeatureCutoffAt    string                            `json:"featureCutoffAt"`
			ControlCompletedAt string                            `json:"controlCompletedAt"`
		} `json:"observation"`
	}
	if err := json.Unmarshal(data, &coordinates); err != nil {
		return err
	}
	doc := coordinates.Observation
	cutoff, cutoffErr := time.Parse(time.RFC3339Nano, doc.FeatureCutoffAt)
	completed, completionErr := time.Parse(time.RFC3339Nano, doc.ControlCompletedAt)
	if cutoffErr != nil || completionErr != nil || !cutoff.Before(start) || !completed.Before(start) {
		return fmt.Errorf("training observation is outside the frozen prior-control window")
	}
	pull, err := sourcePullIdentity(doc.Change)
	if err != nil {
		return err
	}
	if targetPulls[pull] {
		return fmt.Errorf("source pull request crosses into the decision target set")
	}

	return nil
}

type trainingReplay struct {
	WindowStartAt time.Time         `json:"windowStartAt"`
	WindowEndAt   time.Time         `json:"windowEndAt"`
	Episodes      []trainingEpisode `json:"episodes"`
}

type trainingEpisode struct {
	ID           string                `json:"id"`
	Provider     string                `json:"provider"`
	PullRequest  int                   `json:"pullRequest"`
	Base         string                `json:"base"`
	Head         string                `json:"head"`
	Cutoff       time.Time             `json:"featureCutoffAt"`
	Observations []trainingObservation `json:"observations"`
}

type trainingObservation struct {
	SHA256      string    `json:"sha256"`
	Coordinates string    `json:"coordinates"`
	AttemptID   string    `json:"controlAttemptId"`
	StartedAt   time.Time `json:"controlStartedAt"`
	CompletedAt time.Time `json:"controlCompletedAt"`
}

func exportTrainingReplay(replay predictive.Replay, training []predictive.Episode, changes map[string]contracts.ManifestChangeReference) trainingReplay {
	byID := make(map[string]predictive.Episode, len(training))
	for _, episode := range training {
		byID[episode.ID] = episode
	}
	output := trainingReplay{WindowStartAt: replay.HoldoutStart, WindowEndAt: replay.HoldoutEnd,
		Episodes: make([]trainingEpisode, 0, len(replay.Episodes))}
	for _, row := range replay.Episodes {
		episode := byID[row.ID]
		change := changes[episode.Groups[0].ObservationSHA256]
		control := trainingEpisode{ID: episode.ID,
			Provider:    strings.ToLower(change.SourceRepository.Owner + "/" + change.SourceRepository.Name),
			PullRequest: change.PullRequest.Number, Base: change.BaseRevision.Digest, Head: change.HeadRevision.Digest,
			Cutoff: row.FeatureCutoffAt, Observations: make([]trainingObservation, 0, len(episode.Groups))}
		for _, group := range episode.Groups {
			control.Observations = append(control.Observations, trainingObservation{SHA256: group.ObservationSHA256,
				Coordinates: group.Coordinates, AttemptID: group.ControlAttemptID,
				StartedAt: group.ControlStartedAt.UTC(), CompletedAt: group.ControlCompletedAt.UTC()})
		}
		slices.SortFunc(control.Observations, func(a, b trainingObservation) int { return strings.Compare(a.SHA256, b.SHA256) })
		output.Episodes = append(output.Episodes, control)
	}

	return output
}

func exportDecisions(report predictive.DecisionReport, replay trainingReplay, indexData, constraintsData, request []byte) (decisionsResponse, error) {
	replayDigest, err := digest(replay)
	if err != nil {
		return decisionsResponse{}, err
	}
	output := decisionsResponse{APIVersion: decisionsVersion, RequestSHA256: fmt.Sprintf("%x", sha256.Sum256(request)),
		TrainingIndexSHA256: fmt.Sprintf("%x", sha256.Sum256(indexData)), TrainingReplaySHA256: replayDigest, TrainingReplay: replay,
		Costs:      exportStageCost(report.Costs, fmt.Sprintf("%x", sha256.Sum256(constraintsData))),
		Abstention: exportAbstention(report.Abstention)}
	if err := contracts.ValidatePredictiveStageCostV1(output.Costs); err != nil {
		return decisionsResponse{}, err
	}
	if err := contracts.ValidatePredictiveAbstentionV1(output.Abstention); err != nil {
		return decisionsResponse{}, err
	}

	return output, nil
}
