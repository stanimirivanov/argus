package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"
)

func TestStagingHTTPReplayRejectsIncompleteHistoricalCatalog(t *testing.T) {
	t.Parallel()
	dataset, err := os.ReadFile("../../internal/performance/adapters/perfeng/snapshot/pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var pages []json.RawMessage
	if err := json.Unmarshal(dataset, &pages); err != nil || len(pages) != 2 {
		t.Fatalf("read catalog example: %v", err)
	}
	for i := range pages {
		pages[i] = bytes.Replace(pages[i], []byte(`"totalPages": 2`), []byte(`"totalPages": 3`), 1)
	}
	requests := make(chan string, 3)
	sim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.RawQuery
		index := 0
		if r.URL.RawQuery == "cursor=opaque-page-2" {
			index = 1
		}
		if _, err := w.Write(pages[index]); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(sim.Close)

	times := []time.Time{fixtureClock}
	input, err := json.Marshal(map[string][]time.Time{"validationTimes": times})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runStagingReplay(t.Context(), sim.URL+catalogPath, bytes.NewReader(input), &output, 3); err != nil {
		t.Fatal(err)
	}
	var proof stagingObservation
	if err := json.Unmarshal(output.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	if proof.Observation.Outcome != "failed" || proof.Observation.Output.Catalog != "rejected incomplete snapshot" ||
		proof.Observation.Output.Pages != 2 || !slices.EqualFunc(proof.ValidationTimes, times, time.Time.Equal) {
		t.Fatalf("expected a complete rejection with one clock read: %+v", proof)
	}
	if len(requests) != 2 || <-requests != "" || <-requests != "cursor=opaque-page-2" {
		t.Fatal("expected the initial request and recorded continuation in order")
	}
}
