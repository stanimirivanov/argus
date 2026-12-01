package contracts

import (
	"encoding/json"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func predictiveBenchmarkSchema(name string) func() (*jsonschema.Schema, error) {
	return sync.OnceValues(func() (*jsonschema.Schema, error) {
		return compileEmbeddedSchema(mustReadSchema(name+"/v1/"+name+".schema.json"),
			"https://argus.dev/contracts/"+name+"/v1/schema.json", name)
	})
}

var (
	loadDecisionsRequestSchema       = predictiveBenchmarkSchema("predictive-decisions-request")
	loadDecisionsSchema              = predictiveBenchmarkSchema("predictive-decisions")
	loadDecisionsTrainingIndexSchema = predictiveBenchmarkSchema("predictive-decisions-training-index")
	loadOrderedScheduleRequestSchema = predictiveBenchmarkSchema("predictive-ordered-schedule-request")
	loadOrderedScheduleSchema        = predictiveBenchmarkSchema("predictive-ordered-schedule")
)

// DecodePredictiveDecisionsTrainingIndexV1 accepts an explicit empty training corpus for cold start.
func DecodePredictiveDecisionsTrainingIndexV1(data []byte) (PredictiveDatasetIndexV1, error) {
	var index PredictiveDatasetIndexV1
	if err := validateDocument(data, loadDecisionsTrainingIndexSchema, "predictive decisions training index"); err != nil {
		return index, err
	}
	err := json.Unmarshal(data, &index)

	return index, err
}

// ValidatePredictiveDecisionsRequestV1 checks an unlabeled target document before decoding.
func ValidatePredictiveDecisionsRequestV1(data []byte) error {
	return validateDocument(data, loadDecisionsRequestSchema, "predictive decisions request")
}

// ValidatePredictiveDecisionsV1 checks the portable decision response shape.
func ValidatePredictiveDecisionsV1(data []byte) error {
	return validateDocument(data, loadDecisionsSchema, "predictive decisions")
}

// ValidatePredictiveOrderedScheduleRequestV1 checks a caller-ordered request before decoding.
func ValidatePredictiveOrderedScheduleRequestV1(data []byte) error {
	return validateDocument(data, loadOrderedScheduleRequestSchema, "predictive ordered schedule request")
}

// ValidatePredictiveOrderedScheduleV1 checks the portable schedule response shape.
func ValidatePredictiveOrderedScheduleV1(data []byte) error {
	return validateDocument(data, loadOrderedScheduleSchema, "predictive ordered schedule")
}
