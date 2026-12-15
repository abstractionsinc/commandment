package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// checkStagedAliasState asserts the resolved candidate and representation of an
// operation-bound staged destination. It is extracted from the Rule callback to
// keep the callback's control flow shallow.
func checkStagedAliasState(t *testing.T, operation int, state cli.ValueState, ok bool, currentValue string) {
	t.Helper()
	if !ok || state.State() != cli.ResolutionStateResolved {
		t.Errorf("operation %d: bound staged State = %#v ok=%v", operation, state, ok)
		return
	}
	candidates := state.Candidates()
	if len(candidates) != 1 {
		t.Errorf("operation %d: bound staged candidates = %#v", operation, candidates)
		return
	}
	candidate := candidates[0]
	if candidate.ProducerKind() != cli.ValueProducerKindFlag ||
		candidate.Tier() != cli.ResolutionTierExplicit ||
		candidate.Disposition() != cli.ValueCandidateDispositionEffective {
		t.Errorf("operation %d: staged candidate producer = %v/%v/%v", operation,
			candidate.ProducerKind(), candidate.Tier(), candidate.Disposition())
	}
	if input, visible := candidate.Input(); !visible || input != currentValue {
		t.Errorf("operation %d: staged candidate input = (%q,%v), want %q", operation, input, visible, currentValue)
	}
	if representation, represented := state.Representation(); !represented ||
		representation.Redacted || representation.Kind != cli.ValueRepresentationText ||
		representation.Text != currentValue {
		t.Errorf("operation %d: staged representation = %#v, want text %q", operation, representation, currentValue)
	}
}

// Provider-created destination handles are operation-bound. A Rule may inspect
// its own explicitly authorized staged destination but may not use a previous
// operation's structurally equivalent handle or an unlisted same-operation
// destination to observe finalized State.
func TestProviderStagedDestinationStateRequiresExactOperationAndCallbackMembership(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct{ Own, Other string }
	var prior cli.Destination[childConfig, string]
	currentValue := ""
	providerCalls, ruleCalls := 0, 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				providerCalls++
				stale := prior
				batch.Command(cli.Command[childConfig]{
					Name: "child",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						own := child.Values.String(&child.Config.Own)
						other := child.Values.String(&child.Config.Other)
						child.Flags.ValueFor(own).Long("own")
						child.Flags.ValueFor(other).Long("other")
						child.Rule.Check("member", func(_ context.Context, _ *childConfig, deps cli.Dependencies) (bool, error) {
							ruleCalls++
							state, ok := deps.State(own)
							checkStagedAliasState(t, providerCalls, state, ok, currentValue)
							if state, ok := deps.State(other); ok || state.State() != cli.ResolutionStateUnknown {
								t.Errorf("operation %d: unlisted local destination gained State", providerCalls)
							}
							if providerCalls > 1 {
								if state, ok := deps.State(stale); ok || state.State() != cli.ResolutionStateUnknown {
									t.Errorf("operation %d: prior operation's staged alias gained State", providerCalls)
								}
							}
							return true, nil
						}).Subject(own)
						prior = own
					},
					Run: func(context.Context, *childConfig) error { return nil },
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	for operation, value := range []string{"first", "second"} {
		currentValue = value
		request := cli.InspectionRequest{
			Args: []string{"child", "--own", value, "--other", "decoy"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(t,
			clitest.InspectionReady(), clitest.DiagnosticsExactly(),
			clitest.RootCommand().Command("child").Rule("member").Outcome(cli.EvaluationOutcomeSatisfied),
		)
		if providerCalls != operation+1 || ruleCalls != operation+1 {
			t.Fatalf("operation %d: provider calls=%d rule calls=%d, want %d each", operation, providerCalls, ruleCalls, operation+1)
		}
	}
}
