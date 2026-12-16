package clitest_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Execution admission is declarative Inspection state: the observed ready plan
// names the selected handler and effective middleware without running either.
// A rejected invocation proves a blocked admission, not an attempted execution.
func TestExecutionAdmissionReadyAndBlockedRelations(t *testing.T) {
	t.Parallel()
	app := executionAdmissionApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	ready := clitest.Inspect(ctx, app, request)
	blockedRequest := cli.InspectionRequest{
		Args: []string{"--unknown-flag"},
	}
	blocked := clitest.Inspect(ctx, app, blockedRequest)
	expectation := clitest.ExecutionAdmission().Ready()
	expectation2 := clitest.ExecutionAdmission().Handler(clitest.Command("serve"))
	admission2 := clitest.ExecutionAdmission()
	middleware2 := []clitest.MiddlewareLocator{
		clitest.ExecutionAdmission().MiddlewareAt(0),
		clitest.ExecutionAdmission().MiddlewareAt(1),
	}
	inspectionExpectations2 := []clitest.InspectionExpectation{
		expectation,
		expectation2,
		admission2.MiddlewareExactly(middleware2...),
		clitest.ExecutionAdmission().MiddlewareAt(0).Scope(cli.MiddlewareScopeApplication),
		clitest.ExecutionAdmission().MiddlewareAt(0).Command(clitest.RootCommand()),
		clitest.ExecutionAdmission().MiddlewareAt(1).Scope(cli.MiddlewareScopeCommand),
		clitest.ExecutionAdmission().MiddlewareAt(1).Command(clitest.Command("serve")),
	}
	ready.Require(t, inspectionExpectations2...)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		clitest.ExecutionAdmission().Blocked(),
	}
	blocked.Require(t, inspectionExpectations...)
}

// Execution access is a command declaration fact exposed by Schema, Reference
// and Inspection alike. The expected value locators are resolved in each
// operation's own value namespace rather than matching raw IDs.
func TestExecutionAccessMatchesRealSchemaReferenceAndInspection(t *testing.T) {
	t.Parallel()
	app := executionAccessApplication(t)
	expected := clitest.ExecutionAccess{
		Values:           []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		OptionalValues:   []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		ValueStates:      []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		Locale:           true,
		CommandSelection: true,
		WorkingDirectory: true,
		Stdin:            true,
		Stdout:           true,
		Stderr:           true,
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	schema.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
	reference.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
	inspection.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
}

func executionAdmissionApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	middleware := func(ctx context.Context, _ *configuration, next cli.MiddlewareNext) error {
		return next(ctx)
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Middleware: []cli.Middleware[configuration]{
			middleware,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			run := func(context.Context, *configuration) error { return nil }
			command := cli.Command[configuration]{
				Name: "serve",
				Middleware: []cli.Middleware[configuration]{
					middleware,
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
		Run: run,
	}
	return clitest.Compile(t, definition)
}

func executionAccessApplication(t *testing.T) cli.Application {
	t.Helper()
	type childConfiguration struct {
		Profile          string
		OptionalProfile  cli.OptionalValue[string]
		ProfileState     cli.OptionalValue[cli.ValueState]
		Locale           cli.Locale
		Selection        cli.CommandSelection
		WorkingDirectory string
		Stdin            io.Reader
		Stdout           io.Writer
		Stderr           io.Writer
	}
	type rootConfiguration struct {
		Profile string
	}
	definition := cli.Definition[rootConfiguration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			run := func(context.Context, *childConfiguration) error { return nil }
			command := cli.Command[childConfiguration]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfiguration]) {
					child.Access.Value(profile, &child.Config.Profile)
					child.Access.OptionalValue(profile, &child.Config.OptionalProfile)
					child.Access.ValueState(profile, &child.Config.ProfileState)
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
					child.Access.WorkingDirectory(&child.Config.WorkingDirectory)
					child.Access.Stdin(&child.Config.Stdin)
					child.Access.Stdout(&child.Config.Stdout)
					child.Access.Stderr(&child.Config.Stderr)
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func TestExecutionAdmissionInspectionObservesPlanWithoutExecution(t *testing.T) {
	t.Parallel()

	type config struct{}
	middleware := func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection executed middleware") }
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Middleware: []cli.Middleware[config]{middleware},
		Run:        run,
		Declare: func(root *cli.CommandBuilder[config]) {
			run := func(context.Context, *config) error { panic("inspection ran handler") }
			command := cli.Command[config]{
				Name:       "serve",
				Middleware: []cli.Middleware[config]{middleware},
				Run:        run,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	rawInspection, inspectionErr := inspection.Inspection()
	if inspectionErr != nil || rawInspection.Truncated || rawInspection.ExecutionAdmission.HandlerCommand == 0 || rawInspection.ExecutionAdmission.HandlerCommand == rawInspection.Selection.Command.Root || len(rawInspection.ExecutionAdmission.Middleware) != 2 {
		t.Fatalf("execution premise %+v %v", rawInspection.ExecutionAdmission, inspectionErr)
	}
}

// A real ready admission exposes the handler, ordered middleware entries,
// ordered policies, and ordered endpoints.
func TestExecutionAdmissionCoordinates(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	middleware := func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection executed middleware") }
	middlewareTwo := func(context.Context, *config, cli.MiddlewareNext) error {
		panic("inspection executed second middleware")
	}
	var interrupt cli.Signal
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Middleware: []cli.Middleware[config]{middleware, middlewareTwo},
		Run:        run,
		Declare: func(root *cli.CommandBuilder[config]) {
			open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{
					Signal:       "interrupt",
					Classes:      cli.SignalClassInterrupt,
					Capabilities: cli.SignalSourceCapabilityOrigin,
					Fidelity:     cli.SignalSourceDeliveryFidelityExact,
				}},
				Open: open,
			}
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.On(interrupt).Origin(cli.SignalOriginTerminal).Each(), root.Signals.Action.Emit(endpoint).ThenAbort(7))
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	ready := clitest.Inspect(ctx, app, request)
	artifact, err := ready.Inspection()
	if err != nil {
		t.Fatal("invalid ready admission premise (check 1): err is non-nil, want nil")
	}
	if artifact.ExecutionAdmission.Status != cli.ExecutionAdmissionReady {
		t.Fatalf("invalid ready admission premise (check 2): artifact.ExecutionAdmission.Status = %v, want %v", artifact.ExecutionAdmission.Status, cli.ExecutionAdmissionReady)
	}
	if len(artifact.ExecutionAdmission.Middleware) != 2 {
		t.Fatalf("invalid ready admission premise (check 3): len(artifact.ExecutionAdmission.Middleware) = %d, want %d", len(artifact.ExecutionAdmission.Middleware), 2)
	}
	if len(artifact.ExecutionAdmission.SignalPolicies) != 1 {
		t.Fatalf("invalid ready admission premise (check 4): len(artifact.ExecutionAdmission.SignalPolicies) = %d, want %d", len(artifact.ExecutionAdmission.SignalPolicies), 1)
	}
	if len(artifact.ExecutionAdmission.SignalEndpoints) != 1 {
		t.Fatalf("invalid ready admission premise (check 5): len(artifact.ExecutionAdmission.SignalEndpoints) = %d, want %d", len(artifact.ExecutionAdmission.SignalEndpoints), 1)
	}

	admission := clitest.ExecutionAdmission()
	middlewareEntry := admission.MiddlewareAt(0)
	middlewareEntryTwo := admission.MiddlewareAt(1)
	policy := admission.SignalPolicyAt(0)
	endpoint := admission.SignalEndpointAt(0)
	expectations := []clitest.InspectionExpectation{
		admission.Status(cli.ExecutionAdmissionReady),
		admission.Handler(clitest.RootCommand()),
		admission.MiddlewareExactly(middlewareEntry, middlewareEntryTwo),
		middlewareEntry.Scope(cli.MiddlewareScopeApplication),
		middlewareEntry.Command(clitest.RootCommand()),
		admission.SignalPoliciesExactly(policy),
		admission.SignalEndpointsExactly(endpoint),
		endpoint.EffectivePoliciesExactly(policy),
	}
	ready.Require(t, expectations...)
}

func TestSignalIntegrationSeparatesRequirementAndSupply(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	// Inspection plans signals without calling source or handler callbacks.
	// Origin is provided; sender identity is not. Abort is required at the host.
	var interrupt cli.Signal
	open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "interrupt",
			Classes:      cli.SignalClassInterrupt,
			Capabilities: cli.SignalSourceCapabilityOrigin,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: open,
	}
	deliver := func(context.Context, *config, cli.SignalDelivery) error { panic("inspection delivered signal") }
	matchesSender := func(context.Context, *config, cli.SignalSender) (bool, error) { panic("inspection matched sender") }
	peer := cli.SignalTarget[config]{
		Name:          "peer",
		Deliver:       deliver,
		MatchesSender: matchesSender,
	}
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "signals",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.On(interrupt).Origin(cli.SignalOriginTerminal).ExceptSender(peer).Each(), root.Signals.Action.Emit(endpoint).ThenAbort(7))
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	incompatible := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := incompatible.Inspection()
	required := cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender
	missing := cli.SignalSourceCapabilitySender
	if err == nil {
		t.Fatal("invalid source capability premise (check 1): err is nil, want non-nil")
	}
	if raw.SignalSource.Status != cli.SignalIntegrationStatusIncompatible {
		t.Fatalf("invalid source capability premise (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusIncompatible)
	}
	if !raw.SignalSource.Required {
		t.Fatal("invalid source capability premise (check 3): raw.SignalSource.Required = false, want true")
	}
	if !raw.SignalSource.Supplied {
		t.Fatal("invalid source capability premise (check 4): raw.SignalSource.Supplied = false, want true")
	}
	if len(raw.SignalSource.ResolvedSignals) != 1 {
		t.Fatalf("invalid source capability premise (check 5): len(raw.SignalSource.ResolvedSignals) = %d, want %d", len(raw.SignalSource.ResolvedSignals), 1)
	}
	if raw.SignalSource.ResolvedSignals[0] != interrupt {
		t.Fatal("invalid source capability premise (check 6): raw.SignalSource.ResolvedSignals[0] != interrupt = true, want false")
	}
	if len(raw.SignalSource.MissingSignals) != 0 {
		t.Fatalf("invalid source capability premise (check 7): len(raw.SignalSource.MissingSignals) = %d, want %d", len(raw.SignalSource.MissingSignals), 0)
	}
	if raw.SignalSource.RequiredSourceCapabilities != required {
		t.Fatal("invalid source capability premise (check 8): raw.SignalSource.RequiredSourceCapabilities != required = true, want false")
	}
	if raw.SignalSource.MissingSourceCapabilities != missing {
		t.Fatal("invalid source capability premise (check 9): raw.SignalSource.MissingSourceCapabilities != missing = true, want false")
	}
	if raw.SignalSource.RequiredHostCapabilities != cli.SignalHostCapabilityAbort {
		t.Fatal("invalid source capability premise (check 10): raw.SignalSource.RequiredHostCapabilities != cli.SignalHostCapabilityAbort = true, want false")
	}
	if raw.SignalSource.MissingHostCapabilities != cli.SignalHostCapabilityAbort {
		t.Fatal("invalid source capability premise (check 11): raw.SignalSource.MissingHostCapabilities != cli.SignalHostCapabilityAbort = true, want false")
	}

	integration := clitest.SignalIntegration()
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present())
	expectations := []clitest.InspectionExpectation{
		failure,
		integration.Status(cli.SignalIntegrationStatusIncompatible),
		integration.Required(),
		integration.Supplied(),
		integration.ResolvedSignalsExactly(interrupt),
		integration.MissingSignalsExactly(),
		integration.RequiredSourceCapabilities(required),
		integration.MissingSourceCapabilities(missing),
		integration.RequiredHostCapabilities(cli.SignalHostCapabilityAbort),
		integration.MissingHostCapabilities(cli.SignalHostCapabilityAbort),
		integration.AvailableHostCapabilities(0),
	}
	incompatible.Require(t, expectations...)
	// A source can be declared without any active policy. The producer then
	// reports NotRequired and does not establish source supply.
	noPolicyDefinitionRun := func(context.Context, *config) error { panic("inspection ran handler") }
	noPolicyDefinition := cli.Definition[config]{
		Name:    "unused-source",
		Run:     noPolicyDefinitionRun,
		Declare: func(root *cli.CommandBuilder[config]) { root.Signals.Source(source) },
	}
	noPolicyApp := clitest.Compile(t, noPolicyDefinition)
	noPolicy := clitest.Inspect(ctx, noPolicyApp, cli.InspectionRequest{})
	unused, err := noPolicy.Inspection()
	if err != nil {
		t.Fatal("invalid unused source premise (check 1): err is non-nil, want nil")
	}
	if unused.SignalSource.Status != cli.SignalIntegrationStatusNotRequired {
		t.Fatalf("invalid unused source premise (check 2): unused.SignalSource.Status = %v, want %v", unused.SignalSource.Status, cli.SignalIntegrationStatusNotRequired)
	}
	if unused.SignalSource.Required {
		t.Fatal("invalid unused source premise (check 3): unused.SignalSource.Required = true, want false")
	}
	if unused.SignalSource.Supplied {
		t.Fatal("invalid unused source premise (check 4): unused.SignalSource.Supplied = true, want false")
	}

	noPolicy.Require(t, integration.Status(cli.SignalIntegrationStatusNotRequired), integration.ResolvedSignalsExactly(), integration.MissingSignalsExactly())
}

func TestExecutionAdmissionSignalAndMiddlewareCoordinates(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B   bool
		Events <-chan cli.SignalEvent
	}
	middleware := func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection executed middleware") }
	var interrupt cli.Signal
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "admission",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Middleware: []cli.Middleware[config]{middleware},
		Run:        run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{
					Signal:       "interrupt",
					Classes:      cli.SignalClassInterrupt,
					Capabilities: cli.SignalSourceCapabilityOrigin,
					Fidelity:     cli.SignalSourceDeliveryFidelityExact,
				}},
				Open: open,
			}
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(root.Signals.Match.On(interrupt).Origin(cli.SignalOriginTerminal).Each(), root.Signals.Action.Emit(endpoint).ThenAbort(7))
		},
	}
	app := clitest.Compile(t, definition)
	readyRequest := cli.InspectionRequest{
		Args:                   []string{"--a", "--b"},
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	ctx := t.Context()
	ready := clitest.Inspect(ctx, app, readyRequest)
	artifact, err := ready.Inspection()
	if err != nil {
		t.Fatal("invalid ready admission premise (check 1): err is non-nil, want nil")
	}
	if artifact.ExecutionAdmission.Status != cli.ExecutionAdmissionReady {
		t.Fatalf("invalid ready admission premise (check 2): artifact.ExecutionAdmission.Status = %v, want %v", artifact.ExecutionAdmission.Status, cli.ExecutionAdmissionReady)
	}
	if len(artifact.ExecutionAdmission.SignalPolicies) != 1 {
		t.Fatalf("invalid ready admission premise (check 3): len(artifact.ExecutionAdmission.SignalPolicies) = %d, want %d", len(artifact.ExecutionAdmission.SignalPolicies), 1)
	}
	if len(artifact.ExecutionAdmission.SignalEndpoints) != 1 {
		t.Fatalf("invalid ready admission premise (check 4): len(artifact.ExecutionAdmission.SignalEndpoints) = %d, want %d", len(artifact.ExecutionAdmission.SignalEndpoints), 1)
	}
	if len(artifact.ExecutionAdmission.Middleware) != 1 {
		t.Fatalf("invalid ready admission premise (check 5): len(artifact.ExecutionAdmission.Middleware) = %d, want %d", len(artifact.ExecutionAdmission.Middleware), 1)
	}

	admission := clitest.ExecutionAdmission()
	policy := admission.SignalPolicyAt(0)
	endpoint := admission.SignalEndpointAt(0)
	middlewareEntry := admission.MiddlewareAt(0)
	expectations := []clitest.InspectionExpectation{
		admission.Status(cli.ExecutionAdmissionReady),
		admission.Ready(),
		admission.Handler(clitest.RootCommand()),
		admission.MiddlewareExactly(middlewareEntry),
		middlewareEntry.Scope(cli.MiddlewareScopeApplication),
		admission.SignalPoliciesExactly(policy),
		admission.SignalEndpointsExactly(endpoint),
		policy.Status(cli.SignalPolicyStatusReady),
		policy.ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		endpoint.Status(cli.SignalEndpointStatusReady),
		endpoint.EffectivePoliciesExactly(policy),
		clitest.SignalIntegration().ResolvedSignalsExactly(interrupt),
		clitest.SignalIntegration().RequiredSourceCapabilities(cli.SignalSourceCapabilityOrigin),
		clitest.SignalIntegration().RequiredHostCapabilities(cli.SignalHostCapabilityAbort),
	}
	ready.Require(t, expectations...)
	policyID := clitest.SignalPolicyByID(artifact.ExecutionAdmission.SignalPolicies[0])
	endpointID := clitest.SignalEndpointByID(artifact.ExecutionAdmission.SignalEndpoints[0])
	readyExpectations := []clitest.InspectionExpectation{
		admission.SignalPoliciesExactly(policyID),
		admission.SignalEndpointsExactly(endpointID),
		policyID.Status(cli.SignalPolicyStatusReady),
		policyID.ActivationOutcome(cli.EvaluationOutcomeSatisfied),
		endpointID.Status(cli.SignalEndpointStatusReady),
		endpointID.EffectivePoliciesExactly(policyID),
	}
	ready.Require(t, readyExpectations...)
	request := cli.InspectionRequest{
		Args: readyRequest.Args,
	}
	blocked := clitest.Inspect(ctx, app, request)
	failed, err := blocked.Inspection()
	if err == nil {
		t.Fatal("invalid blocked admission premise (check 1): err is nil, want non-nil")
	}
	if failed.ExecutionAdmission.Status != cli.ExecutionAdmissionBlocked {
		t.Fatalf("invalid blocked admission premise (check 2): failed.ExecutionAdmission.Status = %v, want %v", failed.ExecutionAdmission.Status, cli.ExecutionAdmissionBlocked)
	}
	if len(failed.ExecutionAdmission.SignalPolicies) != 1 {
		t.Fatalf("invalid blocked admission premise (check 3): len(failed.ExecutionAdmission.SignalPolicies) = %d, want %d", len(failed.ExecutionAdmission.SignalPolicies), 1)
	}
	if len(failed.ExecutionAdmission.SignalEndpoints) != 1 {
		t.Fatalf("invalid blocked admission premise (check 4): len(failed.ExecutionAdmission.SignalEndpoints) = %d, want %d", len(failed.ExecutionAdmission.SignalEndpoints), 1)
	}

	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present())
	blockedExpectations := []clitest.InspectionExpectation{
		failure,
		admission.Status(cli.ExecutionAdmissionBlocked),
		admission.Blocked(),
		policy.Status(cli.SignalPolicyStatusBlocked),
		endpoint.Status(cli.SignalEndpointStatusBlocked),
	}
	blocked.Require(t, blockedExpectations...)
	limitedRequest := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	limited := clitest.Inspect(ctx, app, limitedRequest)
	partial, err := limited.Inspection()
	if err == nil {
		t.Fatal("invalid truncated admission premise (check 1): err is nil, want non-nil")
	}
	if !partial.Truncated {
		t.Fatal("invalid truncated admission premise (check 2): partial.Truncated = false, want true")
	}
	if len(partial.Diagnostics) != 1 {
		t.Fatalf("invalid truncated admission premise (check 3): len(partial.Diagnostics) = %d, want %d", len(partial.Diagnostics), 1)
	}

	if _, ok := partial.SignalPolicies[999999]; ok {
		t.Fatal("unexpected foreign policy")
	}
	limitedExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		clitest.InspectionTruncated(),
		clitest.SignalPolicyByID(999999).ActionAt(0).SignalEndpoint().DoesNotExist(),
	}
	limited.Require(t, limitedExpectations...)
}

// Signal integration reports the real requirement and capability gap produced
// for a policy whose source-native Reraise capability was not supplied.
func TestSignalIntegrationReportsRealMissingCapability(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	app := signalIntegrationApplication(t)
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
		clitest.SignalIntegration().Status(cli.SignalIntegrationStatusMissing),
		clitest.SignalIntegration().Required(),
		clitest.SignalIntegration().RequiredSourceCapabilities(cli.SignalSourceCapabilityReraise),
		clitest.SignalIntegration().MissingSourceCapabilities(cli.SignalSourceCapabilityReraise),
		clitest.SignalIntegration().ResolvedSignalsExactly(),
		clitest.SignalIntegration().MissingSignalsExactly(),
	}
	proof.Require(t, inspectionExpectations...)
}

func signalIntegrationApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Reraise())
		},
		Run: run,
	}
	return clitest.Compile(t, definition)
}

func TestSignalPlanningPhaseAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Source, Derived string
		Events          <-chan cli.SignalEvent
	}
	for _, ready := range []bool{true, false} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			Run:  run,
			Declare: func(b *cli.CommandBuilder[config]) {
				source := b.Values.String(&b.Config.Source)
				if ready {
					b.Values.Default(source, "present")
				}
				compute := func(_ context.Context, _ *config, d cli.Dependencies) (string, error) {
					v, ok := d.Get(source)
					if !ok {
						return "", errors.New("source absent")
					}
					return v, nil
				}
				b.Values.Derive(&b.Config.Derived, cli.Value.ComputedBy(compute).From(source))
				events := b.Signals.Endpoint(&b.Config.Events)
				open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
				registeredSource := cli.SignalSource[string]{
					Signals: []cli.SignalDescriptor[string]{{
						Signal:   "interrupt",
						Classes:  cli.SignalClassInterrupt,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}},
					Open: open,
				}
				registered := b.Signals.Source(registeredSource)
				b.Signals.Policy(b.Signals.Match.On(registered.Signal("interrupt")).Each(), b.Signals.Action.Emit(events))
				b.Advisory.Always(cli.Advisory{
					Code:     "advice",
					Severity: cli.NoticeSeverityWarning,
					Message:  "late phase notice",
				})
			},
		}
		app := clitest.Compile(t, definition)
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		raw, err := proof.Inspection()
		if err != nil {
			t.Fatal("invalid premise (check 1): err is non-nil, want nil")
		}
		if raw.Truncated {
			t.Fatal("invalid premise (check 2): raw.Truncated = true, want false")
		}
		if len(raw.SignalEndpoints) != 1 {
			t.Fatalf("invalid premise (check 3): len(raw.SignalEndpoints) = %d, want %d", len(raw.SignalEndpoints), 1)
		}

		for id, ep := range raw.SignalEndpoints {
			loc := clitest.SignalEndpointByID(id)
			if ready {
				if raw.Status != cli.InspectionStatusReady {
					t.Fatalf("ready premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
				}
				if raw.SignalSource.Status != cli.SignalIntegrationStatusReady {
					t.Fatalf("ready premise failed (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusReady)
				}
				if len(ep.EffectivePolicies) != 1 {
					t.Fatalf("ready premise failed (check 3): len(ep.EffectivePolicies) = %d, want %d", len(ep.EffectivePolicies), 1)
				}

				proof.Require(t, loc.EffectivePoliciesExactly(clitest.RootCommand().SignalPolicyAt(0)), loc.BlockedPoliciesExactly())
				continue
			}
			if raw.Status != cli.InspectionStatusIncomplete {
				t.Fatalf("partial premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusIncomplete)
			}
			if raw.SignalSource.Status != cli.SignalIntegrationStatusUnknown {
				t.Fatalf("partial premise failed (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusUnknown)
			}
			if len(ep.EffectivePolicies) != 0 {
				t.Fatalf("partial premise failed (check 3): len(ep.EffectivePolicies) = %d, want %d", len(ep.EffectivePolicies), 0)
			}
			if len(ep.BlockedPolicies) != 0 {
				t.Fatalf("partial premise failed (check 4): len(ep.BlockedPolicies) = %d, want %d", len(ep.BlockedPolicies), 0)
			}

			if ep.Status != cli.SignalEndpointStatusUnknown {
				t.Error("unplanned endpoint has authoritative status")
			}
			for _, policy := range raw.SignalPolicies {
				if policy.Status != cli.SignalPolicyStatusUnknown {
					t.Error("unplanned policy has authoritative status")
				}
			}
		}
	}
}

func TestMissingSignalSourceRetainsBlockedEndpointPlan(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "endpoint",
		Run:  run,
		Declare: func(b *cli.CommandBuilder[config]) {
			endpoint := b.Signals.Endpoint(&b.Config.Events)
			b.Signals.Policy(b.Signals.Match.Interrupt().Each(), b.Signals.Action.Emit(endpoint))
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := proof.Inspection()
	if err == nil {
		t.Fatal("missing-source premise (check 1): err is nil, want non-nil")
	}
	if raw.SignalSource.Status != cli.SignalIntegrationStatusMissing {
		t.Fatalf("missing-source premise (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusMissing)
	}
	if !raw.SignalSource.Required {
		t.Fatal("missing-source premise (check 3): raw.SignalSource.Required = false, want true")
	}
	if raw.SignalSource.Supplied {
		t.Fatal("missing-source premise (check 4): raw.SignalSource.Supplied = true, want false")
	}
	if len(raw.SignalSource.ResolvedSignals) != 0 {
		t.Fatalf("missing-source premise (check 5): len(raw.SignalSource.ResolvedSignals) = %d, want %d", len(raw.SignalSource.ResolvedSignals), 0)
	}
	if len(raw.SignalSource.MissingSignals) != 0 {
		t.Fatalf("missing-source premise (check 6): len(raw.SignalSource.MissingSignals) = %d, want %d", len(raw.SignalSource.MissingSignals), 0)
	}
	if len(raw.SignalEndpoints) != 1 {
		t.Fatalf("missing-source premise (check 7): len(raw.SignalEndpoints) = %d, want %d", len(raw.SignalEndpoints), 1)
	}

	policy := clitest.RootCommand().SignalPolicyAt(0)
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present())
	integration := clitest.SignalIntegration()
	expectations := []clitest.InspectionExpectation{
		failure,
		integration.Status(cli.SignalIntegrationStatusMissing),
		integration.Required(),
		integration.ResolvedSignalsExactly(),
		integration.MissingSignalsExactly(),
	}
	proof.Require(t, expectations...)
	for id, endpoint := range raw.SignalEndpoints {
		if endpoint.Status != cli.SignalEndpointStatusBlocked {
			t.Fatalf("blocked endpoint plan not published (check 1): endpoint.Status = %v, want %v", endpoint.Status, cli.SignalEndpointStatusBlocked)
		}
		if len(endpoint.BlockedPolicies) != 1 {
			t.Fatalf("blocked endpoint plan not published (check 2): len(endpoint.BlockedPolicies) = %d, want %d", len(endpoint.BlockedPolicies), 1)
		}
		if len(endpoint.EffectivePolicies) != 0 {
			t.Fatalf("blocked endpoint plan not published (check 3): len(endpoint.EffectivePolicies) = %d, want %d", len(endpoint.EffectivePolicies), 0)
		}

		locator := clitest.SignalEndpointByID(id)
		expectations := []clitest.InspectionExpectation{
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
			locator.Status(cli.SignalEndpointStatusBlocked),
			locator.BlockedPoliciesExactly(policy),
			locator.EffectivePoliciesExactly(),
		}
		proof.Require(t, expectations...)
	}
}
