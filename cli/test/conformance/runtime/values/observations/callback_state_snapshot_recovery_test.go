package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCallbackValueStateSnapshotKeepsSensitiveHistoryDetachedAcrossOperations(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Path, Mode string }
	var retainedSecrets, retainedModes []cli.ValueState
	modes := []string{"first-mode", "second-mode"}
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				calls++
				if calls > len(modes) {
					t.Errorf("unexpected completion callback %d", calls)
					return cli.CompletionContribution{}, nil
				}
				wantMode := modes[calls-1]
				state, ok := request.Dependencies.State(secret)
				if !ok || state.State() != cli.ResolutionStateResolved || !state.Sensitive() {
					t.Errorf("operation %d: sensitive State = %#v ok=%v", calls, state, ok)
					return cli.CompletionContribution{}, nil
				}
				candidates := state.Candidates()
				if len(candidates) != 1 || !candidates[0].Sensitive() || !candidates[0].InputRedacted() {
					t.Errorf("operation %d: candidate history = %#v", calls, candidates)
				}
				if len(candidates) == 1 {
					if value, visible := candidates[0].Input(); visible || value != "" {
						t.Errorf("operation %d: sensitive source input leaked (%q,%v)", calls, value, visible)
					}
				}
				if representation, ok := state.Representation(); ok && !representation.Redacted {
					t.Errorf("operation %d: sensitive representation = %#v", calls, representation)
				}
				retainedSecrets = append(retainedSecrets, state)

				// A second, non-secret history makes cross-operation aliasing
				// falsifiable by value, not only by private plaintext.
				modeState, modeOK := request.Dependencies.State(mode)
				if !modeOK || modeState.State() != cli.ResolutionStateResolved || modeState.Sensitive() {
					t.Errorf("operation %d: mode State = %#v ok=%v", calls, modeState, modeOK)
				} else {
					modeCandidates := modeState.Candidates()
					if len(modeCandidates) != 1 {
						t.Errorf("operation %d: mode candidates = %#v", calls, modeCandidates)
					} else if input, visible := modeCandidates[0].Input(); !visible || input != wantMode {
						t.Errorf("operation %d: mode input = (%q,%v), want %q", calls, input, visible, wantMode)
					}
					if representation, represented := modeState.Representation(); !represented ||
						representation.Redacted || representation.Kind != cli.ValueRepresentationText ||
						representation.Text != wantMode {
						t.Errorf("operation %d: mode representation = %#v, want text %q", calls, representation, wantMode)
					}
				}
				retainedModes = append(retainedModes, modeState)

				producers := state.Producers()
				if len(producers) == 0 || producers[0].Kind != cli.ValueProducerKindFlag {
					t.Errorf("operation %d: producer history = %#v", calls, producers)
				} else {
					producers[0].Kind = cli.ValueProducerKindDerived
					if len(producers[0].Origins) > 0 {
						producers[0].Origins[0] = cli.InputOriginID{}
					}
				}
				if len(candidates) > 0 {
					candidates[0] = cli.ValueCandidate{}
				}
				fresh := state.Candidates()
				if len(fresh) != 1 || fresh[0].ProducerKind() != cli.ValueProducerKindFlag ||
					len(state.Producers()) == 0 || state.Producers()[0].Kind != cli.ValueProducerKindFlag {
					t.Errorf("operation %d: mutated exported slices aliased retained state", calls)
				}
				return cli.CompletionContribution{}, nil
			}).From(secret, mode).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	for _, invocation := range []struct{ secret, mode string }{
		{secret: "private-first", mode: modes[0]},
		{secret: "private-second", mode: modes[1]},
	} {
		clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args:   []string{"--secret", invocation.secret, "--mode", invocation.mode, "--path", ""},
			Cursor: cli.CompletionCursor{Argument: 5},
		}).Require(t, clitest.DiagnosticsExactly())
	}
	if calls != 2 || len(retainedSecrets) != 2 || len(retainedModes) != 2 {
		t.Fatalf("completed operation count=%d retained secret/mode states=%d/%d, want 2 each", calls, len(retainedSecrets), len(retainedModes))
	}
	for index, state := range retainedSecrets {
		candidates := state.Candidates()
		if !state.Sensitive() || len(candidates) != 1 || candidates[0].ProducerKind() != cli.ValueProducerKindFlag ||
			!candidates[0].InputRedacted() {
			t.Fatalf("retained secret state %d was mutated or unredacted: state=%#v candidates=%#v", index, state, candidates)
		}
	}
	firstMode := retainedModes[0]
	if firstMode.Sensitive() {
		t.Fatalf("retained mode state 0 unexpectedly sensitive")
	}
	if candidates := firstMode.Candidates(); len(candidates) != 1 {
		t.Fatalf("retained mode candidates = %#v", candidates)
	} else if input, visible := candidates[0].Input(); !visible || input != modes[0] {
		t.Fatalf("retained first mode history changed after second operation: input=(%q,%v), want %q", input, visible, modes[0])
	}
	if representation, ok := firstMode.Representation(); !ok || representation.Redacted ||
		representation.Kind != cli.ValueRepresentationText || representation.Text != modes[0] {
		t.Fatalf("retained first mode representation changed after second operation: %#v", representation)
	}
}
