package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRuleCommandSelectedScopesRuleToOwningSelectedCommand(t *testing.T) {
	t.Parallel()

	type config = struct{ File string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			configCommand := cli.Command[config]{
				Name: "config",
				Run:  func(context.Context, *config) error { return nil },
				Declare: func(command *cli.CommandBuilder[config]) {
					file := command.Values.String(&command.Config.File)
					command.Flags.ValueFor(file).Long("file")
					command.Rule.When(command.Rule.CommandSelected()).Require(file)
					get := cli.Command[struct{}]{
						Name: "get",
						Run:  func(context.Context, *struct{}) error { return nil },
					}
					command.Subcommands.Command(get)
				},
			}
			root.Subcommands.Command(configCommand)
		},
	}
	app := clitest.Compile(t, definition)
	directRequest := cli.RunRequest{
		Args: []string{"config"},
	}
	if err := app.Run(t.Context(), directRequest); err == nil {
		t.Fatal("Run(config) error = nil, want selected-command Rule violation")
	}
	fileRequest := cli.RunRequest{
		Args: []string{"config", "--file", "x"},
	}
	if err := app.Run(t.Context(), fileRequest); err != nil {
		t.Fatalf("Run(config --file) error = %v", err)
	}
	childRequest := cli.RunRequest{
		Args: []string{"config", "get"},
	}
	if err := app.Run(t.Context(), childRequest); err != nil {
		t.Fatalf("Run(config get) error = %v", err)
	}

	schema := app.Schema()
	var activation *cli.ConditionExpression
	for _, command := range schema.Commands {
		if command.Name == "config" && len(command.Rules) == 1 {
			activation = command.Rules[0].Activation
			break
		}
	}
	if activation == nil || activation.Kind != cli.ConditionExpressionCommandSelected {
		t.Fatalf("config Rule activation = %#v, want CommandSelected", activation)
	}
}

func TestRuleCommandSelectedComposesWithoutChangingAncestorRuleSemantics(t *testing.T) {
	t.Parallel()

	type config = struct {
		Gate string
		File string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Flags.ValueFor(gate).Long("gate")
			file := root.Values.String(&root.Config.File)
			root.Flags.ValueFor(file).Long("file")
			condition := root.Rule.Any(
				root.Rule.CommandSelected(),
				root.When.Equal(gate, "compat"),
			)
			root.Rule.When(condition).Require(file)
			get := cli.Command[struct{}]{
				Name: "get",
				Run:  func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(get)
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err == nil {
		t.Fatal("direct selection error = nil, want Rule violation")
	}
	childRequest := cli.RunRequest{
		Args: []string{"get"},
	}
	if err := app.Run(t.Context(), childRequest); err != nil {
		t.Fatalf("descendant without compat error = %v", err)
	}
	compatRequest := cli.RunRequest{
		Args: []string{"--gate", "compat", "get"},
	}
	if err := app.Run(t.Context(), compatRequest); err == nil {
		t.Fatal("ancestor compat Rule error = nil, want Rule violation")
	}
}
