package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/cli/test/conformance/runtime/process/testdata/processspec"
	"github.com/abstractionsinc/commandment/clitest"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("missing processhost mode")
	}
	mode := args[0]
	rest := args[1:]
	switch mode {
	case "response-file":
		return runResponseFile(ctx)
	case "execution-failure":
		return runExecutionFailure(ctx)
	case "cwd":
		return runCWD(ctx)
	case "unavailable-cwd":
		return runUnavailableCWD(ctx, rest)
	case "signal-pipeline":
		return runSignalPipeline(ctx)
	case "application-contract":
		return runApplicationContract(ctx)
	case "signal-planner":
		return runSignalPlanner(ctx, rest)
	case "response-file-rejected":
		return runResponseFileRejected(ctx)
	case "defaults":
		return runDefaults(ctx)
	case "alienctl-signal":
		return runAlienctlSignal(ctx)
	default:
		return fmt.Errorf("unknown processhost mode %q", mode)
	}
}

func encodeFact(value any) error {
	return json.NewEncoder(os.Stdout).Encode(value)
}

func runResponseFile(ctx context.Context) error {
	type config struct {
		Flag string
	}
	var got config
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.String(&root.Config.Flag).Long("flag")
		},
		Run: func(_ context.Context, cfg *config) error {
			got = *cfg
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile response-file app: %w", err)
	}
	os.Args = []string{"commandment", "@nested/args.txt"}
	if err := app.RunFromProcess(ctx); err != nil {
		return fmt.Errorf("run response-file app: %w", err)
	}
	return encodeFact(got.Flag)
}

func runExecutionFailure(ctx context.Context) error {
	type fact struct {
		HasError        bool   `json:"has_error"`
		MatchesSentinel bool   `json:"matches_sentinel"`
		ErrorText       string `json:"error_text"`
	}
	sentinel := errors.New("ordinary execution failure")
	definition := cli.Definition[struct{}]{
		Name: "commandment",
		Run: func(context.Context, *struct{}) error {
			return sentinel
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile execution-failure app: %w", err)
	}
	os.Args = []string{"commandment"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		HasError:        runErr != nil,
		MatchesSentinel: errors.Is(runErr, sentinel),
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runCWD(ctx context.Context) error {
	type config struct {
		WorkingDirectory string
	}
	type fact struct {
		InitialCWD  string `json:"initial_cwd"`
		ObservedCWD string `json:"observed_cwd"`
		HasError    bool   `json:"has_error"`
		ErrorText   string `json:"error_text"`
	}
	initialCWD, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("read initial cwd: %w", err)
	}
	mutated, err := os.MkdirTemp("", "processhost-cwd-*")
	if err != nil {
		return fmt.Errorf("create mutated cwd: %w", err)
	}
	defer func() { _ = os.RemoveAll(mutated) }()

	var observed string
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Access.WorkingDirectory(&root.Config.WorkingDirectory)
		},
		Run: func(_ context.Context, cfg *config) error {
			if chdirErr := os.Chdir(mutated); chdirErr != nil {
				return chdirErr
			}
			observed = cfg.WorkingDirectory
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile cwd app: %w", err)
	}
	os.Args = []string{"commandment"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		InitialCWD:  initialCWD,
		ObservedCWD: observed,
		HasError:    runErr != nil,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runUnavailableCWD(ctx context.Context, args []string) error {
	type fact struct {
		Removed       bool   `json:"removed"`
		RemoveError   string `json:"remove_error"`
		HandlerCalled bool   `json:"handler_called"`
		HasError      bool   `json:"has_error"`
		IsNotExist    bool   `json:"is_not_exist"`
		ErrorText     string `json:"error_text"`
	}
	if len(args) != 1 || args[0] == "" {
		return errors.New("unavailable-cwd requires a temp root argument")
	}
	leaf, err := os.MkdirTemp(args[0], "leaf-*")
	if err != nil {
		return fmt.Errorf("create leaf directory: %w", err)
	}
	if err := os.Chdir(leaf); err != nil {
		_ = os.Remove(leaf)
		return fmt.Errorf("enter leaf directory: %w", err)
	}
	if removeErr := os.Remove(leaf); removeErr != nil {
		result := fact{
			Removed:     false,
			RemoveError: removeErr.Error(),
		}
		return encodeFact(result)
	}

	handlerCalled := false
	definition := cli.Definition[struct{}]{
		Name: "commandment",
		Run: func(context.Context, *struct{}) error {
			handlerCalled = true
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile unavailable-cwd app: %w", err)
	}
	os.Args = []string{"commandment"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		Removed:       true,
		HandlerCalled: handlerCalled,
		HasError:      runErr != nil,
		IsNotExist:    errors.Is(runErr, os.ErrNotExist),
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runSignalPipeline(ctx context.Context) error {
	type fact struct {
		HandlerCalled bool   `json:"handler_called"`
		HasError      bool   `json:"has_error"`
		ErrorText     string `json:"error_text"`
	}
	handlerCalled := false
	definition := processspec.SignalPipelineDefinition(func() error {
		handlerCalled = true
		return nil
	})
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile signal-pipeline app: %w", err)
	}
	os.Args = []string{"commandment"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		HandlerCalled: handlerCalled,
		HasError:      runErr != nil,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runApplicationContract(ctx context.Context) error {
	type fact struct {
		Calls     int    `json:"calls"`
		HasError  bool   `json:"has_error"`
		ErrorText string `json:"error_text"`
	}
	calls := 0
	definition := cli.Definition[struct{}]{
		Name: "commandment",
		Run: func(context.Context, *struct{}) error {
			calls++
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile application-contract app: %w", err)
	}
	os.Args = []string{"commandment"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		Calls:    calls,
		HasError: runErr != nil,
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runSignalPlanner(ctx context.Context, args []string) error {
	type fact struct {
		HasError        bool     `json:"has_error"`
		ErrorText       string   `json:"error_text"`
		DiagnosticCodes []string `json:"diagnostic_codes"`
	}
	if len(args) != 1 {
		return errors.New("signal-planner requires a policy name")
	}
	var declare func(*cli.CommandBuilder[struct{}])
	switch args[0] {
	case "interrupt":
		declare = func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Interrupt().During(cli.SignalPhaseExecution).Each()
			root.Signals.Policy(matcher, root.Signals.Action.Ignore())
		}
	case "terminate":
		declare = func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Terminate().During(cli.SignalPhaseExecution).Each()
			root.Signals.Policy(matcher, root.Signals.Action.Ignore())
		}
	case "shutdown":
		declare = func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Shutdown().During(cli.SignalPhaseExecution).Each()
			root.Signals.Policy(matcher, root.Signals.Action.Ignore())
		}
	default:
		return fmt.Errorf("unknown signal-planner policy %q", args[0])
	}
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Declare: declare,
		Run: func(context.Context, *struct{}) error {
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile signal-planner app: %w", err)
	}
	os.Args = []string{"tool"}
	runErr := app.RunFromProcess(ctx)
	result := fact{
		HasError:        runErr != nil,
		DiagnosticCodes: diagnosticCodes(runErr),
	}
	if runErr != nil {
		result.ErrorText = runErr.Error()
	}
	return encodeFact(result)
}

func runResponseFileRejected(ctx context.Context) error {
	type config struct {
		Literal string
	}
	type fact struct {
		DisabledHasError       bool     `json:"disabled_has_error"`
		DisabledErrorText      string   `json:"disabled_error_text"`
		DisabledLiteral        string   `json:"disabled_literal"`
		EnabledHasError        bool     `json:"enabled_has_error"`
		EnabledErrorText       string   `json:"enabled_error_text"`
		EnabledRuns            int      `json:"enabled_runs"`
		EnabledDiagnosticCodes []string `json:"enabled_diagnostic_codes"`
	}
	var observed string
	disabledDefinition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.String(&root.Config.Literal, "literal")
		},
		Run: func(_ context.Context, cfg *config) error {
			observed = cfg.Literal
			return nil
		},
	}
	ordinary, err := cli.Compile(disabledDefinition)
	if err != nil {
		return fmt.Errorf("compile disabled response-file app: %w", err)
	}
	os.Args = []string{"commandment", "@does-not-exist.txt"}
	disabledErr := ordinary.RunFromProcess(ctx)

	enabledRuns := 0
	enabledDefinition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.String(&root.Config.Literal, "literal")
		},
		Run: func(context.Context, *config) error {
			enabledRuns++
			return nil
		},
	}
	responseEnabled, err := cli.Compile(enabledDefinition)
	if err != nil {
		return fmt.Errorf("compile enabled response-file app: %w", err)
	}
	enabledErr := responseEnabled.RunFromProcess(ctx)

	result := fact{
		DisabledHasError:       disabledErr != nil,
		DisabledLiteral:        observed,
		EnabledHasError:        enabledErr != nil,
		EnabledRuns:            enabledRuns,
		EnabledDiagnosticCodes: diagnosticCodes(enabledErr),
	}
	if disabledErr != nil {
		result.DisabledErrorText = disabledErr.Error()
	}
	if enabledErr != nil {
		result.EnabledErrorText = enabledErr.Error()
	}
	return encodeFact(result)
}

func runDefaults(ctx context.Context) error {
	type config struct {
		Output string
	}
	type fact struct {
		Outputs []string `json:"outputs"`
	}
	var output cli.Destination[config, string]
	var got []string
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			output = root.Values.String(&root.Config.Output)
			root.Flags.ValueFor(output).Long("output")
		},
		Run: func(_ context.Context, cfg *config) error {
			got = append(got, cfg.Output)
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile defaults app: %w", err)
	}
	provide := func(_ context.Context, supply *cli.DefaultSupply[config]) error {
		supply.Set(output, "wide")
		return nil
	}
	defaults := []cli.DefaultProvider{cli.DefaultsFor(provide)}
	control := cli.RunRequest{
		Defaults: defaults,
	}
	if err := app.Run(ctx, control); err != nil {
		return fmt.Errorf("control Run: %w", err)
	}
	request := cli.ProcessRequest{
		Defaults: defaults,
	}
	os.Args = []string{"tool"}
	if err := app.RunProcess(ctx, request); err != nil {
		return fmt.Errorf("RunProcess default: %w", err)
	}
	os.Args = []string{"tool", "--output=yaml"}
	if err := app.RunProcess(ctx, request); err != nil {
		return fmt.Errorf("RunProcess explicit: %w", err)
	}
	os.Args = []string{"tool"}
	if err := app.RunFromProcess(ctx); err != nil {
		return fmt.Errorf("RunFromProcess expired: %w", err)
	}
	result := fact{
		Outputs: got,
	}
	return encodeFact(result)
}

func runAlienctlSignal(ctx context.Context) error {
	type config struct {
		Events <-chan cli.SignalEvent
	}
	type fact struct {
		Opened                bool   `json:"opened"`
		Closed                bool   `json:"closed"`
		Delivered             bool   `json:"delivered"`
		DeliveredMatchesAlarm bool   `json:"delivered_matches_alarm"`
		RunHasError           bool   `json:"run_has_error"`
		RunErrorText          string `json:"run_error_text"`
	}
	descriptors := []cli.SignalDescriptor[string]{
		{
			Signal:   "alarm",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		},
	}
	sourceOptions := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	source, control := clitest.SignalSource(sourceOptions)
	var alarm cli.Signal
	var delivered bool
	var deliveredMatchesAlarm bool
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			alien := root.Signals.Source(source)
			alarm = alien.Signal("alarm")
			events := root.Signals.Endpoint(&root.Config.Events)
			alarmMatcher := root.Signals.Match.On(alarm).During(cli.SignalPhaseExecution).Each()
			root.Signals.Policy(alarmMatcher, root.Signals.Action.Emit(events))
			interruptMatcher := root.Signals.Match.Interrupt().During(cli.SignalPhaseExecution).Each()
			root.Signals.Policy(interruptMatcher, root.Signals.Action.Ignore())
		},
		Run: func(runCtx context.Context, cfg *config) error {
			select {
			case event := <-cfg.Events:
				delivered = true
				deliveredMatchesAlarm = event.Signal == alarm
				return nil
			case <-runCtx.Done():
				return runCtx.Err()
			}
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		return fmt.Errorf("compile alienctl app: %w", err)
	}
	os.Args = []string{"alienctl"}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- app.RunFromProcess(runCtx)
	}()

	var result fact
	select {
	case <-control.Opened():
		result.Opened = true
	case runErr := <-done:
		result.RunHasError = runErr != nil
		if runErr != nil {
			result.RunErrorText = runErr.Error()
		}
		return encodeFact(result)
	case <-runCtx.Done():
		return fmt.Errorf("wait for source open: %w", runCtx.Err())
	}

	notification := cli.SignalNotification[string]{
		Signal: "alarm",
		Origin: cli.SignalOriginRuntime,
	}
	if err := control.Notify(notification); err != nil {
		return fmt.Errorf("notify alarm: %w", err)
	}

	select {
	case runErr := <-done:
		result.RunHasError = runErr != nil
		if runErr != nil {
			result.RunErrorText = runErr.Error()
		}
	case <-runCtx.Done():
		return fmt.Errorf("wait for RunFromProcess: %w", runCtx.Err())
	}

	select {
	case <-control.Closed():
		result.Closed = true
	case <-runCtx.Done():
		return fmt.Errorf("wait for source close: %w", runCtx.Err())
	}
	result.Delivered = delivered
	result.DeliveredMatchesAlarm = deliveredMatchesAlarm
	return encodeFact(result)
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
