package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
