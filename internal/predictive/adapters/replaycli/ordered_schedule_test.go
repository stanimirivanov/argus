package replaycli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stanimirivanov/argus/internal/predictive/adapters/replaycli"
)

func TestOrderedScheduleAdmitsRequiredClosureThenSuppliedOrder(t *testing.T) {
	t.Parallel()
	input := `{
	  "apiVersion":"argus.dev/predictive-ordered-schedule-request/v1",
	  "budgetMs":34,"overheadMs":3,"forceFullControl":false,
	  "environments":[{"id":"worker","setupMs":7}],
	  "checks":[
	    {"id":"a","environment":"worker","durationMs":5,"required":false,"prerequisites":[]},
	    {"id":"z","environment":"worker","durationMs":13,"required":false,"prerequisites":["a"]},
	    {"id":"b","environment":"worker","durationMs":12,"required":true,"prerequisites":["a"]},
	    {"id":"c","environment":"worker","durationMs":5,"required":false,"prerequisites":["a"]}
	  ],
	  "order":["z","c","b","a"]
	}`
	var output bytes.Buffer
	if err := replaycli.RunOrderedSchedule(nil, strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	want := `{"apiVersion":"argus.dev/predictive-ordered-schedule/v1","mode":"portfolio","order":["z","c","b","a"],"requiredIds":["a","b"],"omittedIds":["z"],"selected":[{"id":"a","reason":"dependency","startMs":10,"endMs":15},{"id":"b","reason":"required","startMs":15,"endMs":27},{"id":"c","reason":"ranked","startMs":27,"endMs":32}],"estimatedDurationMs":32,"overBudget":false}`
	if got := strings.TrimSpace(output.String()); got != want {
		t.Fatalf("schedule = %s, want %s", got, want)
	}
}

func TestOrderedScheduleUsesSuppliedOptionalOrder(t *testing.T) {
	t.Parallel()
	input := `{
	  "apiVersion":"argus.dev/predictive-ordered-schedule-request/v1",
	  "budgetMs":15,"overheadMs":0,"forceFullControl":false,
	  "environments":[{"id":"worker","setupMs":5}],
	  "checks":[
	    {"id":"a","environment":"worker","durationMs":10,"required":false,"prerequisites":[]},
	    {"id":"b","environment":"worker","durationMs":10,"required":false,"prerequisites":[]}
	  ],
	  "order":["b","a"]
	}`
	var output bytes.Buffer
	if err := replaycli.RunOrderedSchedule(nil, strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); !strings.Contains(got, `"selected":[{"id":"b","reason":"ranked","startMs":5,"endMs":15}]`) ||
		!strings.Contains(got, `"omittedIds":["a"]`) {
		t.Fatalf("supplied rank lost: %s", got)
	}
}

func TestOrderedScheduleKeepsMandatoryOverrunAndFullControl(t *testing.T) {
	t.Parallel()
	const input = `{
	  "apiVersion":"argus.dev/predictive-ordered-schedule-request/v1",
	  "budgetMs":0,"overheadMs":3,"forceFullControl":false,
	  "environments":[{"id":"worker","setupMs":7}],
	  "checks":[
	    {"id":"dependency","environment":"worker","durationMs":5,"required":false,"prerequisites":[]},
	    {"id":"required","environment":"worker","durationMs":12,"required":true,"prerequisites":["dependency"]},
	    {"id":"optional","environment":"worker","durationMs":5,"required":false,"prerequisites":["dependency"]}
	  ],
	  "order":["optional","required","dependency"]
	}`
	for _, scenario := range []struct {
		name, input, want string
	}{
		{name: "required overrun", input: input,
			want: `{"apiVersion":"argus.dev/predictive-ordered-schedule/v1","mode":"required-over-budget","order":["optional","required","dependency"],"requiredIds":["dependency","required"],"omittedIds":["optional"],"selected":[{"id":"dependency","reason":"dependency","startMs":10,"endMs":15},{"id":"required","reason":"required","startMs":15,"endMs":27}],"estimatedDurationMs":27,"overBudget":true}`},
		{name: "full control", input: strings.Replace(input, `"forceFullControl":false`, `"forceFullControl":true`, 1),
			want: `{"apiVersion":"argus.dev/predictive-ordered-schedule/v1","mode":"full-control","fallbackReason":"abstention","order":["optional","required","dependency"],"requiredIds":["dependency","optional","required"],"omittedIds":[],"selected":[{"id":"dependency","reason":"fallback","startMs":10,"endMs":15},{"id":"required","reason":"fallback","startMs":15,"endMs":27},{"id":"optional","reason":"fallback","startMs":27,"endMs":32}],"estimatedDurationMs":32,"overBudget":true}`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			if err := replaycli.RunOrderedSchedule(nil, strings.NewReader(scenario.input), &output); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(output.String()); got != scenario.want {
				t.Fatalf("schedule = %s, want %s", got, scenario.want)
			}
		})
	}
}

func TestOrderedScheduleRejectsInvalidGraphAndCoverageWithoutOutput(t *testing.T) {
	t.Parallel()
	const input = `{
	  "apiVersion":"argus.dev/predictive-ordered-schedule-request/v1",
	  "budgetMs":50,"overheadMs":0,"forceFullControl":true,
	  "environments":[{"id":"worker","setupMs":5}],
	  "checks":[
	    {"id":"a","environment":"worker","durationMs":10,"required":false,"prerequisites":[]},
	    {"id":"b","environment":"worker","durationMs":10,"required":false,"prerequisites":["a"]}
	  ],
	  "order":["b","a"]
	}`
	for _, scenario := range []struct {
		name, old, replacement string
	}{
		{name: "repeated candidate", old: `"order":["b","a"]`, replacement: `"order":["a","a"]`},
		{name: "missing candidate", old: `"order":["b","a"]`, replacement: `"order":["b"]`},
		{name: "unknown candidate", old: `"order":["b","a"]`, replacement: `"order":["b","c"]`},
		{name: "unknown environment", old: `"environment":"worker"`, replacement: `"environment":"unknown"`},
		{name: "cycle", old: `"prerequisites":[]`, replacement: `"prerequisites":["b"]`},
		{name: "unknown prerequisite", old: `"prerequisites":[]`, replacement: `"prerequisites":["c"]`},
		{name: "negative budget", old: `"budgetMs":50`, replacement: `"budgetMs":-1`},
		{name: "negative overhead", old: `"overheadMs":0`, replacement: `"overheadMs":-1`},
		{name: "invalid setup", old: `"setupMs":5`, replacement: `"setupMs":86400001`},
		{name: "overflow", old: `"overheadMs":0`, replacement: `"overheadMs":9223372036854775807`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			input := strings.Replace(input, scenario.old, scenario.replacement, 1)
			var output bytes.Buffer
			if err := replaycli.RunOrderedSchedule(nil, strings.NewReader(input), &output); err == nil || output.Len() != 0 {
				t.Fatalf("invalid request accepted or emitted partial output: %v, %s", err, output.Bytes())
			}
		})
	}
}

func TestOrderedScheduleRetainsLongIdentifiersAndReportsOverheadOnly(t *testing.T) {
	t.Parallel()
	name := strings.Repeat("x", 180)
	input := `{"apiVersion":"argus.dev/predictive-ordered-schedule-request/v1","budgetMs":1,"overheadMs":2,"forceFullControl":false,
	"environments":[{"id":"LONG","setupMs":0}],
	"checks":[{"id":"prefix/LONG","environment":"LONG","durationMs":1,"required":false,"prerequisites":[]}],"order":["prefix/LONG"]}`
	var output bytes.Buffer
	if err := replaycli.RunOrderedSchedule(nil, strings.NewReader(strings.ReplaceAll(input, "LONG", name)), &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"mode":"overhead-over-budget"`, `"order":["prefix/` + name + `"]`, `"requiredIds":[]`, `"selected":[]`, `"estimatedDurationMs":2`} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("expected %s in %s", want, output.String())
		}
	}
}
