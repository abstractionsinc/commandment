package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A complete Completion records default selection as a real step. Selection
// answers over that step must be definite: the recorded default is selected,
// and unrecorded default or command-entry identities are not selected.
func TestCompletionDefaultAndUnrecordedEntrySelection(t *testing.T) {
	t.Parallel()

	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "completion-default",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			}).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid completion premise: partial (check 1): err is non-nil, want nil")
	}
	if completion.Partial {
		t.Fatal("invalid completion premise: partial (check 2): completion.Partial = true, want false")
	}
	if completion.Truncated {
		t.Fatal("invalid completion premise: partial (check 3): completion.Truncated = true, want false")
	}

	if len(completion.Selection.Steps) != 1 {
		t.Fatalf("invalid completion default selection premise (check 1): len(completion.Selection.Steps) = %d, want %d", len(completion.Selection.Steps), 1)
	}
	if completion.Selection.Steps[0].Kind != cli.CommandSelectionStepDefault {
		t.Fatalf("invalid completion default selection premise (check 2): completion.Selection.Steps[0].Kind = %v, want %v", completion.Selection.Steps[0].Kind, cli.CommandSelectionStepDefault)
	}
	if completion.Selection.Steps[0].Default == 0 {
		t.Fatal("invalid completion default selection premise (check 3): completion.Selection.Steps[0].Default == 0 = true, want false")
	}
	if completion.Selection.Steps[0].Input != (cli.InputOriginID{}) {
		t.Fatal("invalid completion default selection premise (check 4): completion.Selection.Steps[0].Input != (cli.InputOriginID{}) = true, want false")
	}

	selected := clitest.CommandDefaultByID(completion.Selection.Steps[0].Default)
	unrecordedDefault := clitest.CommandDefaultByID(999999)
	unrecordedEntry := clitest.CommandEntryByID(999999)

	completionExpectations := []clitest.CompletionExpectation{
		selected.Selected(),
		clitest.SelectionStepsExactly(selected.SelectionStep().Selects(clitest.CommandByID(completion.Selection.Root), clitest.CommandByID(completion.Selection.Selected))),
		unrecordedDefault.NotSelected(),
		unrecordedEntry.NotSelected(),
	}
	proof.Require(t, completionExpectations...)
}
