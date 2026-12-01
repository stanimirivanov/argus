package replaycli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stanimirivanov/argus/internal/contracts"
	"github.com/stanimirivanov/argus/internal/predictive/adapters/replaycli"
)

func TestDecisionsProduceCostsAndAbstentionWithoutTargetLabels(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	index := calibrationArchive(t, directory)
	ranking, _ := rankingReport(t, directory, index)
	targetID := "holdout"
	cutoff := "2026-10-20T11:00:00Z"
	holdoutIndex := filepath.Join(directory, "index.json")
	episodeReview := contracts.PredictiveStageReview{ID: targetID, ReviewID: "review-1", ReviewedBy: "maintainer",
		ReviewedAt: "2026-10-20T10:30:00Z", FeatureCutoffAt: cutoff, ManifestSHA256: strings.Repeat("c", 64),
		Environments: []contracts.PredictiveStageEnvironment{{Key: "ci", CapacityUnits: 1, SetupDurationMS: 100}}}
	index.Episodes = slices.DeleteFunc(index.Episodes, func(e contracts.PredictiveIndexEpisode) bool { return e.ID == targetID })
	save(t, directory, "training.json", index)
	trainingIndex := filepath.Join(directory, "training.json")

	repositoryKey := testDigest(`{"Provider":"github","Host":"github.com","ProviderRepositoryID":"tests-a"}`)
	sourcePullKey := testDigest(`{"Provider":"github","Host":"github.com","ProviderRepositoryID":"source-1","Number":43}`)
	requiredID := testDigest(`{"Provider":"github","Host":"github.com","ProviderRepositoryID":"tests-a","Family":"functional-api","Adapter":"playwright","Project":null,"Environment":null,"SuiteKey":"api","TestKey":"orders"}`)
	candidates := make([]map[string]string, 0, len(ranking.Episodes[0].Ranked))
	for _, test := range ranking.Episodes[0].Ranked {
		episodeReview.Tests = append(episodeReview.Tests, contracts.PredictiveStageTestConstraint{
			ID: test.ID, Environment: "ci", ResourceUnits: 1, ColdStartDurationMS: 5000, Dependencies: []string{}})
		decision := "SKIP_FOR_NOW"
		if test.ID == requiredID {
			decision = "RUN_REQUIRED"
		}
		candidates = append(candidates, map[string]string{
			"id": test.ID, "repositoryKey": repositoryKey, "family": "functional-api", "environment": "ci", "decision": decision})
	}
	save(t, directory, "constraints.json", contracts.PredictiveStageConstraintsV1{
		APIVersion: "argus.dev/predictive-stage-constraints/v1", Episodes: []contracts.PredictiveStageReview{episodeReview}})
	constraints := filepath.Join(directory, "constraints.json")

	var expectedCost, expectedAbstention bytes.Buffer
	if err := replaycli.RunCost([]string{"-index", holdoutIndex, "-constraints", constraints}, &expectedCost); err != nil {
		t.Fatal(err)
	}
	if err := replaycli.RunAbstention([]string{"-index", holdoutIndex}, &expectedAbstention); err != nil {
		t.Fatal(err)
	}

	request := map[string]any{
		"apiVersion": "argus.dev/predictive-decisions-request/v1",
		"episodes": []map[string]any{{
			"id": targetID, "featureCutoffAt": cutoff, "sourcePullKey": sourcePullKey, "candidates": candidates,
		}},
	}
	run := func(indexPath string) ([]byte, error) {
		t.Helper()
		data, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var output bytes.Buffer
		err = replaycli.RunDecisions([]string{"-training-index", indexPath, "-constraints", constraints}, bytes.NewReader(data), &output)

		return output.Bytes(), err
	}
	output, err := run(trainingIndex)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		APIVersion           string          `json:"apiVersion"`
		TrainingIndexSHA256  string          `json:"trainingIndexSha256"`
		TrainingReplaySHA256 string          `json:"trainingReplaySha256"`
		Costs                json.RawMessage `json:"costs"`
		Abstention           json.RawMessage `json:"abstention"`
	}
	if err := json.Unmarshal(output, &report); err != nil {
		t.Fatal(err)
	}
	if report.APIVersion != "argus.dev/predictive-decisions/v1" || len(report.TrainingIndexSHA256) != 64 || len(report.TrainingReplaySHA256) != 64 ||
		!reflect.DeepEqual(report.Costs, json.RawMessage(bytes.TrimSpace(expectedCost.Bytes()))) ||
		!reflect.DeepEqual(report.Abstention, json.RawMessage(bytes.TrimSpace(expectedAbstention.Bytes()))) {
		t.Fatalf("standalone decision evidence differs from replay decision evidence: %s", output)
	}
	assertEmptyTrainingFallback(t, directory, index, run)
	if output, err := run(holdoutIndex); err == nil || len(output) != 0 {
		t.Fatalf("training index with a target control was accepted: %s", output)
	}
	candidates[0]["outcome"] = "passed"
	if output, err := run(trainingIndex); err == nil || len(output) != 0 {
		t.Fatalf("target outcome was accepted: %s", output)
	}
	delete(candidates[0], "outcome")
	candidates[0]["durationMs"] = "314"
	if output, err := run(trainingIndex); err == nil || len(output) != 0 {
		t.Fatalf("target duration was accepted: %s", output)
	}
}

func assertEmptyTrainingFallback(t *testing.T, directory string, index contracts.PredictiveDatasetIndexV1, run func(string) ([]byte, error)) {
	t.Helper()
	index.Episodes = []contracts.PredictiveIndexEpisode{}
	save(t, directory, "empty.json", index)
	emptyIndex := filepath.Join(directory, "empty.json")
	empty, err := run(emptyIndex)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(empty, []byte(`"source":"reviewed-cold-start"`)) ||
		!bytes.Contains(empty, []byte(`"mode":"full-control","evidenceState":"unavailable"`)) ||
		!bytes.Contains(empty, []byte(`"trainingReplay":{"windowStartAt":`)) {
		t.Fatalf("incomplete cold-start decision: %s", empty)
	}
	var replay bytes.Buffer
	if err := replaycli.Run([]string{"-index", emptyIndex}, &replay); err == nil || replay.Len() != 0 {
		t.Fatalf("ordinary replay accepted an empty dataset: %v %s", err, replay.Bytes())
	}
}

func testDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
