package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func selectionAuthorityApplication(t *testing.T) cli.Application {
	t.Helper()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name:    "selection-authority",
		Release: cli.Release.SemVer("1.0.0"),
		Run:     run,
	}
	return clitest.Compile(t, definition)
}

func TestSelectionRetainsKnownActionAndTrigger(t *testing.T) {
	t.Parallel()
	app := selectionAuthorityApplication(t)
	ctx := t.Context()
	run := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	i, err := run.Inspection()
	if err != nil {
		t.Fatal("run selection premise (check 1): err is non-nil, want nil")
	}
	if i.Selection.Action.Selected != cli.InvocationActionRun {
		t.Fatal("run selection premise (check 2): i.Selection.Action.Selected != cli.InvocationActionRun = true, want false")
	}
	if i.Selection.Action.Entry != 0 {
		t.Fatal("run selection premise (check 3): i.Selection.Action.Entry != 0 = true, want false")
	}

	run.Require(t, clitest.InvocationAction(cli.InvocationActionRun).Selected())
	request := cli.InspectionRequest{
		Args: []string{"--help", "--version"},
	}
	conflict := clitest.Inspect(ctx, app, request)
	c, err := conflict.Inspection()
	if err == nil {
		t.Fatal("conflict premise (check 1): err is nil, want non-nil")
	}
	if c.Selection.Action.Selected != cli.InvocationActionUnknown {
		t.Fatal("conflict premise (check 2): c.Selection.Action.Selected != cli.InvocationActionUnknown = true, want false")
	}

	conflict.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticActionConflict)))
	laterRequest := cli.InspectionRequest{
		Args: []string{"--version", "unexpected"},
	}
	later := clitest.Inspect(ctx, app, laterRequest)
	l, err := later.Inspection()
	if err == nil {
		t.Fatal("later rejection premise (check 1): err is nil, want non-nil")
	}
	if l.Selection.Action.Selected != cli.InvocationActionVersion {
		t.Fatal("later rejection premise (check 2): l.Selection.Action.Selected != cli.InvocationActionVersion = true, want false")
	}
	if l.Selection.Action.Entry == 0 {
		t.Fatal("later rejection premise (check 3): l.Selection.Action.Entry == 0 = true, want false")
	}

	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		clitest.InvocationAction(cli.InvocationActionVersion).Selected(),
		clitest.InvocationAction(cli.InvocationActionVersion).Trigger(cli.InvocationActionTriggerEntry),
		clitest.ActionEntryByID(l.Selection.Action.Entry).Selected(),
		clitest.InvocationAction(cli.InvocationActionVersion).TriggeredBy(clitest.TokenAt(0).Origin()),
	}
	later.Require(t, expectations...)
}

func TestCompletionSelectionRetainsEntryAndCommandIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"serve", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	result := clitest.Complete(ctx, app, request)
	c, err := result.Completion()
	if err != nil {
		t.Fatal("invalid completion selection premise (check 1): err is non-nil, want nil")
	}
	if c.Partial {
		t.Fatal("invalid completion selection premise (check 2): c.Partial = true, want false")
	}
	if c.Truncated {
		t.Fatal("invalid completion selection premise (check 3): c.Truncated = true, want false")
	}
	if len(c.Selection.Steps) != 1 {
		t.Fatalf("invalid completion selection premise (check 4): len(c.Selection.Steps) = %d, want %d", len(c.Selection.Steps), 1)
	}
	if c.Selection.Steps[0].Entry == 0 {
		t.Fatal("invalid completion selection premise (check 5): c.Selection.Steps[0].Entry == 0 = true, want false")
	}

	entry := clitest.CommandEntryByID(c.Selection.Steps[0].Entry)
	result.Require(t, entry.Selected(), clitest.CommandByID(c.Selection.Selected).Selected())
}

func TestIncompleteSelectionRetainsRootPathAndProviderFailure(t *testing.T) {
	t.Parallel()
	app := proofBoundaryProviderApplication(t)
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	i, inspectErr := inspection.Inspection()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	c, completeErr := completion.Completion()
	if inspectErr == nil {
		t.Fatal("invalid incomplete selection premise: inspection (check 1): inspectErr is nil, want non-nil")
	}
	if i.Truncated {
		t.Fatal("invalid incomplete selection premise: inspection (check 2): i.Truncated = true, want false")
	}
	if len(i.Selection.Command.Steps) != 0 {
		t.Fatalf("invalid incomplete selection premise: inspection (check 3): len(i.Selection.Command.Steps) = %d, want %d", len(i.Selection.Command.Steps), 0)
	}
	if completeErr == nil {
		t.Fatal("invalid incomplete selection premise: inspection (check 4): completeErr is nil, want non-nil")
	}
	if !c.Partial {
		t.Fatal("invalid incomplete selection premise: inspection (check 5): c.Partial = false, want true")
	}
	if c.Truncated {
		t.Fatal("invalid incomplete selection premise: inspection (check 6): c.Truncated = true, want false")
	}
	if len(c.Selection.Steps) != 0 {
		t.Fatalf("invalid incomplete selection premise: inspection (check 7): len(c.Selection.Steps) = %d, want %d", len(c.Selection.Steps), 0)
	}

	schema := app.Schema()
	declared := schema.Commands[schema.Root]
	if len(declared.CommandDefaults) != 1 {
		t.Fatalf("invalid root path or declared-default premise (check 1): len(declared.CommandDefaults) = %d, want %d", len(declared.CommandDefaults), 1)
	}
	if schema.Root == 0 {
		t.Fatal("invalid root path or declared-default premise (check 2): schema.Root == 0 = true, want false")
	}
	if i.Selection.Command.Root != schema.Root {
		t.Fatal("invalid root path or declared-default premise (check 3): i.Selection.Command.Root != schema.Root = true, want false")
	}
	if c.Selection.Root != schema.Root {
		t.Fatal("invalid root path or declared-default premise (check 4): c.Selection.Root != schema.Root = true, want false")
	}
	if len(i.Selection.Command.Path) != 1 {
		t.Fatalf("invalid root path or declared-default premise (check 5): len(i.Selection.Command.Path) = %d, want %d", len(i.Selection.Command.Path), 1)
	}
	if i.Selection.Command.Path[0] != schema.Root {
		t.Fatal("invalid root path or declared-default premise (check 6): i.Selection.Command.Path[0] != schema.Root = true, want false")
	}
	if len(c.Selection.Path) != 1 {
		t.Fatalf("invalid root path or declared-default premise (check 7): len(c.Selection.Path) = %d, want %d", len(c.Selection.Path), 1)
	}
	if c.Selection.Path[0] != schema.Root {
		t.Fatal("invalid root path or declared-default premise (check 8): c.Selection.Path[0] != schema.Root = true, want false")
	}

	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	inspection.Require(t, failure)
	completion.Require(t, failure)
}

func TestIncompleteNamespaceLeavesActionSelectionUnknown(t *testing.T) {
	t.Parallel()
	app := proofBoundaryProviderApplication(t)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := proof.Inspection()
	rootRecord := raw.Commands[raw.Selection.Command.Root]
	if err == nil {
		t.Fatal("incomplete namespace premise: root (check 1): err is nil, want non-nil")
	}
	if rootRecord.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
		t.Fatal("incomplete namespace premise: root (check 2): rootRecord.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
	}

	if raw.Selection.Command.Selected == 0 {
		t.Fatal("incomplete namespace action premise: command (check 1): raw.Selection.Command.Selected == 0 = true, want false")
	}
	if raw.Selection.Action.Selected != cli.InvocationActionUnknown {
		t.Fatal("incomplete namespace action premise: command (check 2): raw.Selection.Action.Selected != cli.InvocationActionUnknown = true, want false")
	}

	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	proof.Require(t, failure)
}
