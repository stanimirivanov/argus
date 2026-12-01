package replaycli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/contracts"
	"github.com/stanimirivanov/argus/internal/predictive"
	"github.com/stanimirivanov/argus/internal/selection"
)

const decisionsRequestVersion = "argus.dev/predictive-decisions-request/v1"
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
	TrainingIndexSHA256  string                           `json:"trainingIndexSha256"`
	TrainingReplaySHA256 string                           `json:"trainingReplaySha256"`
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
	if err := decodeDecisionRequest(stdin, &document); err != nil {
		return err
	}
	targets, err := document.targets()
	if err != nil {
		return err
	}
	response, err := decisionEvidence(*indexPath, *constraintsPath, targets)
	if err != nil {
		return err
	}

	return writeDecisionResponse(stdout, response)
}

func (d decisionsRequest) targets() ([]predictive.DecisionEpisode, error) {
	if d.APIVersion != decisionsRequestVersion || len(d.Episodes) < 1 || len(d.Episodes) > 1000 {
		return nil, fmt.Errorf("invalid predictive decisions request version or episodes")
	}
	targets := make([]predictive.DecisionEpisode, 0, len(d.Episodes))
	for _, episode := range d.Episodes {
		at, err := time.Parse(time.RFC3339Nano, episode.FeatureCutoffAt)
		if err != nil || !decisionSHA256(episode.SourcePullKey) || len(episode.Candidates) < 1 || len(episode.Candidates) > 10000 {
			return nil, fmt.Errorf("invalid decision episode %q cutoff, source pull key or candidates", episode.ID)
		}
		target := predictive.DecisionEpisode{ID: episode.ID, SourcePullKey: episode.SourcePullKey, FeatureCutoffAt: at.UTC(),
			Candidates: make([]predictive.DecisionCandidate, 0, len(episode.Candidates))}
		for _, candidate := range episode.Candidates {
			if !decisionSHA256(candidate.ID) || !decisionSHA256(candidate.RepositoryKey) || candidate.Environment == "" {
				return nil, fmt.Errorf("invalid decision candidate identity, repository or environment for %q", episode.ID)
			}
			target.Candidates = append(target.Candidates, predictive.DecisionCandidate{ID: candidate.ID,
				RepositoryKey: candidate.RepositoryKey, Family: candidate.Family, Environment: candidate.Environment,
				Decision: selection.Outcome(candidate.Decision)})
		}
		targets = append(targets, target)
	}

	return targets, nil
}

func decisionSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)

	return err == nil
}

func decisionEvidence(indexPath, constraintsPath string, targets []predictive.DecisionEpisode) (decisionsResponse, error) {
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
	index, err := contracts.DecodePredictiveDatasetIndexV1(indexData)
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
	training, archive, err := loadDatasetEpisodes(indexPath, index, true, guard)
	if err != nil {
		return decisionsResponse{}, err
	}
	report, err := predictive.EvaluateDecisions(training, archive, targets, constraints, start, end)
	if err != nil {
		return decisionsResponse{}, err
	}

	return exportDecisions(report, indexData, constraintsData)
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

func exportDecisions(report predictive.DecisionReport, indexData, constraintsData []byte) (decisionsResponse, error) {
	indexDigest := sha256.Sum256(indexData)
	constraintsDigest := sha256.Sum256(constraintsData)
	replayDigest, err := digest(exportReplay(report.Training))
	if err != nil {
		return decisionsResponse{}, err
	}
	output := decisionsResponse{APIVersion: decisionsVersion, TrainingIndexSHA256: hex.EncodeToString(indexDigest[:]),
		TrainingReplaySHA256: replayDigest, Costs: exportStageCost(report.Costs, hex.EncodeToString(constraintsDigest[:])),
		Abstention: exportAbstention(report.Abstention)}
	if err := contracts.ValidatePredictiveStageCostV1(output.Costs); err != nil {
		return decisionsResponse{}, err
	}
	if err := contracts.ValidatePredictiveAbstentionV1(output.Abstention); err != nil {
		return decisionsResponse{}, err
	}

	return output, nil
}
