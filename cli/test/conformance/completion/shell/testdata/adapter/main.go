package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/abstractionsinc/commandment/cli"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("missing adapter mode")
	}
	mode := args[0]
	rest := args[1:]
	switch mode {
	case "wire":
		return runWire(ctx, rest, false)
	case "closed-sink":
		return runWire(ctx, rest, true)
	case "projection":
		return runProjection(ctx, rest)
	case "export":
		return runExport(ctx, rest)
	case "count":
		return runCount(ctx, rest)
	case "mapping":
		return runMapping(ctx, rest)
	case "activation":
		return runActivation(ctx, rest)
	case "framing":
		return runFraming(ctx, rest)
	case "catalog":
		return runCatalog(ctx, rest)
	case "reader":
		return runReader(ctx, rest)
	case "private":
		return runPrivate(ctx, rest)
	case "modes":
		return runModes(ctx, rest)
	default:
		return fmt.Errorf("unknown adapter mode %q", mode)
	}
}

type adapterFacts struct {
	DiagnosticCode    string `json:"diagnostic_code,omitempty"`
	SinkErrorRetained bool   `json:"sink_error_retained,omitempty"`
}

func captureGeneration(app cli.Application) (cli.ShellCompletionGeneration, error) {
	var got cli.ShellCompletionGeneration
	provider := cli.Shell.Custom("probe", func(value cli.ShellCompletionGeneration) (string, error) {
		got = value
		return "probe", nil
	})
	if _, err := app.ShellCompletionScript(provider); err != nil {
		return cli.ShellCompletionGeneration{}, fmt.Errorf("capture generation: %w", err)
	}
	if got.ActivationEnvironment == "" || got.ActivationValue == "" {
		return cli.ShellCompletionGeneration{}, errors.New("incomplete shell completion generation")
	}
	return got, nil
}

func writeJSONFile(path string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}

func diagnosticCodes(err error) []string {
	if err == nil {
		return nil
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) == 0 {
		return nil
	}
	codes := make([]string, len(report.Diagnostics))
	for index, diagnostic := range report.Diagnostics {
		codes[index] = string(diagnostic.Code)
	}
	return codes
}

func createTempInput(content string) (*os.File, func(), error) {
	file, err := os.CreateTemp("", "adapter-input-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		name := file.Name()
		_ = file.Close()
		_ = os.Remove(name)
	}
	if _, err := file.WriteString(content); err != nil {
		cleanup()
		return nil, nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, err
	}
	return file, cleanup, nil
}

func runWire(ctx context.Context, args []string, closedSink bool) error {
	if len(args) != 4 {
		return errors.New("wire mode requires requestPath candidatePath outputPath resultPath")
	}
	requestPath, candidatePath, outputPath, resultPath := args[0], args[1], args[2], args[3]
	candidateBytes, err := os.ReadFile(candidatePath)
	if err != nil {
		return fmt.Errorf("read candidate: %w", err)
	}
	stdin, err := os.Open(requestPath)
	if err != nil {
		return fmt.Errorf("open request: %w", err)
	}
	defer func() { _ = stdin.Close() }()
	output, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	os.Stdin = stdin
	os.Stdout = output
	os.Args = []string{"tool"}
	if closedSink {
		if err := output.Close(); err != nil {
			return fmt.Errorf("close output sink: %w", err)
		}
	}

	type config struct {
		Value string
	}
	candidate := string(candidateBytes)
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: candidate,
						},
					},
				}
				return contribution, nil
			}).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile wire app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		return fmt.Errorf("set activation env: %w", err)
	}

	runErr := app.RunFromProcess(ctx)
	if !closedSink {
		if err := output.Close(); err != nil {
			return fmt.Errorf("close output: %w", err)
		}
	}
	facts := adapterFacts{
		SinkErrorRetained: errors.Is(runErr, os.ErrClosed),
	}
	if runErr != nil {
		report := cli.Diagnostics(runErr)
		facts.DiagnosticCode = "non-diagnostic-error"
		if len(report.Diagnostics) != 0 {
			facts.DiagnosticCode = string(report.Diagnostics[0].Code)
		}
	}
	return writeJSONFile(resultPath, facts)
}

func runProjection(ctx context.Context, args []string) error {
	if len(args) != 3 {
		return errors.New("projection mode requires requestPath responsePath variant")
	}
	requestPath, responsePath, variant := args[0], args[1], args[2]
	type config struct {
		Value                string
		Native               string
		Paths                string
		Directories          string
		Executables          string
		Users                string
		Hosts                string
		EnvironmentVariables string
		FilteredFiles        string
		RootedDirectories    string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.FilteredFiles).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}}}, nil
			}).Long("filtered-files")
			root.Flags.String(&root.Config.RootedDirectories).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Directory: "config root"}}, nil
			}).Long("rooted-directories")
			root.Flags.String(&root.Config.Native).CompleteWith(cli.CompletionNativeFiles).Long("native")
			root.Flags.String(&root.Config.Paths).CompleteWith(cli.CompletionNativePaths).Long("paths")
			root.Flags.String(&root.Config.Directories).CompleteWith(cli.CompletionNativeDirectories).Long("directories")
			root.Flags.String(&root.Config.Executables).CompleteWith(cli.CompletionNativeExecutables).Long("executables")
			root.Flags.String(&root.Config.Users).CompleteWith(cli.CompletionNativeUsers).Long("users")
			root.Flags.String(&root.Config.Hosts).CompleteWith(cli.CompletionNativeHosts).Long("hosts")
			root.Flags.String(&root.Config.EnvironmentVariables).CompleteWith(cli.CompletionNativeEnvironmentVariables).Long("environment-variables")
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:            "candidate",
							DisplayText:      "display",
							Description:      "description",
							Detail:           "detail",
							Kind:             cli.CompletionCandidateValue,
							GroupID:          "paths",
							CommitCharacters: []rune{'/'},
						},
					},
					Groups: []cli.CompletionGroup{
						{
							ID:    "paths",
							Label: "Paths",
						},
					},
					Messages: []cli.CompletionMessage{
						{
							Kind: cli.CompletionMessageInformation,
							Text: "message",
						},
					},
				}
				if variant == "callback-error" {
					return contribution, errors.New("intentional callback failure")
				}
				if variant == "replacement" {
					contribution.Candidates[0].Replacement = []string{"first", "second"}
				}
				return contribution, nil
			}).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile projection app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	stdin, err := os.Open(requestPath)
	if err != nil {
		return fmt.Errorf("open request: %w", err)
	}
	defer func() { _ = stdin.Close() }()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return fmt.Errorf("create response: %w", err)
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return fmt.Errorf("set activation env: %w", err)
	}
	runErr := app.RunFromProcess(ctx)
	closeErr := stdout.Close()
	if runErr != nil {
		return fmt.Errorf("RunFromProcess projection: %w", runErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close projection response: %w", closeErr)
	}
	return nil
}

func runExport(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("export mode requires responsePath resultPath")
	}
	responsePath, resultPath := args[0], args[1]
	type fact struct {
		HasError        bool   `json:"has_error"`
		ErrorText       string `json:"error_text"`
		ProviderCalls   int    `json:"provider_calls"`
		HandlerCalls    int    `json:"handler_calls"`
		MiddlewareCalls int    `json:"middleware_calls"`
	}
	cause := errors.New("provider failed")
	providerCalls, handlerCalls, middlewareCalls := 0, 0, 0
	definition := cli.Definition[struct{}]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Shells: []cli.ShellCompletionProvider{cli.Shell.Fish},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				providerCalls++
				return cause
			})
		},
		Middleware: []cli.Middleware[struct{}]{
			func(runCtx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
				middlewareCalls++
				return next(runCtx)
			},
		},
		Run: func(context.Context, *struct{}) error {
			handlerCalls++
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile export app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	const request = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":3,"words":[{"value":"completion","fidelity":"exact"},{"value":"not-a-shell","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":2,"byte":0,"space":"argument-bytes"}}}`
	stdin, cleanupIn, err := createTempInput(request)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	runErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		HasError:        runErr != nil,
		ProviderCalls:   providerCalls,
		HandlerCalls:    handlerCalls,
		MiddlewareCalls: middlewareCalls,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runCount(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("count mode requires responsePath resultPath")
	}
	responsePath, resultPath := args[0], args[1]
	type fact struct {
		DirectHasError   bool     `json:"direct_has_error"`
		DirectErrorText  string   `json:"direct_error_text"`
		DirectCalls      int      `json:"direct_calls"`
		DirectItems      []string `json:"direct_items"`
		AdapterHasError  bool     `json:"adapter_has_error"`
		AdapterErrorText string   `json:"adapter_error_text"`
		AdapterCalls     int      `json:"adapter_calls"`
	}
	var count int
	type cfg struct {
		Value string
	}
	definition := cli.Definition[cfg]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[cfg]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *cfg, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				count++
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: "candidate",
						},
					},
				}
				return contribution, nil
			}).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile count app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	observed := &cli.CompletionInputObservation{
		Topology:        cli.CompletionArgvTopologyExact,
		ExactArgvPrefix: 1,
		Words: []cli.CompletionObservedWord{
			{
				Value:    "--value",
				Fidelity: cli.CompletionInputFidelityExact,
			},
			{
				Value:    "",
				Fidelity: cli.CompletionInputFidelityExact,
			},
		},
		Cursor: cli.CompletionObservedCursor{
			Word:  1,
			Byte:  0,
			Space: cli.CompletionCursorSpaceArgumentBytes,
		},
	}
	directRequest := cli.CompletionRequest{
		ObservedInput: observed,
		Trigger: cli.CompletionTrigger{
			Kind: cli.CompletionTriggerInvoked,
		},
		Visibility: cli.CompletionVisibilityPublic,
		Client: cli.CompletionClient{
			Name:    "probe",
			Version: "1",
			Shell: cli.CompletionShell{
				Family:  "probe",
				Version: "1",
			},
			Match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModeUnfiltered,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldValue},
			},
			Ranking: cli.CompletionRankingModeRelevance,
		},
	}
	direct, directErr := app.Complete(ctx, directRequest)
	directCalls := count
	directItems := make([]string, len(direct.Items))
	for i, item := range direct.Items {
		directItems[i] = item.Value
	}

	count = 0
	const wire = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`
	stdin, cleanupIn, err := createTempInput(wire)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	adapterErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		DirectHasError:  directErr != nil,
		DirectCalls:     directCalls,
		DirectItems:     directItems,
		AdapterHasError: adapterErr != nil,
		AdapterCalls:    count,
	}
	if directErr != nil {
		result.DirectErrorText = directErr.Error()
	}
	if adapterErr != nil {
		result.AdapterErrorText = adapterErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runMapping(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("mapping mode requires responsePath resultPath")
	}
	responsePath, resultPath := args[0], args[1]
	type fact struct {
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
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	type config struct {
		Value string
	}
	result := fact{
		InitialCWD: cwd,
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				result.CallbackCalls++
				result.Text = request.Text
				result.Cursor = request.Cursor
				result.ReplaceStart = request.Replace.Start
				result.ReplaceEnd = request.Replace.End
				result.WorkingDirectory = request.WorkingDirectory
				result.TriggerKind = string(request.Trigger.Kind)
				result.Limit = request.Limit
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: "mapped",
						},
					},
				}
				return contribution, nil
			}).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile mapping app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	const request = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"42"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"aé","fidelity":"exact"}],"cursor":{"word":1,"byte":3,"space":"argument-bytes"}},"matching":"client"}`
	stdin, cleanupIn, err := createTempInput(request)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	runErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result.HasError = runErr != nil
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runActivation(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("activation mode requires resultPath")
	}
	resultPath := args[0]
	type fact struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
		Ran             bool     `json:"ran"`
	}
	ran := false
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run: func(context.Context, *struct{}) error {
			ran = true
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile activation app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, "2"); err != nil {
		return err
	}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		HasError:        runErr != nil,
		DiagnosticCodes: diagnosticCodes(runErr),
		Ran:             ran,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runFraming(ctx context.Context, args []string) error {
	if len(args) != 3 {
		return errors.New("framing mode requires caseName responsePath resultPath")
	}
	caseName, responsePath, resultPath := args[0], args[1], args[2]
	type fact struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
		Ran             bool     `json:"ran"`
	}
	ran := false
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run: func(context.Context, *struct{}) error {
			ran = true
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile framing app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	var extraArgs []string
	var input string
	switch caseName {
	case "arguments":
		extraArgs = []string{"unexpected"}
		input = "json\n"
	case "carriage-return":
		input = "records\r\n"
	case "case":
		input = "RECORDS\n"
	case "unterminated":
		input = "records"
	default:
		return fmt.Errorf("unknown framing case %q", caseName)
	}
	stdin, cleanupIn, err := createTempInput(input)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = append([]string{"tool"}, extraArgs...)
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	runErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		HasError:        runErr != nil,
		DiagnosticCodes: diagnosticCodes(runErr),
		Ran:             ran,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runCatalog(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("catalog mode requires responsePath resultPath")
	}
	responsePath, resultPath := args[0], args[1]
	type fact struct {
		DirectHasError   bool     `json:"direct_has_error"`
		DirectErrorText  string   `json:"direct_error_text"`
		DirectItems      []string `json:"direct_items"`
		AdapterHasError  bool     `json:"adapter_has_error"`
		AdapterErrorText string   `json:"adapter_error_text"`
	}
	type config struct{}
	const customSignal = "custom"
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   customSignal,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			panic("completion must not open application signal runtime")
		},
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			signal := root.Signals.Source(source).Signal(customSignal)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[config]) {
						matcher := child.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each()
						child.Signals.Policy(matcher, child.Signals.Action.Ignore())
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile catalog app: %w", err)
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
	direct, directErr := app.Complete(ctx, completionRequest)
	directItems := make([]string, len(direct.Items))
	for i, item := range direct.Items {
		directItems[i] = item.Value
	}

	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	const request = "json\n" +
		`{"response_encoding":"json","shell":{"family":"probe","version":"1"},` +
		`"input":{"words":[{"value":"re"}],"cursor":{"word":0,"byte":2}},` +
		`"matching":"prefix"}`
	stdin, cleanupIn, err := createTempInput(request)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	adapterErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		DirectHasError:  directErr != nil,
		DirectItems:     directItems,
		AdapterHasError: adapterErr != nil,
	}
	if directErr != nil {
		result.DirectErrorText = directErr.Error()
	}
	if adapterErr != nil {
		result.AdapterErrorText = adapterErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runReader(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("reader mode requires resultPath")
	}
	resultPath := args[0]
	type fact struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		IsClosed        bool     `json:"is_closed"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
	}
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile reader app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = writer.Close() }()
	if err := reader.Close(); err != nil {
		return err
	}
	os.Stdin = reader
	os.Args = []string{"alienctl"}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		return err
	}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		HasError:        runErr != nil,
		IsClosed:        errors.Is(runErr, os.ErrClosed),
		DiagnosticCodes: diagnosticCodes(runErr),
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runPrivate(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("private mode requires responsePath resultPath")
	}
	responsePath, resultPath := args[0], args[1]
	type fact struct {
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
	const userEnv = "COMMANDMENT_CONFORMANCE_SHELL_USER_INPUT"
	preflight, err := cli.Compile(cli.Definition[struct{}]{
		Name: "tool",
	})
	if err != nil {
		return err
	}
	generation, err := captureGeneration(preflight)
	if err != nil {
		return err
	}
	type config struct {
		Value   string
		User    string
		Private string
	}
	callbackCalls := 0
	var lastUser string
	var lastDepPresent bool
	var lastDepResolved bool
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			user := root.Values.String(&root.Config.User)
			root.Values.Environment(user, userEnv)
			private := root.Values.String(&root.Config.Private)
			root.Values.Environment(private, generation.ActivationEnvironment)
			root.Flags.String(&root.Config.Value).CompleteBy(func(_ context.Context, cfg *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				callbackCalls++
				lastUser = cfg.User
				state, ok := request.Dependencies.State(user)
				lastDepPresent = ok
				lastDepResolved = ok && state.State() == cli.ResolutionStateResolved
				value := "private-stripped"
				if cfg.Private != "" {
					value = "private-leak"
				}
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: value,
						},
					},
				}
				return contribution, nil
			}).From(user, private.OptionalDependency()).Long("value")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile private app: %w", err)
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Env: cli.Env{
			{
				Name:  userEnv,
				Value: "visible-user",
			},
			{
				Name:  generation.ActivationEnvironment,
				Value: "explicit-user-input",
			},
		},
	}
	direct, directErr := app.Complete(ctx, completionRequest)
	directCalls := callbackCalls
	directItems := make([]string, len(direct.Items))
	for i, item := range direct.Items {
		directItems[i] = item.Value
	}

	callbackCalls = 0
	lastUser = ""
	lastDepPresent = false
	lastDepResolved = false
	const request = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`
	stdin, cleanupIn, err := createTempInput(request)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	if err := os.Setenv(userEnv, "visible-user"); err != nil {
		_ = stdout.Close()
		return err
	}
	if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
		_ = stdout.Close()
		return err
	}
	processErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		DirectHasError:  directErr != nil,
		DirectCalls:     directCalls,
		DirectItems:     directItems,
		UserValue:       lastUser,
		UserDepPresent:  lastDepPresent,
		UserDepResolved: lastDepResolved,
		ProcessCalls:    callbackCalls,
		ProcessHasError: processErr != nil,
	}
	if directErr != nil {
		result.DirectErrorText = directErr.Error()
	}
	if processErr != nil {
		result.ProcessError = processErr.Error()
	}
	return writeJSONFile(resultPath, result)
}

func runModes(ctx context.Context, args []string) error {
	if len(args) != 3 {
		return errors.New("modes mode requires activationMode responsePath resultPath")
	}
	activationMode, responsePath, resultPath := args[0], args[1], args[2]
	type fact struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
		RunCalls        int      `json:"run_calls"`
		CompletionCalls int      `json:"completion_calls"`
	}
	type config struct {
		Value string
	}
	runCalls, completionCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				completionCalls++
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: "completion-only",
						},
					},
				}
				return contribution, nil
			}).Long("value")
		},
		Run: func(context.Context, *config) error {
			runCalls++
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile modes app: %w", err)
	}
	generation, err := captureGeneration(app)
	if err != nil {
		return err
	}
	const request = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`
	stdin, cleanupIn, err := createTempInput(request)
	if err != nil {
		return err
	}
	defer cleanupIn()
	stdout, err := os.Create(responsePath)
	if err != nil {
		return err
	}
	os.Stdin = stdin
	os.Stdout = stdout
	os.Args = []string{"tool"}
	switch activationMode {
	case "missing":
		if err := os.Unsetenv(generation.ActivationEnvironment); err != nil {
			_ = stdout.Close()
			return err
		}
	case "released":
		if err := os.Setenv(generation.ActivationEnvironment, generation.ActivationValue); err != nil {
			_ = stdout.Close()
			return err
		}
	case "unsupported":
		if err := os.Setenv(generation.ActivationEnvironment, "2"); err != nil {
			_ = stdout.Close()
			return err
		}
	default:
		_ = stdout.Close()
		return fmt.Errorf("unknown activation mode %q", activationMode)
	}
	runErr := app.RunFromProcess(ctx)
	if err := stdout.Close(); err != nil {
		return err
	}
	result := fact{
		HasError:        runErr != nil,
		DiagnosticCodes: diagnosticCodes(runErr),
		RunCalls:        runCalls,
		CompletionCalls: completionCalls,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return writeJSONFile(resultPath, result)
}
