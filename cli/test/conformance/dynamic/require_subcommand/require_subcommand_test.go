package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderCommandMayRequireSubcommand(t *testing.T) {
	t.Parallel()

	childRuns := 0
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
							Run:  func(context.Context, *struct{}) error { childRuns++; return nil },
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
	if childRuns != 0 {
		t.Fatalf("child handler runs after required-subcommand failure = %d, want 0", childRuns)
	}
	childRequest := cli.RunRequest{
		Args: []string{"dynamic", "run"},
	}
	if err := app.Run(t.Context(), childRequest); err != nil {
		t.Fatalf("Run(dynamic run) error = %v", err)
	}
	if childRuns != 1 {
		t.Fatalf("child handler runs after explicit child = %d, want 1", childRuns)
	}
}

func TestProviderRequireSubcommandRejectsRunContradiction(t *testing.T) {
	t.Parallel()
	type config = struct{}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name:              "bad",
					RequireSubcommand: true,
					Run:               func(context.Context, *config) error { return nil },
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
	)
}
