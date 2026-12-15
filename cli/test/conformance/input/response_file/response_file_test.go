package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func responseFileMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type responseFileNameConfig struct{ Name string }

type responseFileValuesConfig struct{ Values []string }

type responseFileArgsConfig struct{ Args []string }

type responseFileConfig struct{}

func responseFileApp(t *testing.T) cli.Application {
	t.Helper()
	type config = responseFileNameConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.String(&root.Config.Name).Long("name")
		},
	}
	return responseFileMustCompilePublic(t, definition)
}

func responseFileSequenceApp(t *testing.T) cli.Application {
	t.Helper()
	type config = responseFileValuesConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			values := root.Values.Sequence(&root.Config.Values, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Sequence(values, "value", cli.Count.ZeroOrMore()).Greedy()
			})
		},
	}
	return responseFileMustCompilePublic(t, definition)
}

func declareResponseFileFixture(root *cli.CommandBuilder[struct{}]) {
	root.Dialect.ResponseFiles(true)
}

func TestResponseFileCompleteOwnsMarkerBoundaryAndSnapshotsContribution(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	request := cli.ResponseFileCompletionRequest{
		Path:   "fi",
		Base:   "/work",
		Cursor: 2,
		Replace: cli.CompletionRange{
			Start: 0,
			End:   2,
		},
		Trigger: cli.CompletionTrigger{
			Kind: cli.CompletionTriggerInvoked,
		},
	}
	replace := cli.CompletionRange{
		Start: 0,
		End:   2,
	}
	candidates := []cli.CompletionCandidate{
		{
			Value:       "file.txt",
			Replacement: []string{"file.txt"},
			Kind:        cli.CompletionCandidateFile,
		},
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Completions: map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{
			request: {
				Replace:    &replace,
				Candidates: candidates,
			},
		},
		Requests: &requests,
	}
	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"@fi"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     3,
			},
			WorkingDirectory: "/work",
			ResponseFiles:    files.Access(),
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItem("file.txt").Present())
		return proof.Completion()
	}()
	if err != nil || len(result.Items) != 1 || result.Items[0].Value != "file.txt" {
		t.Fatalf("Complete=%#v err=%v", result, err)
	}
	if result.Replace.Start != 1 || result.Replace.End != 3 {
		t.Fatalf("response completion replaced marker: range=%#v, want path bytes [1,3)", result.Replace)
	}
	candidates[0].Value = "mutated"
	replace.End = 99
	if result.Items[0].Value != "file.txt" || result.Replace.End == 99 {
		t.Fatalf("completion aliases callback contribution: %#v", result)
	}
	if got := requests.Completions(); !slices.Equal(got, []cli.ResponseFileCompletionRequest{request}) {
		t.Fatalf("requests=%#v", got)
	}
}

func TestResponseFileCompleteRejectsPathExternalReplacementAndPreservesCallbackFailure(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	bad := cli.ResponseFileAccess{
		Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
			r := cli.CompletionRange{
				Start: 0,
				End:   99,
			}
			contribution := cli.CompletionContribution{
				Replace: &r,
			}
			return contribution, nil
		},
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		ResponseFiles: bad,
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()))

	sentinel := errors.New("completion failed")
	failure := cli.ResponseFileAccess{
		Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
			return cli.CompletionContribution{}, sentinel
		},
	}
	completionRequestUnderTest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		ResponseFiles: failure,
	}
	proof := clitest.Complete(t.Context(), app, completionRequestUnderTest)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present()))
	_, err := proof.Completion()
	if !errors.Is(err, sentinel) {
		t.Fatalf("callback failure=%v", err)
	}
}

func TestResponseFileDiagnosticFailureMapsBoundedDiagnosticIdentities(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	cases := []struct {
		name   string
		access cli.ResponseFileAccess
		args   []string
		code   cli.DiagnosticCode
	}{
		{
			name:   "access unavailable",
			access: cli.ResponseFileAccess{},
			args:   []string{"@missing"},
			code:   cli.DiagnosticResponseFileAccessUnavailable,
		},
		{
			name: "load failure",
			access: cli.ResponseFileAccess{
				Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					return cli.ResponseFile{}, errors.New("load failed")
				},
			},
			args: []string{"@missing"},
			code: cli.DiagnosticResponseFileLoadFailure,
		},
		{
			name: "invalid source",
			access: cli.ResponseFileAccess{
				Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					return cli.ResponseFile{}, nil
				},
			},
			args: []string{"@missing"},
			code: cli.DiagnosticInvalidResponseFileSource,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args:          tc.args,
				ResponseFiles: tc.access,
			}).Require(
				t,
				clitest.FailsWith(clitest.Diagnostic(tc.code).Present()),
			)
		})
	}
}

func TestResponseFileDiagnosticFailurePublishesSourceClosedFlatTextSpan(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			{
				Path: "root",
				Base: "/work",
			}: {
				Key:         "root-key",
				Revision:    cli.Revision("r1"),
				Location:    "virtual:root",
				IncludeBase: "/work",
				Content:     []byte("@missing"),
			},
		},
		LoadErrors: map[cli.ResponseFileRequest]error{
			{
				Path: "missing",
				Base: "/work",
			}: errors.New("gone"),
		},
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure)
	inspectionRequest := cli.InspectionRequest{
		Args:             []string{"@root"},
		WorkingDirectory: "/work",
		ResponseFiles:    files.Access(),
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(
		t,
		clitest.FailsWith(
			diagnostic.Present(),
			diagnostic.SpanSource().Kind(cli.InputKindResponseFile),
			diagnostic.SpanSource().Key("root-key"),
			diagnostic.SpanSource().Location("virtual:root"),
		),
	)
}

func TestRevisionIsOpaqueComparableIngress(t *testing.T) {
	t.Parallel()
	if cli.Revision("") != (cli.InputRevision{}) {
		t.Fatal("empty revision token did not produce zero revision")
	}
	left := cli.Revision("same")
	right := cli.Revision("same")
	if left != right {
		t.Fatal("equal revision tokens did not compare equal")
	}
	if cli.Revision("left") == cli.Revision("right") {
		t.Fatal("distinct revision tokens compared equal")
	}
}

func TestCompleteResponseFileTargetOwnsMarkerAndUsesPathRelativeCompleter(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
	}
	app := clitest.Compile(t, definition)

	var request cli.ResponseFileCompletionRequest
	loads, completions := 0, 0
	target := clitest.CompletionTarget(cli.CompletionTargetResponseFile)
	completionRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		WorkingDirectory: "/work",
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, _ cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{}, errors.New("incomplete response reference must not be loaded")
			},
			Complete: func(_ context.Context, got cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
				completions++
				request = got
				replace := cli.CompletionRange{
					Start: 0,
					End:   2,
				}
				intent := &cli.CompletionNativeIntent{
					Kind: cli.CompletionNativeFiles,
					Mode: cli.CompletionNativeAlways,
				}
				contribution := cli.CompletionContribution{
					Replace: &replace,
					Candidates: []cli.CompletionCandidate{{
						Value: "file.txt",
						Kind:  cli.CompletionCandidateFile,
					}},
					Native: intent,
				}
				return contribution, nil
			},
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
				Native: cli.CompletionNativeCapabilities{
					Files: true,
				},
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetResponseFile),
		target.OnSelectedCommand(),
		target.CommandIdentityPresent(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 0,
			Start:    1,
			End:      3,
		}),
		clitest.CompletionItemsExactly(clitest.CompletionItem("file.txt")),
		clitest.CompletionItem("file.txt").Kind(cli.CompletionCandidateFile),
		clitest.CompletionItem("file.txt").Match(cli.CompletionMatchKindPrefix),
		clitest.CompletionNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestAt(0).Kind(cli.CompletionNativeFiles),
		clitest.CompletionNativeRequestAt(0).Mode(cli.CompletionNativeAlways),
		clitest.CompletionNativeRequestAt(0).Target().Kind(cli.CompletionTargetResponseFile),
	)
	wantRequest := cli.ResponseFileCompletionRequest{
		Path:   "fi",
		Base:   "/work",
		Cursor: 2,
		Replace: cli.CompletionRange{
			Start: 0,
			End:   2,
		},
		Trigger: cli.CompletionTrigger{
			Kind: cli.CompletionTriggerInvoked,
		},
	}
	if request != wantRequest {
		t.Fatalf("request = %#v, want %#v", request, wantRequest)
	}
	if loads != 0 || completions != 1 {
		t.Fatalf("incomplete target: Load=%d Complete=%d, want 0/1", loads, completions)
	}
}

func TestCompleteResponseFileSupportLoadsEarlierExpansionBeforeCompletingCurrentReference(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	ordinary, err := func() (cli.Completion, error) {
		request := cli.CompletionRequest{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
			},
		}
		proof := clitest.Complete(t.Context(), app, request)
		proof.Require(t, clitest.CompletionItem("child").Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("ordinary Complete() error = %v", err)
	}
	foundChild := false
	for _, item := range ordinary.Items {
		foundChild = foundChild || item.Value == "child"
	}
	if !foundChild {
		t.Fatalf("ordinary response-enabled completion omitted child: %#v", ordinary.Items)
	}

	loads, completions := 0, 0
	completionRequest := cli.CompletionRequest{
		Args: []string{"@prior", "@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     3,
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				if request.Path != "prior" {
					t.Fatalf("load path = %q", request.Path)
				}
				file := cli.ResponseFile{
					Key:      "prior",
					Revision: cli.Revision("r1"),
					Content:  nil,
				}
				return file, nil
			},
			Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
				completions++
				return cli.CompletionContribution{}, nil
			},
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil || loads != 1 || completions != 1 {
		t.Fatalf("earlier response join = err %v loads=%d completions=%d", err, loads, completions)
	}
	if result.Replace.Argument != 1 || len(result.Targets) != 1 ||
		result.Targets[0].Kind != cli.CompletionTargetResponseFile {
		t.Fatalf("completion result = %#v", result)
	}
}

func TestCompleteResponseFileCallbackFailureReturnsPartialTargetAndStructuredCompletionFailure(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[config]) { root.Dialect.ResponseFiles(true) },
	}
	app := clitest.Compile(t, definition)
	cause := errors.New("response completion failed")
	completionRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		ResponseFiles: cli.ResponseFileAccess{
			Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "must-not-commit",
					}},
				}
				return contribution, cause
			},
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(
		t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionObservedItemsExactly(),
	)
	_, err := proof.Completion()
	if !errors.Is(err, cause) {
		t.Fatalf("completion error = %v, want cause %v", err, cause)
	}
}

func TestResponseExpansionFailureRollsBackLexicalFrameButPreservesAcceptedProviderBatch(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	providerCalls := 0
	app := responseFileMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name:    "remote",
					Declare: func(child *cli.CommandBuilder[config]) { child.Dialect.ResponseFiles(true) },
				})
				return nil
			})
		},
	})
	nestedFailure := errors.New("nested response failure")
	loadedBroken := false
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@outer"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				switch request.Path {
				case "outer":
					file := cli.ResponseFile{
						Key:      "outer",
						Revision: cli.Revision("r1"),
						Content:  []byte("remote @broken"),
					}
					return file, nil
				case "broken":
					loadedBroken = true
					return cli.ResponseFile{}, nestedFailure
				default:
					return cli.ResponseFile{}, errors.New("unexpected response path")
				}
			},
		},
	}
	failed := clitest.Inspect(t.Context(), app, inspectionRequest)
	failed.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()))
	_, err := failed.Inspection()
	if !errors.Is(err, nestedFailure) {
		t.Fatalf("Inspect() error = %v, want nested response failure", err)
	}
	if providerCalls != 1 {
		t.Fatalf("provider calls after failed lexical frame = %d, want 1", providerCalls)
	}
	if !loadedBroken {
		t.Fatal(
			"provider-contributed remote command did not remain usable through nested response recognition before failure",
		)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"remote"},
	}).Require(
		t,
		clitest.InspectionReady(),
		clitest.RootCommand().Command("remote").Exists(),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile),
	)
	if providerCalls != 2 {
		t.Fatalf("provider calls after fresh operation = %d, want 2", providerCalls)
	}
}

func TestResponseFileProviderDemandUsesChildFactSnapshot(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	var gate cli.Destination[config, string]
	factCalls := 0
	providerCalls := 0

	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			gate = root.Facts.Require(&root.Config.Gate)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				return nil
			}, gate)
		},
	}
	app := clitest.Compile(t, definition)

	access := cli.ResponseFileAccess{
		Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			file := cli.ResponseFile{
				Key:      request.Path,
				Revision: cli.Revision("r1"),
				Content:  []byte("remote"),
			}
			return file, nil
		},
	}
	facts := []cli.FactProvider{cli.FactsFor[config](func(_ context.Context, supply *cli.FactSupply[config]) error {
		factCalls++
		if factCalls == 1 {
			supply.Set(gate, "open")
		}
		return nil
	})}

	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@args"},
		Facts:         facts,
		ResponseFiles: access,
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(
		t,
		clitest.InspectionReady(),
		clitest.RootCommand().Command("remote").Exists(),
	)

	if factCalls != 2 || providerCalls != 1 {
		t.Fatalf("response child demand calls = facts %d providers %d, want 2/1", factCalls, providerCalls)
	}
}

func TestResponseFileProviderDemandPreservesChildFactFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	var gate cli.Destination[config, string]
	cause := errors.New("response child fact failure")

	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			gate = root.Facts.Require(&root.Config.Gate)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				return nil
			}, gate)
		},
	}
	app := clitest.Compile(t, definition)

	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@args"},
		Facts: []cli.FactProvider{cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error {
			return cause
		})},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				file := cli.ResponseFile{
					Key:      request.Path,
					Revision: cli.Revision("r1"),
					Content:  []byte("remote"),
				}
				return file, nil
			},
		},
	}
	proof := clitest.Inspect(t.Context(), app, inspectionRequest)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticFactSupplyFailure).Present()),
	)
	_, err := proof.Inspection()
	if !errors.Is(err, cause) {
		t.Fatalf("Inspect() error = %v, want %v", err, cause)
	}
}

func TestResponseFileSelectsProviderCommandConsistentlyAcrossInspectionAndRun(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	providerCalls := 0
	handlerCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Run: func(context.Context, *config) error {
						handlerCalls++
						return nil
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	access := cli.ResponseFileAccess{
		Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			if request.Path != "args" {
				return cli.ResponseFile{}, errors.New("unexpected response path")
			}
			file := cli.ResponseFile{
				Key:      "args",
				Revision: cli.Revision("r1"),
				Content:  []byte("remote"),
			}
			return file, nil
		},
	}
	inspection, err := func() (cli.Inspection, error) {
		request := cli.InspectionRequest{
			Args:          []string{"@args"},
			ResponseFiles: access,
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(t, clitest.InspectionReady())
		return proof.Inspection()
	}()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	selected := inspection.Commands[inspection.Selection.Command.Selected]
	if selected.Name != "remote" || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspection selection/status = %#v selected=%#v", inspection.Selection, selected)
	}
	if handlerCalls != 0 {
		t.Fatalf("Inspection executed provider handler %d times", handlerCalls)
	}
	runRequest := cli.RunRequest{
		Args:          []string{"@args"},
		ResponseFiles: access,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if providerCalls != 2 || handlerCalls != 1 {
		t.Fatalf("operation isolation/provider execution = providers %d handlers %d", providerCalls, handlerCalls)
	}
}

func TestInvocationNeedsResponseFileRecognitionIsLexicallyNarrow(t *testing.T) {
	t.Parallel()
	type config = responseFileArgsConfig
	definition := cli.Definition[config]{
		Name: "response-lexical",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Args, "ARG", cli.Count.ZeroOrMore())
			})
		},
	}
	app := clitest.Compile(t, definition)
	for _, test := range []struct {
		name         string
		args         []string
		wantLoads    int
		wantLoadPath string
		wantToken    string
	}{
		{
			name: "empty",
			args: nil,
		},
		{
			name: "ordinary",
			args: []string{"serve", "file.txt"},
		},
		{
			name:         "include",
			args:         []string{"@args.txt"},
			wantLoads:    1,
			wantLoadPath: "args.txt",
		},
		{
			name:      "literal marker",
			args:      []string{"@@literal"},
			wantToken: "@literal",
		},
		{
			name:      "escaped marker",
			args:      []string{`\@literal`},
			wantToken: "@literal",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			loads := 0
			var path string
			inspectionRequest := cli.InspectionRequest{
				Args: append([]string(nil), test.args...),
				ResponseFiles: cli.ResponseFileAccess{
					Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
						loads++
						path = request.Path
						file := cli.ResponseFile{
							Key:      request.Path,
							Revision: cli.Revision("r1"),
						}
						return file, nil
					},
				},
			}
			proof := clitest.Inspect(t.Context(), app, inspectionRequest)
			if test.wantToken != "" {
				proof.Require(t, clitest.TokenAt(0).Text(test.wantToken))
			}
			_, err := proof.Inspection()
			clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Absent())
			if loads != test.wantLoads || path != test.wantLoadPath {
				t.Fatalf("loads=%d path=%q, want loads=%d path=%q", loads, path, test.wantLoads, test.wantLoadPath)
			}
		})
	}
}

func TestResponseFilePositionPreservesResponseFileContract(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "response-position",
		Declare: func(root *cli.CommandBuilder[struct{}]) { root.Dialect.ResponseFiles(true) },
	}
	app := clitest.Compile(t, definition)
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			{
				Path: "root",
			}: {
				Key:      "root",
				Location: "virtual:root",
				Content:  []byte("one\n@missing"),
			},
		},
		LoadErrors: map[cli.ResponseFileRequest]error{
			{
				Path: "missing",
			}: errors.New("gone"),
		},
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args:          []string{"@root"},
		ResponseFiles: files.Access(),
	}).Require(
		t,
		clitest.FailsWith(diagnostic.Present(), diagnostic.SpanPositioned()),
	)
}

func cutoverResponseApp(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Rest []string }
	helpConfig := cli.HelpConfig{
		Disabled: true,
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: helpConfig,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Rest, "REST", cli.Count.ZeroOrMore())
			})
		},
	}
	return clitest.Compile(t, definition)
}

type responseFileSensitiveCountConfig struct{ Count int }

func TestSensitiveResponseSourceRedactsFailureAndRetainsSourceIdentity(t *testing.T) {
	t.Parallel()

	type config = responseFileSensitiveCountConfig
	declare := func(root *cli.CommandBuilder[config]) {
		root.Dialect.ResponseFiles(true)
		root.Flags.Int(&root.Config.Count).Long("count")
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:       "secret-key",
			Revision:  cli.Revision("r1"),
			Location:  "vault:secret",
			Content:   []byte("--count classified"),
			Sensitive: true,
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@secret"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}

	proof := clitest.Inspect(t.Context(), app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("Inspect() error = nil, want invalid-value failure")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.Diagnostic(cli.DiagnosticInvalidValue).InputRedacted(),
		clitest.DiagnosticInputGraphClosed(),
	)
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("Diagnostics() count = %d, want 1", len(report.Diagnostics))
	}
	diagnostic := report.Diagnostics[0]
	if diagnostic.Input != "" || !diagnostic.InputRedacted || !diagnostic.Sensitive {
		t.Fatalf("sensitive Diagnostic = %#v", diagnostic)
	}
	if diagnostic.InputSource == (cli.InputSourceID{}) {
		t.Fatal("sensitive Diagnostic lost response source identity")
	}
	source, ok := report.Sources[diagnostic.InputSource]
	if !ok || source.Key != "secret-key" || source.Location != "vault:secret" {
		t.Fatalf("response source = %#v, ok=%v", source, ok)
	}
}

// Only the already-selected command's dialect may interpret an include.
func TestResponseFileRecognitionUsesCurrentSelectedCommandDialect(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(false)
			root.Subcommands.Command(cli.Command[config]{Name: "enabled", Declare: func(child *cli.CommandBuilder[config]) {
				child.Dialect.ResponseFiles(true)
				child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Strings(&form.Config.Args, "ARG", cli.Count.ZeroOrMore())
				})
			}})
			root.Subcommands.Command(cli.Command[config]{Name: "disabled", Declare: func(child *cli.CommandBuilder[config]) {
				child.Dialect.ResponseFiles(false)
				child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Strings(&form.Config.Args, "ARG", cli.Count.ZeroOrMore())
				})
			}})
		},
	}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name      string
		args      []string
		wantLoads int
	}{
		{"unselected child cannot make prior token an include", []string{"@file", "enabled"}, 0},
		{"enabled child includes later token", []string{"enabled", "@file"}, 1},
		{"disabled sibling retains literal marker", []string{"disabled", "@file"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loads := 0
			request := cli.InspectionRequest{Args: tc.args, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				if r.Path != "file" {
					t.Fatalf("loader path=%q", r.Path)
				}
				return cli.ResponseFile{Key: r.Path, Content: []byte("leaf")}, nil
			}}}
			in, err := app.Inspect(t.Context(), request)
			if loads != tc.wantLoads {
				t.Fatalf("loads=%d want=%d, status=%v err=%v", loads, tc.wantLoads, in.Status, err)
			}
			if tc.args[0] == "@file" {
				// The root cannot interpret the marker using a later command's dialect.
				// This is an unknown command, not a response-file loader failure.
				if err == nil || in.Status != cli.InspectionStatusRejected || len(in.Diagnostics) == 0 || in.Diagnostics[0].Code != cli.DiagnosticUnknownCommand {
					t.Fatalf("root literal @file was not rejected as an unknown command: status=%v err=%v diagnostics=%#v", in.Status, err, in.Diagnostics)
				}
				return
			}
			if err != nil || in.Status == cli.InspectionStatusRejected {
				t.Fatalf("dialect selection failed: status=%v err=%v diagnostics=%#v", in.Status, err, in.Diagnostics)
			}
			if tc.args[0] == "enabled" || tc.args[0] == "disabled" {
				selected, present := in.Commands[in.Selection.Command.Selected]
				if !present || selected.Name != tc.args[0] {
					t.Fatalf("selected command = %#v, present=%t, want %q", selected, present, tc.args[0])
				}
				wantToken := "@file"
				if tc.wantLoads == 1 {
					wantToken = "leaf"
				}
				found := false
				for _, token := range in.Tokens {
					if token.Text == wantToken {
						found = true
					}
				}
				if !found {
					t.Fatalf("selected %q token %q absent: %#v", tc.args[0], wantToken, in.Tokens)
				}
			}
		})
	}
}
