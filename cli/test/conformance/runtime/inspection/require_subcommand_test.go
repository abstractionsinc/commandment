package conformance

import (
	"context"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRequireSubcommandProjectsToInspection(t *testing.T) {
	t.Parallel()

	childRuns := 0
	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			cmd := cli.Command[struct{}]{
				Name:              "config",
				RequireSubcommand: true,
				Declare: func(cb *cli.CommandBuilder[struct{}]) {
					get := cli.Command[struct{}]{
						Name: "get",
						Run:  func(context.Context, *struct{}) error { childRuns++; return nil },
					}
					cb.Subcommands.Command(get)
				},
			}
			root.Subcommands.Command(cmd)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	reference, err := app.Reference(cli.ReferenceOptions{})
	if err != nil {
		t.Fatalf("Reference: %v", err)
	}
	if !schema.Commands[schema.Root].RequiresSubcommand || !reference.Commands[reference.Root].RequiresSubcommand {
		t.Fatal("root required-child lost in static artifacts")
	}
	request := cli.InspectionRequest{
		Args: []string{"config"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	selectedID := inspection.Selection.Command.Selected
	selected := inspection.Commands[selectedID]
	if !selected.RequiresSubcommand || !schema.Commands[selectedID].RequiresSubcommand || !reference.Commands[selectedID].RequiresSubcommand {
		t.Fatalf("required-child for selected command: Inspect=%#v Schema=%#v Reference=%#v", selected, schema.Commands[selectedID], reference.Commands[selectedID])
	}
	runRequest := cli.RunRequest{Args: []string{"config"}, Stdout: io.Discard}
	err = app.Run(t.Context(), runRequest)
	if err == nil || childRuns != 0 {
		t.Fatalf("Run(config): err=%v child runs=%d, want required-child failure and no execution", err, childRuns)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"config", "get"}, Stdout: io.Discard}); err != nil || childRuns != 1 {
		t.Fatalf("Run(config get) err=%v child runs=%d, want one execution", err, childRuns)
	}
}
