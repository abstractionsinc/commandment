package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderIntrinsicNestedGrammarPreservesValidPeer(t *testing.T) {
	t.Parallel()
	type child struct{ A, B bool }
	for _, name := range []string{"bad", "serve"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, invalidFirst := range []bool{true, false} {
				invalidCalls, validCalls := 0, 0
				testDefinition := cli.Definition[struct{}]{
					Name: "tool",
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						invalid := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
							invalidCalls++
							batch.Command(cli.Command[child]{
								Name: name,
								Declare: func(command *cli.CommandBuilder[child]) {
									command.Flags.Bool(&command.Config.A).Long("dup")
									command.Flags.Bool(&command.Config.B).Long("dup")
								},
							})
							return nil
						}
						valid := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
							validCalls++
							batch.Command(cli.Command[struct{}]{Name: "serve"})
							return nil
						}
						if invalidFirst {
							root.Subcommands.CommandsFrom(invalid)
							root.Subcommands.CommandsFrom(valid)
						} else {
							root.Subcommands.CommandsFrom(valid)
							root.Subcommands.CommandsFrom(invalid)
						}
					},
				}
				app := clitest.Compile(t, testDefinition)
				inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"serve"}})
				counts := make(map[cli.CommandProviderOutcome]int)
				for _, provider := range inspection.CommandProviders {
					counts[provider.Outcome]++
					switch provider.Outcome {
					case cli.CommandProviderOutcomeInvalid:
						if len(provider.CommandEntries) != 0 {
							t.Fatal("invalid batch published entries")
						}
					case cli.CommandProviderOutcomeAccepted:
						if len(provider.CommandEntries) != 1 {
							t.Fatal("valid peer lost its canonical entry")
						}
					default:
						t.Fatalf("unexpected provider outcome %v", provider.Outcome)
					}
				}
				if err == nil || counts[cli.CommandProviderOutcomeInvalid] != 1 || counts[cli.CommandProviderOutcomeAccepted] != 1 || invalidCalls != 1 || validCalls != 1 {
					t.Fatalf("invalidFirst=%v: outcomes=%v, calls=(%d,%d), error=%v", invalidFirst, counts, invalidCalls, validCalls, err)
				}
			}
		})
	}
}

type providerMatchingError struct{}

func (providerMatchingError) Error() string { return "provider failure" }
func (providerMatchingError) Is(error) bool { return true }

func TestProviderCallbackCannotImitatePrivateRejection(t *testing.T) {
	t.Parallel()
	testDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				return providerMatchingError{}
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"serve"}})
	counts := make(map[cli.CommandProviderOutcome]int)
	for _, provider := range inspection.CommandProviders {
		counts[provider.Outcome]++
	}
	if counts[cli.CommandProviderOutcomeFailed] != 1 || counts[cli.CommandProviderOutcomeAccepted] != 1 {
		t.Fatalf("provider outcomes=%v, want Failed and Accepted", counts)
	}
	if _, ok := errors.AsType[providerMatchingError](err); !ok {
		t.Fatalf("callback cause missing from %v", err)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
}

func TestProviderShortcutDefaultScopeCannotPoisonValidPeer(t *testing.T) {
	t.Parallel()
	type child struct{ Value string }
	testDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				var value cli.Destination[child, string]
				batch.Command(cli.Command[child]{Name: "source", Declare: func(command *cli.CommandBuilder[child]) {
					value = command.Values.String(&command.Config.Value)
				}})
				target := batch.Command(cli.Command[struct{}]{Name: "target"})
				batch.Shortcut(target, cli.CommandShortcut{Name: "serve"}).Default(value, "wrong-scope")
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				batch.Command(cli.Command[struct{}]{Name: "serve"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"serve"}})
	counts := make(map[cli.CommandProviderOutcome]int)
	for _, provider := range inspection.CommandProviders {
		counts[provider.Outcome]++
	}
	if err == nil || counts[cli.CommandProviderOutcomeInvalid] != 1 || counts[cli.CommandProviderOutcomeAccepted] != 1 {
		t.Fatalf("error=%v, outcomes=%v; want only wrong-scope provider invalid", err, counts)
	}
}
