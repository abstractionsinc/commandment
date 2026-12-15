package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSuppliedFactSuppressesUnavailableResolverDependency(t *testing.T) {
	t.Parallel()
	type config struct {
		Source string
		Fact   string
	}
	for _, supplied := range []bool{false, true} {
		name := "unsupplied"
		if supplied {
			name = "supplied"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var fact cli.Destination[config, string]
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(b *cli.CommandBuilder[config]) {
					source := b.Values.String(&b.Config.Source)
					b.Flags.ValueFor(source).Long("source")
					fact = b.Facts.Resolve(&b.Config.Fact, func(context.Context, *config, cli.Dependencies) (string, error) {
						calls++
						return "resolved", nil
					}).From(source).Destination()
				},
			}
			app := clitest.Compile(t, definition)
			req := cli.InspectionRequest{}
			if supplied {
				req.Facts = []cli.FactProvider{cli.FactsFor[config](func(_ context.Context, s *cli.FactSupply[config]) error {
					s.Set(fact, "supplied")
					return nil
				})}
			}
			result, err := app.Inspect(t.Context(), req)
			schema := app.Schema()
			value := result.Values[schema.Commands[schema.Root].Facts[0]]
			if calls != 0 {
				t.Fatalf("resolver calls=%d", calls)
			}
			if supplied {
				if err != nil || len(value.Contributors) != 1 || len(value.Candidates) != 1 || len(value.Producers) != 2 {
					t.Fatalf("supplied fact blocked or fabricated history: err=%v value=%+v", err, value)
				}
				if value.Producers[1].Outcome != cli.ValueProducerOutcomeSkipped || len(value.Producers[1].Dependencies) != 1 || len(value.Producers[1].BlockedBy) != 0 {
					t.Fatalf("incorrect skipped resolver observation: %+v", value.Producers[1])
				}
			} else if value.State != cli.ResolutionStateBlocked || len(value.Contributors) != 0 || len(value.Producers) != 1 || value.Producers[0].Outcome != cli.ValueProducerOutcomeBlocked {
				t.Fatalf("unsupplied dependency control: err=%v value=%+v", err, value)
			}
		})
	}
}

func TestSuppliedFactEnablesProviderWithoutResolverPrerequisite(t *testing.T) {
	t.Parallel()
	type config struct {
		Source string
		Fact   string
	}
	var fact cli.Destination[config, string]
	resolverCalls, providerCalls, handlerCalls := 0, 0, 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			source := b.Values.String(&b.Config.Source)
			b.Flags.ValueFor(source).Long("source")
			fact = b.Facts.Resolve(&b.Config.Fact, func(context.Context, *config, cli.Dependencies) (string, error) {
				resolverCalls++
				return "resolved", nil
			}).From(source).Destination()
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				value, ok := batch.Dependencies.Get(fact)
				if !ok || value != "supplied" {
					t.Errorf("provider saw %q %t", value, ok)
				}
				batch.Command(cli.Command[struct{}]{
					Name: "child",
					Run:  func(context.Context, *struct{}) error { handlerCalls++; return nil },
				})
				return nil
			}, fact)
		},
	}
	app := clitest.Compile(t, definition)
	facts := []cli.FactProvider{cli.FactsFor[config](func(_ context.Context, s *cli.FactSupply[config]) error {
		s.Set(fact, "supplied")
		return nil
	})}
	request := cli.RunRequest{Args: []string{"child"}, Facts: facts}
	err := app.Run(t.Context(), request)
	if err != nil || resolverCalls != 0 || providerCalls != 1 || handlerCalls != 1 {
		t.Fatalf("err=%v resolver=%d provider=%d handler=%d", err, resolverCalls, providerCalls, handlerCalls)
	}
}
