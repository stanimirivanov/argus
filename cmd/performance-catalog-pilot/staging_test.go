package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestVerifyStagingRequiresValidTruncationEvidence(t *testing.T) {
	t.Parallel()
	seed, err := os.ReadFile("../../internal/performance/adapters/perfeng/snapshot/pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var pages []json.RawMessage
	if err := json.Unmarshal(seed, &pages); err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatal("expected two fixture pages")
	}
	for index := range pages {
		pages[index] = bytes.Replace(pages[index], []byte(`"totalPages": 2`), []byte(`"totalPages": 3`), 1)
	}
	wrongPrincipal := func(page json.RawMessage) json.RawMessage {
		return bytes.Replace(page, []byte(`"argus-service"`), []byte(`"some-other-service"`), 1)
	}
	malformed := bytes.Replace(pages[1], []byte(`"PerformanceCatalogPage"`), []byte(`"WrongCatalogPage"`), 1)
	for _, scenario := range []struct {
		name          string
		first, second json.RawMessage
		valid         bool
	}{
		{name: "valid truncation", first: pages[0], second: pages[1], valid: true},
		{name: "wrong principal", first: wrongPrincipal(pages[0]), second: wrongPrincipal(pages[1])},
		{name: "malformed second page", first: pages[0], second: malformed},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			fixture, err := json.Marshal(struct {
				Exchanges       []exchange  `json:"exchanges"`
				ValidationTimes []time.Time `json:"validationTimes"`
			}{
				Exchanges:       []exchange{{Body: scenario.first}, {Cursor: "opaque-page-2", Body: scenario.second}},
				ValidationTimes: []time.Time{fixtureClock},
			})
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = verifyStaging(t.Context(), bytes.NewReader(fixture), &output, 3)
			if !scenario.valid {
				if err == nil || output.Len() != 0 {
					t.Fatalf("expected an unverified attempt with no observation, got %v and %s", err, output.Bytes())
				}
				return
			}
			if err != nil || !bytes.Contains(output.Bytes(), []byte(`"catalog":"rejected incomplete snapshot"`)) {
				t.Fatalf("expected a completed rejection, got %v and %s", err, output.Bytes())
			}
		})
	}
}
