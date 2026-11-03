package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderCommandMayRequireSubcommand(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				cmd := cli.Command[struct{}]{
					Name:              "dynamic",
					RequireSubcommand: true,
					Declare: func(cb *cli.CommandBuilder[struct{}]) {
						child := cli.Command[struct{}]{
							Name: "run",
							Run:  func(context.Context, *struct{}) error { return nil },
						}
						cb.Subcommands.Command(child)
					},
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
	err := app.Run(t.Context(), directRequest)
	if err == nil {
		t.Fatal("Run(dynamic) error = nil, want subcommand-required failure")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	childRequest := cli.RunRequest{
		Args: []string{"dynamic", "run"},
	}
	if err := app.Run(t.Context(), childRequest); err != nil {
		t.Fatalf("Run(dynamic run) error = %v", err)
	}
}
