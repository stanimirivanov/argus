package predictive

import (
	"fmt"
	"math"
	"slices"

	"github.com/stanimirivanov/argus/internal/selection"
)

// OrderedCheck is an estimated serial check and whether policy mandates it.
type OrderedCheck struct {
	ID, Environment string
	DurationMS      int64
	Required        bool
	Prerequisites   []string
}

// OrderedSchedule is a caller-ranked serial stage with all estimates in milliseconds.
type OrderedSchedule struct {
	BudgetMS, OverheadMS int64
	ForceFullControl     bool
	Environments         []StageEnvironment
	Checks               []OrderedCheck
	Order                []string
}

// ScheduleOrdered admits mandatory closure before following the supplied order.
// Full control and mandatory coverage take precedence over the estimated budget.
func ScheduleOrdered(request OrderedSchedule) (PortfolioEpisode, error) {
	stage, metadata, ranked, err := orderedStage(request)
	if err != nil {
		return PortfolioEpisode{}, err
	}
	b := newPortfolioBuilder(stage, metadata, maxPortfolioWork)
	b.overheadMS = request.OverheadMS
	b.entry.EstimatedDurationMS = b.overheadMS
	budget := request.BudgetMS
	if request.ForceFullControl {
		return b.orderedFullControl(stage, ranked, budget, "abstention"), nil
	}
	if !b.require(stage) {
		return b.orderedFullControl(stage, ranked, budget, "optimizer-limit"), nil
	}
	if b.entry.EstimatedDurationMS > budget {
		b.entry.Mode = "required-over-budget"
		if len(b.entry.RequiredTestIDs) == 0 {
			b.entry.Mode = "overhead-over-budget"
		}
	} else if !b.admitOrder(ranked, budget) {
		return b.orderedFullControl(stage, ranked, budget, "optimizer-limit"), nil
	}
	for _, test := range stage.Tests {
		if !b.selected[test.ID] {
			b.entry.OmittedTestIDs = append(b.entry.OmittedTestIDs, test.ID)
		}
	}
	b.entry.OverBudget = b.entry.EstimatedDurationMS > budget

	return b.entry, nil
}

func orderedStage(request OrderedSchedule) (StageCost, []EvaluationTest, []TestCost, error) {
	if request.BudgetMS < 0 || request.OverheadMS < 0 || len(request.Environments) > 100 ||
		len(request.Checks) > 10000 || len(request.Order) != len(request.Checks) {
		return StageCost{}, nil, nil, fmt.Errorf("%w: ordered schedule parameters", ErrInvalid)
	}
	environments, err := reviewedEnvironments(request.Environments, 16<<20)
	if err != nil {
		return StageCost{}, nil, nil, err
	}
	stage := StageCost{Tests: make([]TestCost, 0, len(request.Checks)), Environments: make([]EnvironmentCost, 0, len(environments))}
	for _, environment := range environments {
		stage.Environments = append(stage.Environments, environment)
	}
	metadata := make([]EvaluationTest, 0, len(request.Checks))
	byID := make(map[string]TestCost, len(request.Checks))
	var total int64
	for _, check := range request.Checks {
		if _, exists := byID[check.ID]; exists || check.ID == "" || len(check.ID) > 16<<20 ||
			check.DurationMS < 1 || check.DurationMS > 86400000 || len(check.Prerequisites) > 100 {
			return StageCost{}, nil, nil, fmt.Errorf("%w: ordered schedule check", ErrInvalid)
		}
		if _, exists := environments[check.Environment]; !exists {
			return StageCost{}, nil, nil, fmt.Errorf("%w: ordered schedule environment", ErrInvalid)
		}
		test := TestCost{StageTestConstraint: StageTestConstraint{ID: check.ID, Environment: check.Environment,
			Dependencies: slices.Clone(check.Prerequisites)}, DurationMS: check.DurationMS}
		slices.Sort(test.Dependencies)
		stage.Tests = append(stage.Tests, test)
		byID[check.ID] = test
		total += test.DurationMS
		if check.Required {
			metadata = append(metadata, EvaluationTest{ID: check.ID, Decision: selection.OutcomeRunRequired})
		}
	}
	for _, environment := range environments {
		total += environment.SetupDurationMS
	}
	if request.OverheadMS > math.MaxInt64-total {
		return StageCost{}, nil, nil, fmt.Errorf("%w: ordered schedule duration overflow", ErrInvalid)
	}
	if _, err := dependencyCost(stage.Tests, environments); err != nil {
		return StageCost{}, nil, nil, err
	}
	ranked := make([]TestCost, 0, len(request.Order))
	for _, id := range request.Order {
		test, exists := byID[id]
		if !exists {
			return StageCost{}, nil, nil, fmt.Errorf("%w: order must cover each check once", ErrInvalid)
		}
		ranked = append(ranked, test)
		delete(byID, id)
	}
	slices.SortFunc(stage.Tests, func(a, b TestCost) int { return compare(a.ID, b.ID) })

	return stage, metadata, ranked, nil
}

func (b *portfolioBuilder) admitOrder(ranked []TestCost, budget int64) bool {
	for _, test := range ranked {
		closure, ok := b.closure(test.ID, true)
		if !ok {
			return false
		}
		cost, _, ok := b.measure(closure)
		if !ok {
			return false
		}
		if b.entry.EstimatedDurationMS+cost <= budget {
			b.admit(closure, test.ID, "ranked")
		}
	}

	return true
}

func (b *portfolioBuilder) orderedFullControl(stage StageCost, ranked []TestCost, budget int64, reason string) PortfolioEpisode {
	tests := make([]TestCost, 0, len(ranked))
	for _, test := range stage.Tests {
		if b.metadata[test.ID].Decision == selection.OutcomeRunRequired {
			tests = append(tests, test)
		}
	}
	for _, test := range ranked {
		if b.metadata[test.ID].Decision != selection.OutcomeRunRequired {
			tests = append(tests, test)
		}
	}
	stage.Tests = tests
	entry := b.fullControl(stage, budget, reason)
	slices.Sort(entry.RequiredTestIDs)

	return entry
}
