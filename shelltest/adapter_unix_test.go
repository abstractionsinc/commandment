//go:build !windows

package shelltest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestNativeAdapterProjectsNativeCapabilities(t *testing.T) {
	t.Parallel()
	tokens := []string{"paths", "files", "directories", "executables", "users", "hosts", "environment-variables"}
	kinds := []cli.CompletionNativeKind{cli.CompletionNativePaths, cli.CompletionNativeFiles, cli.CompletionNativeDirectories, cli.CompletionNativeExecutables, cli.CompletionNativeUsers, cli.CompletionNativeHosts, cli.CompletionNativeEnvironmentVariables}
	type configuration struct{ Value string }
	complete := func(_ context.Context, _ *configuration, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		for index, token := range tokens {
			if request.Text == token {
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: token,
						Kind:  cli.CompletionCandidateFlag,
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageWarning,
						Text: "careful",
					}},
					Native: &cli.CompletionNativeIntent{
						Kind: kinds[index],
						Mode: cli.CompletionNativeAlways,
					},
				}
				return result, nil
			}
		}
		return cli.CompletionContribution{}, fmt.Errorf("unexpected request %q", request.Text)
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	requests := make([]string, 0, 2*len(tokens))
	for _, token := range tokens {
		base := fmt.Sprintf("records\nshell\tbash\t5.2\ninput\texact\t1\t0\t%d\targument-bytes\nword\t0\t%s\texact\ncapability\tcandidate-kinds\ncapability\tmessages\n", len(token), token)
		requests = append(requests, base+"native-capability\tfuture-native\nend\n", base+"native-capability\t"+token+"\nend\n")
	}
	record := t.TempDir()
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	for index, token := range tokens {
		without := wireResponse(t, record, 2*index)
		with := wireResponse(t, record, 2*index+1)
		for _, output := range []string{without, with} {
			if !strings.Contains(output, "item-kind\t0\tflag\n") {
				t.Fatalf("candidate projection for %s: %s", token, output)
			}
			if !strings.Contains(output, "message\t0\twarning\tcareful\n") {
				t.Fatalf("candidate projection for %s: %s", token, output)
			}
		}
		if strings.Contains(without, "native\t") {
			t.Fatalf("native capability %s: without=%q with=%q", token, without, with)
		}
		if !strings.Contains(with, "native\t0\t"+token+"\n") {
			t.Fatalf("native capability %s: without=%q with=%q", token, without, with)
		}
	}
}

func TestNativeAdapterProjectsDelegation(t *testing.T) {
	t.Parallel()
	type configuration struct{ Rest []string }
	delegate := func(_ context.Context, _ *configuration, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) { //nolint:unparam // The public delegation callback contract includes the error result.
		result := cli.CompletionDelegation{
			Args:   request.Args,
			Cursor: request.Cursor,
		}
		return result, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			destination := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				argument := form.Remainder(destination, "rest", cli.Count.ZeroOrMore())
				argument.DelegateCompletionBy(delegate)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	const records = "records\nshell\tbash\t5.2\ninput\texact\t2\t1\t2\targument-bytes\nword\t0\tleft\texact\nword\t1\tri\texact\n"
	const jsonRequest = `{"shell":{"family":"bash","version":"5.2"},"input":{"topology":"exact","words":[{"value":"left","fidelity":"exact"},{"value":"ri","fidelity":"exact"}],"cursor":{"word":1,"byte":2,"space":"argument-bytes"}}}`
	requests := []string{records + "end\n", records + "capability\tdelegation\nend\n", "json\n" + jsonRequest, "json\n" + strings.TrimSuffix(jsonRequest, "}") + `,"capabilities":["delegation"]}`}
	record := t.TempDir()
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	target := wireTarget(t, requests, record)
	shelltest.Complete(t, app, target, input)

	if output := wireResponse(t, record, 0); strings.Contains(output, "delegation") {
		t.Fatalf("unrequested delegation: %s", output)
	}
	output := wireResponse(t, record, 1)
	for _, line := range []string{"delegation\t1\t2\n", "delegation-arg\t0\tleft\n", "delegation-arg\t1\tri\n"} {
		if !strings.Contains(output, line) {
			t.Fatalf("delegation missing %q: %s", line, output)
		}
	}
	for index := 2; index < 4; index++ {
		var response struct {
			Delegation json.RawMessage `json:"delegation"`
		}
		wireValue := wireResponse(t, record, index)
		if err := json.Unmarshal([]byte(wireValue), &response); err != nil {
			t.Fatal(err)
		}
		var want string
		if index == 3 {
			want = `{"args":["left","ri"],"cursor":{"argument":1,"byte":2}}`
		}
		if string(response.Delegation) != want {
			t.Fatalf("delegation = %s, want %s", response.Delegation, want)
		}
	}
}

func TestNativeRecordsPreservesOpaqueWord(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	complete := func(_ context.Context, _ *configuration, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		if request.Text != "a\xffb" || request.Cursor != 3 {
			return cli.CompletionContribution{}, fmt.Errorf("opaque input changed: %q/%d", request.Text, request.Cursor)
		}
		result := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{{
				Value:  "remote",
				Detail: request.Text,
			}},
		}
		return result, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := "records\nshell\tbash\t\ninput\texact\t-1\t0\t3\targument-bytes\nword\t0\ta\\xFFb\texact\nmatching\tclient\ncapability\tdetails\nend\n"
	record := t.TempDir()
	requests := []string{request}
	target := wireTarget(t, requests, record)
	completionInput := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, completionInput)
	output := wireResponse(t, record, 0)
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) == 5 && fields[0] == "item" && fields[2] == "remote" && strings.Contains(output, "item-detail\t"+fields[1]+"\ta\\xFFb\n") {
			return
		}
	}
	t.Fatalf("opaque value not preserved: %q", output)
}

// The test provider is a wire consumer. It emits the documented adapter
// request through the generated integration's actual helper and records the
// returned stdout bytes before native completion finishes. It does not use
// the engine's codecs or publish an interpretation of their private state.
func wireTarget(t *testing.T, requests []string, record string) shelltest.Target[string] {
	t.Helper()
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		activation := shellQuote(g.ActivationValue)
		application := shellQuote(g.ApplicationName)
		var source strings.Builder
		source.WriteString("__wire_complete() {\n")
		for index, request := range requests {
			// Octal escapes preserve every request byte, including malformed
			// UTF-8 and NUL, without requiring those bytes in a setup text file.
			name := fmt.Sprintf("sent-%d", index)
			path := filepath.Join(record, name)
			quoted := shellQuote(path)
			fmt.Fprintf(&source, "  printf sent > %s\n", quoted)
			printf := terminalPrintf(request)
			payload := strings.TrimSuffix(printf, "\n")
			id := strconv.Itoa(index)
			response := filepath.Join(record, id)
			destination := shellQuote(response)
			fmt.Fprintf(&source, "  %s | env %s=%s %s > %s || return\n", payload, g.ActivationEnvironment, activation, application, destination)
		}
		source.WriteString("  COMPREPLY=()\n}\ncomplete -F __wire_complete -- ")
		source.WriteString(application)
		source.WriteByte('\n')
		return source.String(), nil
	}
	provider := cli.Shell.Custom("wire-consumer", generate)
	bash := bashRuntime(t)
	target := bashTarget(t, bash, provider)
	target.Interpret = func(shelltest.Observation) (string, error) {
		t.Log("wire observation interpreted")
		return "observed", nil
	}
	return target
}

func wireResponse(t *testing.T, record string, index int) string {
	t.Helper()
	name := strconv.Itoa(index)
	path := filepath.Join(record, name)
	data, err := os.ReadFile(path) //nolint:gosec // Test-owned adapter output.
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const (
	wireRecordsRequest = "records\nshell\tbash\t5.2\ninput\texact\t1\t0\t2\targument-bytes\nword\t0\tre\texact\n"
	wireJSONRequest    = `{"shell":{"family":"bash","version":"5.2"},"input":{"topology":"exact","words":[{"value":"re","fidelity":"exact"}],"cursor":{"word":0,"byte":2,"space":"argument-bytes"}}}`
)

func TestNativeAdapterRequestAndResponseCodecs(t *testing.T) {
	t.Parallel()
	caps := []string{"descriptions", "details", "groups", "candidate-kinds", "match-ranges", "commit-characters", "messages", "delegation", "future-capability"}
	native := []string{"files", "future-native"}
	var capabilityRecords strings.Builder
	for _, capability := range caps {
		capabilityRecords.WriteString("capability\t" + capability + "\n")
	}
	for _, capability := range native {
		capabilityRecords.WriteString("native-capability\t" + capability + "\n")
	}
	capJSON, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	nativeJSON, err := json.Marshal(native)
	if err != nil {
		t.Fatal(err)
	}
	fullJSONRequest := strings.TrimSuffix(wireJSONRequest, "}") + `,"capabilities":` + string(capJSON) + `,"native_capabilities":` + string(nativeJSON) + `}`
	requests := []string{
		wireRecordsRequest + "end\n",
		"json\n" + wireJSONRequest,
		wireRecordsRequest + capabilityRecords.String() + "end\n",
		"json\n" + fullJSONRequest,
		strings.Replace(wireRecordsRequest, "records\n", "records\nresponse-encoding\tjson\n", 1) + capabilityRecords.String() + "end\n",
		"json\n" + strings.Replace(fullJSONRequest, `{"shell"`, `{"response_encoding":"records","shell"`, 1),
		// The exact topology ignores the serialized prefix; omitted JSON
		// defaults use the observed-word lane and prefix matching.
		strings.Replace(wireRecordsRequest, "exact\t1\t0", "exact\t-1\t0", 1) + "end\n",
		"json\n" + `{"shell":{"family":"bash","version":""},"input":{"words":[{"value":"re"}],"cursor":{"word":0,"byte":2}}}`,
	}
	type configuration struct{ Value string }
	var mu sync.Mutex
	var observed []string
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(_ context.Context, _ *configuration, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				mu.Lock()
				observed = append(observed, request.Text)
				mu.Unlock()
				if request.Cursor != 2 || request.Text != "re" || request.Trigger.Kind != cli.CompletionTriggerInvoked || request.Limit != 0 || request.WorkingDirectory == "" {
					return cli.CompletionContribution{}, fmt.Errorf("unexpected semantic request: text=%q cursor=%d trigger=%v limit=%d cwd=%q", request.Text, request.Cursor, request.Trigger.Kind, request.Limit, request.WorkingDirectory)
				}
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:            "remote",
						Replacement:      []string{"remote"},
						DisplayText:      "Remote",
						Description:      "description",
						Detail:           "detail",
						GroupID:          "g",
						Kind:             cli.CompletionCandidateValue,
						Spacing:          cli.CompletionSpacingNoSpace,
						CommitCharacters: []rune{'/'},
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "g",
						Label: "Group",
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageWarning,
						Text: "message",
					}},
					Native: &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					},
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	record := t.TempDir()
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if got != "observed" {
		t.Fatalf("wire operation result = %q", got)
	}
	if len(observed) < len(requests) {
		t.Fatalf("insufficient semantic requests: %q", observed)
	}
	invalid := func(value string) bool {
		return value != "re"
	}
	if slices.ContainsFunc(observed, invalid) {
		t.Fatalf("unexpected semantic requests: %q", observed)
	}
	minimalRecords := wireResponse(t, record, 0)
	minimalJSON := wireResponse(t, record, 1)
	fullRecords := wireResponse(t, record, 2)
	fullJSON := wireResponse(t, record, 3)
	jsonPreference := wireResponse(t, record, 4)
	if jsonPreference != fullJSON {
		t.Fatalf("JSON preference response = %q, want %q", jsonPreference, fullJSON)
	}
	recordsPreference := wireResponse(t, record, 5)
	if recordsPreference != fullRecords {
		t.Fatalf("records preference response = %q, want %q", recordsPreference, fullRecords)
	}
	defaultRecords := wireResponse(t, record, 6)
	if defaultRecords != minimalRecords {
		t.Fatalf("default records = %q, want %q", defaultRecords, minimalRecords)
	}
	defaultJSON := wireResponse(t, record, 7)
	if defaultJSON != minimalJSON {
		t.Fatalf("default JSON = %q, want %q", defaultJSON, minimalJSON)
	}
	assertAdapterProjection(t, minimalRecords, minimalJSON, fullRecords, fullJSON)
}

func assertAdapterProjection(t *testing.T, minimalRecords, minimalJSON, fullRecords, fullJSON string) {
	t.Helper()
	// Core expectations come from the public completion declaration and the
	// documented adapter grammar, not from an engine encoder.
	for _, output := range []string{minimalRecords, fullRecords} {
		for _, line := range []string{"result\tfalse\n", "replace\t0\t0\t2\n", "item\t0\tremote\ttrue\tno-space\n", "item-replacement\t0\t0\tremote\n", "item-display\t0\tRemote\n", "end\n"} {
			if !strings.Contains(output, line) {
				t.Fatalf("Records core missing %q:\n%s", line, output)
			}
		}
	}
	for _, line := range []string{"item-description\t0\tdescription\n", "item-detail\t0\tdetail\n", "item-kind\t0\tvalue\n", "item-group\t0\tg\n", "item-match-range\t0\t0\t0\t2\n", "item-commit-character\t0\t0\t/\n", "group\t0\tg\tGroup\n", "message\t0\twarning\tmessage\n", "native\t0\tfiles\n"} {
		if strings.Contains(minimalRecords, line) {
			t.Fatalf("Records optional projection of %q: minimal=%q full=%q", line, minimalRecords, fullRecords)
		}
		if !strings.Contains(fullRecords, line) {
			t.Fatalf("Records optional projection of %q: minimal=%q full=%q", line, minimalRecords, fullRecords)
		}
	}
	for _, test := range []struct {
		wire string
		full bool
	}{{
		wire: minimalJSON,
		full: false,
	}, {
		wire: fullJSON,
		full: true,
	}} {
		var response struct {
			Failed  bool `json:"failed"`
			Replace struct {
				Argument int `json:"argument"`
				Start    int `json:"start"`
				End      int `json:"end"`
			} `json:"replace"`
			Items      []map[string]json.RawMessage `json:"items"`
			Groups     json.RawMessage              `json:"groups"`
			Messages   json.RawMessage              `json:"messages"`
			Native     json.RawMessage              `json:"native"`
			Delegation json.RawMessage              `json:"delegation"`
		}
		if err := json.Unmarshal([]byte(test.wire), &response); err != nil {
			t.Fatalf("decode JSON core: %v", err)
		}
		if response.Failed {
			t.Fatalf("JSON reports failure: %s", test.wire)
		}
		if response.Replace.Argument != 0 || response.Replace.Start != 0 || response.Replace.End != 2 {
			t.Fatalf("JSON replacement = %+v", response.Replace)
		}
		if len(response.Items) != 1 {
			t.Fatalf("JSON item count = %d, want 1", len(response.Items))
		}
		for name, want := range map[string]string{"value": `"remote"`, "replacement": `["remote"]`, "spacing": `"no-space"`, "display_text": `"Remote"`} {
			if string(response.Items[0][name]) != want {
				t.Fatalf("JSON core member %s = %s, want %s", name, response.Items[0][name], want)
			}
		}
		for name, want := range map[string]string{"description": `"description"`, "detail": `"detail"`, "kind": `"value"`, "group": `"g"`, "match_ranges": `[{"start":0,"end":2}]`, "commit_characters": `["/"]`} {
			if !test.full {
				want = ""
			}
			if string(response.Items[0][name]) != want {
				t.Fatalf("JSON optional member %s = %s, want %s", name, response.Items[0][name], want)
			}
		}
		for _, forbidden := range []string{"sensitive", "target_indexes", "required", "conditional", "score", "declaration", "diagnostics", "repairs"} {
			if strings.Contains(test.wire, `"`+forbidden+`"`) {
				t.Fatalf("private metadata crossed adapter: %s", test.wire)
			}
		}
		if test.full {
			if string(response.Groups) != `[{"id":"g","label":"Group"}]` || string(response.Messages) != `[{"kind":"warning","text":"message"}]` || string(response.Native) != `["files"]` {
				t.Fatalf("JSON full response: %s", test.wire)
			}
		} else if len(response.Groups)+len(response.Messages)+len(response.Native)+len(response.Delegation) != 0 {
			t.Fatalf("JSON baseline leaked optional material: %s", test.wire)
		}
	}
}

// The expected envelopes are independent of the implementation under test.
type responseEnvelope struct {
	name    string
	request string
	prefix  string
	suffix  string
}

const responseLimit = 8 << 20

var responseEnvelopes = [...]responseEnvelope{ //nolint:gochecknoglobals // Read-only wire fixtures.
	{
		name:    "records",
		request: wireRecordsRequest + "capability\tdetails\nend\n",
		prefix:  "result\tfalse\nreplace\t0\t0\t2\nspacing\tdefault\nitem\t0\tremote\tfalse\tdefault\nitem-detail\t0\t",
		suffix:  "\nend\n",
	},
	{
		name:    "json",
		request: "json\n" + `{"shell":{"family":"bash","version":"5.2"},"input":{"topology":"exact","words":[{"value":"re","fidelity":"exact"}],"cursor":{"word":0,"byte":2,"space":"argument-bytes"}},"capabilities":["details"]}`,
		prefix:  `{"failed":false,"replace":{"argument":0,"start":0,"end":2},"spacing":"default","items":[{"value":"remote","spacing":"default","detail":"`,
		suffix:  "\"}]}\n",
	},
}

func responseApplication(t *testing.T, contribution cli.CompletionContribution, invoked *atomic.Bool) cli.Application {
	t.Helper()
	type configuration struct{ Value string }
	complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) { //nolint:unparam // The public callback contract includes the error result.
		invoked.Store(true)
		return contribution, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestNativeAdapterPublishesExactLimit(t *testing.T) {
	t.Parallel()
	for _, envelope := range responseEnvelopes {
		t.Run(envelope.name, func(t *testing.T) {
			t.Parallel()
			size := responseLimit - len(envelope.prefix) - len(envelope.suffix)
			detail := strings.Repeat("x", size)
			contribution := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{
					{
						Value:  "remote",
						Detail: detail,
					},
				},
			}
			got := publishResponse(t, envelope.request, contribution)
			if len(got) != responseLimit {
				t.Fatalf("exact frame = %d bytes, want %d", len(got), responseLimit)
			}
			want := envelope.prefix + detail + envelope.suffix
			if got != want {
				t.Fatal("exact frame differs from the independent wire expectation")
			}
		})
	}
}

func TestNativeAdapterPreservesJSONText(t *testing.T) {
	t.Parallel()
	const detail = "valid\ufffd<&\\\t\r\n\x00\u2028\u2029"
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:  "remote",
				Detail: detail,
			},
		},
	}
	request := "json\n" + strings.TrimSuffix(wireJSONRequest, "}") + `,"capabilities":["details"]}`
	output := publishResponse(t, request, contribution)
	var decoded struct {
		Items []struct {
			Detail string `json:"detail"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(output), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(decoded.Items) != 1 {
		t.Fatalf("JSON items = %d, want 1", len(decoded.Items))
	}
	if decoded.Items[0].Detail != detail {
		t.Fatalf("JSON text changed: %q", output)
	}
	if !strings.Contains(output, "\ufffd<&") {
		t.Fatalf("JSON wire text changed: %q", output)
	}
	if !strings.Contains(output, `\u0000`) {
		t.Fatalf("JSON wire text changed: %q", output)
	}
}

func TestNativeAdapterPreservesRecordsText(t *testing.T) {
	t.Parallel()
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:  "remote",
				Detail: "valid\ufffd<&\\\t\r\n",
			},
		},
	}
	request := wireRecordsRequest + "capability\tdetails\nend\n"
	output := publishResponse(t, request, contribution)
	want := `item-detail` + "\t0\t" + `valid\xEF\xBF\xBD<&\\\t\r\n` + "\n"
	if !strings.Contains(output, want) {
		t.Fatalf("Records exact byte field missing: %q", output)
	}
}

func publishResponse(t *testing.T, request string, contribution cli.CompletionContribution) string {
	t.Helper()
	var invoked atomic.Bool
	app := responseApplication(t, contribution, &invoked)
	record := t.TempDir()
	requests := []string{request}
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	if !invoked.Load() {
		t.Fatal("application completion was not invoked")
	}
	return wireResponse(t, record, 0)
}

// Failure of an application contribution is a semantic response, not a
// failure of the helper exchange. Preserve valid replacement presence and
// reject a present zero-entry replacement as a semantic failure.
func TestNativeAdapterProjectsSemanticFailureAndReplacement(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(_ context.Context, _ *configuration, r cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				if r.Text == "fail" {
					return cli.CompletionContribution{}, errors.New("semantic source failure")
				}
				var replacement []string
				switch r.Text {
				case "empty":
					replacement = []string{}
				case "re":
					replacement = []string{""}
				case "multi":
					replacement = []string{"first", "second"}
				}
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:       r.Text + "-candidate",
							Replacement: replacement,
							Spacing:     cli.CompletionSpacingNoSpace,
						},
					},
					Spacing: cli.CompletionSpacingAppendSpace,
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		text          string
		failed        bool
		records, json string
	}{
		{
			text:   "fail",
			failed: true,
		},
		{
			text: "absent",
		},
		{
			text:   "empty",
			failed: true,
		},
		{
			text:    "re",
			records: "item-replacement\t0\t0\t\n",
			json:    `[""]`,
		},
		{
			text:    "multi",
			records: "item-replacement\t0\t0\tfirst\nitem-replacement\t0\t1\tsecond\n",
			json:    `["first","second"]`,
		},
	}
	requests := make([]string, 0, 2*len(cases))
	for _, tc := range cases {
		text := tc.text
		length := strconv.Itoa(len(text))
		recordsRequest := strings.Replace(wireRecordsRequest, "0\t2\targument-bytes", "0\t"+length+"\targument-bytes", 1)
		records := strings.Replace(recordsRequest, "word\t0\tre\t", "word\t0\t"+text+"\t", 1) + "end\n"
		jsonRequestInput := strings.Replace(wireJSONRequest, `"value":"re"`, `"value":"`+text+`"`, 1)
		jsonRequest := "json\n" + strings.Replace(jsonRequestInput, `"byte":2`, `"byte":`+length, 1)
		requests = append(requests, records, jsonRequest)
	}
	record := t.TempDir()
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	for i, tc := range cases {
		records, jsonWire := wireResponse(t, record, 2*i), wireResponse(t, record, 2*i+1)
		if tc.failed {
			assertFailedContributionResponse(t, records, jsonWire, len(tc.text))
		} else {
			assertReplacementResponse(t, records, jsonWire, tc.text, tc.records, tc.json)
		}
	}
}

// These literal envelopes require both encodings to publish semantic failure,
// the known replacement span, and no rejected item or replacement data.
func assertFailedContributionResponse(t *testing.T, records, jsonWire string, length int) {
	t.Helper()
	end := strconv.Itoa(length)
	wantRecords := "result\ttrue\nreplace\t0\t0\t" + end + "\nspacing\tdefault\nend\n"
	wantJSON := `{"failed":true,"replace":{"argument":0,"start":0,"end":` + end + `},"spacing":"default","items":[]}` + "\n"
	if records != wantRecords {
		t.Fatalf("failed contribution response: %q / %s", records, jsonWire)
	}
	if jsonWire != wantJSON {
		t.Fatalf("failed contribution response: %q / %s", records, jsonWire)
	}
}

func assertReplacementResponse(t *testing.T, records, jsonWire, value, wantRecords, wantJSON string) {
	t.Helper()
	var response struct {
		Failed bool                         `json:"failed"`
		Items  []map[string]json.RawMessage `json:"items"`
	}
	err := json.Unmarshal([]byte(jsonWire), &response)
	if err != nil {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	if response.Failed {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	if len(response.Items) != 1 {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	present := wantRecords != ""
	item := "item\t0\t" + value + "-candidate\t" + strconv.FormatBool(present) + "\tno-space\n"
	if !strings.Contains(records, item) {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if strings.Contains(records, "item-replacement\t") != present {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if present && !strings.Contains(records, wantRecords) {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if string(response.Items[0]["replacement"]) != wantJSON {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
}
