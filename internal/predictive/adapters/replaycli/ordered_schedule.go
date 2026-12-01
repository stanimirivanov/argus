package replaycli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/contracts"
	"github.com/stanimirivanov/argus/internal/predictive"
)

const orderedScheduleRequestVersion = "argus.dev/predictive-ordered-schedule-request/v1"
const orderedScheduleVersion = "argus.dev/predictive-ordered-schedule/v1"
const maxDecisionDocumentBytes = 16 << 20

type orderedScheduleRequest struct {
	APIVersion       string `json:"apiVersion"`
	BudgetMS         *int64 `json:"budgetMs"`
	OverheadMS       *int64 `json:"overheadMs"`
	ForceFullControl *bool  `json:"forceFullControl"`
	Environments     []struct {
		ID      string `json:"id"`
		SetupMS *int64 `json:"setupMs"`
	} `json:"environments"`
	Checks []struct {
		ID            string   `json:"id"`
		Environment   string   `json:"environment"`
		DurationMS    int64    `json:"durationMs"`
		Required      *bool    `json:"required"`
		Prerequisites []string `json:"prerequisites"`
	} `json:"checks"`
	Order []string `json:"order"`
}

type orderedScheduleResponse struct {
	APIVersion          string                              `json:"apiVersion"`
	Mode                string                              `json:"mode"`
	FallbackReason      string                              `json:"fallbackReason,omitempty"`
	RequiredIDs         []string                            `json:"requiredIds"`
	OmittedIDs          []string                            `json:"omittedIds"`
	Selected            []contracts.PredictiveScheduledTest `json:"selected"`
	EstimatedDurationMS int64                               `json:"estimatedDurationMs"`
	OverBudget          bool                                `json:"overBudget"`
}

// RunOrderedSchedule reads a supplied order and emits one validated serial plan.
func RunOrderedSchedule(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 0 {
		return commandline.UsageText("usage: predictive-ordered-schedule < request.json")
	}
	var document orderedScheduleRequest
	if err := decodeDecisionRequest(stdin, &document); err != nil {
		return err
	}
	request, err := document.schedule()
	if err != nil {
		return err
	}
	plan, err := predictive.ScheduleOrdered(request)
	if err != nil {
		return err
	}
	response := orderedScheduleResponse{APIVersion: orderedScheduleVersion, Mode: plan.Mode, FallbackReason: plan.FallbackReason,
		RequiredIDs: plan.RequiredTestIDs, OmittedIDs: plan.OmittedTestIDs, EstimatedDurationMS: plan.EstimatedDurationMS, OverBudget: plan.OverBudget,
		Selected: make([]contracts.PredictiveScheduledTest, 0, len(plan.Selected))}
	for _, test := range plan.Selected {
		response.Selected = append(response.Selected, contracts.PredictiveScheduledTest{ID: test.ID, Reason: test.Reason, StartMS: test.StartMS, EndMS: test.EndMS})
	}

	return writeDecisionResponse(stdout, response)
}

func (d orderedScheduleRequest) schedule() (predictive.OrderedSchedule, error) {
	if d.APIVersion != orderedScheduleRequestVersion || d.BudgetMS == nil || d.OverheadMS == nil || d.ForceFullControl == nil ||
		d.Environments == nil || d.Checks == nil || d.Order == nil {
		return predictive.OrderedSchedule{}, fmt.Errorf("invalid ordered schedule request fields or version")
	}
	request := predictive.OrderedSchedule{BudgetMS: *d.BudgetMS, OverheadMS: *d.OverheadMS, ForceFullControl: *d.ForceFullControl, Order: d.Order}
	for _, environment := range d.Environments {
		if environment.SetupMS == nil {
			return predictive.OrderedSchedule{}, fmt.Errorf("missing setupMs for environment %q", environment.ID)
		}
		request.Environments = append(request.Environments, predictive.StageEnvironment{Key: environment.ID, CapacityUnits: 1, SetupDurationMS: *environment.SetupMS})
	}
	for _, check := range d.Checks {
		if check.Required == nil || check.Prerequisites == nil {
			return predictive.OrderedSchedule{}, fmt.Errorf("missing required or prerequisites for check %q", check.ID)
		}
		request.Checks = append(request.Checks, predictive.OrderedCheck{ID: check.ID, Environment: check.Environment,
			DurationMS: check.DurationMS, Required: *check.Required, Prerequisites: check.Prerequisites})
	}

	return request, nil
}

func decodeDecisionRequest(reader io.Reader, target any) error {
	data, err := io.ReadAll(io.LimitReader(reader, maxDecisionDocumentBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxDecisionDocumentBytes {
		return fmt.Errorf("request exceeds 16 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode decision request: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected a single decision request")
	}

	return nil
}

func writeDecisionResponse(writer io.Writer, response any) error {
	data, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if len(data) > maxDecisionDocumentBytes {
		return fmt.Errorf("response exceeds 16 MiB")
	}
	_, err = writer.Write(append(data, '\n'))

	return err
}
