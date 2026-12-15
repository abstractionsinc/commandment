package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Access.ValueState is a typed, finalized state producer; counting candidates
// without classifying their kind, precedence, and disposition misses incorrect
// producer histories that still happen to resolve the same Go string.
func TestAccessValueStateProducerCandidatePrecedenceAndConfigDetachment(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode  string
		State cli.OptionalValue[cli.ValueState]
	}
	var seen []cli.ValueState
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.Default(mode, "fallback")
			root.Flags.ValueFor(mode).Long("mode")
			root.Access.ValueState(mode, &root.Config.State)
		},
		Run: func(_ context.Context, cfg *config) error {
			if !cfg.State.Present || cfg.State.Value.State() != cli.ResolutionStateResolved {
				t.Errorf("execution state = %#v, want finalized resolved state", cfg.State)
			}
			seen = append(seen, cfg.State.Value)
			cfg.Mode = "application-mutated" // never feeds back into semantic observations
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	for _, args := range [][]string{{"--mode", "explicit"}, nil} {
		if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
			t.Fatalf("Run(%q): %v", args, err)
		}
	}
	if len(seen) != 2 {
		t.Fatalf("Run execution state count=%d, want two operation-local snapshots", len(seen))
	}
	for index, test := range []struct {
		wantText string
		wantKind cli.ValueProducerKind
		wantTier cli.ResolutionTier
	}{
		{"explicit", cli.ValueProducerKindFlag, cli.ResolutionTierExplicit},
		{"fallback", cli.ValueProducerKindStaticDefault, cli.ResolutionTierStaticDefault},
	} {
		state := seen[index]
		if representation, ok := state.Representation(); !ok || representation.Redacted || representation.Text != test.wantText {
			t.Fatalf("operation %d: detached state representation=(%#v,%v), want %q", index, representation, ok, test.wantText)
		}
		contributors := state.Contributors()
		if len(contributors) != 1 || contributors[0].ProducerKind() != test.wantKind ||
			contributors[0].Tier() != test.wantTier ||
			contributors[0].Disposition() != cli.ValueCandidateDispositionEffective {
			t.Fatalf("operation %d: effective contributor %#v, want kind %v tier %v", index, contributors, test.wantKind, test.wantTier)
		}
		candidates := state.Candidates()
		if len(candidates) != 2-index { // explicit has two candidates; fallback has one
			t.Fatalf("operation %d: candidates=%d, want %d", index, len(candidates), 2-index)
		}
		kinds := make(map[cli.ValueProducerKind]cli.ValueCandidate, len(candidates))
		for _, candidate := range candidates {
			kinds[candidate.ProducerKind()] = candidate
		}
		if candidate, ok := kinds[test.wantKind]; !ok || candidate.Disposition() != cli.ValueCandidateDispositionEffective {
			t.Fatalf("operation %d: effective candidate kind %v missing: %#v", index, test.wantKind, candidates)
		}
		if index == 0 {
			fallback, ok := kinds[cli.ValueProducerKindStaticDefault]
			if !ok || fallback.Tier() != cli.ResolutionTierStaticDefault ||
				fallback.Disposition() != cli.ValueCandidateDispositionSuppressed {
				t.Fatalf("explicit input did not suppress static default: %#v", candidates)
			}
		}
		matched := false
		for _, producer := range state.Producers() {
			if producer.Kind == test.wantKind && producer.Tier == test.wantTier &&
				producer.Outcome == cli.ValueProducerOutcomeContributed {
				matched = true
			}
		}
		if !matched {
			t.Fatalf("operation %d: producer history lacks effective tier/kind/contribution: %#v", index, state.Producers())
		}
	}
	if got, _ := seen[0].Representation(); got.Text != "explicit" {
		t.Fatalf("first detached state was rewritten by later Run or application config mutation: %#v", got)
	}
}
