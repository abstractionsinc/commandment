package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSelectionRelationshipsAcrossOperations(t *testing.T) {
	t.Parallel()

	type config struct{ Selector string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.0.0"),
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "first",
				Run:  run,
			}
			root.Subcommands.Command(command).DefaultWhen(root.When.Matches(selector, "a"))
			secondRun := func(context.Context, *config) error { return nil }
			secondCommand := cli.Command[config]{
				Name: "second",
				Run:  secondRun,
			}
			root.Subcommands.Command(secondCommand).DefaultWhen(root.When.Matches(selector, "b"))
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	defaultSelection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	request := cli.InspectionRequest{
		Args: []string{"first"},
	}
	explicitSelection := clitest.Inspect(ctx, app, request)
	actionSelectionRequest := cli.InspectionRequest{
		Args: []string{"--version"},
	}
	actionSelection := clitest.Inspect(ctx, app, actionSelectionRequest)
	// A distinct application with the known provider-failure premise. Never
	// infer that a missing detail from this application belongs to another.
	partialDefinition := cli.Definition[struct{}]{
		Name: "partial",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "leaf",
			}).Default()
			provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error { return errors.New("provider failure") }
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	partialApp := clitest.Compile(t, partialDefinition)
	partial := clitest.Inspect(ctx, partialApp, cli.InspectionRequest{})
	rawPartial, partialErr := partial.Inspection()
	if partialErr == nil {
		t.Fatal("partial namespace (check 1): partialErr is nil, want non-nil")
	}
	if len(rawPartial.Diagnostics) == 0 {
		t.Fatal("partial namespace (check 2): len(rawPartial.Diagnostics) == 0 = true, want false")
	}
	if rawPartial.Commands[rawPartial.Selection.Command.Root].NamespaceCompleteness == cli.CommandNamespaceComplete {
		t.Fatal("partial namespace (check 3): rawPartial.Commands[rawPartial.Selection.Command.Root].NamespaceCompleteness == cli.CommandNamespaceComplete = true, want false")
	}

	conflictRequest := cli.InspectionRequest{
		Args: []string{"--help", "--version"},
	}
	conflict := clitest.Inspect(ctx, app, conflictRequest)
	rawConflict, conflictErr := conflict.Inspection()
	if conflictErr == nil {
		t.Fatal("action conflict (check 1): conflictErr is nil, want non-nil")
	}
	if rawConflict.Selection.Action.Selected != cli.InvocationActionUnknown {
		t.Fatal("action conflict (check 2): rawConflict.Selection.Action.Selected != cli.InvocationActionUnknown = true, want false")
	}

	rawSchema := schema.Schema()
	rawReference, referenceErr := reference.Reference()
	rawDefault, defaultErr := defaultSelection.Inspection()
	rawExplicit, explicitErr := explicitSelection.Inspection()
	rawAction, actionErr := actionSelection.Inspection()
	root := clitest.RootCommand()
	first := root.Command("first")
	firstDefault, secondDefault := root.DefaultAt(0), root.DefaultAt(1)
	if referenceErr != nil {
		t.Fatal("operations (check 1): referenceErr is non-nil, want nil")
	}
	if defaultErr != nil {
		t.Fatal("operations (check 2): defaultErr is non-nil, want nil")
	}
	if explicitErr != nil {
		t.Fatal("operations (check 3): explicitErr is non-nil, want nil")
	}
	if actionErr != nil {
		t.Fatal("operations (check 4): actionErr is non-nil, want nil")
	}
	if rawDefault.Truncated {
		t.Fatal("operations (check 5): rawDefault.Truncated = true, want false")
	}
	if rawExplicit.Truncated {
		t.Fatal("operations (check 6): rawExplicit.Truncated = true, want false")
	}
	if rawAction.Truncated {
		t.Fatal("operations (check 7): rawAction.Truncated = true, want false")
	}

	rootSchema := rawSchema.Commands[rawSchema.Root]
	if len(rootSchema.CommandDefaults) != 2 {
		t.Fatalf("selection premises (check 1): len(rootSchema.CommandDefaults) = %d, want %d", len(rootSchema.CommandDefaults), 2)
	}
	if len(rawReference.Commands[rawSchema.Root].CommandDefaults) != 2 {
		t.Fatalf("selection premises (check 2): len(rawReference.Commands[rawSchema.Root].CommandDefaults) = %d, want %d", len(rawReference.Commands[rawSchema.Root].CommandDefaults), 2)
	}
	if len(rawDefault.Commands[rawSchema.Root].CommandDefaults) != 2 {
		t.Fatalf("selection premises (check 3): len(rawDefault.Commands[rawSchema.Root].CommandDefaults) = %d, want %d", len(rawDefault.Commands[rawSchema.Root].CommandDefaults), 2)
	}
	if len(rawExplicit.Selection.Command.Steps) != 1 {
		t.Fatalf("selection premises (check 4): len(rawExplicit.Selection.Command.Steps) = %d, want %d", len(rawExplicit.Selection.Command.Steps), 1)
	}
	if len(rawDefault.Selection.Command.Steps) != 1 {
		t.Fatalf("selection premises (check 5): len(rawDefault.Selection.Command.Steps) = %d, want %d", len(rawDefault.Selection.Command.Steps), 1)
	}
	if rawAction.Selection.Action.Selected != cli.InvocationActionVersion {
		t.Fatal("selection premises (check 6): rawAction.Selection.Action.Selected != cli.InvocationActionVersion = true, want false")
	}
	if rawAction.Selection.Action.Entry == 0 {
		t.Fatal("selection premises (check 7): rawAction.Selection.Action.Entry == 0 = true, want false")
	}

	version := clitest.InvocationAction(cli.InvocationActionVersion)
	entry := clitest.ActionEntryByID(rawAction.Selection.Action.Entry)
	t.Run("selected-exact-action-entry", func(t *testing.T) {
		t.Parallel()
		actionSelection.Require(t, version.SelectedEntry(entry))
	})
	t.Run("reference-defaults", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, root.DefaultsExactly(firstDefault, secondDefault))
	})
	t.Run("inspection-defaults", func(t *testing.T) {
		t.Parallel()
		defaultSelection.Require(t, root.DefaultsExactly(firstDefault, secondDefault))
	})
	t.Run("selected-exact-command-entry", func(t *testing.T) {
		t.Parallel()
		explicitSelection.Require(t, clitest.CommandEntryByID(rawExplicit.Selection.Command.Steps[0].Entry).Selected())
	})
	t.Run("selected-entry", func(t *testing.T) {
		t.Parallel()
		explicitSelection.Require(t, first.CanonicalEntry().Selected())
	})
}

func TestKnownSelectionWithUnavailableRelatedCoordinates(t *testing.T) {
	t.Parallel()

	type config struct{ A, B int }
	definitionRun := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.0.0"),
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: definitionRun,
		Declare: func(root *cli.CommandBuilder[config]) {
			firstRun := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "first",
				Run:  firstRun,
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Flags.Int(&b.Config.A).Long("a")
					b.Flags.Int(&b.Config.B).Long("b")
				},
			}
			root.Subcommands.Command(command).Default()
			remoteCommand := cli.Command[config]{
				Name: "remote",
				Declare: func(b *cli.CommandBuilder[config]) {
					provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return errors.New("undemanded provider") }
					b.Subcommands.CommandsFrom(provideCommands)
				},
			}
			root.Subcommands.Command(remoteCommand)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--version"},
	}
	versionSelection := clitest.Inspect(ctx, app, request)
	rawVersion, versionErr := versionSelection.Inspection()
	if versionErr != nil {
		t.Fatal("version premise (check 1): versionErr is non-nil, want nil")
	}
	if rawVersion.Selection.Action.Selected != cli.InvocationActionVersion {
		t.Fatal("version premise (check 2): rawVersion.Selection.Action.Selected != cli.InvocationActionVersion = true, want false")
	}
	if rawVersion.Selection.Action.Entry == 0 {
		t.Fatal("version premise (check 3): rawVersion.Selection.Action.Entry == 0 = true, want false")
	}

	truncatedRequest := cli.InspectionRequest{
		Args: []string{"--a", "x", "--b", "y"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("truncated default premise (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("truncated default premise (check 2): rawTruncated.Truncated = false, want true")
	}
	if rawTruncated.Selection.Action.Selected != cli.InvocationActionRun {
		t.Fatal("truncated default premise (check 3): rawTruncated.Selection.Action.Selected != cli.InvocationActionRun = true, want false")
	}
	if len(rawTruncated.Selection.Command.Steps) != 1 {
		t.Fatalf("truncated default premise (check 4): len(rawTruncated.Selection.Command.Steps) = %d, want %d", len(rawTruncated.Selection.Command.Steps), 1)
	}
	if rawTruncated.Selection.Command.Steps[0].Kind != cli.CommandSelectionStepDefault {
		t.Fatalf("truncated default premise (check 5): rawTruncated.Selection.Command.Steps[0].Kind = %v, want %v", rawTruncated.Selection.Command.Steps[0].Kind, cli.CommandSelectionStepDefault)
	}
	if len(rawTruncated.Selection.Command.Steps[0].Commands) != 2 {
		t.Fatalf("truncated default premise (check 6): len(rawTruncated.Selection.Command.Steps[0].Commands) = %d, want %d", len(rawTruncated.Selection.Command.Steps[0].Commands), 2)
	}
}
