package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
