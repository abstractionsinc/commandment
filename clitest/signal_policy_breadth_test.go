package clitest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type signalPolicyBreadthConfig struct {
	Events <-chan cli.SignalEvent
	Signal cli.Signal
	Delay  time.Duration
}

type signalPolicyBreadthEndpointsConfig struct {
	First  <-chan cli.SignalEvent
	Second <-chan cli.SignalEvent
}

func signalPolicyBreadthSource() cli.SignalSource[string] {
	descriptors := []cli.SignalDescriptor[string]{
		{
			Signal:       "interrupt",
			Classes:      cli.SignalClassInterrupt,
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		},
		{
			Signal:       "terminate",
			Classes:      cli.SignalClassTerminate,
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		},
		{
			Signal:       "asynchronous",
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		},
		{
			Signal:       "shutdown",
			Reserved:     true,
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		},
	}
	open := func(context.Context) (cli.SignalStream[string], error) {
		panic("Inspection opened a signal source")
	}
	reraise := func(context.Context, string) error { return nil }
	source := cli.SignalSource[string]{
		Signals: descriptors,
		Open:    open,
		Reraise: reraise,
	}
	return source
}

func signalPolicyBreadthApplication(t testing.TB) (cli.Application, cli.Signal, cli.Signal) {
	t.Helper()
	type config = signalPolicyBreadthConfig
	var interrupt cli.Signal
	var terminate cli.Signal
	handle := func(context.Context, *config, cli.SignalEvent) error { return nil }
	handler := cli.SignalHandler[config]{
		Name:   "shutdown-handler",
		Handle: handle,
	}
	deliver := func(context.Context, *config, cli.SignalDelivery) error { return nil }
	matchesSender := func(context.Context, *config, cli.SignalSender) (bool, error) { return false, nil }
	peer := cli.SignalTarget[config]{
		Name:          "peer",
		Deliver:       deliver,
		MatchesSender: matchesSender,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			signalDestination := root.Values.Destination(&root.Config.Signal, cli.Value.Assign[cli.Signal]()).Sensitive()
			delayDestination := root.Values.Destination(&root.Config.Delay, cli.Value.Assign[time.Duration]()).Sensitive()
			events := root.Signals.Endpoint(&root.Config.Events)
			source := signalPolicyBreadthSource()
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			terminate = registered.Signal("terminate")

			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Ignore())
			match := root.Signals.Match.Terminate().AtMost(3).ContinueMatching()
			plan := root.Signals.Action.Cancel().ThenAbort(3)
			root.Signals.Policy(match, plan)
			match2 := root.Signals.Match.Asynchronous().AtLeast(2).Latest()
			plan2 := root.Signals.Action.Cancel().ThenReraise()
			root.Signals.Policy(match2, plan2)
			match3 := root.Signals.Match.Shutdown().At(1).Each().Hint("shutdown hint")
			plan3 := root.Signals.Action.Handle(handler).ThenAbort(4)
			root.Signals.Policy(match3, plan3)
			match4 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan4 := root.Signals.Action.Forward(peer).ThenAbort(5)
			root.Signals.Policy(match4, plan4)
			match5 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan5 := root.Signals.Action.Send(peer, terminate).ThenAbort(6)
			root.Signals.Policy(match5, plan5)
			match6 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan6 := root.Signals.Action.Emit(events)
			root.Signals.Policy(match6, plan6)
			match7 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution, cli.SignalPhaseCleanup).Coalesce().Deferred().Hint("escalate")
			plan7 := root.Signals.Action.SendFrom(peer, signalDestination).AfterFrom(delayDestination).Abort(7)
			root.Signals.Policy(match7, plan7)
			match8 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan8 := root.Signals.Action.Cancel().After(time.Second).Abort(8)
			root.Signals.Policy(match8, plan8)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().
					Except(terminate).
					Origin(cli.SignalOriginTerminal, cli.SignalOriginProcess).
					ExceptOrigin(cli.SignalOriginKernel).
					ExceptSender(peer).
					During(cli.SignalPhaseExecution, cli.SignalPhaseCleanup).
					Between(2, 4).
					Coalesce().
					ContinueMatching(),
				root.Signals.Action.Abort(9),
			)
			match9 := root.Signals.Match.On(interrupt).During(cli.SignalPhaseResolution).Each()
			plan9 := root.Signals.Action.Ignore()
			root.Signals.Policy(match9, plan9)
		},
	}
	app := clitest.Compile(t, definition)
	return app, interrupt, terminate
}

func signalPolicyBreadthSingleEndpoint(t testing.TB, schema cli.Schema) cli.SignalEndpointID {
	t.Helper()
	if len(schema.SignalEndpoints) != 1 {
		t.Fatalf("signal endpoint declaration inventory = %d endpoints", len(schema.SignalEndpoints))
	}
	for id := range schema.SignalEndpoints {
		return id
	}
	return 0
}

func TestSignalPolicyBreadthStaticSelectors(t *testing.T) {
	t.Parallel()
	app, interrupt, terminate := signalPolicyBreadthApplication(t)
	root := clitest.RootCommand()
	p0 := root.SignalPolicyAt(0)
	p1 := root.SignalPolicyAt(1)
	p2 := root.SignalPolicyAt(2)
	p3 := root.SignalPolicyAt(3)
	p4 := root.SignalPolicyAt(4)
	p5 := root.SignalPolicyAt(5)
	p6 := root.SignalPolicyAt(6)
	p7 := root.SignalPolicyAt(7)
	p8 := root.SignalPolicyAt(8)
	p9 := root.SignalPolicyAt(9)
	p10 := root.SignalPolicyAt(10)

	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		root.SignalPoliciesExactly(p0, p1, p2, p3, p4, p5, p6, p7, p8, p9, p10),
		p0.Exists(),
		p0.Origin(cli.DeclarationOriginApplication),
		p0.Reachability(cli.ReachabilityReachable),
		p0.Selector().Kind(cli.SignalSelectorInterrupt),
		p0.Selector().SignalsExactly(),
		p0.Selector().PhasesExactly(cli.SignalPhaseExecution),
		p0.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 0,
		}),
		p0.Aggregation(cli.SignalAggregationEach),
		p0.NotDeferred(),
		p0.StopsMatching(),
		p1.Selector().Kind(cli.SignalSelectorTerminate),
		p1.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 3,
		}),
		p1.Aggregation(cli.SignalAggregationEach),
		p1.ContinuesMatching(),
		p1.RequiredHostCapabilities(cli.SignalHostCapabilityAbort),
		p2.Selector().Kind(cli.SignalSelectorAsynchronous),
		p2.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 2,
			Maximum: 0,
		}),
		p2.Aggregation(cli.SignalAggregationLatest),
		p2.RequiredSourceCapabilities(cli.SignalSourceCapabilityReraise),
		p3.Selector().Kind(cli.SignalSelectorShutdown),
		p3.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 1,
		}),
		p3.Hint("shutdown hint"),
		p4.Selector().Kind(cli.SignalSelectorListed),
		p4.Selector().SignalsExactly(interrupt),
		p5.Selector().Kind(cli.SignalSelectorListed),
		p5.Selector().SignalsExactly(interrupt),
		p6.Selector().Kind(cli.SignalSelectorListed),
		p6.Selector().SignalsExactly(interrupt),
		p7.Selector().Kind(cli.SignalSelectorListed),
		p7.Selector().PhasesExactly(cli.SignalPhaseExecution, cli.SignalPhaseCleanup),
		p7.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 0,
		}),
		p7.Aggregation(cli.SignalAggregationCoalesced),
		p7.Deferred(),
		p7.Hint("escalate"),
		p8.Selector().Kind(cli.SignalSelectorListed),
		p9.Selector().Kind(cli.SignalSelectorInterrupt),
		p9.Selector().ExcludedSignalsExactly(terminate),
		p9.Selector().OriginsExactly(cli.SignalOriginTerminal, cli.SignalOriginProcess),
		p9.Selector().ExcludedOriginsExactly(cli.SignalOriginKernel),
		p9.Selector().ExcludedSender("peer"),
		p9.Selector().PhasesExactly(cli.SignalPhaseExecution, cli.SignalPhaseCleanup),
		p9.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 2,
			Maximum: 4,
		}),
		p9.Aggregation(cli.SignalAggregationCoalesced),
		p9.ContinuesMatching(),
		p10.Selector().PhasesExactly(cli.SignalPhaseResolution),
	}
	schema2.Require(t, schemaExpectations...)
}

func TestSignalPolicyBreadthStaticActionsAndEndpoints(t *testing.T) {
	t.Parallel()
	app, _, terminate := signalPolicyBreadthApplication(t)
	root := clitest.RootCommand()
	p0 := root.SignalPolicyAt(0)
	p1 := root.SignalPolicyAt(1)
	p2 := root.SignalPolicyAt(2)
	p3 := root.SignalPolicyAt(3)
	p4 := root.SignalPolicyAt(4)
	p5 := root.SignalPolicyAt(5)
	p6 := root.SignalPolicyAt(6)
	p7 := root.SignalPolicyAt(7)
	p8 := root.SignalPolicyAt(8)
	p9 := root.SignalPolicyAt(9)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	endpointID := signalPolicyBreadthSingleEndpoint(t, schema)
	endpoint := clitest.SignalEndpointByID(endpointID)
	signalValue := root.ValueAt(0)
	delayValue := root.ValueAt(1)

	schemaExpectations := []clitest.SchemaExpectation{
		clitest.SignalEndpointCount(1),
		endpoint.Exists(),
		endpoint.Capacity(cli.SignalBacklogCapacity),
		endpoint.Origin(cli.DeclarationOriginApplication),
		p0.ActionCount(1),
		p0.ActionAt(0).Kind(cli.SignalActionIgnore),
		p0.ActionAt(0).Immediate(),
		p1.ActionCount(2),
		p1.ActionAt(0).Kind(cli.SignalActionCancel),
		p1.ActionAt(0).Immediate(),
		p1.ActionAt(1).Kind(cli.SignalActionAbort),
		p1.ActionAt(1).ExitCode(3),
		p1.ActionAt(1).Immediate(),
		p2.ActionCount(2),
		p2.ActionAt(0).Kind(cli.SignalActionCancel),
		p2.ActionAt(1).Kind(cli.SignalActionReraise),
		p3.ActionCount(2),
		p3.ActionAt(0).Kind(cli.SignalActionHandle),
		p3.ActionAt(0).Name("shutdown-handler"),
		p3.ActionAt(1).Kind(cli.SignalActionAbort),
		p3.ActionAt(1).ExitCode(4),
		p4.ActionAt(0).Kind(cli.SignalActionForward),
		p4.ActionAt(0).Name("peer"),
		p5.ActionAt(0).Kind(cli.SignalActionSend),
		p5.ActionAt(0).Name("peer"),
		p5.ActionAt(0).Signal(terminate),
		p6.ActionCount(1),
		p6.ActionAt(0).Kind(cli.SignalActionEmit),
		p6.ActionAt(0).Immediate(),
		p6.ActionAt(0).Endpoint(endpoint),
		p6.ActionAt(0).SignalEndpoint().Exists(),
		p6.ActionAt(0).SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
		p6.ActionAt(0).SignalEndpoint().Origin(cli.DeclarationOriginApplication),
		p7.Sensitive(),
		p7.ActionAt(0).Kind(cli.SignalActionSend),
		p7.ActionAt(0).Name("peer"),
		p7.ActionAt(0).SignalValue(signalValue),
		p7.ActionAt(0).SignalRedacted(),
		p7.ActionAt(0).Sensitive(),
		p7.ActionAt(0).Immediate(),
		p7.ActionAt(1).Kind(cli.SignalActionAbort),
		p7.ActionAt(1).ExitCode(7),
		p7.ActionAt(1).Delayed(),
		p7.ActionAt(1).DelayValue(delayValue),
		p7.ActionAt(1).DelayRedacted(),
		p7.ActionAt(1).Sensitive(),
		p8.ActionAt(0).Kind(cli.SignalActionCancel),
		p8.ActionAt(0).Immediate(),
		p8.ActionAt(1).Kind(cli.SignalActionAbort),
		p8.ActionAt(1).ExitCode(8),
		p8.ActionAt(1).Delayed(),
		p8.ActionAt(1).Delay(time.Second),
		p9.ActionAt(0).Kind(cli.SignalActionAbort),
		p9.ActionAt(0).ExitCode(9),
	}
	schemaResult.Require(t, schemaExpectations...)

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		clitest.SignalEndpointCount(1),
		endpoint.Exists(),
		endpoint.Capacity(cli.SignalBacklogCapacity),
		endpoint.Origin(cli.DeclarationOriginApplication),
		p0.Available(),
		p0.Visible(),
		p7.Sensitive(),
		p9.Selector().ExcludedSender("peer"),
	}
	reference.Require(t, referenceExpectations...)
}

func signalPolicyBreadthEndpointApplication(t testing.TB) (cli.Application, cli.Signal, cli.Signal) {
	t.Helper()
	type config = signalPolicyBreadthConfig
	var interrupt cli.Signal
	var terminate cli.Signal
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			events := root.Signals.Endpoint(&root.Config.Events)
			source := signalPolicyBreadthSource()
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			terminate = registered.Signal("terminate")
			match := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan := root.Signals.Action.Emit(events)
			root.Signals.Policy(match, plan)
			match2 := root.Signals.Match.Terminate().During(cli.SignalPhaseExecution).Each()
			plan2 := root.Signals.Action.Cancel().ThenEmit(events).ThenAbort(5)
			root.Signals.Policy(match2, plan2)
		},
	}
	app := clitest.Compile(t, definition)
	return app, interrupt, terminate
}

func TestSignalPolicyBreadthInspectionEndpointReadiness(t *testing.T) {
	t.Parallel()
	app, interrupt, terminate := signalPolicyBreadthEndpointApplication(t)
	root := clitest.RootCommand()
	emitAction := root.SignalPolicyAt(1).ActionAt(1)
	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		root.SignalPolicyAt(0).ActionAt(0).Kind(cli.SignalActionEmit),
		root.SignalPolicyAt(1).ActionCount(3),
		emitAction.Kind(cli.SignalActionEmit),
		emitAction.SignalEndpoint().Exists(),
		emitAction.SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
	}
	schema2.Require(t, schemaExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	readyProof := clitest.Inspect(ctx, app, request)
	readyPolicy0 := clitest.ExecutionAdmission().SignalPolicyAt(0)
	readyPolicy1 := clitest.ExecutionAdmission().SignalPolicyAt(1)
	readyEndpoint := clitest.InspectionSignalEndpoint(cli.SignalEndpointStatusReady)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.SignalIntegration().Status(cli.SignalIntegrationStatusReady),
		clitest.SignalIntegration().Required(),
		clitest.SignalIntegration().Supplied(),
		clitest.SignalIntegration().ResolvedSignalsExactly(interrupt, terminate),
		clitest.SignalIntegration().MissingSignalsExactly(),
		clitest.SignalIntegration().MissingSourceCapabilities(0),
		clitest.SignalIntegration().MissingHostCapabilities(0),
		clitest.SignalIntegration().AvailableHostCapabilities(cli.SignalHostCapabilityAbort),
		clitest.ExecutionAdmission().Ready(),
		clitest.ExecutionAdmission().SignalPoliciesExactly(readyPolicy0, readyPolicy1),
		clitest.ExecutionAdmission().SignalEndpointsExactly(clitest.ExecutionAdmission().SignalEndpointAt(0)),
		clitest.InspectionObservedSignalEndpointCount(1),
		readyEndpoint.Status(cli.SignalEndpointStatusReady),
		readyEndpoint.Capacity(cli.SignalBacklogCapacity),
		readyEndpoint.Origin(cli.DeclarationOriginApplication),
		readyEndpoint.EffectivePoliciesExactly(readyPolicy0, readyPolicy1),
		readyEndpoint.BlockedPoliciesExactly(),
		readyPolicy0.Status(cli.SignalPolicyStatusReady),
		readyPolicy1.Status(cli.SignalPolicyStatusReady),
	}
	readyProof.Require(t, inspectionExpectations...)

	blockedProof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	blockedPolicy0 := clitest.ExecutionAdmission().SignalPolicyAt(0)
	blockedPolicy1 := clitest.ExecutionAdmission().SignalPolicyAt(1)
	blockedEndpoint := clitest.InspectionSignalEndpoint(cli.SignalEndpointStatusBlocked)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
		clitest.SignalIntegration().Status(cli.SignalIntegrationStatusIncompatible),
		clitest.SignalIntegration().Required(),
		clitest.SignalIntegration().Supplied(),
		clitest.SignalIntegration().MissingHostCapabilities(cli.SignalHostCapabilityAbort),
		clitest.SignalIntegration().AvailableHostCapabilities(0),
		clitest.ExecutionAdmission().Blocked(),
		clitest.ExecutionAdmission().SignalPoliciesExactly(blockedPolicy0, blockedPolicy1),
		clitest.ExecutionAdmission().SignalEndpointsExactly(clitest.ExecutionAdmission().SignalEndpointAt(0)),
		clitest.InspectionObservedSignalEndpointCount(1),
		blockedEndpoint.Status(cli.SignalEndpointStatusBlocked),
		blockedEndpoint.EffectivePoliciesExactly(),
		blockedEndpoint.BlockedPoliciesExactly(blockedPolicy0, blockedPolicy1),
		blockedPolicy0.Status(cli.SignalPolicyStatusBlocked),
		blockedPolicy1.Status(cli.SignalPolicyStatusBlocked),
	}
	blockedProof.Require(t, inspectionExpectations2...)
}

func signalPolicyBreadthAmbiguousEndpointApplication(t testing.TB) cli.Application {
	t.Helper()
	type config = signalPolicyBreadthEndpointsConfig
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Signals.Endpoint(&root.Config.First)
			second := root.Signals.Endpoint(&root.Config.Second)
			source := signalPolicyBreadthSource()
			registered := root.Signals.Source(source)
			interrupt := registered.Signal("interrupt")
			terminate := registered.Signal("terminate")
			root.Signals.Policy(root.Signals.Match.On(interrupt).Each(), root.Signals.Action.Emit(first))
			root.Signals.Policy(root.Signals.Match.On(terminate).Each(), root.Signals.Action.Emit(second))
		},
	}
	app := clitest.Compile(t, definition)
	return app
}

func signalPolicyBreadthIncompleteApplication(t testing.TB) cli.Application {
	t.Helper()
	type config = signalPolicyBreadthConfig
	providerFailure := errors.New("provider failed to resolve the command namespace")
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Ignore())
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				return providerFailure
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	return app
}

func TestSignalPolicyBreadthAmbiguousEndpointsAndIncompleteCommand(t *testing.T) {
	t.Parallel()
	app := signalPolicyBreadthAmbiguousEndpointApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	if len(schema.SignalEndpoints) != 2 {
		t.Fatalf("signal endpoint inventory = %d, want two", len(schema.SignalEndpoints))
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("expected two observed endpoints without error, got (check 1): err is non-nil, want nil")
	}
	if len(inspection.SignalEndpoints) != 2 {
		t.Fatalf("expected two observed endpoints without error, got (check 2): len(inspection.SignalEndpoints) = %d, want %d", len(inspection.SignalEndpoints), 2)
	}
	if len(inspection.ExecutionAdmission.SignalEndpoints) != 2 {
		t.Fatalf("expected two admitted endpoints, got: len(inspection.ExecutionAdmission.SignalEndpoints) = %d, want %d", len(inspection.ExecutionAdmission.SignalEndpoints), 2)
	}
	for id, endpoint := range inspection.SignalEndpoints {
		if endpoint.Status != cli.SignalEndpointStatusReady {
			t.Fatalf("endpoint %v status = %v, want ready", id, endpoint.Status)
		}
	}

	incompleteApp := signalPolicyBreadthIncompleteApplication(t)
	incompleteProof := clitest.Inspect(ctx, incompleteApp, cli.InspectionRequest{})
	incompleteInspection, incompleteErr := incompleteProof.Inspection()
	if incompleteErr == nil {
		t.Fatal("expected rejected incomplete inspection, got status (check 1): err is nil, want non-nil")
	}
	if incompleteInspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("expected rejected incomplete inspection, got status (check 2): inspection.Status = %v, want %v", incompleteInspection.Status, cli.InspectionStatusRejected)
	}
	incompleteProof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
}

// The real breadth fixture declares policy 7 sensitive through its sensitive
// signal/delay destinations and retains it in execution admission.
func TestSensitiveSignalPolicyStatusObservation(t *testing.T) {
	t.Parallel()
	app, _, _ := signalPolicyBreadthApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("invalid sensitive policy inspection premise: %v", err)
	}
	var sensitiveID cli.SignalPolicyID
	for _, id := range inspection.ExecutionAdmission.SignalPolicies {
		policy := inspection.SignalPolicies[id]
		if policy.Sensitive {
			sensitiveID = id
			break
		}
	}
	if sensitiveID == 0 {
		t.Fatal("invalid sensitive policy premise: no sensitive policy in admission")
	}
}
