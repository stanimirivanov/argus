package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestStagingReplayUsesRecordedClockOverHTTP(t *testing.T) {
	t.Parallel()
	dataset, err := os.ReadFile("../../internal/performance/adapters/perfeng/snapshot/pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var pages []struct {
		Snapshot map[string]any    `json:"snapshot"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(dataset, &pages); err != nil || len(pages) != 2 {
		t.Fatalf("read catalog example: %v", err)
	}
	validation := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	freshness := validation.Add(time.Second)
	snapshot := pages[0].Snapshot
	snapshot["totalPages"] = 1
	snapshot["generatedAt"] = validation.Add(-time.Minute)
	snapshot["validUntil"] = validation.Add(time.Minute)
	input, err := json.Marshal(map[string][]time.Time{"validationTimes": {validation, freshness}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, outcome string
		want          output
		items         []json.RawMessage
	}{
		{
			name: "matching profile", outcome: "passed",
			want:  output{"accepted complete snapshot", 1, "checkout-smoke", "approved-baseline"},
			items: append(pages[0].Items, pages[1].Items...),
		},
		{
			name: "accepted catalog with missing profile", outcome: "failed",
			want:  output{Catalog: "pinned profile or approved baseline missing", Pages: 1},
			items: []json.RawMessage{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			metadata := maps.Clone(snapshot)
			if len(test.items) == 0 {
				ref := maps.Clone(snapshot["reference"].(map[string]any))
				ref["sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte("[]")))
				metadata["reference"] = ref
				metadata["totalItems"] = 0
			}
			page, err := json.Marshal(map[string]any{
				"schemaVersion": 1, "kind": "PerformanceCatalogPage", "snapshot": metadata,
				"page":  map[string]any{"index": 0, "cursor": nil, "nextCursor": nil},
				"items": test.items,
			})
			if err != nil {
				t.Fatal(err)
			}

			const path = "/rest/Staging/1/v1/performance-catalog"
			var requests atomic.Int32
			simulation := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != path || r.URL.RawQuery != "" {
					t.Errorf("unexpected replay request %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write(page); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(simulation.Close)

			var result bytes.Buffer
			if err := runStagingReplay(t.Context(), simulation.URL+path, bytes.NewReader(input), &result); err != nil {
				t.Fatal(err)
			}
			var proof stagingObservation
			if err := json.Unmarshal(result.Bytes(), &proof); err != nil {
				t.Fatal(err)
			}
			if requests.Load() != 1 || proof.Observation != (observation{test.outcome, test.want}) ||
				len(proof.ValidationTimes) != 2 || !proof.ValidationTimes[0].Equal(validation) || !proof.ValidationTimes[1].Equal(freshness) {
				t.Fatalf("unexpected replay result with %d requests: %+v", requests.Load(), proof)
			}
			if test.outcome == "failed" {
				fixture, err := json.Marshal(struct {
					Response        json.RawMessage `json:"response"`
					ValidationTimes []time.Time     `json:"validationTimes"`
				}{page, []time.Time{validation, freshness}})
				if err != nil {
					t.Fatal(err)
				}
				result.Reset()
				if err := verifyStaging(t.Context(), bytes.NewReader(fixture), &result, 1); err == nil || result.Len() != 0 {
					t.Fatalf("staging verification accepted a failed assertion: %v, %s", err, result.Bytes())
				}
			}
		})
	}
}
