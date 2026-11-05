package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

var _ = errors.Is

func processAdapterComplete(t *testing.T, app cli.Application, request cli.CompletionRequest) (cli.Completion, error) {
	t.Helper()
	return clitest.Complete(t.Context(), app, request).Completion()
}

const (
	processAdapterRemoteName   = "remote"
	processAdapterChildEnv     = "COMMANDMENT_CONFORMANCE_PROCESS_ADAPTER_CHILD"
	processAdapterChildCaseEnv = "COMMANDMENT_CONFORMANCE_PROCESS_ADAPTER_CASE"
)

func runProcessAdapterChild(t *testing.T, testName string, environment ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+regexp.QuoteMeta(testName)+"$")
	command.Env = append(os.Environ(), processAdapterChildEnv+"="+testName)
	command.Env = append(command.Env, environment...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated process adapter %s: %v\n%s", testName, err, output)
	}
}

func isProcessAdapterChild(testName string) bool {
	return os.Getenv(processAdapterChildEnv) == testName
}

func TestRunFromProcessRejectsUnreleasedShellCompletionActivationValueTwo(t *testing.T) {
	const testName = "TestRunFromProcessRejectsUnreleasedShellCompletionActivationValueTwo"
	if isProcessAdapterChild(testName) {
		app, err := cli.Compile(cli.Definition[struct{}]{
			Name: "tool",
		})
		if err != nil {
			t.Fatal(err)
		}

		var generation cli.ShellCompletionGeneration
		provider := cli.Shell.Custom("probe", func(value cli.ShellCompletionGeneration) (string, error) {
			generation = value
			return "probe", nil
		})
		if _, err := app.ShellCompletionScript(provider); err != nil {
			t.Fatalf("capture shell-adapter activation: %v", err)
		}
		if generation.ActivationEnvironment == "" {
			t.Fatal("shell-adapter activation environment is empty")
		}

		os.Args = []string{"tool"}
		if err := os.Setenv(generation.ActivationEnvironment, "2"); err != nil {
			t.Fatal(err)
		}
		if err := app.RunFromProcess(t.Context()); err == nil {
			t.Fatal("RunFromProcess accepted unreleased shell-completion activation value 2")
		}
		return
	}

	t.Parallel()
	runProcessAdapterChild(t, testName)
}

func TestRunFromProcessRejectsInvalidShellCompletionProcessFraming(t *testing.T) {
	if runAdapterFuzzChildMode(t) {
		return
	}

	const testName = "TestRunFromProcessRejectsInvalidShellCompletionProcessFraming"
	if isProcessAdapterChild(testName) {
		app, err := cli.Compile(cli.Definition[struct{}]{
			Name: "tool",
		})
		if err != nil {
			t.Fatal(err)
		}

		var generation cli.ShellCompletionGeneration
		provider := cli.Shell.Custom("probe", func(value cli.ShellCompletionGeneration) (string, error) {
			generation = value
			return "probe", nil
		})
		if _, err := app.ShellCompletionScript(provider); err != nil {
			t.Fatalf("capture shell-adapter activation: %v", err)
		}

		var args []string
		var input string
		switch name := os.Getenv(processAdapterChildCaseEnv); name {
		case "arguments":
			args = []string{"unexpected"}
			input = "json\n"
		case "carriage-return":
			input = "records\r\n"
		case "case":
			input = "RECORDS\n"
		case "unterminated":
			input = "records"
		default:
			t.Fatalf("unknown isolated adapter case %q", name)
		}

		stdin, err := os.CreateTemp(t.TempDir(), "adapter-request-")
		if err != nil {
			t.Fatal(err)
		}
		defer stdin.Close()
		if _, err := stdin.WriteString(input); err != nil {
			t.Fatal(err)
		}
		if _, err := stdin.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		stdout, err := os.CreateTemp(t.TempDir(), "adapter-response-")
		if err != nil {
			t.Fatal(err)
		}
		defer stdout.Close()

		previousStdin, previousStdout := os.Stdin, os.Stdout
		os.Stdin = stdin
		os.Stdout = stdout
		defer func() {
			os.Stdin = previousStdin
			os.Stdout = previousStdout
		}()
		os.Args = append([]string{"tool"}, args...)
		if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
			t.Fatal(err)
		}
		if err := app.RunFromProcess(t.Context()); err == nil {
			t.Fatal("RunFromProcess accepted invalid shell-completion process framing")
		}
		return
	}

	t.Parallel()
	for _, name := range []string{"arguments", "carriage-return", "case", "unterminated"} {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runProcessAdapterChild(t, testName, processAdapterChildCaseEnv+"="+name)
		})
	}
}

func TestRunFromProcessShellAdapterUsesSameNonProcessSignalCatalogAsDirectComplete(t *testing.T) {
	const testName = "TestRunFromProcessShellAdapterUsesSameNonProcessSignalCatalogAsDirectComplete"
	if isProcessAdapterChild(testName) {
		type config struct{}
		const customSignal = "custom"
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{{
				Signal:   customSignal,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			}},
			Open: func(context.Context) (cli.SignalStream[string], error) {
				panic("completion must not open application signal runtime")
			},
		}
		app, err := cli.Compile(cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				signal := root.Signals.Source(source).Signal(customSignal)
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					batch.Command(cli.Command[config]{
						Name: processAdapterRemoteName,
						Declare: func(child *cli.CommandBuilder[config]) {
							child.Signals.Policy(
								child.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
								child.Signals.Action.Ignore(),
							)
						},
					})
					return nil
				})
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		completionRequest := cli.CompletionRequest{
			Args: []string{"re"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     2,
			},
			Visibility: cli.CompletionVisibilityPublic,
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSmart,
				},
				Ranking: cli.CompletionRankingModeRelevance,
			},
		}
		direct, err := processAdapterComplete(t, app, completionRequest)
		if err != nil {
			t.Fatalf("direct Complete: %v", err)
		}
		foundDirect := false
		for _, item := range direct.Items {
			foundDirect = foundDirect || item.Value == processAdapterRemoteName
		}
		if !foundDirect {
			t.Fatalf("direct Complete did not materialize signal-dependent provider command: %#v", direct.Items)
		}

		var generation cli.ShellCompletionGeneration
		probe := cli.Shell.Custom("probe", func(value cli.ShellCompletionGeneration) (string, error) {
			generation = value
			return "probe", nil
		})
		if _, err := app.ShellCompletionScript(probe); err != nil {
			t.Fatalf("capture shell-adapter activation: %v", err)
		}
		if generation.ActivationEnvironment == "" || generation.ActivationValue == "" {
			t.Fatalf("invalid shell-adapter activation: %#v", generation)
		}
		const request = "json\n" +
			`{"response_encoding":"json","shell":{"family":"probe","version":"1"},` +
			`"input":{"words":[{"value":"re"}],"cursor":{"word":0,"byte":2}},` +
			`"matching":"prefix"}`

		stdin, err := os.CreateTemp(t.TempDir(), "adapter-request-")
		if err != nil {
			t.Fatal(err)
		}
		defer stdin.Close()
		if _, err := stdin.WriteString(request); err != nil {
			t.Fatal(err)
		}
		if _, err := stdin.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		stdout, err := os.CreateTemp(t.TempDir(), "adapter-response-")
		if err != nil {
			t.Fatal(err)
		}
		defer stdout.Close()
		previousStdin, previousStdout := os.Stdin, os.Stdout
		os.Stdin = stdin
		os.Stdout = stdout
		defer func() {
			os.Stdin = previousStdin
			os.Stdout = previousStdout
		}()
		os.Args = []string{"tool"}
		if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
			t.Fatal(err)
		}

		if err := app.RunFromProcess(t.Context()); err != nil {
			t.Fatalf("RunFromProcess shell adapter: %v", err)
		}
		if _, err := stdout.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		encoded, err := io.ReadAll(stdout)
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
		return
	}

	t.Parallel()
	runProcessAdapterChild(t, testName)
}

// The adapter's committed contract is its process-level wire response. Test a
// real completion callback and the actual public process entry rather than
// internal encoder representations or impossible intermediate response states.
func TestShellCompletionAdapterPublishedResponseAndWriterError(t *testing.T) {
	t.Parallel()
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
		{name: "records", request: recordsRequest},
		{name: "json", request: jsonRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterFuzzChild(t, "candidate", test.request)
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
			unpublished, failed := runAdapterFuzzChildWithSink(t, "candidate", test.request, true)
			if !failed.SinkErrorRetained || len(unpublished) != 0 {
				t.Fatalf("conforming writer error identity lost: result=%#v bytes=%q", failed, unpublished)
			}
		})
	}
}

func TestShellCompletionAdapterInvalidRequestDoesNotPublish(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		request string
	}{
		{"records late invalid field", "records\nshell\tprobe\t1\ninput\tuncertain\t0\t0\t0\tobserved-word-bytes\nword\t0\tx\tlexical\nunknown\tlate\nend\n"},
		{"json late invalid field", "json\n" + `{"shell":{"family":"probe","version":"1"},"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}},"unknown":"late"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterFuzzChild(t, "candidate", test.request)
			if result.DiagnosticCode == "" || len(wire) != 0 {
				t.Fatalf("invalid completion request published: result=%#v wire=%q", result, wire)
			}
		})
	}
}

// The strict JSON decoder owns UTF-8 and duplicate-name rejection; the adapter
// additionally requires its full document and canonical protocol grammar.
// Verify those requirements through the public process protocol, not a parser seam.
func TestShellCompletionAdapterJSONRequestStrictness(t *testing.T) {
	t.Parallel()
	const shell = `"shell":{"family":"probe","version":"1"}`
	const input = `"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}}`
	for _, test := range []struct {
		name    string
		request string
		valid   bool
	}{
		{"valid canonical request", "json\n{" + shell + "," + input + "}", true},
		{"malformed UTF-8", "json\n{" + shell + `,"input":{"words":[{"value":"` + string([]byte{0xff}) + `"}],"cursor":{"word":0,"byte":0}}}`, false},
		{"duplicate decoded object name", "json\n{" + shell + "," + shell + "," + input + "}", false},
		{"Unicode-escape-equivalent decoded name", "json\n{" + shell + `,"s\u0068ell":{"family":"probe","version":"1"},` + input + "}", false},
		{"nested duplicate object name", "json\n{" + shell + `,"input":{"words":[{"value":"x","value":"y"}],"cursor":{"word":0,"byte":0}}}`, false},
		{"trailing JSON object", "json\n{" + shell + "," + input + `}{}`, false},
		{"null document", "json\nnull", false},
		{"null typed field", "json\n{" + shell + `,"input":null}`, false},
		{"noncanonical decimal fraction", "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0.0,"byte":0}}}`, false},
		{"noncanonical decimal exponent", "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0e0,"byte":0}}}`, false},
		{"noncanonical negative zero", "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":-0,"byte":0}}}`, false},
		{"uppercase root shell", "json\n" + `{"SHELL":{"family":"probe","version":"1"},` + input + "}", false},
		{"mixed-case root input", "json\n{" + shell + `,"Input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0}}}`, false},
		{"uppercase nested family", "json\n" + `{"shell":{"FAMILY":"probe","version":"1"},` + input + "}", false},
		{"mixed-case nested version", "json\n" + `{"shell":{"family":"probe","Version":"1"},` + input + "}", false},
		{"uppercase nested words", "json\n{" + shell + `,"input":{"WORDS":[{"value":"x"}],"cursor":{"word":0,"byte":0}}}`, false},
		{"root shadow shell", "json\n{" + shell + `,"SHELL":{"family":"probe","version":"1"},` + input + "}", false},
		{"cursor byte shadow", "json\n{" + shell + `,"input":{"words":[{"value":"x"}],"cursor":{"word":0,"byte":0,"BYTE":0}}}`, false},
		{"unknown core field", "json\n{" + shell + "," + input + `,"unknown":true}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			wire, result := runAdapterFuzzChild(t, "candidate", test.request)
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
	long := strings.Repeat("x", 1<<17)
	jsonWords, err := json.Marshal([]map[string]string{
		{"value": "--value", "fidelity": "exact"},
		{"value": long, "fidelity": "exact"},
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
			wire, result := runAdapterFuzzChild(t, "candidate", test.request)
			if result.DiagnosticCode != "" || len(wire) == 0 {
				t.Fatalf("valid large %s request rejected: result=%#v wire length=%d", test.name, result, len(wire))
			}
		})
	}
}
