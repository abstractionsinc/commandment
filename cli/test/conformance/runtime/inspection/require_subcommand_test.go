package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRequireSubcommandProjectsToInspection(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			cmd := cli.Command[struct{}]{
				Name:              "config",
				RequireSubcommand: true,
				Declare: func(cb *cli.CommandBuilder[struct{}]) {
					get := cli.Command[struct{}]{
						Name: "get",
					}
					cb.Subcommands.Command(get)
				},
			}
			root.Subcommands.Command(cmd)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"config"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	selected := inspection.Commands[inspection.Selection.Command.Selected]
	if !selected.RequiresSubcommand {
		t.Fatalf("Inspection selected command = %#v", selected)
	}
}
