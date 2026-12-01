package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stanimirivanov/argus/internal/performance/adapters/cataloghttp"
	"github.com/stanimirivanov/argus/internal/performance/adapters/perfeng"
)

// Report only the clock reads reached during the traversal. The capture tool
// owns persistence and matches each observation to the approved scenario.
type stagingObservation struct {
	Observation     observation `json:"observation"`
	ValidationTimes []time.Time `json:"validationTimes"`
}

type stagingFixture struct {
	Response        json.RawMessage `json:"response"`
	Exchanges       []exchange      `json:"exchanges"`
	ValidationTimes []time.Time     `json:"validationTimes"`
}

const stagingFixtureLimit = 3 << 20

func runStaging(ctx context.Context, endpoint, token string, output io.Writer, expectedPages int) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != catalogPath ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("staging requires a disposable loopback catalog endpoint")
	}

	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	result := stagingObservation{}
	var observed []exchange
	source := cataloghttp.Source{
		Endpoint: endpoint,
		Token:    token,
		Expected: fixtureExpectations(),
		Client:   &http.Client{Transport: recordCatalog(transport, &observed)},
		Clock: func() time.Time {
			now := time.Now().UTC()
			result.ValidationTimes = append(result.ValidationTimes, now)

			return now
		},
	}

	if err := observeStaging(ctx, source, &observed, &result, expectedPages); err != nil {
		return err
	}

	return json.NewEncoder(output).Encode(result)
}

func verifyStaging(ctx context.Context, input io.Reader, output io.Writer, expectedPages int) error {
	fixture, err := readStagingFixture(input, expectedPages)
	if err != nil {
		return err
	}
	count := len(fixture.Exchanges)

	result := stagingObservation{}
	var observed []exchange
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		index := len(observed)
		if index >= count || r.Method != http.MethodGet || r.URL.Path != catalogPath {
			return nil, errors.New("request absent from staging fixture")
		}
		captured := fixture.Exchanges[index]
		query := ""
		if captured.Cursor != "" {
			query = url.Values{"cursor": {captured.Cursor}}.Encode()
		}
		if r.URL.RawQuery != query || len(captured.Body) == 0 || len(captured.Body) > 2<<20 {
			return nil, errors.New("request absent from staging fixture")
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(captured.Body)),
		}, nil
	})
	source := cataloghttp.Source{
		Endpoint: "http://127.0.0.1" + catalogPath,
		Token:    fixtureToken,
		Expected: fixtureExpectations(),
		Client:   &http.Client{Transport: recordCatalog(transport, &observed)},
		Clock:    stagingClock(fixture.ValidationTimes, &result),
	}
	if err := observeStaging(ctx, source, &observed, &result, expectedPages); err != nil {
		return err
	}
	if len(observed) != count || len(result.ValidationTimes) != len(fixture.ValidationTimes) {
		return errors.New("sanitized staging fixture has unused evidence")
	}

	return json.NewEncoder(output).Encode(result)
}

// runStagingReplay routes the existing assertion through an isolated HTTP
// simulation. The runner receives only the recorded clock evidence on stdin.
func runStagingReplay(ctx context.Context, endpoint string, input io.Reader, output io.Writer, expectedPages int) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !strings.HasSuffix(u.EscapedPath(), catalogPath) {
		return errors.New("staging replay requires a disposable loopback catalog endpoint")
	}
	var clock struct {
		ValidationTimes []time.Time `json:"validationTimes"`
	}
	if !decodeStagingInput(input, 4096, &clock) || !validStagingReplayClock(clock.ValidationTimes, expectedPages) {
		return errors.New("invalid staging replay clock evidence")
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	result := stagingObservation{}
	var observed []exchange
	source := cataloghttp.Source{
		Endpoint: endpoint,
		Token:    fixtureToken,
		Expected: fixtureExpectations(),
		Client:   &http.Client{Transport: recordCatalog(transport, &observed)},
		Clock:    stagingClock(clock.ValidationTimes, &result),
	}
	result.Observation, err = inspectSource(ctx, source, &observed, expectedPages)
	if err != nil || ctx.Err() != nil || len(result.ValidationTimes) != len(clock.ValidationTimes) {
		return errors.New("staging catalog observation is unverified")
	}
	if len(clock.ValidationTimes) == 1 && (result.Observation.Output.Catalog != "rejected incomplete snapshot" ||
		!validTruncation(observed, source.Expected, result.ValidationTimes[0])) {
		return errors.New("staging catalog observation is unverified")
	}

	return json.NewEncoder(output).Encode(result)
}

func validStagingReplayClock(times []time.Time, expectedPages int) bool {
	if len(times) == 1 {
		return expectedPages == 3 && !times[0].IsZero()
	}

	return len(times) == 2 && !times[0].IsZero() && !times[1].Before(times[0])
}

func stagingClock(times []time.Time, result *stagingObservation) func() time.Time {
	return func() time.Time {
		index := len(result.ValidationTimes)
		if index >= len(times) {
			return time.Time{}
		}
		now := times[index]
		result.ValidationTimes = append(result.ValidationTimes, now)

		return now
	}
}

func decodeStagingInput(input io.Reader, limit int64, destination any) bool {
	// Detect a longer stream with a valid prefix before accepting EOF.
	wire := &io.LimitedReader{R: input, N: limit + 1}
	decoder := json.NewDecoder(wire)
	decoder.DisallowUnknownFields()

	return decoder.Decode(destination) == nil && decoder.Decode(new(json.RawMessage)) == io.EOF && wire.N != 0
}

func readStagingFixture(input io.Reader, expectedPages int) (stagingFixture, error) {
	var fixture stagingFixture
	if !decodeStagingInput(input, stagingFixtureLimit, &fixture) {
		return stagingFixture{}, errors.New("invalid sanitized staging fixture")
	}
	if expectedPages == 1 && fixture.Exchanges == nil {
		fixture.Exchanges = []exchange{{Body: fixture.Response}}
	} else if fixture.Response != nil || expectedPages == 1 {
		return stagingFixture{}, errors.New("invalid sanitized staging fixture")
	}
	count := len(fixture.Exchanges)
	if count < 1 || count > expectedPages || (expectedPages == 3 && count < 2) ||
		len(fixture.ValidationTimes) < 1 || len(fixture.ValidationTimes) > 2 || fixture.ValidationTimes[0].IsZero() ||
		(len(fixture.ValidationTimes) == 2 && fixture.ValidationTimes[1].Before(fixture.ValidationTimes[0])) {
		return stagingFixture{}, errors.New("invalid sanitized staging fixture")
	}

	return fixture, nil
}

func observeStaging(ctx context.Context, source cataloghttp.Source, trace *[]exchange, result *stagingObservation, expectedPages int) error {
	var err error
	result.Observation, err = inspectSource(ctx, source, trace, expectedPages)
	if err != nil || ctx.Err() != nil {
		return errors.New("staging catalog observation is unverified")
	}
	if result.Observation.Outcome == "passed" && len(result.ValidationTimes) == 2 {
		return nil
	}
	if expectedPages == 3 && result.Observation.Output.Catalog == "rejected incomplete snapshot" &&
		len(result.ValidationTimes) == 1 && validTruncation(*trace, source.Expected, result.ValidationTimes[0]) {
		return nil
	}

	return errors.New("staging catalog observation is unverified")
}

// The normal reader reports an incomplete snapshot before checking scope,
// freshness or later page shapes. Validate each observed page as evidence.
func validTruncation(trace []exchange, expected perfeng.Expectations, at time.Time) bool {
	if len(trace) != 2 || perfeng.ValidatePageEvidence(trace[0].Body, expected, at) != nil ||
		perfeng.ValidatePageEvidence(trace[1].Body, expected, at) != nil {
		return false
	}
	type page struct {
		Snapshot json.RawMessage `json:"snapshot"`
		Page     struct {
			Index      int     `json:"index"`
			Cursor     *string `json:"cursor"`
			NextCursor *string `json:"nextCursor"`
		} `json:"page"`
	}
	var first, second page
	if json.Unmarshal(trace[0].Body, &first) != nil || json.Unmarshal(trace[1].Body, &second) != nil ||
		!bytes.Equal(first.Snapshot, second.Snapshot) || first.Page.Index != 0 || second.Page.Index != 1 ||
		trace[0].Cursor != "" || first.Page.Cursor != nil || first.Page.NextCursor == nil ||
		second.Page.Cursor == nil || *first.Page.NextCursor != *second.Page.Cursor || second.Page.NextCursor != nil ||
		trace[1].Cursor != (url.Values{"cursor": {*first.Page.NextCursor}}).Encode() {
		return false
	}
	var snapshot struct {
		TotalPages int `json:"totalPages"`
	}

	return json.Unmarshal(first.Snapshot, &snapshot) == nil && snapshot.TotalPages == 3
}
