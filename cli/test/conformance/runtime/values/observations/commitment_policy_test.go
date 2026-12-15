package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestStrictTiersDoNotDemandUnnecessaryProducer(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	calls := 0
	cause := errors.New("unnecessary evaluation")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			value := b.Values.String(&b.Config.Value)
			b.Flags.ValueFor(value).Long("value")
			b.Values.Default(value, "static")
			b.Values.ComputedDefault(value, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
				calls++
				return "", cause
			}))
			b.Values.ResolveWith(value, cli.Value.RejectMultipleTiers())
		},
	}
	app := clitest.Compile(t, definition)
	result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--value", "explicit"}})
	if err == nil || errors.Is(err, cause) || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	schema := app.Schema()
	id := schema.Commands[schema.Root].Values[0]
	value := result.Values[id]
	if len(value.Candidates) != 2 || len(value.Contributors) != 0 {
		t.Fatalf("incorrect conflict history: %+v", value)
	}
	for _, ref := range value.Candidates {
		candidate := result.ValueCandidates[ref]
		if candidate.Disposition != cli.ValueCandidateDispositionConflicting || len(candidate.ConflictsWith) != 1 {
			t.Fatalf("incorrect conflict: %+v", candidate)
		}
	}
}

func TestSequenceFailureHasNoEffectivePrefix(t *testing.T) {
	t.Parallel()
	type config struct{ Values []int }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			value := b.Values.Sequence(&b.Config.Values, cli.Value.Int())
			b.Flags.Sequence(value).Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--value", "1", "--value", "bad"}})
	if err == nil {
		t.Fatal("missing invalid value failure")
	}
	schema := app.Schema()
	id := schema.Commands[schema.Root].Values[0]
	value := result.Values[id]
	if len(value.Candidates) != 2 || len(value.Contributors) != 0 {
		t.Fatalf("incorrect failure history: %+v", value)
	}
	first := result.ValueCandidates[value.Candidates[0]]
	second := result.ValueCandidates[value.Candidates[1]]
	if first.Disposition != cli.ValueCandidateDispositionUnresolved || second.Disposition != cli.ValueCandidateDispositionRejected {
		t.Fatalf("dispositions=%v,%v", first.Disposition, second.Disposition)
	}
}
