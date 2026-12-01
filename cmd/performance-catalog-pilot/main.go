// Command performance-catalog-pilot runs the Argus-owned Release Verification
// assertion against disposable Perfeng catalog builds or their offline captures.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/performance/adapters/cataloghttp"
	"github.com/stanimirivanov/argus/internal/performance/adapters/perfeng"
)

const catalogPath = "/v1/performance-catalog"
const fixtureToken = "local-catalog-pilot"

var fixtureClock = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

type exchange struct {
	Cursor string          `json:"cursor"`
	Body   json.RawMessage `json:"response"`
}

type capture struct {
	Control   *capture   `json:"control,omitempty"`
	Single    bool       `json:"singlePage"`
	Baseline  []exchange `json:"baseline"`
	Candidate []exchange `json:"candidate"`
}

type observation struct {
	Outcome string `json:"outcome"`
	Output  output `json:"output"`
}

type output struct {
	Catalog  string `json:"catalog"`
	Pages    int    `json:"pages"`
	Profile  string `json:"profile,omitempty"`
	Baseline string `json:"approvedBaseline,omitempty"`
}

type reference struct {
	ID       string `json:"id"`
	Issuer   string `json:"issuer"`
	Revision string `json:"revision"`
	SHA      string `json:"sha256"`
}

type catalogPage struct {
	Snapshot struct {
		TotalPages int `json:"totalPages"`
	} `json:"snapshot"`
	Page struct {
		NextCursor *string `json:"nextCursor"`
	} `json:"page"`
	Items []struct {
		Kind       string    `json:"kind"`
		State      string    `json:"state"`
		Reference  reference `json:"reference"`
		Selections []struct {
			Baseline reference `json:"baseline"`
		} `json:"selections"`
	} `json:"items"`
}

func inspect(ctx context.Context, endpoint string, transport http.RoundTripper, trace *[]exchange, single bool) (observation, error) {
	source := cataloghttp.Source{
		Endpoint: endpoint, Token: fixtureToken, Client: &http.Client{Transport: transport},
		Clock:    func() time.Time { return fixtureClock },
		Expected: fixtureExpectations(),
	}

	expectedPages := 2
	if single {
		expectedPages = 1
	}

	return inspectSource(ctx, source, trace, expectedPages)
}

func fixtureExpectations() perfeng.Expectations {
	return perfeng.Expectations{
		Issuer: "https://provider.example/identity", PrincipalIssuer: "https://auth.example/tenant",
		PrincipalID: "argus-service", ProducerID: "perfeng-control-plane", ProducerVersion: "1.0.0",
	}
}

func inspectSource(ctx context.Context, source cataloghttp.Source, trace *[]exchange, expectedPages int) (observation, error) {
	pages, err := source.Fetch(ctx)
	if err != nil {
		// A finding requires the real reader to reject the whole catalog.
		// Transport and other validation errors leave the attempt unresolved.
		if pages == nil && ctx.Err() == nil && expectedPages > 1 && len(*trace) == expectedPages-1 &&
			err.Error() == "incomplete, mixed or reordered catalog pages" {
			var page catalogPage
			if json.Unmarshal((*trace)[len(*trace)-1].Body, &page) == nil &&
				page.Snapshot.TotalPages > len(*trace) && page.Page.NextCursor == nil {
				return observation{"failed", output{Catalog: "rejected incomplete snapshot", Pages: len(*trace)}}, nil
			}
		}

		return observation{}, fmt.Errorf("no usable catalog observation: %w", err)
	}
	var target catalogPage
	if len(pages) == expectedPages && json.Unmarshal(pages[len(pages)-1], &target) == nil {
		for _, item := range target.Items {
			profile := fixtureReference("checkout-smoke")
			baseline := fixtureReference("approved-baseline")
			if item.Kind == "profile" && item.State == "ACTIVE" && item.Reference == profile &&
				len(item.Selections) == 1 && item.Selections[0].Baseline == baseline {
				return observation{"passed", output{"accepted complete snapshot", len(pages), profile.ID, baseline.ID}}, nil
			}
		}
	}

	return observation{"failed", output{Catalog: "pinned profile or approved baseline missing", Pages: len(pages)}}, nil
}

func fixtureReference(id string) reference {
	return reference{id, "https://provider.example/identity", "1", strings.Repeat("a", 64)}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func replay(ctx context.Context, data capture) error {
	if data.Single || data.Control == nil || !data.Control.Single || data.Control.Control != nil {
		return errors.New("expected a paired regression capture and a passing control")
	}
	control, err := replayPair(ctx, *data.Control)
	if err != nil {
		return err
	}
	if control["baseline"].Outcome != "passed" || control["candidate"].Outcome != "passed" {
		return errors.New("the offline single-page control failed")
	}
	results, err := replayPair(ctx, data)
	if err != nil {
		return err
	}

	return json.NewEncoder(os.Stdout).Encode(results)
}

func replayPair(ctx context.Context, data capture) (map[string]observation, error) {
	results := map[string]observation{}
	for _, side := range []struct {
		name  string
		trace []exchange
	}{{"baseline", data.Baseline}, {"candidate", data.Candidate}} {
		var observed []exchange
		play := transportFunc(func(r *http.Request) (*http.Response, error) {
			index := len(observed)
			if index >= len(side.trace) || r.Method != "GET" || r.URL.Path != catalogPath ||
				r.URL.Query().Encode() != side.trace[index].Cursor {
				return nil, errors.New("request absent from published capture")
			}
			x := side.trace[index]
			observed = append(observed, x)

			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(x.Body)), Header: make(http.Header)}, nil
		})
		result, err := inspect(ctx, "http://127.0.0.1"+catalogPath, play, &observed, data.Single)
		if err != nil {
			return nil, err
		}
		if len(observed) != len(side.trace) {
			return nil, errors.New("unused exchanges in published capture")
		}
		results[side.name] = result
	}

	return results, nil
}

func captureLive(ctx context.Context, path, seed string, single bool) (_ observation, _ []exchange, resultErr error) {
	cmd := exec.CommandContext(ctx, path, "-test.run=^TestServeCatalogPilot$")
	cmd.Env = []string{"PERFENG_CATALOG_PILOT=multi"}
	if single {
		cmd.Env = []string{"PERFENG_CATALOG_PILOT=single"}
	}
	fixture, err := os.ReadFile(seed)
	if err != nil {
		return observation{}, nil, err
	}
	cmd.Stdin = bytes.NewReader(fixture)
	cmd.Stderr = os.Stderr
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return observation{}, nil, err
	}
	if err := cmd.Start(); err != nil {
		return observation{}, nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, stopProvider(cmd)) }()
	line, err := bufio.NewReader(stream).ReadString('\n')
	if err != nil {
		return observation{}, nil, err
	}
	endpoint := strings.TrimSpace(line)
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != catalogPath || u.RawQuery != "" {
		return observation{}, nil, errors.New("provider fixture did not return a loopback catalog endpoint")
	}
	var observed []exchange
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	o, err := inspect(ctx, endpoint, recordCatalog(transport, &observed), &observed, single)

	return o, observed, err
}

// recordCatalog keeps the bounded observed exchanges in memory for the assertion.
func recordCatalog(transport http.RoundTripper, observed *[]exchange) transportFunc {
	return func(r *http.Request) (*http.Response, error) {
		response, err := transport.RoundTrip(r)
		if err != nil || response.StatusCode != 200 {
			return response, err
		}
		b, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
		err = errors.Join(err, response.Body.Close())
		if err != nil || len(b) > 2<<20 || !json.Valid(b) {
			return nil, errors.New("invalid catalog capture")
		}
		response.Body = io.NopCloser(bytes.NewReader(b))
		*observed = append(*observed, exchange{r.URL.Query().Encode(), b})

		return response, nil
	}
}

func stopProvider(cmd *exec.Cmd) error {
	kill := cmd.Process.Kill()
	if errors.Is(kill, os.ErrProcessDone) {
		kill = nil
	}
	wait := cmd.Wait()
	var exited *exec.ExitError
	if errors.As(wait, &exited) {
		wait = nil // The process usually exits because the pilot stopped it.
	}

	return errors.Join(kill, wait)
}

// Only the standalone fixture's projected JSON and normalized cursor queries
// enter replay. Authentication, transport headers and endpoint origins stay local.
func sanitize(trace []exchange) error {
	aliases := map[string]string{"": ""}
	for index, x := range trace {
		query, err := url.ParseQuery(x.Cursor)
		if err != nil {
			return err
		}
		cursor, ok := aliases[query.Get("cursor")]
		if !ok {
			return errors.New("unexpected cursor in fixture capture")
		}
		var page map[string]json.RawMessage
		if err := json.Unmarshal(x.Body, &page); err != nil {
			return err
		}
		var position struct {
			Index  int     `json:"index"`
			Cursor *string `json:"cursor"`
			Next   *string `json:"nextCursor"`
		}
		if err := json.Unmarshal(page["page"], &position); err != nil {
			return err
		}
		if position.Cursor != nil {
			position.Cursor = &cursor
			trace[index].Cursor = url.Values{"cursor": {cursor}}.Encode()
		}
		if position.Next != nil {
			alias := fmt.Sprintf("page-%d", index+1)
			aliases[*position.Next] = alias
			position.Next = &alias
		}
		page["page"], err = json.Marshal(position)
		if err != nil {
			return err
		}
		if err := normalizeSnapshot(page); err != nil {
			return err
		}
		trace[index].Body, err = json.Marshal(page)
		if err != nil {
			return err
		}
	}

	return nil
}

func normalizeSnapshot(page map[string]json.RawMessage) error {
	var metadata map[string]json.RawMessage
	var identity map[string]json.RawMessage
	if err := json.Unmarshal(page["snapshot"], &metadata); err != nil {
		return err
	}
	if err := json.Unmarshal(metadata["reference"], &identity); err != nil {
		return err
	}
	identity["id"] = json.RawMessage(`"catalog-pilot"`)
	encoded, err := json.Marshal(identity)
	if err != nil {
		return err
	}
	metadata["reference"] = encoded
	page["snapshot"], err = json.Marshal(metadata)
	if err != nil {
		return err
	}

	return nil
}

type request struct {
	ID        string `json:"requestID"`
	Baseline  string `json:"baselineSHA256"`
	Candidate string `json:"candidateSHA256"`
	Receipt   struct {
		Registration struct {
			Runner    string `json:"runner"`
			Consumer  string `json:"consumerRevision"`
			Assertion string `json:"assertionRevision"`
		} `json:"registration"`
	} `json:"receipt"`
}

func digest(path string) (_ string, resultErr error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { resultErr = errors.Join(resultErr, f.Close()) }()
	h := sha256.New()
	_, err = io.Copy(h, f)

	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func run() error {
	offline := flag.Bool("replay", false, "read the pinned capture from stdin")
	stagingEndpoint := flag.String("staging-endpoint", "", "record reader times for one disposable loopback staging traversal")
	stagingReplayEndpoint := flag.String("staging-replay-endpoint", "", "replay a staging traversal through a loopback simulation using recorded times from stdin")
	stagingVerify := flag.Bool("staging-verify", false, "verify one sanitized staging traversal from stdin")
	stagingPages := flag.Int("staging-pages", 1, "expected complete staging catalog pages (1 or 3)")
	base := flag.String("baseline", "", "disposable baseline test executable")
	head := flag.String("candidate", "", "disposable candidate test executable")
	single := flag.Bool("single-page", false, "exercise the passing single-page control")
	seed := flag.String("seed", "", "provider-owned pilot seed JSON")
	capturePath := flag.String("capture", "", "write the sanitized replay capture to this path")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	if *stagingVerify || *stagingEndpoint != "" || *stagingReplayEndpoint != "" || *stagingPages != 1 {
		if *offline || *base != "" || *head != "" || *single || *seed != "" || *capturePath != "" || flag.NArg() != 0 {
			return errors.New("select exactly one staging pilot mode")
		}

		return runStagingMode(ctx, *stagingEndpoint, *stagingReplayEndpoint, *stagingVerify, *stagingPages)
	}
	if *offline {
		var data capture
		d := json.NewDecoder(io.LimitReader(os.Stdin, 8<<20))
		d.DisallowUnknownFields()
		if err := d.Decode(&data); err != nil {
			return err
		}

		return replay(ctx, data)
	}

	return runLive(ctx, *base, *head, *seed, *capturePath, *single)
}

func runStagingMode(ctx context.Context, endpoint, replayEndpoint string, verify bool, expectedPages int) error {
	if expectedPages != 1 && expectedPages != 3 {
		return errors.New("staging requires a one-page or three-page catalog scenario")
	}
	if replayEndpoint != "" {
		if endpoint != "" || verify {
			return errors.New("select the staging replay mode on its own")
		}

		return runStagingReplay(ctx, replayEndpoint, os.Stdin, os.Stdout, expectedPages)
	}
	if verify {
		if endpoint != "" {
			return errors.New("select exactly one staging pilot mode")
		}

		return verifyStaging(ctx, os.Stdin, os.Stdout, expectedPages)
	}

	return runStaging(ctx, endpoint, os.Getenv("ARGUS_CATALOG_STAGING_TOKEN"), os.Stdout, expectedPages)
}

func runLive(ctx context.Context, baseline, candidate, seed, capturePath string, single bool) error {
	var req request
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 2<<20)).Decode(&req); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	self, err := digest(executable)
	reg := req.Receipt.Registration
	runner := "argus-catalog-ci"
	if single {
		runner += "-single"
	}
	if err != nil || req.ID == "" || reg.Runner != runner || reg.Consumer != self || reg.Assertion != self {
		return errors.New("request does not pin the authorized Argus runner and assertion")
	}
	seedSHA, err := digest(seed)
	if err != nil {
		return err
	}
	actual := capture{Single: single}
	var attempts []any
	for _, side := range []struct {
		name, path, pin string
		trace           *[]exchange
	}{
		{"baseline", baseline, req.Baseline, &actual.Baseline}, {"candidate", candidate, req.Candidate, &actual.Candidate},
	} {
		got, err := digest(side.path)
		if err != nil || got != side.pin {
			return errors.New("provider build pin does not match the authorized request")
		}
		result, trace, err := captureLive(ctx, side.path, seed, single)
		if err != nil {
			return err
		}
		*side.trace = trace
		attempts = append(attempts, map[string]any{"requestID": req.ID, "producer": reg.Runner, "attemptID": rand.Text(),
			"side": side.name, "mode": "live", "providerSHA256": got, "consumerRevision": self, "assertionRevision": self,
			"configuration":      map[string]string{"scenario": fmt.Sprintf("single-page=%t", single)},
			"startingConditions": map[string]string{"fixtureSHA256": seedSHA, "fixture": "fresh fixture provider and authorized checkout profile"},
			"outcome":            result.Outcome, "output": result.Output})
	}
	if capturePath != "" {
		if err := writeCapture(capturePath, actual); err != nil {
			return err
		}
	}

	return json.NewEncoder(os.Stdout).Encode(map[string]any{"attempts": attempts})
}

func writeCapture(path string, actual capture) error {
	if err := errors.Join(sanitize(actual.Baseline), sanitize(actual.Candidate)); err != nil {
		return err
	}
	b, err := json.Marshal(actual)
	if err != nil {
		return err
	}

	return os.WriteFile(path, append(b, '\n'), 0600)
}

var commandSpec = commandline.Spec{
	Name:     "performance-catalog-pilot",
	Role:     "run the registered Perfeng catalog assertion and its offline replay",
	Synopsis: "performance-catalog-pilot [--replay | --staging-endpoint URL [--staging-pages N] | --staging-verify [--staging-pages N] | --staging-replay-endpoint URL [--staging-pages N] | --baseline PATH --candidate PATH --seed PATH [--single-page] [--capture PATH]]",
}

func main() {
	if code, handled := commandline.HandleMeta(os.Args[1:], os.Stdout, os.Stderr, commandSpec); handled {
		os.Exit(code)
	}

	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
