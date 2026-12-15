package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

const processAdapterRemoteName = "remote"

func TestRunFromProcessRejectsUnreleasedShellCompletionActivationValueTwo(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	resultPath := filepath.Join(t.TempDir(), "result.json")
	runAdapterCommand(t, executable, "activation", resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
		Ran             bool     `json:"ran"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode activation facts: %v", err)
	}
	wantCode := string(cli.DiagnosticCompletionProtocolMismatch)
	if !got.HasError || !slices.Equal(got.DiagnosticCodes, []string{wantCode}) {
		t.Fatalf("unsupported activation did not return protocol mismatch: error=%q diagnostics=%v", got.ErrorText, got.DiagnosticCodes)
	}
	if got.Ran {
		t.Fatal("unsupported activation entered ordinary Run")
	}
}

func TestRunFromProcessRejectsInvalidShellCompletionProcessFraming(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	wantCode := string(cli.DiagnosticCompletionProtocolMismatch)
	for _, name := range []string{"arguments", "carriage-return", "case", "unterminated"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			responsePath := filepath.Join(dir, "response")
			resultPath := filepath.Join(dir, "result.json")
			runAdapterCommand(t, executable, "framing", name, responsePath, resultPath)
			// #nosec G304 -- Private temp path owned by this test.
			resultBytes, err := os.ReadFile(resultPath)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				HasError        bool     `json:"has_error"`
				ErrorText       string   `json:"error_text"`
				DiagnosticCodes []string `json:"diagnostic_codes"`
				Ran             bool     `json:"ran"`
			}
			if err := json.Unmarshal(resultBytes, &got); err != nil {
				t.Fatalf("decode framing facts: %v", err)
			}
			if !got.HasError || !slices.Equal(got.DiagnosticCodes, []string{wantCode}) {
				t.Fatalf("invalid framing did not return protocol mismatch: error=%q diagnostics=%v", got.ErrorText, got.DiagnosticCodes)
			}
			if got.Ran {
				t.Fatal("invalid framing entered ordinary Run")
			}
			// #nosec G304 -- Private temp path owned by this test.
			wire, err := os.ReadFile(responsePath)
			if err != nil {
				t.Fatal(err)
			}
			if len(wire) != 0 {
				t.Fatalf("invalid framing published %q", wire)
			}
		})
	}
}

func TestRunFromProcessShellAdapterUsesSameNonProcessSignalCatalogAsDirectComplete(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	dir := t.TempDir()
	responsePath := filepath.Join(dir, "response")
	resultPath := filepath.Join(dir, "result.json")
	runAdapterCommand(t, executable, "catalog", responsePath, resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DirectHasError   bool     `json:"direct_has_error"`
		DirectErrorText  string   `json:"direct_error_text"`
		DirectItems      []string `json:"direct_items"`
		AdapterHasError  bool     `json:"adapter_has_error"`
		AdapterErrorText string   `json:"adapter_error_text"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode catalog facts: %v", err)
	}
	if got.DirectHasError {
		t.Fatalf("direct Complete: %s", got.DirectErrorText)
	}
	if !slices.Contains(got.DirectItems, processAdapterRemoteName) {
		t.Fatalf("direct Complete did not materialize signal-dependent provider command: %#v", got.DirectItems)
	}
	if got.AdapterHasError {
		t.Fatalf("RunFromProcess shell adapter: %s", got.AdapterErrorText)
	}
	// #nosec G304 -- Private temp path owned by this test.
	encoded, err := os.ReadFile(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Failed bool `json:"failed"`
		Items  []struct {
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatalf("decode shell-adapter response: %v; wire=%q", err, encoded)
	}
	if response.Failed {
		t.Fatalf("shell-adapter process completion reported failure: %s", encoded)
	}
	for _, item := range response.Items {
		if item.Value == processAdapterRemoteName {
			return
		}
	}
	t.Fatalf("shell-adapter process completion diverged from direct Complete signal catalog: %s", encoded)
}

// The adapter's committed contract is its process-level wire response. Test a
// real completion callback and the actual public process entry rather than
// internal encoder representations or impossible intermediate response states.
func TestShellCompletionAdapterPublishedResponseAndWriterError(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const recordsRequest = "records\n" +
		"response-encoding\trecords\n" +
		"shell\tprobe\t1\n" +
		"input\texact\t1\t1\t0\targument-bytes\n" +
		"word\t0\t--value\texact\n" +
		"word\t1\t\texact\n" +
		"matching\tclient\nend\n"
	const jsonRequest = "json\n" +
		`{"response_encoding":"json","shell":{"family":"probe","version":"1"},` +
		`"input":{"topology":"exact","exact_argv_prefix":1,"words":[` +
		`{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],` +
		`"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`

	for _, test := range []struct {
		name    string
		request string
	}{
		{
			name:    "records",
			request: recordsRequest,
		},
		{
			name:    "json",
			request: jsonRequest,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", test.request)
			if result.DiagnosticCode != "" || len(wire) == 0 {
				t.Fatalf("completion publication: result=%#v wire=%q", result, wire)
			}
			if test.name == "records" {
				records := parseAdapterFuzzRecords(t, wire)
				if !adapterFuzzRecordExists(records, "item", "0", "candidate", "false", "default") {
					t.Fatalf("valid Records candidate missing: %#v", records)
				}
			} else {
				var response struct {
					Failed bool `json:"failed"`
					Items  []struct {
						Value string `json:"value"`
					} `json:"items"`
				}
				if err := json.Unmarshal(wire, &response); err != nil || response.Failed || len(response.Items) != 1 || response.Items[0].Value != "candidate" {
					t.Fatalf("valid JSON candidate: result=%#v response=%#v err=%v wire=%q", result, response, err, wire)
				}
			}

			// An actual *os.File that returns a write error must retain
			// that error through the entire public completion process.
			unpublished, failed := runAdapterWireWithSink(t, executable, "candidate", test.request, true)
			if !failed.SinkErrorRetained || len(unpublished) != 0 {
				t.Fatalf("conforming writer error identity lost: result=%#v bytes=%q", failed, unpublished)
			}
		})
	}
}

func TestShellCompletionAdapterInvalidRequestDoesNotPublish(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	for _, test := range []struct {
		name    string
		request string
	}{
		{
			name:    "records late invalid field",
			request: "records\nshell\tprobe\t1\ninput\tuncertain\t0\t0\t0\tobserved-word-bytes\nword\t0\tx\tlexical\nunknown\tlate\nend\n",
		},
		{
			name:    "json late invalid field",
			request: "json\n" + `{"shell":{"family":"probe","version":"1"},"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}},"unknown":"late"}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", test.request)
			if result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
				t.Fatalf("invalid completion request did not fail closed with protocol mismatch: result=%#v wire=%q", result, wire)
			}
		})
	}
}

// The strict JSON decoder owns UTF-8 and duplicate-name rejection; the adapter
// additionally requires its full document and canonical protocol grammar.
// Verify those requirements through the public process protocol, not a parser seam.
func TestShellCompletionAdapterJSONRequestStrictness(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const shell = `"shell":{"family":"probe","version":"1"}`
	const input = `"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}}`
	for _, test := range []struct {
		name    string
		request string
		valid   bool
	}{
		{
			name:    "valid canonical request",
			request: "json\n{" + shell + "," + input + "}",
			valid:   true,
		},
		{
			name:    "unknown optional capability",
			request: "json\n{" + shell + "," + input + `,"capabilities":["future-presentation-feature"]}`,
			valid:   true,
		},
		{
			name:    "unknown optional native capability",
			request: "json\n{" + shell + "," + input + `,"native_capabilities":["future-native-feature"]}`,
			valid:   true,
		},
		{
			name:    "malformed UTF-8",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"` + string([]byte{0xff}) + `"}],"cursor":{"word":0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "duplicate decoded object name",
			request: "json\n{" + shell + "," + shell + "," + input + "}",
			valid:   false,
		},
		{
			name:    "Unicode-escape-equivalent decoded name",
			request: "json\n{" + shell + `,"s\u0068ell":{"family":"probe","version":"1"},` + input + "}",
			valid:   false,
		},
		{
			name:    "nested duplicate object name",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"x","value":"y"}],"cursor":{"word":0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "trailing JSON object",
			request: "json\n{" + shell + "," + input + `}{}`,
			valid:   false,
		},
		{
			name:    "null document",
			request: "json\nnull",
			valid:   false,
		},
		{
			name:    "null typed field",
			request: "json\n{" + shell + `,"input":null}`,
			valid:   false,
		},
		{
			name:    "noncanonical decimal fraction",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0.0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "noncanonical decimal exponent",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0e0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "noncanonical negative zero",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":-0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "uppercase root shell",
			request: "json\n" + `{"SHELL":{"family":"probe","version":"1"},` + input + "}",
			valid:   false,
		},
		{
			name:    "mixed-case root input",
			request: "json\n{" + shell + `,"Input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "uppercase nested family",
			request: "json\n" + `{"shell":{"FAMILY":"probe","version":"1"},` + input + "}",
			valid:   false,
		},
		{
			name:    "mixed-case nested version",
			request: "json\n" + `{"shell":{"family":"probe","Version":"1"},` + input + "}",
			valid:   false,
		},
		{
			name:    "uppercase nested words",
			request: "json\n{" + shell + `,"input":{"WORDS":[{"value":"x"}],"cursor":{"word":0,"byte":0}}}`,
			valid:   false,
		},
		{
			name:    "root shadow shell",
			request: "json\n{" + shell + `,"SHELL":{"family":"probe","version":"1"},` + input + "}",
			valid:   false,
		},
		{
			name:    "cursor byte shadow",
			request: "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0,"BYTE":0}}}`,
			valid:   false,
		},
		{
			name:    "unknown core field",
			request: "json\n{" + shell + "," + input + `,"unknown":true}`,
			valid:   false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", test.request)
			if test.valid {
				if result.DiagnosticCode != "" || len(wire) == 0 {
					t.Fatalf("valid JSON request rejected: result=%#v wire=%q", result, wire)
				}
				return
			}
			if result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
				t.Fatalf("invalid JSON request not rejected as protocol mismatch: result=%#v wire=%q", result, wire)
			}
		})
	}
}

// Completion input has no invented transport-size cap. These large fields
// exercise both incremental readers through the real process protocol.
func TestShellCompletionAdapterLargeRequestFields(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	long := strings.Repeat("x", 1<<17)
	jsonWords, err := json.Marshal([]map[string]string{
		{
			"value":    "--value",
			"fidelity": "exact",
		},
		{
			"value":    long,
			"fidelity": "exact",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		request string
	}{
		{
			name:    "JSON",
			request: "json\n" + `{"shell":{"family":"probe","version":"1"},"matching":"client","input":{"topology":"exact","exact_argv_prefix":1,"words":` + string(jsonWords) + `,"cursor":{"word":1,"byte":0,"space":"argument-bytes"}}}`,
		},
		{
			name:    "Records",
			request: "records\nshell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--value\texact\nword\t1\t" + long + "\texact\nmatching\tclient\nend\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", test.request)
			if result.DiagnosticCode != "" || len(wire) == 0 {
				t.Fatalf("valid large %s request rejected: result=%#v wire length=%d", test.name, result, len(wire))
			}
		})
	}
}

func TestShellCompletionAdapterRecordsRequireContiguousWordIndexes(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	for count := 1; count <= 16; count++ {
		lines := make([]string, 0, count)
		for i := range count {
			lines = append(lines, "word\t"+strconv.Itoa(i)+"\tx\tlexical")
		}
		_, canonical := runAdapterWire(t, executable, "x", recordsFuzzRequest(lines, "0"))
		if canonical.DiagnosticCode != "" {
			t.Fatalf("count %d contiguous indexes rejected: %s", count, canonical.DiagnosticCode)
		}
		if count == 1 {
			continue
		}
		gap := append([]string(nil), lines...)
		gap[1] = "word\t" + strconv.Itoa(count+1) + "\tx\tlexical"
		wire, bad := runAdapterWire(t, executable, "x", recordsFuzzRequest(gap, "0"))
		if bad.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
			t.Fatalf("count %d non-contiguous word indexes did not fail closed: diagnostic=%q wire=%q", count, bad.DiagnosticCode, wire)
		}
	}
}

// The public adapter owns stdin itself; arbitrary io.Reader injection into its
// private JSON/records decoder is not part of the supported contract. An
// invalidated process stdin is projected into the public protocol diagnostic;
// the private prelude reader intentionally does not export the OS error cause.
func TestShellCompletionAdapterRequestReaderErrorIdentity(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	resultPath := filepath.Join(t.TempDir(), "result.json")
	runAdapterCommand(t, executable, "reader", resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		IsClosed        bool     `json:"is_closed"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode reader facts: %v", err)
	}
	wantCode := string(cli.DiagnosticCompletionProtocolMismatch)
	if !got.HasError || !strings.Contains(got.ErrorText, wantCode) || got.IsClosed {
		t.Fatalf("RunFromProcess failed to classify an unusable process request as a protocol failure: %#v", got)
	}
	if !slices.Equal(got.DiagnosticCodes, []string{wantCode}) {
		t.Fatalf("process request diagnostic: %v", got.DiagnosticCodes)
	}
}

// The activation flag is a private process switch, not application environment
// input. This control uses a declared environment destination so it tests the
// semantic snapshot rather than inspecting os.Getenv from inside the callback.
func TestShellCompletionAdapterStripsOnlyPrivateActivationFromSemanticEnvironment(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	dir := t.TempDir()
	responsePath := filepath.Join(dir, "response")
	resultPath := filepath.Join(dir, "result.json")
	runAdapterCommand(t, executable, "private", responsePath, resultPath)
	// #nosec G304 -- Private temp path owned by this test.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DirectHasError  bool     `json:"direct_has_error"`
		DirectErrorText string   `json:"direct_error_text"`
		DirectCalls     int      `json:"direct_calls"`
		DirectItems     []string `json:"direct_items"`
		UserValue       string   `json:"user_value"`
		UserDepPresent  bool     `json:"user_dep_present"`
		UserDepResolved bool     `json:"user_dep_resolved"`
		ProcessCalls    int      `json:"process_calls"`
		ProcessHasError bool     `json:"process_has_error"`
		ProcessError    string   `json:"process_error"`
	}
	if err := json.Unmarshal(resultBytes, &got); err != nil {
		t.Fatalf("decode private facts: %v", err)
	}
	if got.DirectHasError || got.DirectCalls != 1 || !slices.Equal(got.DirectItems, []string{"private-leak"}) {
		t.Fatalf("explicit direct environment control: %#v", got)
	}
	if got.ProcessHasError {
		t.Fatalf("RunFromProcess: %s", got.ProcessError)
	}
	if got.ProcessCalls != 1 {
		t.Fatalf("process callback calls=%d, want 1", got.ProcessCalls)
	}
	if got.UserValue != "visible-user" || !got.UserDepPresent || !got.UserDepResolved {
		t.Fatalf("independent environment lost or unresolved: %#v", got)
	}
	// #nosec G304 -- Private temp path owned by this test.
	wire, err := os.ReadFile(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	var published struct {
		Failed bool `json:"failed"`
		Items  []struct {
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(wire, &published); err != nil || published.Failed ||
		len(published.Items) != 1 || published.Items[0].Value != "private-stripped" {
		t.Fatalf("private activation leaked or user env lost: wire=%s response=%#v err=%v", wire, published, err)
	}
}

// Entering the private completion lane is explicitly gated by activation:
// absent activation remains ordinary Run, the released value executes only
// Complete, and an unknown value must fail closed before application effects.
func TestShellCompletionActivationModes(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	wantCode := string(cli.DiagnosticCompletionProtocolMismatch)
	for _, mode := range []string{"missing", "released", "unsupported"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			responsePath := filepath.Join(dir, "response")
			resultPath := filepath.Join(dir, "result.json")
			runAdapterCommand(t, executable, "modes", mode, responsePath, resultPath)
			// #nosec G304 -- Private temp path owned by this test.
			resultBytes, err := os.ReadFile(resultPath)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				HasError        bool     `json:"has_error"`
				ErrorText       string   `json:"error_text"`
				DiagnosticCodes []string `json:"diagnostic_codes"`
				RunCalls        int      `json:"run_calls"`
				CompletionCalls int      `json:"completion_calls"`
			}
			if err := json.Unmarshal(resultBytes, &got); err != nil {
				t.Fatalf("decode modes facts: %v", err)
			}
			// #nosec G304 -- Private temp path owned by this test.
			wire, err := os.ReadFile(responsePath)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "missing":
				if got.HasError || got.RunCalls != 1 || got.CompletionCalls != 0 || len(wire) != 0 {
					t.Fatalf("ordinary Run: facts=%#v wire=%q", got, wire)
				}
			case "released":
				var response struct {
					Failed bool `json:"failed"`
					Items  []struct {
						Value string `json:"value"`
					} `json:"items"`
				}
				decodeErr := json.Unmarshal(wire, &response)
				if got.HasError || decodeErr != nil || response.Failed || got.RunCalls != 0 || got.CompletionCalls != 1 ||
					len(response.Items) != 1 || response.Items[0].Value != "completion-only" {
					t.Fatalf("released activation: facts=%#v decode=%v wire=%q", got, decodeErr, wire)
				}
			case "unsupported":
				if !got.HasError || !slices.Equal(got.DiagnosticCodes, []string{wantCode}) ||
					got.RunCalls != 0 || got.CompletionCalls != 0 || len(wire) != 0 {
					t.Fatalf("unknown activation: facts=%#v wire=%q", got, wire)
				}
			}
		})
	}
}

// Records rejects malformed arity and escapes atomically, including a late
// failure after a valid earlier record; none may produce a partial response.
func TestShellCompletionAdapterRecordsMalformedFieldCountsAndEscapeAtomicity(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const prefix = "records\nshell\tprobe\t1\ninput\tuncertain\t0\t0\t0\tobserved-word-bytes\n"
	const validWord = "word\t0\tx\tlexical\n"
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"canonical control", validWord + "matching\tclient\nend\n", true},
		{"too few word fields", "word\t0\tx\nend\n", false},
		{"too many word fields", "word\t0\tx\tlexical\textra\nend\n", false},
		{"too few input fields", "input\tuncertain\t0\n" + validWord + "end\n", false},
		{"malformed late hex", validWord + "word\t1\t\\xG1\tlexical\nend\n", false},
		{"lowercase late hex", validWord + "word\t1\t\\xff\tlexical\nend\n", false},
		{"incomplete late hex", validWord + "word\t1\t\\xF\tlexical\nend\n", false},
		{"invalid late escape", validWord + "word\t1\t\\q\tlexical\nend\n", false},
		{"missing end", validWord, false},
		{"trailing record after end", validWord + "end\nmatching\tclient\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", prefix+tc.body)
			if tc.valid {
				if result.DiagnosticCode != "" || len(wire) == 0 {
					t.Fatalf("valid Records request rejected: diagnostic=%q wire=%q", result.DiagnosticCode, wire)
				}
				return
			}
			if result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
				t.Fatalf("malformed Records published/was misclassified: diagnostic=%q wire=%q", result.DiagnosticCode, wire)
			}
		})
	}
}

// Compare canonical omitted JSON fields with an independently authored request
// that spells out all documented defaults. The two forms must return the same
// semantic output. Records separately checks its optional codec and matching
// defaults. A root flag with matching and nonmatching words distinguishes the
// specified prefix default from an incorrect unfiltered/client default.
func TestShellCompletionAdapterOmittedDefaultsMatchExplicitWireSemantics(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	for _, word := range []string{"--v", "zz"} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			wantFlag := word == "--v"
			for _, codec := range []string{"JSON", "Records"} {
				t.Run(codec, func(t *testing.T) {
					t.Parallel()
					var omitted, explicit, unfiltered string
					if codec == "JSON" {
						core := fmt.Sprintf(`"shell":{"family":"probe","version":"1"},"input":{"words":[{"value":%q}],"cursor":{"word":0,"byte":%d}}`, word, len(word))
						full := fmt.Sprintf(`"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"uncertain","exact_argv_prefix":0,"words":[{"value":%q,"fidelity":"lexical"}],"cursor":{"word":0,"byte":%d,"space":"observed-word-bytes"}},"matching":"prefix","capabilities":[],"native_capabilities":[]`, word, len(word))
						omitted, explicit = "json\n{"+core+"}", "json\n{"+full+"}"
						unfiltered = strings.Replace(explicit, `"matching":"prefix"`, `"matching":"client"`, 1)
					} else {
						body := fmt.Sprintf("shell\tprobe\t1\ninput\tuncertain\t0\t0\t%d\tobserved-word-bytes\nword\t0\t%s\tlexical\n", len(word), word)
						omitted = "records\n" + body + "end\n"
						explicit = "records\nresponse-encoding\trecords\n" + body + "matching\tprefix\nend\n"
						unfiltered = "records\nresponse-encoding\trecords\n" + body + "matching\tclient\nend\n"
					}
					omittedWire, omittedResult := runAdapterWire(t, executable, "candidate", omitted)
					explicitWire, explicitResult := runAdapterWire(t, executable, "candidate", explicit)
					if omittedResult.DiagnosticCode != "" || explicitResult.DiagnosticCode != "" {
						t.Fatalf("valid defaults rejected: omitted=%#v explicit=%#v", omittedResult, explicitResult)
					}
					if !bytes.Equal(omittedWire, explicitWire) || len(omittedWire) == 0 {
						t.Fatalf("omitted defaults differ from explicit: omitted=%q explicit=%q", omittedWire, explicitWire)
					}
					flagPresent := func(wire []byte) bool {
						if codec == "Records" {
							for _, record := range parseAdapterFuzzRecords(t, wire) {
								if len(record) >= 3 && record[0] == "item" && record[2] == "--value" {
									return true
								}
							}
							return false
						}
						var response struct {
							Failed bool `json:"failed"`
							Items  []struct {
								Value string `json:"value"`
							} `json:"items"`
						}
						if err := json.Unmarshal(wire, &response); err != nil || response.Failed {
							t.Fatalf("invalid JSON response: %q err=%v", wire, err)
						}
						for _, item := range response.Items {
							if item.Value == "--value" {
								return true
							}
						}
						return false
					}
					if flagPresent(omittedWire) != wantFlag {
						t.Fatalf("wrong default prefix: word=%q response=%q", word, omittedWire)
					}
					if !wantFlag {
						clientWire, clientResult := runAdapterWire(t, executable, "candidate", unfiltered)
						if clientResult.DiagnosticCode != "" || !flagPresent(clientWire) {
							t.Fatalf("independent unfiltered control did not publish unmatched flag: result=%#v response=%q", clientResult, clientWire)
						}
					}
				})
			}
		})
	}
}

func TestShellCompletionAdapterSemanticAdmission(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const valid = "records\nshell\tbash\t5.2\ninput\texact\t1\t0\t1\tobserved-word-bytes\nword\t0\tx\texact\nend\n"
	const jsonValid = `{"shell":{"family":"bash","version":"5.2"},"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":1}}}`
	for _, tc := range []struct {
		name, request string
		valid         bool
	}{
		{"ordinary", valid, true},
		{"empty version", strings.Replace(valid, "5.2\n", "\n", 1), true},
		{"invalid family", strings.Replace(valid, "bash", "ba\\xFFsh", 1), false},
		{"invalid version", strings.Replace(valid, "5.2", "5.\\xFF", 1), false},
		{"opaque word", strings.Replace(valid, "\tx\texact", "\t\\xFF\texact", 1), true},
		{"exact ignores prefix", strings.Replace(valid, "exact\t1\t0", "exact\t-1\t0", 1), true},
		{"prefix exact invalid extent", strings.Replace(valid, "exact\t1\t0", "prefix-exact\t2\t0", 1), false},
		{"out of order words", "records\nshell\tbash\t5.2\ninput\texact\t2\t0\t0\tobserved-word-bytes\nword\t1\ty\texact\nword\t0\tx\texact\nend\n", false},
		{"matching before word", strings.Replace(valid, "word\t0\tx\texact\nend", "matching\tclient\nword\t0\tx\texact\nend", 1), false},
		{"invalid observed offset", "records\nshell\tbash\t5.2\ninput\tuncertain\t0\t1\t2\tobserved-word-bytes\nword\t0\tx\tlexical\nword\t1\ty\tlexical\nend\n", false},
		{"JSON omitted defaults", "json\n" + jsonValid, true},
		{"JSON explicit empty response", "json\n" + strings.Replace(jsonValid, `{"shell"`, `{"response_encoding":"","shell"`, 1), false},
		{"JSON explicit empty topology", "json\n" + strings.Replace(jsonValid, `"words":`, `"topology":"","words":`, 1), false},
		{"JSON explicit empty fidelity", "json\n" + strings.Replace(jsonValid, `"value":"x"`, `"value":"x","fidelity":""`, 1), false},
		{"JSON explicit empty space", "json\n" + strings.Replace(jsonValid, `"byte":1`, `"byte":1,"space":""`, 1), false},
		{"JSON explicit empty matching", "json\n" + strings.Replace(jsonValid, `{"shell"`, `{"matching":"","shell"`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterWire(t, executable, "candidate", tc.request)
			if tc.valid {
				if result.DiagnosticCode != "" || len(wire) == 0 {
					t.Fatalf("valid request rejected: %#v %q", result, wire)
				}
			} else if result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
				t.Fatalf("invalid request admitted: %#v %q", result, wire)
			}
		})
	}
}
