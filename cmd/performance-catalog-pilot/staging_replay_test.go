package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestStagingReplayUsesRecordedClockOverHTTP(t *testing.T) {
	t.Parallel()
	validation := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	times := []time.Time{validation, validation.Add(time.Second)}
	input, err := json.Marshal(map[string][]time.Time{"validationTimes": times})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		empty bool
		want  observation
	}{
		{
			name: "matching profile",
			want: observation{"passed", output{"accepted complete snapshot", 1, "checkout-smoke", "approved-baseline"}},
		},
		{
			name: "accepted catalog with missing profile", empty: true,
			want: observation{"failed", output{Catalog: "pinned profile or approved baseline missing", Pages: 1}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := stagingReplayTestPage(t, validation, test.empty)
			proof := stagingReplayFromTestServer(t, page, input)
			if proof.Observation != test.want || !slices.EqualFunc(proof.ValidationTimes, times, time.Time.Equal) {
				t.Fatalf("unexpected replay observation: %+v", proof)
			}
			if test.empty {
				fixture, err := json.Marshal(stagingFixture{Response: page, ValidationTimes: times})
				if err != nil {
					t.Fatal(err)
				}
				var result bytes.Buffer
				if err := verifyStaging(t.Context(), bytes.NewReader(fixture), &result, 1); err == nil || result.Len() != 0 {
					t.Fatalf("staging verification accepted a failed assertion: %v, %s", err, result.Bytes())
				}
			}
		})
	}
}

func stagingReplayTestPage(t *testing.T, validation time.Time, empty bool) json.RawMessage {
	t.Helper()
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
	snapshot := pages[0].Snapshot
	snapshot["totalPages"] = 1
	snapshot["generatedAt"] = validation.Add(-time.Minute)
	snapshot["validUntil"] = validation.Add(time.Minute)
	items := append(pages[0].Items, pages[1].Items...)
	if empty {
		snapshot["reference"].(map[string]any)["sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte("[]")))
		snapshot["totalItems"] = 0
		items = []json.RawMessage{}
	}
	page, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "kind": "PerformanceCatalogPage", "snapshot": snapshot,
		"page":  map[string]any{"index": 0, "cursor": nil, "nextCursor": nil},
		"items": items,
	})
	if err != nil {
		t.Fatal(err)
	}

	return page
}

func stagingReplayFromTestServer(t *testing.T, page, clocks []byte) stagingObservation {
	t.Helper()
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
	if err := runStagingReplay(t.Context(), simulation.URL+path, bytes.NewReader(clocks), &result, 1); err != nil {
		t.Fatal(err)
	}
	var proof stagingObservation
	if err := json.Unmarshal(result.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("expected one replay request, got %d", requests.Load())
	}

	return proof
}
