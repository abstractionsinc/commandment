package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
