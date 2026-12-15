package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderRuleMayApplyOnlyWhenOwningCommandIsSelected(t *testing.T) {
	t.Parallel()

	type config = struct{ File string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				cmd := cli.Command[config]{
					Name: "dynamic",
					Declare: func(cb *cli.CommandBuilder[config]) {
						file := cb.Values.String(&cb.Config.File)
						cb.Flags.ValueFor(file).Long("file")
						cb.Rule.When(cb.Rule.CommandSelected()).Require(file)
						child := cli.Command[struct{}]{
							Name: "show",
							Run:  func(context.Context, *struct{}) error { return nil },
						}
						cb.Subcommands.Command(child)
					},
					Run: func(context.Context, *config) error { return nil },
				}
				batch.Command(cmd)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	directRequest := cli.RunRequest{
		Args: []string{"dynamic"},
	}
	directErr := app.Run(t.Context(), directRequest)
	if directErr == nil {
		t.Fatal("Run(dynamic) error = nil, want selected-command Rule violation")
	}
	clitest.Diagnostics(directErr).Require(t,
		clitest.Diagnostic(cli.DiagnosticRuleViolation).Present(),
	)
	childRequest := cli.RunRequest{
		Args: []string{"dynamic", "show"},
	}
	if err := app.Run(t.Context(), childRequest); err != nil {
		t.Fatalf("Run(dynamic show) inherited selected-command Rule error = %v", err)
	}
}
