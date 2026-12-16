package clitest_test

import (
	"context"
	"errors"
	"io"
	"slices"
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

// A failing dynamic provider retains observed sibling facts but cannot close
// the unobserved command namespace. Both artifacts are genuinely CLI-produced.
func TestCommandCollectionClosureFromProviderObservation(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("provider failed to complete command namespace")
	survivorCommand := cli.Command[config]{
		Name: "survivor",
	}
	provide := func(ctx context.Context, batch *cli.CommandBatch[config]) error {
		batch.Command(survivorCommand)
		return context.Cause(ctx)
	}
	fail := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		discarded := cli.Command[config]{
			Name: "discarded",
		}
		batch.Command(discarded)
		return failure
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(provide)
			root.Subcommands.CommandsFrom(fail)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"survivor"},
	}
	testCtx := t.Context()
	proof := clitest.Inspect(testCtx, app, request)
	inspection, err := proof.Inspection()
	if !errors.Is(err, failure) {
		t.Fatal("produced provider failure (check 1): !errors.Is(err, failure) = true, want false")
	}
	if len(inspection.CommandOrder) == 0 {
		t.Fatal("produced provider failure (check 2): len(inspection.CommandOrder) == 0 = true, want false")
	}

	rootID := inspection.CommandOrder[0]
	rootNode := inspection.Commands[rootID]
	if rootNode.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
		t.Fatalf("produced root completeness = %v, want incomplete", rootNode.NamespaceCompleteness)
	}
	root := clitest.RootCommand()
	survivor := root.Command("survivor")
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
		root.NamespaceCompleteness(cli.CommandNamespaceIncomplete),
		survivor.Exists(),
	}
	proof.Require(t, expectations...)
	// Command entries are owner-local retained facts; the failed child provider
	// does not clear the root's effective entry collection.
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()), root.EntriesExactly(root.EntryAt(0)))
}

func TestCommandCollectionCompleteNamespace(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			survivor := cli.Command[config]{
				Name: "survivor",
			}
			root.Subcommands.Command(survivor)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("produced closed namespace (check 1): err is non-nil, want nil")
	}
	if len(inspection.CommandOrder) == 0 {
		t.Fatal("produced closed namespace (check 2): len(inspection.CommandOrder) == 0 = true, want false")
	}

	root := clitest.RootCommand()
	survivor := root.Command("survivor")
	expectations := []clitest.InspectionExpectation{
		clitest.DiagnosticsExactly(),
		root.NamespaceCompleteness(cli.CommandNamespaceComplete),
		survivor.Exists(),
		root.Command("missing").DoesNotExist(),
		root.ChildrenExactly(survivor),
		clitest.CommandsExactly(root, survivor),
	}
	proof.Require(t, expectations...)
}

func TestCommandMetadataAcrossOperations(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Required, Optional, State string }
	type config struct {
		RequiredCopy   string
		OptionalCopy   cli.OptionalValue[string]
		StateCopy      cli.OptionalValue[cli.ValueState]
		Locale         cli.Locale
		Selection      cli.CommandSelection
		Directory      string
		Stdin          io.Reader
		Stdout, Stderr io.Writer
	}
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Dialect.FlagMatching(cli.NameMatchingUniquePrefix)
			root.Dialect.CommandMatching(cli.NameMatchingExact)
			root.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
			root.Dialect.CommandNormalization(cli.NameNormalizationExact)
			root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			root.Dialect.EndOfOptions("--", "++")
			root.Dialect.ResponseFiles(true)
			required := root.Values.String(&root.Config.Required)
			optional := root.Values.String(&root.Config.Optional)
			state := root.Values.String(&root.Config.State)
			root.Values.Default(required, "r")
			root.Flags.ValueFor(required).Long("required")
			root.Flags.ValueFor(optional).Long("optional")
			root.Flags.ValueFor(state).Long("state")
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Access.Value(required, &child.Config.RequiredCopy)
					child.Access.OptionalValue(optional, &child.Config.OptionalCopy)
					child.Access.ValueState(state, &child.Config.StateCopy)
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
					child.Access.WorkingDirectory(&child.Config.Directory)
					child.Access.Stdin(&child.Config.Stdin)
					child.Access.Stdout(&child.Config.Stdout)
					child.Access.Stderr(&child.Config.Stderr)
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		diagnostics := cli.Diagnostics(err)
		t.Fatalf("invalid metadata fixture: %v, %+v", err, diagnostics)
	}
	root := clitest.RootCommand()
	child := root.Command("child")
	dialect := cli.CommandDialect{
		FlagOrder:            cli.FlagOrderInterspersed,
		ShortFlagClustering:  cli.ShortFlagClusteringEnabled,
		FlagMatching:         cli.NameMatchingUniquePrefix,
		CommandMatching:      cli.NameMatchingExact,
		FlagNormalization:    cli.NameNormalizationASCIICaseFold,
		CommandNormalization: cli.NameNormalizationExact,
		DashlessFlags:        cli.DashlessFlagModeInitialCluster,
		EndOfOptions:         []string{"--", "++"},
		ResponseFiles:        true,
	}
	required := root.Flag("--required").Value()
	optional := root.Flag("--optional").Value()
	state := root.Flag("--state").Value()
	access := clitest.ExecutionAccess{
		Values:           []clitest.ValueLocator{required},
		OptionalValues:   []clitest.ValueLocator{optional},
		ValueStates:      []clitest.ValueLocator{state},
		Locale:           true,
		CommandSelection: true,
		WorkingDirectory: true,
		Stdin:            true,
		Stdout:           true,
		Stderr:           true,
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	// Each captured expectation must retain the original caller slices.
	dialectExpectation := root.EffectiveDialect(dialect)
	accessExpectation := child.ExecutionAccessExactly(access)
	dialect.EndOfOptions[0] = "mutated"
	access.Values[0] = optional
	access.OptionalValues[0] = state
	access.ValueStates[0] = required
	schema.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
	reference.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
	inspection.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
}

func TestCommandMetadataUsesClosedCatalogUnderDiagnosticLimit(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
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
	artifact, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncation premise (check 1): err is nil, want non-nil")
	}
	if !artifact.Truncated {
		t.Fatal("invalid truncation premise (check 2): artifact.Truncated = false, want true")
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	proof.Require(t, failure)
	missing := clitest.CommandByID(999999)
	if _, ok := artifact.Commands[999999]; ok {
		t.Fatal("unexpected command")
	}
	proof.Require(t, failure, missing.DoesNotExist())
}

func TestCommandMetadataProducerRejectsDuplicateCanonicalPaths(t *testing.T) {
	t.Parallel()
	for _, second := range []string{"duplicate", "distinct"} {
		t.Run(second, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.Command(cli.Command[struct{}]{
						Name: "duplicate",
					})
					root.Subcommands.Command(cli.Command[struct{}]{
						Name: second,
					})
				},
			}
			app, err := cli.Compile(definition)
			if second == "duplicate" {
				if err == nil {
					t.Fatal("CLI published duplicate canonical command paths")
				}
				return
			}
			if err != nil {
				t.Fatalf("distinct commands rejected: %v", err)
			}
			schema := clitest.Schema(app)
			schema.Require(t, clitest.Command("duplicate").Origin(cli.DeclarationOriginApplication), clitest.Command("distinct").Origin(cli.DeclarationOriginApplication))
		})
	}
}

// A closed root does not establish absence under an unresolved child.
// Materializing the child can close its namespace or retain a partial namespace.
func TestNestedCommandNamespaceAuthority(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("serve command provider failed")
	root := clitest.RootCommand()
	serve, other := root.Command("serve"), root.Command("other")
	known := serve.Command("known")
	missing := serve.Command("missing")
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	for _, state := range []string{"unresolved", "incomplete", "complete"} {
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(b *cli.CommandBuilder[config]) {
				command := cli.Command[config]{
					Name: "serve",
					Declare: func(child *cli.CommandBuilder[config]) {
						command := cli.Command[config]{
							Name: "known",
							Run:  run,
						}
						child.Subcommands.Command(command)
						provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
							if state == "unresolved" {
								panic("unselected provider called")
							}
							if state == "incomplete" {
								return failure
							}
							return nil
						}
						child.Subcommands.CommandsFrom(provideCommands)
					},
				}
				b.Subcommands.Command(command)
				otherCommand := cli.Command[config]{
					Name:       "other",
					Run:        run,
					Middleware: []cli.Middleware[config]{func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection ran middleware") }},
				}
				b.Subcommands.Command(otherCommand)
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{
			Args: []string{"serve", "known"},
		}
		if state == "unresolved" {
			request.Args = []string{"other"}
		}
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, request)
		observed, err := proof.Inspection()
		rootRecord := observed.Commands[observed.Selection.Command.Root]
		var serveRecord cli.CommandInspection
		for _, record := range observed.Commands {
			if slices.Equal(record.Path, []string{"serve"}) {
				serveRecord = record
			}
		}
		want := cli.CommandNamespaceComplete
		var prefix []clitest.InspectionExpectation
		switch state {
		case "unresolved":
			want = cli.CommandNamespaceUnresolved
		case "incomplete":
			want = cli.CommandNamespaceIncomplete
			prefix = []clitest.InspectionExpectation{clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())}
		}
		if observed.Truncated || rootRecord.NamespaceCompleteness != cli.CommandNamespaceComplete || serveRecord.ID == 0 || serveRecord.NamespaceCompleteness != want || (state == "incomplete" && !errors.Is(err, failure)) || (state != "incomplete" && err != nil) {
			t.Fatalf("invalid %s namespace premise: root=%v serve=%v truncated=%v err=%v", state, rootRecord.NamespaceCompleteness, serveRecord.NamespaceCompleteness, observed.Truncated, err)
		}
		prove := func(expectations ...clitest.InspectionExpectation) {
			t.Helper()
			clonedPrefix := slices.Clone(prefix)
			proof.Require(t, append(clonedPrefix, expectations...)...)
		}
		prove(root.NamespaceCompleteness(cli.CommandNamespaceComplete), serve.NamespaceCompleteness(want), serve.Exists(), other.Exists(), known.Exists(), root.ChildrenExactly(serve, other))
		if state == "complete" {
			prove(missing.DoesNotExist(), clitest.Command("serve", "missing").DoesNotExist(), clitest.CommandByID(999999).DefaultAt(0).DoesNotExist(), serve.ChildrenExactly(known), serve.ProviderAt(0).NoLocalization(), serve.ProviderAt(0).EntriesExactly())
		}
		if state == "unresolved" {
			if observed.ExecutionAdmission.Status != cli.ExecutionAdmissionReady {
				t.Fatalf("invalid execution premise (check 1): observed.ExecutionAdmission.Status = %v, want %v", observed.ExecutionAdmission.Status, cli.ExecutionAdmissionReady)
			}
			if len(observed.ExecutionAdmission.Middleware) != 1 {
				t.Fatalf("invalid execution premise (check 2): len(observed.ExecutionAdmission.Middleware) = %d, want %d", len(observed.ExecutionAdmission.Middleware), 1)
			}
			if len(observed.Tokens) != 1 {
				t.Fatal("invalid execution premise (check 3): len(observed.Tokens) != 1 = true, want false")
			}
		}
	}
}

// The expected identity must belong to the command whose selection is proved.
func TestCommandSelectionRetainsOwnedCoordinates(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(b *cli.CommandBuilder[config]) {
			for _, name := range []string{"first", "second"} {
				command := cli.Command[config]{
					Name: name,
					Declare: func(branch *cli.CommandBuilder[config]) {
						command := cli.Command[config]{
							Name: "leaf",
							Declare: func(leaf *cli.CommandBuilder[config]) {
								leaf.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("fixed") })
							},
						}
						branch.Subcommands.Command(command).Default()
					},
				}
				b.Subcommands.Command(command)
			}
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"first", "fixed"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid selection premise (check 1): err is non-nil, want nil")
	}
	if observed.Truncated {
		t.Fatal("invalid selection premise (check 2): observed.Truncated = true, want false")
	}

	var first, second, firstLeaf, secondLeaf cli.CommandInspection
	for _, record := range observed.Commands {
		switch {
		case slices.Equal(record.Path, []string{"first"}):
			first = record
		case slices.Equal(record.Path, []string{"second"}):
			second = record
		case slices.Equal(record.Path, []string{"first", "leaf"}):
			firstLeaf = record
		case slices.Equal(record.Path, []string{"second", "leaf"}):
			secondLeaf = record
		}
	}
	if len(first.CommandDefaults) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 1): len(first.CommandDefaults) = %d, want %d", len(first.CommandDefaults), 1)
	}
	if len(second.CommandDefaults) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 2): len(second.CommandDefaults) = %d, want %d", len(second.CommandDefaults), 1)
	}
	if len(firstLeaf.ArgumentForms) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 3): len(firstLeaf.ArgumentForms) = %d, want %d", len(firstLeaf.ArgumentForms), 1)
	}
	if len(secondLeaf.ArgumentForms) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 4): len(secondLeaf.ArgumentForms) = %d, want %d", len(secondLeaf.ArgumentForms), 1)
	}
	if !slices.Equal(first.DefaultSelection.Candidates, first.CommandDefaults) {
		t.Fatal("invalid owned selection premise: defaults (check 5): !slices.Equal(first.DefaultSelection.Candidates, first.CommandDefaults) = true, want false")
	}
	if !slices.Equal(firstLeaf.ArgumentFormSelection.Matches, firstLeaf.ArgumentForms) {
		t.Fatal("invalid owned selection premise: defaults (check 6): !slices.Equal(firstLeaf.ArgumentFormSelection.Matches, firstLeaf.ArgumentForms) = true, want false")
	}

	one := clitest.Command("first")
	leaf := one.Command("leaf")
	expectations := []clitest.InspectionExpectation{
		one.DefaultCandidatesExactly(one.DefaultAt(0)),
		one.DefaultCandidatesExactly(clitest.CommandDefaultByID(first.CommandDefaults[0])),
		leaf.MatchingArgumentFormsExactly(leaf.ArgumentFormAt(0)),
		leaf.MatchingArgumentFormsExactly(clitest.ArgumentFormByID(firstLeaf.ArgumentForms[0])),
	}
	proof.Require(t, expectations...)
}

// Distinct authored declarations establish order. Exact ID coordinates and
// semantic coordinates must identify the same records in each artifact.
func TestCommandRelationshipOrder(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second, FirstFact, SecondFact string }
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Values.Default(first, "one")
			root.Values.Default(second, "two")
			root.Flags.ValueFor(first).Long("first")
			root.Flags.ValueFor(second).Long("second")
			resolve := func(context.Context, *config, cli.Dependencies) (string, error) { return "fact-one", nil }
			root.Facts.Resolve(&root.Config.FirstFact, resolve)
			resolveForFixture := func(context.Context, *config, cli.Dependencies) (string, error) { return "fact-two", nil }
			root.Facts.Resolve(&root.Config.SecondFact, resolveForFixture)
			command := cli.Command[config]{
				Name: "alpha",
				Run:  run,
			}
			root.Subcommands.Command(command)
			betaCommand := cli.Command[config]{
				Name: "beta",
				Run:  run,
			}
			root.Subcommands.Command(betaCommand)
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return nil }
			root.Subcommands.CommandsFrom(provideCommands)
			successfulProvideCommands := func(context.Context, *cli.CommandBatch[config]) error { return nil }
			root.Subcommands.CommandsFrom(successfulProvideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"alpha"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	r, refErr := reference.Reference()
	i, err := inspection.Inspection()
	sc, rc, ic := s.Commands[s.Root], r.Commands[s.Root], i.Commands[s.Root]
	if err != nil {
		t.Fatal("invalid relationship premise (check 1): err is non-nil, want nil")
	}
	if refErr != nil {
		t.Fatal("invalid relationship premise (check 2): refErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid relationship premise (check 3): i.Truncated = true, want false")
	}
	if ic.NamespaceCompleteness != cli.CommandNamespaceComplete {
		t.Fatal("invalid relationship premise (check 4): ic.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
	}

	if len(sc.Values) != 2 {
		t.Fatal("unexpected authored collection counts: values (check 1): len(sc.Values) != 2 = true, want false")
	}
	if len(sc.Facts) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 2): len(sc.Facts) = %d, want %d", len(sc.Facts), 2)
	}
	if len(sc.CommandProviders) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 3): len(sc.CommandProviders) = %d, want %d", len(sc.CommandProviders), 2)
	}
	if len(sc.Children) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 4): len(sc.Children) = %d, want %d", len(sc.Children), 2)
	}
	if len(sc.CommandEntries) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 5): len(sc.CommandEntries) = %d, want %d", len(sc.CommandEntries), 2)
	}
	if len(sc.Flags) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 6): len(sc.Flags) = %d, want %d", len(sc.Flags), 2)
	}

	if len(rc.Values) != 2 {
		t.Fatal("reference or inspection omitted authored relationships (check 1): len(rc.Values) != 2 = true, want false")
	}
	if len(ic.Values) != 2 {
		t.Fatal("reference or inspection omitted authored relationships (check 2): len(ic.Values) != 2 = true, want false")
	}
	if len(rc.Facts) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 3): len(rc.Facts) = %d, want %d", len(rc.Facts), 2)
	}
	if len(ic.Facts) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 4): len(ic.Facts) = %d, want %d", len(ic.Facts), 2)
	}
	if len(rc.CommandProviders) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 5): len(rc.CommandProviders) = %d, want %d", len(rc.CommandProviders), 2)
	}
	if len(ic.CommandProviders) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 6): len(ic.CommandProviders) = %d, want %d", len(ic.CommandProviders), 2)
	}

	root := clitest.RootCommand()
	alpha, beta := root.Command("alpha"), root.Command("beta")
	first := root.Flag("--first")
	second := root.Flag("--second")
	flags := []clitest.FlagLocator{first, second}
	retainedFlags := root.FlagsExactly(flags...)
	flags[0] = clitest.FlagLocator{}
	positive := []clitest.DeclarationExpectation{
		root.Exists(),
		clitest.CommandByID(s.Root).Exists(),
		clitest.CommandByID(999999).DoesNotExist(),
		root.ChildrenExactly(alpha, beta),
		root.ChildrenExactly(clitest.CommandByID(sc.Children[0]), clitest.CommandByID(sc.Children[1])),
		root.EntriesExactly(root.EntryAt(0), root.EntryAt(1)),
		retainedFlags,
		root.FlagsExactly(clitest.FlagByID(sc.Flags[0]), clitest.FlagByID(sc.Flags[1])),
		root.ValuesExactly(root.ValueAt(0), root.ValueAt(1)),
		root.ValuesExactly(clitest.ValueByID(sc.Values[0]), clitest.ValueByID(sc.Values[1])),
		root.FactsExactly(root.FactAt(0), root.FactAt(1)),
		root.FactsExactly(clitest.FactByID(sc.Facts[0]), clitest.FactByID(sc.Facts[1])),
		root.ProvidersExactly(root.ProviderAt(0), root.ProviderAt(1)),
		root.ProvidersExactly(clitest.CommandProviderByID(sc.CommandProviders[0]), clitest.CommandProviderByID(sc.CommandProviders[1])),
		root.ArgumentFormsExactly(),
	}
	for _, expectation := range positive {
		schema.Require(t, expectation)
		reference.Require(t, expectation)
		inspection.Require(t, expectation)
	}
}

func TestCommandRelationshipsUseRetainedIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *struct{}) error { return nil }
			command := cli.Command[struct{}]{
				Name: "leaf",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					reject := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, nil }
					child.Rule.Check("first", reject)
					child.Rule.Check("second", reject)
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	s := schema.Schema()
	leaf := clitest.Command("leaf")
	if len(s.Commands[s.Root].Children) != 1 {
		t.Fatalf("invalid static relationship premise (check 1): len(s.Commands[s.Root].Children) = %d, want %d", len(s.Commands[s.Root].Children), 1)
	}
	if len(s.Commands[s.Root].CommandDefaults) != 1 {
		t.Fatalf("invalid static relationship premise (check 2): len(s.Commands[s.Root].CommandDefaults) = %d, want %d", len(s.Commands[s.Root].CommandDefaults), 1)
	}

	leafID := s.Commands[s.Root].Children[0]
	defID := s.Commands[s.Root].CommandDefaults[0]
	def := clitest.CommandDefaultByID(defID)
	entry := leaf.CanonicalEntry()
	exact := clitest.CommandByID(leafID)
	schema.Require(t, def.Target(exact), entry.Targets(exact))
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, def.Target(exact), entry.Targets(exact))
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"leaf"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid retained relationship premise: error (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid retained relationship premise: error (check 2): i.Truncated = false, want true")
	}
	if len(i.Diagnostics) != 1 {
		t.Fatalf("invalid retained relationship premise: error (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
	}
	if len(i.Tokens) != 1 {
		t.Fatal("invalid retained relationship premise: error (check 4): len(i.Tokens) != 1 = true, want false")
	}
	if i.Tokens[0].Command != s.Root {
		t.Fatal("invalid retained relationship premise: error (check 5): i.Tokens[0].Command != s.Root = true, want false")
	}
	if i.CommandDefaults[defID].Target != leafID {
		t.Fatal("invalid retained relationship premise: error (check 6): i.CommandDefaults[defID].Target != leafID = true, want false")
	}

	const foreign = 999999
	if _, ok := i.Commands[foreign]; ok {
		t.Fatal("foreign command has detail")
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	token := clitest.TokenAt(0)
	proof.Require(t, failure, def.Target(exact), entry.Targets(exact), token.OwnedBy(clitest.CommandByID(s.Root)))
}

func TestDeclarationCommandLocatorsAndState(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	svcID := declarationCommandID(t, schema, "svc")
	statusID := declarationCommandID(t, schema, "svc", "status")
	if schema.Commands[rootID].Name != "fleetctl" {
		t.Fatal("compiled command oracle (check 1): schema.Commands[rootID].Name != \"fleetctl\" = true, want false")
	}
	if schema.Commands[svcID].Name != "svc" {
		t.Fatal("compiled command oracle (check 2): schema.Commands[svcID].Name != \"svc\" = true, want false")
	}
	if schema.Commands[statusID].Name != "status" {
		t.Fatal("compiled command oracle (check 3): schema.Commands[statusID].Name != \"status\" = true, want false")
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "svc"},
	}
	prod := clitest.Inspect(ctx, app, request)
	devRequest := cli.InspectionRequest{
		Args: []string{"--profile", "dev"},
	}
	dev := clitest.Inspect(ctx, app, devRequest)
	root := clitest.RootCommand()
	svc := clitest.Command("svc")
	status := svc.Command("status")
	internal := clitest.Command("internal")
	legacy := clitest.Command("legacy")
	retired := clitest.Command("retired")
	deploy := clitest.Command("deploy")
	svcDescription := cli.Description{
		Short: "service command",
	}
	svcExample := cli.Example{
		Description: "service example",
		CommandLine: "fleetctl svc status",
	}
	schemaExpectations := []clitest.SchemaExpectation{
		root.Exists(),
		root.Name("fleetctl"),
		root.NotRunnable(),
		root.ChildrenExactly(svc, internal, legacy, retired, deploy),
		clitest.CommandsExactly(root, svc, status, internal, legacy, retired, deploy),
		clitest.CommandByID(rootID).Name("fleetctl"),
		clitest.CommandByID(svcID).Name("svc"),
		clitest.CommandByID(statusID).Name("status"),
		clitest.Command("svc", "status").Exists(),
		clitest.Command("missing").DoesNotExist(),
		svc.Runnable(),
		svc.Origin(cli.DeclarationOriginApplication),
		svc.SourceDescription(svcDescription),
		svc.SourceExamplesExactly(svcExample),
		internal.Hidden(),
		internal.NotRunnable(),
		legacy.Lifecycle(cli.LifecycleStateDeprecated),
		retired.Lifecycle(cli.LifecycleStateRemoved),
		deploy.Runnable(),
	}
	schemaResult.Require(t, schemaExpectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		clitest.CommandByID(svcID).PresentedDescription(svcDescription),
		clitest.CommandByID(svcID).PresentedExamplesExactly(svcExample),
		internal.Hidden(),
	}
	reference.Require(t, referenceExpectations...)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.SelectionPathExactly(root, svc),
		svc.Selected(),
		svc.Available(),
		svc.Visible(),
		svc.CanonicalEntry().Selected(),
		internal.NotSelected(),
		root.NamespaceCompleteness(cli.CommandNamespaceComplete),
		clitest.Command("missing").ObservedDoesNotExist(),
	}
	prod.Require(t, inspectionExpectations...)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		root.Available(),
		root.Visible(),
		svc.Available(),
		svc.Visible(),
		internal.Available(),
		internal.NotVisible(),
		retired.Unavailable(),
		retired.NotVisible(),
	}
	dev.Require(t, inspectionExpectations2...)
}

// The same parent-scoped relation must have the same order and authority in
// every declaration artifact. A closed parent cannot authorize another
// command's policy merely because its code or position is equal.
func TestCommandPolicyCollections(t *testing.T) {
	t.Parallel()
	type config struct{ Gate string }
	failure := errors.New("provider failed")
	for _, partial := range []bool{false, true} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "policy",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Run: run,
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "on")
				declare := func(b *cli.CommandBuilder[config]) {
					b.AvailableWhen(b.When.Resolved(gate))
					b.VisibleWhen(b.When.Equal(gate, "on"))
					for _, code := range []string{"first", "second"} {
						checkForFixture := func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil }
						b.Rule.Check(cli.RuleCode(code), checkForFixture).DependsOn(gate)
						b.Advisory.Always(cli.Advisory{
							Code:     cli.AdvisoryCode(code),
							Severity: cli.NoticeSeverityWarning,
							Message:  code,
						})
						b.Notice.SuppressWhen(b.When.Resolved(gate), cli.NoticeMatch{
							AdvisoryCode: cli.AdvisoryCode(code),
						})
					}
					b.Signals.Policy(b.Signals.Match.Interrupt().Each(), b.Signals.Action.Ignore())
					b.Signals.Policy(b.Signals.Match.Terminate().Each(), b.Signals.Action.Ignore())
				}
				open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
				source := cli.SignalSource[string]{
					Signals: []cli.SignalDescriptor[string]{{
						Signal:   "interrupt",
						Classes:  cli.SignalClassInterrupt,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}, {
						Signal:   "terminate",
						Classes:  cli.SignalClassTerminate,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}},
					Open: open,
				}
				root.Signals.Source(source)
				declare(root)
				command := cli.Command[config]{
					Name:    "child",
					Declare: declare,
				}
				root.Subcommands.Command(command)
				if partial {
					provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return failure }
					root.Subcommands.CommandsFrom(provideCommands)
				}
			},
		}
		app, compileErr := cli.Compile(definition)
		if compileErr != nil {
			diagnostics := cli.Diagnostics(compileErr)
			t.Fatalf("policy fixture: %v; %+v", compileErr, diagnostics)
		}
		schema := clitest.Schema(app)
		reference := clitest.Reference(app, cli.ReferenceOptions{})
		ctx := t.Context()
		inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		s := schema.Schema()
		sr := s.Commands[s.Root]
		r, refErr := reference.Reference()
		i, err := inspection.Inspection()
		ir := i.Commands[i.Selection.Command.Root]
		// Explicit authored codes and counts establish the order independently of clitest.
		if len(sr.Conditions) != 2 {
			t.Fatalf("invalid schema policy premise (check 1): len(sr.Conditions) = %d, want %d", len(sr.Conditions), 2)
		}
		if len(sr.Rules) != 2 {
			t.Fatalf("invalid schema policy premise (check 2): len(sr.Rules) = %d, want %d", len(sr.Rules), 2)
		}
		if sr.Rules[0].Code != "first" {
			t.Fatal("invalid schema policy premise (check 3): sr.Rules[0].Code != \"first\" = true, want false")
		}
		if sr.Rules[1].Code != "second" {
			t.Fatal("invalid schema policy premise (check 4): sr.Rules[1].Code != \"second\" = true, want false")
		}
		if len(sr.Advisories) != 2 {
			t.Fatalf("invalid schema policy premise (check 5): len(sr.Advisories) = %d, want %d", len(sr.Advisories), 2)
		}
		if sr.Advisories[0].Code != "first" {
			t.Fatal("invalid schema policy premise (check 6): sr.Advisories[0].Code != \"first\" = true, want false")
		}
		if sr.Advisories[1].Code != "second" {
			t.Fatal("invalid schema policy premise (check 7): sr.Advisories[1].Code != \"second\" = true, want false")
		}
		if len(sr.NoticeSuppressions) != 2 {
			t.Fatalf("invalid schema policy premise (check 8): len(sr.NoticeSuppressions) = %d, want %d", len(sr.NoticeSuppressions), 2)
		}
		if len(sr.SignalPolicies) != 2 {
			t.Fatalf("invalid schema policy premise (check 9): len(sr.SignalPolicies) = %d, want %d", len(sr.SignalPolicies), 2)
		}

		if partial { //nolint:nestif // Prescribed split proof guards stay adjacent to their fixture ownership.
			if !errors.Is(err, failure) {
				t.Fatal("invalid partial policy premise (check 1): !errors.Is(err, failure) = true, want false")
			}
			if i.Truncated {
				t.Fatal("invalid partial policy premise (check 2): i.Truncated = true, want false")
			}
			if ir.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
				t.Fatal("invalid partial policy premise (check 3): ir.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
			}
		} else {
			if err != nil {
				t.Fatal("invalid complete policy premise (check 1): err is non-nil, want nil")
			}
			if refErr != nil {
				t.Fatal("invalid complete policy premise (check 2): refErr is non-nil, want nil")
			}
			if i.Truncated {
				t.Fatal("invalid complete policy premise (check 3): i.Truncated = true, want false")
			}
			if ir.NamespaceCompleteness != cli.CommandNamespaceComplete {
				t.Fatal("invalid complete policy premise (check 4): ir.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
			}
			if len(ir.Conditions) != 2 {
				t.Fatalf("invalid complete policy premise (check 5): len(ir.Conditions) = %d, want %d", len(ir.Conditions), 2)
			}
			if len(ir.Rules) != 2 {
				t.Fatalf("invalid complete policy premise (check 6): len(ir.Rules) = %d, want %d", len(ir.Rules), 2)
			}
			if len(ir.Advisories) != 2 {
				t.Fatalf("invalid complete policy premise (check 7): len(ir.Advisories) = %d, want %d", len(ir.Advisories), 2)
			}
			if len(ir.NoticeSuppressions) != 2 {
				t.Fatalf("invalid complete policy premise (check 8): len(ir.NoticeSuppressions) = %d, want %d", len(ir.NoticeSuppressions), 2)
			}
			if len(ir.SignalPolicies) != 2 {
				t.Fatalf("invalid complete policy premise (check 9): len(ir.SignalPolicies) = %d, want %d", len(ir.SignalPolicies), 2)
			}
			if !slices.Equal(ir.SignalPolicies, sr.SignalPolicies) {
				t.Fatal("invalid complete policy premise (check 10): !slices.Equal(ir.SignalPolicies, sr.SignalPolicies) = true, want false")
			}
			if len(r.Commands[r.Root].Rules) != 2 {
				t.Fatalf("invalid complete policy premise (check 11): len(r.Commands[r.Root].Rules) = %d, want %d", len(r.Commands[r.Root].Rules), 2)
			}
		}
		root := clitest.RootCommand()
		firstRule, secondRule := root.Rule("first"), root.Rule("second")
		firstAdvice, secondAdvice := root.Advisory("first"), root.Advisory("second")
		firstCondition, secondCondition := root.ConditionAt(0), root.ConditionAt(1)
		firstSuppression, secondSuppression := root.NoticeSuppressionAt(0), root.NoticeSuppressionAt(1)
		firstSignal, secondSignal := root.SignalPolicyAt(0), root.SignalPolicyAt(1)
		checks := []clitest.DeclarationExpectation{root.ConditionsExactly(firstCondition, secondCondition), root.RulesExactly(firstRule, secondRule), root.AdvisoriesExactly(firstAdvice, secondAdvice), root.NoticeSuppressionsExactly(firstSuppression, secondSuppression), root.SignalPoliciesExactly(firstSignal, secondSignal)}
		if partial {
			diagnostic := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
			partialChecks := make([]clitest.InspectionExpectation, 0, 3+len(checks))
			partialChecks = append(
				partialChecks,
				diagnostic,
				root.Rule("missing").DoesNotExist(),
				root.Advisory("missing").DoesNotExist(),
			)
			for _, check := range checks {
				partialChecks = append(partialChecks, check)
			}
			inspection.Require(t, partialChecks...)
			continue
		}
		for _, check := range checks {
			schema.Require(t, check)
			reference.Require(t, check)
			inspection.Require(t, check)
		}
	}
}

// A removed or not-yet-introduced command has a real authored command record
// but no visible place in CommandOrder. Without the unavailable detail, the
// exact command collection is proved from the complete ordered observation.
func TestUnavailableCommandDetailTopologyAndCompleteOrderControl(t *testing.T) {
	t.Parallel()

	root := clitest.RootCommand()
	served := clitest.Command("served")
	retired := clitest.Command("retired")
	ctx := t.Context()
	app := unavailableCommandDetailApplication(t, true)
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		served.Available(),
		retired.Exists(),
		retired.Unavailable(),
		retired.NotVisible(),
	}
	proof.Require(t, inspectionExpectations2...)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if observed.Truncated {
		t.Fatal("invalid topology premise: truncated (check 1): observed.Truncated = true, want false")
	}
	if len(observed.Commands) != len(observed.CommandOrder)+1 {
		t.Fatal("invalid topology premise: truncated (check 2): len(observed.Commands) != len(observed.CommandOrder)+1 = true, want false")
	}

	ordered := make(map[cli.CommandID]bool, len(observed.CommandOrder))
	for _, id := range observed.CommandOrder {
		ordered[id] = true
	}
	for id, command := range observed.Commands {
		if command.Name == "retired" && ordered[id] {
			t.Fatalf("retired command %v appeared in CommandOrder", id)
		}
	}

	// Positive control: without the unavailable detail the same exact
	// collection is proved from the complete ordered observation.
	proofApp := unavailableCommandDetailApplication(t, false)
	proof3 := clitest.Inspect(ctx, proofApp, cli.InspectionRequest{})
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.CommandsExactly(root, served),
		root.ChildrenExactly(served),
	}
	proof3.Require(t, inspectionExpectations3...)
}

func unavailableCommandDetailApplication(t *testing.T, withUnavailable bool) cli.Application {
	t.Helper()
	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "command-detail-authority",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "served",
			})
			if withUnavailable {
				command := cli.Command[config]{
					Name: "retired",
					Release: cli.ReleaseLifecycle{
						RemovedIn: "2.0.0",
					},
				}
				root.Subcommands.Command(command)
			}
		},
	}
	return clitest.Compile(t, definition)
}
