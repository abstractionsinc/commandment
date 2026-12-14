package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type signalPolicyConfig struct{}

func TestSignalPolicyDeclarationsAcrossSchemaReferenceAndInspection(t *testing.T) {
	t.Parallel()
	app, policy, action, interrupt := signalPolicyApplication(t)

	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	if len(schema.SignalPolicies) != 1 {
		t.Fatalf("signal declaration inventory = %d policies", len(schema.SignalPolicies))
	}
	schemaExpectations := []clitest.SchemaExpectation{
		clitest.SignalEndpointCount(0),
		clitest.RootCommand().SignalPoliciesExactly(policy),
		policy.Exists(),
		policy.Reachability(cli.ReachabilityReachable),
		policy.Origin(cli.DeclarationOriginApplication),
		policy.Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 0,
		}),
		policy.Aggregation(cli.SignalAggregationEach),
		policy.NotDeferred(),
		policy.StopsMatching(),
		policy.ActionCount(1),
		action.Kind(cli.SignalActionAbort),
		action.ExitCode(17),
		action.Immediate(),
		policy.Selector().Kind(cli.SignalSelectorListed),
		policy.Selector().SignalsExactly(interrupt),
		policy.Selector().PhasesExactly(cli.SignalPhaseExecution),
		clitest.SignalPolicyByID(cli.SignalPolicyID(^uint32(0))).DoesNotExist(),
	}
	schemaResult.Require(t, schemaExpectations...)

	referenceResult := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		policy.Available(),
		policy.Visible(),
	}
	referenceResult.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	inspection := clitest.Inspect(ctx, app, request)
	admissionPolicy := clitest.ExecutionAdmission().SignalPolicyAt(0)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.InspectionObservedSignalEndpointCount(0),
		clitest.SignalIntegration().Status(cli.SignalIntegrationStatusReady),
		clitest.SignalIntegration().Required(),
		clitest.SignalIntegration().Supplied(),
		clitest.SignalIntegration().ResolvedSignalsExactly(interrupt),
		clitest.ExecutionAdmission().SignalPoliciesExactly(admissionPolicy),
		clitest.ExecutionAdmission().SignalEndpointsExactly(),
		admissionPolicy.Exists(),
		admissionPolicy.Status(cli.SignalPolicyStatusReady),
		admissionPolicy.ActivationOutcome(cli.EvaluationOutcomeSatisfied),
	}
	inspection.Require(t, inspectionExpectations...)
}

func signalPolicyApplication(t testing.TB) (cli.Application, clitest.SignalPolicyLocator, clitest.SignalActionLocator, cli.Signal) {
	t.Helper()
	var interrupt cli.Signal
	open := func(context.Context) (cli.SignalStream[string], error) {
		panic("Inspect opened a signal source")
	}
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   "SIGINT",
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
		Open: open,
	}
	run := func(context.Context, *signalPolicyConfig) error { return nil }
	definition := cli.Definition[signalPolicyConfig]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[signalPolicyConfig]) {
			interrupt = root.Signals.Source(source).Signal("SIGINT")
			match := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			plan := root.Signals.Action.Abort(17)
			root.Signals.Policy(match, plan)
		},
	}
	app := clitest.Compile(t, definition)
	proofSchema := clitest.Schema(app)
	schema := proofSchema.Schema()
	var policyID cli.SignalPolicyID
	for id := range schema.SignalPolicies {
		policyID = id
	}
	policy := clitest.SignalPolicyByID(policyID)
	action := policy.ActionAt(0)
	return app, policy, action, interrupt
}
