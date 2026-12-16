package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestUnknownSignalPolicyEndpointDoesNotExist(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	s := schema.Schema()
	r, referenceErr := reference.Reference()
	i, inspectionErr := inspection.Inspection()
	if referenceErr != nil {
		t.Fatal("invalid complete signal premise: reference (check 1): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("invalid complete signal premise: reference (check 2): inspectionErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid complete signal premise: reference (check 3): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid complete signal premise: reference (check 4): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}
	if len(s.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 5): len(s.SignalPolicies) = %d, want %d", len(s.SignalPolicies), 0)
	}
	if len(r.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 6): len(r.SignalPolicies) = %d, want %d", len(r.SignalPolicies), 0)
	}
	if len(i.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 7): len(i.SignalPolicies) = %d, want %d", len(i.SignalPolicies), 0)
	}

	valid := clitest.SignalPolicyByID(123).ActionAt(0).SignalEndpoint().DoesNotExist()
	schema.Require(t, valid)
	reference.Require(t, valid)
	inspection.Require(t, valid)
}

// A signal action that declares no endpoint has no signal-action-endpoint
// relation. That absence is a proven fact of the action, not an invalid
// coordinate and not an endpoint whose identity is zero. The same authored
// policy list also proves that the relation follows the selected action index.
func TestSignalActionEndpointAbsenceAndSelectedActionIdentity(t *testing.T) {
	t.Parallel()

	app := signalActionEndpointAbsenceApplication(t)
	root := clitest.RootCommand()
	emit := root.SignalPolicyAt(0).ActionAt(0)
	ignored := root.SignalPolicyAt(1).ActionAt(0)
	cancel := root.SignalPolicyAt(2).ActionAt(0)
	selectedEmit := root.SignalPolicyAt(2).ActionAt(1)

	schema := clitest.Schema(app)
	raw := schema.Schema()
	first := raw.SignalPolicies[raw.Commands[raw.Root].SignalPolicies[0]].Actions[0].EndpointID
	second := raw.SignalPolicies[raw.Commands[raw.Root].SignalPolicies[2]].Actions[1].EndpointID
	if first == 0 || second == 0 || first == second {
		t.Fatalf("invalid authored endpoint premise: first=%v second=%v", first, second)
	}

	schemaExpectations := []clitest.SchemaExpectation{
		emit.SignalEndpoint().Exists(),
		emit.SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
		emit.SignalEndpoint().Origin(cli.DeclarationOriginApplication),
		emit.Endpoint(clitest.SignalEndpointByID(first)),
		ignored.SignalEndpoint().DoesNotExist(),
		cancel.SignalEndpoint().DoesNotExist(),
		selectedEmit.SignalEndpoint().Exists(),
		selectedEmit.SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
		selectedEmit.Endpoint(clitest.SignalEndpointByID(second)),
	}
	schema.Require(t, schemaExpectations...)

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		ignored.SignalEndpoint().DoesNotExist(),
		cancel.SignalEndpoint().DoesNotExist(),
		selectedEmit.SignalEndpoint().Exists(),
		selectedEmit.SignalEndpoint().Capacity(cli.SignalBacklogCapacity),
	}
	reference.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	inspection := clitest.Inspect(ctx, app, request)
	observed, err := inspection.Inspection()
	if err != nil {
		t.Fatal("invalid action endpoint premise (check 1): err is non-nil, want nil")
	}
	if observed.Truncated {
		t.Fatal("invalid action endpoint premise (check 2): observed.Truncated = true, want false")
	}
	if observed.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid action endpoint premise (check 3): observed.Status = %v, want %v", observed.Status, cli.InspectionStatusReady)
	}
	if len(observed.SignalEndpoints) != 2 {
		t.Fatalf("invalid action endpoint premise (check 4): len(observed.SignalEndpoints) = %d, want %d", len(observed.SignalEndpoints), 2)
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		ignored.SignalEndpoint().DoesNotExist(),
		cancel.SignalEndpoint().DoesNotExist(),
		selectedEmit.SignalEndpoint().Exists(),
		selectedEmit.SignalEndpoint().Status(cli.SignalEndpointStatusReady),
	}
	inspection.Require(t, inspectionExpectations...)
}

func signalActionEndpointAbsenceApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct {
		First  <-chan cli.SignalEvent
		Second <-chan cli.SignalEvent
	}
	var interrupt cli.Signal
	open := func(context.Context) (cli.SignalStream[string], error) {
		panic("Inspection opened a signal source")
	}
	reraise := func(context.Context, string) error { return nil }
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "interrupt",
			Classes:      cli.SignalClassInterrupt,
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		}},
		Open:    open,
		Reraise: reraise,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Signals.Endpoint(&root.Config.First)
			second := root.Signals.Endpoint(&root.Config.Second)
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			root.Signals.Policy(root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(first))
			root.Signals.Policy(root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Cancel().ThenEmit(second))
		},
	}
	return clitest.Compile(t, definition)
}

func TestSignalActionEndpointRelationAcrossPublicArtifacts(t *testing.T) {
	t.Parallel()

	app := signalActionEndpointApplication(t)
	relation := clitest.RootCommand().SignalPolicyAt(0).ActionAt(0).SignalEndpoint()

	schema := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		relation.Exists(),
		relation.Capacity(cli.SignalBacklogCapacity),
		relation.Origin(cli.DeclarationOriginApplication),
	}
	schema.Require(t, schemaExpectations...)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		relation.Exists(),
		relation.Capacity(cli.SignalBacklogCapacity),
		relation.Origin(cli.DeclarationOriginApplication),
	}
	reference.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	inspection := clitest.Inspect(ctx, app, request)
	raw, err := inspection.Inspection()
	if err != nil {
		t.Fatal("invalid signal endpoint plan premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid signal endpoint plan premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid signal endpoint plan premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
	}
	if len(raw.SignalEndpoints) != 1 {
		t.Fatalf("invalid signal endpoint plan premise (check 4): len(raw.SignalEndpoints) = %d, want %d", len(raw.SignalEndpoints), 1)
	}

	for _, endpoint := range raw.SignalEndpoints {
		if endpoint.Status != cli.SignalEndpointStatusReady {
			t.Fatalf("unexpected endpoint plan (check 1): endpoint.Status = %v, want %v", endpoint.Status, cli.SignalEndpointStatusReady)
		}
		if endpoint.Capacity != cli.SignalBacklogCapacity {
			t.Fatal("unexpected endpoint plan (check 2): endpoint.Capacity != cli.SignalBacklogCapacity = true, want false")
		}
		if endpoint.Origin != cli.DeclarationOriginApplication {
			t.Fatal("unexpected endpoint plan (check 3): endpoint.Origin != cli.DeclarationOriginApplication = true, want false")
		}
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		relation.Capacity(cli.SignalBacklogCapacity),
		relation.Origin(cli.DeclarationOriginApplication),
		relation.Status(cli.SignalEndpointStatusReady),
	}
	inspection.Require(t, inspectionExpectations...)
}

func signalActionEndpointApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Events <-chan cli.SignalEvent }
	var interrupt cli.Signal
	open := func(context.Context) (cli.SignalStream[string], error) {
		panic("Inspection opened a signal source")
	}
	reraise := func(context.Context, string) error { return nil }
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "interrupt",
			Classes:      cli.SignalClassInterrupt,
			Capabilities: cli.SignalSourceCapabilityOrigin | cli.SignalSourceCapabilitySender | cli.SignalSourceCapabilityReraise,
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: open,
		// A descriptor that advertises SignalSourceCapabilityReraise must be
		// paired with a nonnil source Reraise implementation; otherwise the
		// compiler rejects the declaration (cli/signal_source.go:327-330).
		Reraise: reraise,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			events := root.Signals.Endpoint(&root.Config.Events)
			registered := root.Signals.Source(source)
			interrupt = registered.Signal("interrupt")
			match := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan2 := root.Signals.Action.Emit(events)
			root.Signals.Policy(match, plan2)
		},
	}
	app := clitest.Compile(t, definition)
	return app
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
