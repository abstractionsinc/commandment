package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestIncompleteChildNamespaceRetainsProviderFailure(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("serve command provider failed")
	build := func(failing bool) cli.Application {
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				command := cli.Command[config]{
					Name: "serve",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Subcommands.Command(cli.Command[config]{
							Name: "known",
						})
						provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
							if failing {
								return failure
							}
							return nil
						}
						child.Subcommands.CommandsFrom(provideCommands)
					},
				}
				root.Subcommands.Command(command)
			},
		}
		return clitest.Compile(t, definition)
	}
	ctx := t.Context()
	app := build(true)
	request := cli.InspectionRequest{
		Args: []string{"serve", "known"},
	}
	incomplete := clitest.Inspect(ctx, app, request)
	observed, err := incomplete.Inspection()
	if err == nil {
		t.Fatal("invalid incomplete premise: truncated (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("invalid incomplete premise: truncated (check 2): observed.Truncated = true, want false")
	}

	diagnostic := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	incomplete.Require(t, diagnostic)
}

func TestTruncatedInspectionRetainsExactOwnerCollections(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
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
	if len(observed.CommandOrder) == 0 {
		t.Fatal("invalid truncated premise: truncated (check 4): len(observed.CommandOrder) == 0 = true, want false")
	}
	if len(observed.Commands) == 0 {
		t.Fatal("invalid truncated premise: truncated (check 5): len(observed.Commands) == 0 = true, want false")
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	root := clitest.RootCommand()
	rootRecord := observed.Commands[observed.Selection.Command.Root]
	children := make([]clitest.CommandLocator, len(rootRecord.Children))
	for i, id := range rootRecord.Children {
		children[i] = clitest.CommandByID(id)
	}
	entries := make([]clitest.CommandEntryLocator, len(rootRecord.CommandEntries))
	for i, id := range rootRecord.CommandEntries {
		entries[i] = clitest.CommandEntryByID(id)
	}
	flags := make([]clitest.FlagLocator, len(rootRecord.Flags))
	for i, id := range rootRecord.Flags {
		flags[i] = clitest.FlagByID(id)
	}
	values := make([]clitest.ValueLocator, len(rootRecord.Values))
	for i, id := range rootRecord.Values {
		values[i] = clitest.ValueByID(id)
	}
	var helpEntries []clitest.ActionEntryLocator
	for _, id := range rootRecord.ActionEntries {
		if observed.ActionEntries[id].Action == cli.InvocationActionHelp {
			helpEntries = append(helpEntries, clitest.ActionEntryByID(id))
		}
	}
	// The command namespace and all owner-local collections are effective and
	// retained even though unrelated diagnostic discovery is truncated.
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		root.ChildrenExactly(children...),
		root.EntriesExactly(entries...),
		root.ActionEntries(cli.InvocationActionHelp).Exactly(helpEntries...),
		root.FlagsExactly(flags...),
		root.FactsExactly(),
		root.ValuesExactly(values...),
		root.ArgumentFormsExactly(),
		root.RulesExactly(),
		root.ConditionsExactly(),
		root.AdvisoriesExactly(),
		root.NoticeSuppressionsExactly(),
		root.SignalPoliciesExactly(),
	}
	proof.Require(t, inspectionExpectations...)
	// The catalog is static and the two ordered commands are retained.
	if len(observed.CommandOrder) != 2 || observed.CommandOrder[0] != rootRecord.ID {
		t.Fatal("invalid static command order premise")
	}
	for _, command := range observed.Commands {
		if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("static command namespace is incomplete")
		}
	}
	proof.Require(t, failure, clitest.CommandsExactly(root, clitest.CommandByID(observed.CommandOrder[1])))
}
