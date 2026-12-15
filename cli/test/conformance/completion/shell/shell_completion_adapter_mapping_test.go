package conformance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// An adapter client that asks to own matching must see candidates that do not
// have the typed word as a prefix. In contrast, prefix mode filters them.
// Both codecs use literal, independent requests from the documented protocol.
func TestShellCompletionAdapterPreservesClientMatching(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	for _, tc := range []struct {
		name, wire string
		match      bool
	}{
		{"JSON client", "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"zz","fidelity":"exact"}],"cursor":{"word":1,"byte":2,"space":"argument-bytes"}},"matching":"client"}`, true},
		{"JSON prefix", "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"zz","fidelity":"exact"}],"cursor":{"word":1,"byte":2,"space":"argument-bytes"}},"matching":"prefix"}`, false},
		{"Records client", "records\nresponse-encoding\tjson\nshell\tprobe\t1\ninput\texact\t1\t1\t2\targument-bytes\nword\t0\t--value\texact\nword\t1\tzz\texact\nmatching\tclient\nend\n", true},
		{"Records prefix", "records\nresponse-encoding\tjson\nshell\tprobe\t1\ninput\texact\t1\t1\t2\targument-bytes\nword\t0\t--value\texact\nword\t1\tzz\texact\nmatching\tprefix\nend\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", tc.wire)
			if result.DiagnosticCode != "" {
				t.Fatalf("protocol failure %s: %q", result.DiagnosticCode, wire)
			}
			var response struct {
				Failed bool `json:"failed"`
				Items  []struct {
					Value string `json:"value"`
				} `json:"items"`
			}
			if err := json.Unmarshal(wire, &response); err != nil || response.Failed {
				t.Fatalf("unexpected publication: %s err=%v", wire, err)
			}
			values := make([]string, 0, len(response.Items))
			for _, item := range response.Items {
				values = append(values, item.Value)
			}
			if slices.Contains(values, "candidate") != tc.match {
				t.Fatalf("matching=%v candidate present=%v: %#v", tc.match, slices.Contains(values, "candidate"), values)
			}
		})
	}
}

// A single value target is a reproducible public observation of the number of
// semantic completions demanded by the adapter. A direct Complete control
// verifies the same compiled definition does not call the callback twice.
func TestShellCompletionAdapterInvokesExactlyOneSemanticCompletion(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	dir := t.TempDir()
	responsePath := filepath.Join(dir, "response")
	resultPath := filepath.Join(dir, "result.json")
	runAdapterCommand(t, executable, "count", responsePath, resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DirectHasError   bool     `json:"direct_has_error"`
		DirectErrorText  string   `json:"direct_error_text"`
		DirectCalls      int      `json:"direct_calls"`
		DirectItems      []string `json:"direct_items"`
		AdapterHasError  bool     `json:"adapter_has_error"`
		AdapterErrorText string   `json:"adapter_error_text"`
		AdapterCalls     int      `json:"adapter_calls"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode count facts: %v", err)
	}
	if got.DirectHasError || got.DirectCalls != 1 || !slices.Equal(got.DirectItems, []string{"candidate"}) {
		t.Fatalf("direct control: has_error=%t error=%q calls=%d items=%#v", got.DirectHasError, got.DirectErrorText, got.DirectCalls, got.DirectItems)
	}
	if got.AdapterHasError || got.AdapterCalls != 1 {
		t.Fatalf("shell adapter: has_error=%t error=%q semantic callback calls=%d; wanted one", got.AdapterHasError, got.AdapterErrorText, got.AdapterCalls)
	}
	// #nosec G304 -- Private temp path owned by this test.
	wire, err := os.ReadFile(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	var projected struct {
		Failed bool `json:"failed"`
		Items  []struct {
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(wire, &projected); err != nil || projected.Failed || len(projected.Items) != 1 || projected.Items[0].Value != "candidate" {
		t.Fatalf("wire response %q err=%v", wire, err)
	}
}

// A shell adapter is a transport for one Completion operation, not a second
// parser: observed bytes, client metadata and the process host snapshot must
// reach the public semantic callback without being replaced by transport state.
func TestShellCompletionAdapterMapsAllObservedFactsAndHostSnapshot(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	dir := t.TempDir()
	responsePath := filepath.Join(dir, "response")
	resultPath := filepath.Join(dir, "result.json")
	runAdapterCommand(t, executable, "mapping", responsePath, resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		InitialCWD       string `json:"initial_cwd"`
		CallbackCalls    int    `json:"callback_calls"`
		Text             string `json:"text"`
		Cursor           int    `json:"cursor"`
		ReplaceStart     int    `json:"replace_start"`
		ReplaceEnd       int    `json:"replace_end"`
		WorkingDirectory string `json:"working_directory"`
		TriggerKind      string `json:"trigger_kind"`
		Limit            int    `json:"limit"`
		HasError         bool   `json:"has_error"`
		ErrorText        string `json:"error_text"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode mapping facts: %v", err)
	}
	if got.HasError {
		t.Fatalf("RunFromProcess: %s", got.ErrorText)
	}
	if got.CallbackCalls != 1 {
		t.Fatalf("semantic callback calls = %d, want one", got.CallbackCalls)
	}
	if got.Text != "aé" || got.Cursor != len("aé") || got.ReplaceStart != 0 || got.ReplaceEnd != len("aé") {
		t.Fatalf("adapter lost observed value/byte cursor: %#v", got)
	}
	if got.WorkingDirectory != got.InitialCWD || got.TriggerKind != string(cli.CompletionTriggerInvoked) || got.Limit != 0 {
		t.Fatalf("adapter lost process snapshot/trigger/limit: %#v", got)
	}
	// #nosec G304 -- Private temp path owned by this test.
	wire, err := os.ReadFile(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Failed  bool `json:"failed"`
		Replace struct {
			Argument int `json:"argument"`
			Start    int `json:"start"`
			End      int `json:"end"`
		} `json:"replace"`
		Items []struct {
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(wire, &result); err != nil || result.Failed ||
		result.Replace.Argument != 1 || result.Replace.Start != 0 || result.Replace.End != len("aé") ||
		len(result.Items) != 1 || result.Items[0].Value != "mapped" {
		t.Fatalf("wrong process projection: response=%s decoded=%#v err=%v", wire, result, err)
	}
}
