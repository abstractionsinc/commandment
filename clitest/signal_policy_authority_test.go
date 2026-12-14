package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalPolicyAndEndpointObservationAuthority(t *testing.T) {
	t.Parallel()

	app, _, _ := signalPolicyBreadthApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		SignalHostCapabilities: cli.SignalHostCapabilityAbort,
	}
	inspection := clitest.Inspect(ctx, app, request)
	rawSchema := schema.Schema()
	rawReference, referenceErr := reference.Reference()
	rawInspection, inspectionErr := inspection.Inspection()
	if referenceErr != nil {
		t.Fatal("signal operations (check 1): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("signal operations (check 2): inspectionErr is non-nil, want nil")
	}
	if rawInspection.Truncated {
		t.Fatal("signal operations (check 3): rawInspection.Truncated = true, want false")
	}

	root := clitest.RootCommand()
	p0 := root.SignalPolicyAt(0)
	p7 := root.SignalPolicyAt(7)
	p9 := root.SignalPolicyAt(9)
	ids := rawSchema.Commands[rawSchema.Root].SignalPolicies
	if len(ids) != 11 {
		t.Fatalf("sensitivity premise (check 1): len(ids) = %d, want %d", len(ids), 11)
	}
	if !rawSchema.SignalPolicies[ids[7]].Sensitive {
		t.Fatal("sensitivity premise (check 2): rawSchema.SignalPolicies[ids[7]].Sensitive = false, want true")
	}
	if !rawInspection.SignalPolicies[ids[7]].Sensitive {
		t.Fatal("sensitivity premise (check 3): rawInspection.SignalPolicies[ids[7]].Sensitive = false, want true")
	}

	origin := cli.DeclarationOriginApplication
	schemaPolicy := rawSchema.SignalPolicies[ids[9]]
	inspectionPolicy := rawInspection.SignalPolicies[ids[9]]
	referencePolicy := rawReference.SignalPolicies[ids[9]]
	if schemaPolicy.Origin != origin {
		t.Fatal("policy requirement premise (check 1): schemaPolicy.Origin != origin = true, want false")
	}
	if inspectionPolicy.Origin != origin {
		t.Fatal("policy requirement premise (check 2): inspectionPolicy.Origin != origin = true, want false")
	}
	if referencePolicy.Origin != origin {
		t.Fatal("policy requirement premise (check 3): referencePolicy.Origin != origin = true, want false")
	}
	if schemaPolicy.RequiredSourceCapabilities == 0 {
		t.Fatal("policy requirement premise (check 4): schemaPolicy.RequiredSourceCapabilities == 0 = true, want false")
	}
	if inspectionPolicy.RequiredSourceCapabilities != schemaPolicy.RequiredSourceCapabilities {
		t.Fatal("policy requirement premise (check 5): inspectionPolicy.RequiredSourceCapabilities != schemaPolicy.RequiredSourceCapabilities = true, want false")
	}
	if referencePolicy.RequiredSourceCapabilities != schemaPolicy.RequiredSourceCapabilities {
		t.Fatal("policy requirement premise (check 6): referencePolicy.RequiredSourceCapabilities != schemaPolicy.RequiredSourceCapabilities = true, want false")
	}
	if schemaPolicy.RequiredHostCapabilities != cli.SignalHostCapabilityAbort {
		t.Fatal("policy requirement premise (check 7): schemaPolicy.RequiredHostCapabilities != cli.SignalHostCapabilityAbort = true, want false")
	}

	endpointID := signalPolicyBreadthSingleEndpoint(t, rawSchema)
	if endpointID == 0 {
		t.Fatal("endpoint premise (check 1): endpointID == 0 = true, want false")
	}
	if rawSchema.SignalEndpoints[endpointID].Capacity != cli.SignalBacklogCapacity {
		t.Fatal("endpoint premise (check 2): rawSchema.SignalEndpoints[endpointID].Capacity != cli.SignalBacklogCapacity = true, want false")
	}
	if rawInspection.SignalEndpoints[endpointID].Origin != origin {
		t.Fatal("endpoint premise (check 3): rawInspection.SignalEndpoints[endpointID].Origin != origin = true, want false")
	}

	type config struct {
		A, B   bool
		Events <-chan cli.SignalEvent
	}
	run := func(context.Context, *config) error { return nil }
	partialDefinition := cli.Definition[config]{
		Name: "partial",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			source := signalPolicyBreadthSource()
			registered := root.Signals.Source(source)
			root.Signals.Policy(root.Signals.Match.On(registered.Signal("interrupt")).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(endpoint))
			root.Signals.Policy(root.Signals.Match.On(registered.Signal("interrupt")).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
		},
	}
	partialApp := clitest.Compile(t, partialDefinition)
	proofSchema := clitest.Schema(partialApp)
	partialSchema := proofSchema.Schema()
	truncatedRequest := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, partialApp, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("limited inspection (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("limited inspection (check 2): rawTruncated.Truncated = false, want true")
	}

	partialEndpointID := signalPolicyBreadthSingleEndpoint(t, partialSchema)
	if partialEndpointID == 0 {
		t.Fatalf("partial declared endpoint")
	}
	incompleteDefinitionRun := func(context.Context, *struct{}) error { return nil }
	incompleteDefinition := cli.Definition[struct{}]{
		Name: "incomplete",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: incompleteDefinitionRun,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error { return errors.New("provider failed") }
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	incompleteApp := clitest.Compile(t, incompleteDefinition)
	incomplete := clitest.Inspect(ctx, incompleteApp, cli.InspectionRequest{})
	rawIncomplete, incompleteErr := incomplete.Inspection()
	if incompleteErr == nil {
		t.Fatal("provider error (check 1): incompleteErr is nil, want non-nil")
	}
	if len(rawIncomplete.Diagnostics) == 0 {
		t.Fatal("provider error (check 2): len(rawIncomplete.Diagnostics) == 0 = true, want false")
	}

	t.Run("reference-reachability", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, p9.Reachability(cli.ReachabilityReachable))
	})
	t.Run("inspection-reachability", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, p9.Reachability(cli.ReachabilityReachable))
	})
	t.Run("inspection-sensitive", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, p7.Sensitive())
	})
	t.Run("reference-source", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, p9.RequiredSourceCapabilities(cli.SignalSourceCapabilityOrigin|cli.SignalSourceCapabilitySender))
	})
	t.Run("inspection-source", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, p9.RequiredSourceCapabilities(cli.SignalSourceCapabilityOrigin|cli.SignalSourceCapabilitySender))
	})
	t.Run("reference-host", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, p9.RequiredHostCapabilities(cli.SignalHostCapabilityAbort))
	})
	t.Run("inspection-host", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, p9.RequiredHostCapabilities(cli.SignalHostCapabilityAbort))
	})
	t.Run("reference-origin", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, p0.Origin(origin))
	})
	t.Run("inspection-origin", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, p0.Origin(origin))
	})
}
