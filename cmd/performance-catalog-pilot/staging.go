package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/stanimirivanov/argus/internal/performance/adapters/cataloghttp"
)

// A successful read supplies the times used for validation and for the final
// freshness check, in that order. The capture tool owns persistence.
type stagingObservation struct {
	Observation     observation `json:"observation"`
	ValidationTimes []time.Time `json:"validationTimes"`
}

type stagingFixture struct {
	Response        json.RawMessage `json:"response"`
	ValidationTimes []time.Time     `json:"validationTimes"`
}

const stagingFixtureLimit = 3 << 20

func runStaging(ctx context.Context, endpoint, token string, output io.Writer) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != catalogPath ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("staging requires a disposable loopback catalog endpoint")
	}

	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	result := stagingObservation{}
	source := cataloghttp.Source{
		Endpoint: endpoint,
		Token:    token,
		Expected: fixtureExpectations(),
		Client:   &http.Client{Transport: transport},
		Clock: func() time.Time {
			now := time.Now().UTC()
			result.ValidationTimes = append(result.ValidationTimes, now)

			return now
		},
	}

	return reportStaging(ctx, source, &result, output)
}

func verifyStaging(ctx context.Context, input io.Reader, output io.Writer) error {
	var fixture stagingFixture
	// Read one extra byte so the decoder's end-of-input check can distinguish
	// actual EOF from a longer stream with a valid prefix.
	wire := &io.LimitedReader{R: input, N: stagingFixtureLimit + 1}
	decoder := json.NewDecoder(wire)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil || len(fixture.Response) == 0 || len(fixture.Response) > 2<<20 ||
		len(fixture.ValidationTimes) != 2 || fixture.ValidationTimes[0].IsZero() ||
		fixture.ValidationTimes[1].Before(fixture.ValidationTimes[0]) || decoder.Decode(new(json.RawMessage)) != io.EOF || wire.N == 0 {
		return errors.New("invalid sanitized staging fixture")
	}

	result := stagingObservation{}
	requests := 0
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests != 1 || r.Method != http.MethodGet || r.URL.Path != catalogPath || r.URL.RawQuery != "" {
			return nil, errors.New("request absent from single-page staging fixture")
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(fixture.Response)),
		}, nil
	})
	source := cataloghttp.Source{
		Endpoint: "http://127.0.0.1" + catalogPath,
		Token:    fixtureToken,
		Expected: fixtureExpectations(),
		Client:   &http.Client{Transport: transport},
		Clock: func() time.Time {
			index := len(result.ValidationTimes)
			if index >= len(fixture.ValidationTimes) {
				return time.Time{}
			}
			now := fixture.ValidationTimes[index]
			result.ValidationTimes = append(result.ValidationTimes, now)

			return now
		},
	}

	return reportStaging(ctx, source, &result, output)
}

func reportStaging(ctx context.Context, source cataloghttp.Source, result *stagingObservation, output io.Writer) error {
	var err error
	result.Observation, err = inspectSource(ctx, source, nil, true)
	if err != nil || result.Observation.Outcome != "passed" || len(result.ValidationTimes) != 2 {
		return errors.New("staging catalog did not satisfy the single-page assertion")
	}

	return json.NewEncoder(output).Encode(result)
}
