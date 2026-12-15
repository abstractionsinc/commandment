//go:build !windows

package shelltest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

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
