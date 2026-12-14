package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
