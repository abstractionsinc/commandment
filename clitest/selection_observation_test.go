package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompleteInspectionProvesUnselectedEntryAndActionEntry(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name:    "selection-negations",
		Release: cli.Release.SemVer("1.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "status",
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	root := clitest.RootCommand()
	unselectedEntry := root.Command("status").CanonicalEntry()
	unselectedActionEntry := root.ActionEntries(cli.InvocationActionHelp).Long("--help")
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.Command("status").NotSelected(),
		unselectedEntry.NotSelected(),
		unselectedActionEntry.NotSelected(),
	}
	inspection.Require(t, inspectionExpectations...)
}

func TestDiagnosticLimitPreservesPublishedSelection(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "truncated-selection",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("fixed")
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "leaf",
			}).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated premise: truncated (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("invalid truncated premise: truncated (check 2): observed.Truncated = false, want true")
	}
	if len(observed.Diagnostics) != 1 {
		t.Fatalf("invalid truncated premise: truncated (check 3): len(observed.Diagnostics) = %d, want %d", len(observed.Diagnostics), 1)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	for _, step := range observed.Selection.Command.Steps {
		if step.Entry == 999999 || step.Default == 999999 {
			t.Fatal("unexpected selection identity")
		}
	}
	proof.Require(t, failure, clitest.CommandEntryByID(999999).NotSelected(), clitest.CommandDefaultByID(999999).NotSelected())
}
