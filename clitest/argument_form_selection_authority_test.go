package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A real accepted literal argument form is positively selected in the public
// Inspection. The aggregate ArgumentFormSelection outcome is not sufficient:
// the form's own Outcome and its identity as the selected form are separately
// observable and must be proved.
func TestLiteralArgumentFormSelectionIsDefinite(t *testing.T) {
	t.Parallel()

	type config struct{}
	definition := cli.Definition[config]{
		Name: "literal-selection",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("fixed")
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	form := root.ArgumentFormAt(0)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"fixed"},
	}
	proof := clitest.Inspect(ctx, app, request)

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionSelected),
		root.MatchingArgumentFormsExactly(form),
		form.Outcome(cli.ArgumentFormOutcomeSelected),
		form.Selected(),
	}
	proof.Require(t, inspectionExpectations...)
}
