package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A copy of a domain blueprint is one semantic declaration. Calling Domain
// twice with the *same callback* creates two independent declarations.
// Equal outputs are intentionally not evidence of shared identity.
func TestDynamicDomainCopiedBlueprintVersusEqualOutputFactories(t *testing.T) {
	t.Parallel()
	type config struct{ First, Copy, Independent, Cold string }
	calls := 0
	coldCalls := 0
	provide := func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error { //nolint:unparam // Shared blueprint fixture must succeed; the provider contract requires an error result.
		calls++
		b.Value("same", "value")
		return nil
	}
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Run:             func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			shared := root.Values.Domain(provide)
			copied := shared
			independent := root.Values.Domain(provide)
			cold := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
				coldCalls++
				b.Value("cold", "unused")
				return nil
			})
			root.Flags.Value(&root.Config.First, shared).Long("first")
			root.Flags.Value(&root.Config.Copy, copied).Long("copy")
			root.Flags.Value(&root.Config.Independent, independent).Long("independent")
			root.Flags.Value(&root.Config.Cold, cold).Long("cold")
		},
	}
	app := clitest.Compile(t, definition)
	_ = app.Schema()
	if calls != 0 || coldCalls != 0 {
		t.Fatalf("static Schema executed dynamic factories: demanded=%d cold=%d", calls, coldCalls)
	}

	request := cli.InspectionRequest{Args: []string{
		"--first", "same", "--copy", "same", "--independent", "same",
	}}
	for operation := 1; operation <= 2; operation++ {
		inspection, err := app.Inspect(t.Context(), request)
		if err != nil {
			t.Fatalf("Inspect operation %d: %v", operation, err)
		}
		if calls != operation*2 || coldCalls != 0 {
			t.Fatalf("operation %d: demanded factory calls=%d (want %d), cold=%d", operation, calls, operation*2, coldCalls)
		}
		if len(inspection.ValueDomains) != 3 {
			t.Fatalf("operation %d: domain declarations=%d, want two demanded identities plus cold", operation, len(inspection.ValueDomains))
		}
		flags := map[string]cli.ValueID{}
		for _, flag := range inspection.Flags {
			for _, spelling := range flag.Spellings {
				flags[inspection.FlagSpellings[spelling].Spelling.Text] = flag.Destination
			}
		}
		first, copied, independent, cold := flags["--first"], flags["--copy"], flags["--independent"], flags["--cold"]
		if first == 0 || copied == 0 || independent == 0 || cold == 0 {
			t.Fatalf("operation %d: missing flags: %#v", operation, flags)
		}
		sharedSeen, independentSeen, coldSeen := false, false, false
		for _, domain := range inspection.ValueDomains {
			if !domain.InvocationScoped {
				t.Fatalf("operation %d: non-dynamic domain %#v", operation, domain)
			}
			if domain.Outcome == cli.ValueDomainOutcomeNotNeeded {
				coldSeen = len(domain.Uses) == 1 && domain.Uses[0].Destination == cold && len(domain.Entries) == 0
				continue
			}
			if domain.Outcome != cli.ValueDomainOutcomeReady || len(domain.Entries) != 1 {
				t.Fatalf("operation %d: unexpected demanded domain %#v", operation, domain)
			}
			switch len(domain.Uses) {
			case 2:
				sharedSeen = domain.Uses[0].Destination == first && domain.Uses[1].Destination == copied ||
					domain.Uses[0].Destination == copied && domain.Uses[1].Destination == first
			case 1:
				independentSeen = domain.Uses[0].Destination == independent
			}
			for _, use := range domain.Uses {
				if use.Destination == cold {
					t.Fatal("undemanded domain joined a demanded blueprint")
				}
			}
		}
		if !sharedSeen || !independentSeen || !coldSeen {
			t.Fatalf("operation %d: blueprint-use identity not preserved: %#v", operation, inspection.ValueDomains)
		}
	}
}

// Domain dependencies authorize a finalized State observation for exactly the
// listed destination. They do not authorize another local destination or make
// an undeclared value visible through Get.
func TestDynamicDomainCallbackStateIsFinalizedAndMembershipBound(t *testing.T) {
	t.Parallel()
	type config struct{ Region, Other, Mode string }
	expected := []string{"first", "second"}
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			region := root.Values.String(&root.Config.Region)
			other := root.Values.String(&root.Config.Other)
			root.Flags.ValueFor(region).Long("region")
			root.Flags.ValueFor(other).Long("other")
			domain := root.Values.Domain(func(_ context.Context, _ *config, dependencies cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				calls++
				if calls > len(expected) {
					t.Errorf("unexpected domain demand %d", calls)
					return nil
				}
				want := expected[calls-1]
				state, ok := dependencies.State(region)
				if !ok || state.State() != cli.ResolutionStateResolved {
					t.Errorf("demand %d: declared dependency State = %#v ok=%v", calls, state, ok)
				} else {
					assertResolvedDependencyState(t, calls, want, state)
				}
				if state, ok := dependencies.State(other); ok || state.State() != cli.ResolutionStateUnknown {
					t.Errorf("demand %d: undeclared local dependency gained State", calls)
				}
				if _, ok := dependencies.Get(other); ok {
					t.Errorf("demand %d: undeclared local dependency gained Get", calls)
				}
				builder.Value("kind", "canonical")
				return nil
			}, region)
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	for _, region := range []string{"first", "second"} {
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{
			"--region", region, "--other", "decoy", "--mode", "kind",
		}}).Require(t, clitest.InspectionReady(), clitest.DiagnosticsExactly())
	}
	if calls != 2 {
		t.Fatalf("domain State callback count=%d, want one per demanded operation", calls)
	}
}

// assertResolvedDependencyState verifies the finalized State observation for one
// declared domain dependency.
func assertResolvedDependencyState(t *testing.T, call int, want string, state cli.ValueState) {
	t.Helper()
	candidates := state.Candidates()
	if len(candidates) != 1 {
		t.Errorf("demand %d: declared candidates = %#v", call, candidates)
	} else {
		candidate := candidates[0]
		if candidate.ProducerKind() != cli.ValueProducerKindFlag ||
			candidate.Tier() != cli.ResolutionTierExplicit ||
			candidate.Disposition() != cli.ValueCandidateDispositionEffective {
			t.Errorf("demand %d: candidate producer = %v/%v/%v", call,
				candidate.ProducerKind(), candidate.Tier(), candidate.Disposition())
		}
		if input, visible := candidate.Input(); !visible || input != want {
			t.Errorf("demand %d: candidate input = (%q,%v), want %q", call, input, visible, want)
		}
		if len(candidate.Origins()) == 0 {
			t.Errorf("demand %d: candidate lost provenance origins", call)
		}
	}
	if representation, represented := state.Representation(); !represented ||
		representation.Redacted || representation.Kind != cli.ValueRepresentationText ||
		representation.Text != want {
		t.Errorf("demand %d: representation = %#v, want text %q", call, representation, want)
	}
	contributors := state.Contributors()
	if len(contributors) != 1 || contributors[0].ProducerKind() != cli.ValueProducerKindFlag {
		t.Errorf("demand %d: contributors = %#v", call, contributors)
	}
	contributed := false
	for _, producer := range state.Producers() {
		contributed = contributed || producer.Kind == cli.ValueProducerKindFlag &&
			producer.Tier == cli.ResolutionTierExplicit &&
			producer.Outcome == cli.ValueProducerOutcomeContributed
	}
	if !contributed {
		t.Errorf("demand %d: producer history lacks contributing explicit flag: %#v", call, state.Producers())
	}
}
