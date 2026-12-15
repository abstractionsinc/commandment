package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func inspectionMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type inspectionFirstSecondConfig struct{ First, Second string }

type inspectionDeclaredUndeclaredConfig struct {
	Declared   string
	Undeclared string
}

type inspectionNameConfig struct{ Name string }

type inspectionConfig struct{}

func TestInspectionArgumentFormSelectionPreservesAmbiguousMatches(t *testing.T) {
	t.Parallel()
	type config = inspectionFirstSecondConfig
	app := inspectionMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(first, "first") })
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(second, "second") })
		},
	})
	request := cli.InspectionRequest{
		Args: []string{"value"},
	}
	root := clitest.RootCommand()
	f0, f1 := root.ArgumentFormAt(0), root.ArgumentFormAt(1)
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(
		t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionAmbiguous),
		root.MatchingArgumentFormsExactly(f0, f1),
		f0.Outcome(cli.ArgumentFormOutcomeMatched),
		f1.Outcome(cli.ArgumentFormOutcomeMatched),
	)
	inspection, _ := proof.Inspection()
	selection := inspection.Commands[inspection.Selection.Command.Selected].ArgumentFormSelection
	selection.Matches[0] = 0
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
		root.MatchingArgumentFormsExactly(f0, f1),
		f0.Outcome(cli.ArgumentFormOutcomeMatched), f1.Outcome(cli.ArgumentFormOutcomeMatched),
	)
}

func TestInspectionArgumentFormSelectionDistinguishesNoMatchFromUnrelatedGrammarFailure(t *testing.T) {
	t.Parallel()
	app := inspectionMustCompilePublic(t, cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) { form.Literal("fixed") })
		},
	})
	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"other"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnexpectedArgument).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionNoMatch),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--unknown"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionNotEvaluated),
	)
}

func TestInspectionProjectsPolicyOutcomesAndNoticeSuppression(t *testing.T) {
	t.Parallel()
	type config = inspectionNameConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Default(name, "ready")
			root.Rule.Require(name)
			root.Advisory.Always(cli.Advisory{
				Code:     "ready",
				Severity: cli.NoticeSeverityWarning,
				Message:  "ready",
			}).Subject(name)
			root.Notice.SuppressWhen(root.When.Resolved(name), cli.NoticeMatch{
				AdvisoryCode: "ready",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	root := clitest.RootCommand()
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{})
	proof.Require(t,
		clitest.InspectionReady(),
		root.RuleAt(0).Outcome(cli.EvaluationOutcomeSatisfied),
		root.Advisory("ready").Outcome(cli.AdvisoryOutcomeMatched),
		root.NoticeSuppressionAt(0).ConditionOutcome(cli.EvaluationOutcomeSatisfied),
		clitest.Notice(cli.NoticeAdvisory).Advisory("ready").Suppression(cli.NoticeSuppressionSuppressed),
		clitest.Notice(cli.NoticeAdvisory).Advisory("ready").SuppressedByExactly(root.NoticeSuppressionAt(0)),
	)
	inspection, err := proof.Inspection()
	if err != nil || len(inspection.Notices) != 1 {
		t.Fatalf("suppressed notice observation: err=%v notices=%#v, want one retained", err, inspection.Notices)
	}
	notice := inspection.Notices[0]
	if notice.AdvisoryCode != "ready" || notice.Subject != "" || notice.Suppression != cli.NoticeSuppressionSuppressed || len(notice.AdvisorySubjects) != 1 {
		t.Fatalf("advisory subject/suppression = %#v, want resolved ready retained and suppressed", notice)
	}
	// Framework intrinsic commands can coexist with the authored root.
	// Check the exact root identity and its owned value relationship.
	rootID := app.Schema().Root
	rootCommand, present := inspection.Commands[rootID]
	if !present || rootCommand.Name != "tool" {
		t.Fatalf("authored root command = %#v, present=%t", rootCommand, present)
	}
	valueIDs := rootCommand.Values
	if len(valueIDs) != 1 || notice.AdvisorySubjects[0].Destination != valueIDs[0] || notice.AdvisorySubjects[0].State.State() != cli.ResolutionStateResolved {
		t.Fatalf("subject destination/state = %#v, root values = %v", notice.AdvisorySubjects, valueIDs)
	}
	representation, available := notice.AdvisorySubjects[0].State.Representation()
	if !available || representation.Kind != cli.ValueRepresentationText || representation.Text != "ready" {
		t.Fatalf("subject representation = %#v available=%t, want scalar ready", representation, available)
	}
}

func TestInspectionUsesStableOperationLocaleAndResolvedPresentation(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Description: cli.Description{
			Short: "tool short",
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"tool short": "outil court",
				},
			}},
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	clitest.Schema(app).Require(t, clitest.RootCommand().SourceDescription(cli.Description{
		Short: "tool short",
	}))
	clitest.Reference(app, cli.ReferenceOptions{
		Locale: "C",
	}).Require(t,
		clitest.EffectiveLocale("C"),
		clitest.RootCommand().PresentedDescription(cli.Description{
			Short: "tool short",
		}),
	)
	clitest.Reference(app, cli.ReferenceOptions{
		Locale: "fr",
	}).Require(t,
		clitest.EffectiveLocale("fr"),
		clitest.RootCommand().PresentedDescription(cli.Description{
			Short: "outil court",
		}),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Locale: "fr",
	}).Require(t,
		clitest.InspectionReady(),
		clitest.EffectiveLocale("fr"),
		clitest.RootCommand().PresentedDescription(cli.Description{
			Short: "outil court",
		}),
	)
}

func TestContextualValueStateAuthorizationDoesNotCreateDependency(t *testing.T) {
	t.Parallel()
	type config = inspectionDeclaredUndeclaredConfig
	var ruleCalled, advisoryCalled bool
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			declared := root.Values.String(&root.Config.Declared)
			undeclared := root.Values.String(&root.Config.Undeclared)
			root.Values.Default(declared, "declared")
			root.Values.Default(undeclared, "undeclared")

			root.Rule.Check("context-authority", func(_ context.Context, _ *config, dependencies cli.Dependencies) (bool, error) {
				ruleCalled = true
				if got, ok := dependencies.Get(declared); !ok || got != "declared" {
					t.Fatalf("declared Rule dependency = %q, %v", got, ok)
				}
				if _, ok := dependencies.State(declared); !ok {
					t.Fatal("declared Rule contextual value state unavailable")
				}
				if _, ok := dependencies.State(undeclared); ok {
					t.Fatal("undeclared Rule contextual value state became available")
				}
				return true, nil
			}).
				Subject(declared).
				DependsOn(declared)

			root.Advisory.Detect(func(_ context.Context, _ *config, dependencies cli.Dependencies) (bool, error) {
				advisoryCalled = true
				if got, ok := dependencies.Get(declared); !ok || got != "declared" {
					t.Fatalf("declared Advisory dependency = %q, %v", got, ok)
				}
				if _, ok := dependencies.State(declared); !ok {
					t.Fatal("declared Advisory contextual value state unavailable")
				}
				if _, ok := dependencies.State(undeclared); ok {
					t.Fatal("undeclared Advisory contextual value state became available")
				}
				return true, nil
			}, cli.Advisory{
				Code:     "context-authority",
				Severity: cli.NoticeSeverityInformation,
				Message:  "context",
			}).Subject(declared).DependsOn(declared)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	root := clitest.RootCommand()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		root.Rule("context-authority").Outcome(cli.EvaluationOutcomeSatisfied),
		root.Advisory("context-authority").Outcome(cli.AdvisoryOutcomeMatched),
	)
	if !ruleCalled || !advisoryCalled {
		t.Fatalf("ruleCalled=%v advisoryCalled=%v", ruleCalled, advisoryCalled)
	}
}

func TestInspectionHelpAndVersionStopBeforeRunOnlyDemand(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		args   []string
		action cli.InvocationAction
	}{
		{
			name:   "help",
			args:   []string{"--help"},
			action: cli.InvocationActionHelp,
		},
		{
			name:   "version",
			args:   []string{"--version"},
			action: cli.InvocationActionVersion,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Required string
				Mode     string
			}

			factCalls := 0
			domainCalls := 0
			ruleCalls := 0
			middlewareCalls := 0
			handlerCalls := 0

			definition := cli.Definition[config]{
				Name:    "tool",
				Release: cli.Release.Ordered("v1", "v1"),
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Facts.Require(&root.Config.Required)
					domain := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						return errors.New("run-only domain executed")
					})
					mode := root.Values.Value(&root.Config.Mode, domain)
					root.Rule.Check("run-only", func(context.Context, *config, cli.Dependencies) (bool, error) {
						ruleCalls++
						return false, errors.New("run-only policy executed")
					}).DependsOn(mode)
				},
				Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
					middlewareCalls++
					return next(ctx)
				}},
				Run: func(context.Context, *config) error {
					handlerCalls++
					return nil
				},
			}
			app := clitest.Compile(t, definition)

			facts := []cli.FactProvider{cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error {
				factCalls++
				return errors.New("run-only facts executed")
			})}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{
				Args:  test.args,
				Facts: facts,
			}).Require(t,
				clitest.InspectionReady(),
				clitest.InvocationAction(test.action).Selected(),
			)

			if factCalls != 0 || domainCalls != 0 || ruleCalls != 0 || middlewareCalls != 0 || handlerCalls != 0 {
				t.Fatalf(
					"Help/Version Inspection demanded Run-only work: facts=%d domains=%d rules=%d middleware=%d handler=%d",
					factCalls,
					domainCalls,
					ruleCalls,
					middlewareCalls,
					handlerCalls,
				)
			}
		})
	}
}

func TestInspectionPreservesEstablishedActionSelectionAcrossLaterGrammarFailure(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	definition := cli.Definition[config]{
		Name:    "commandment",
		Release: cli.Release.Ordered("v1.2.3", "v1.2.3"),
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	entry := root.ActionEntries(cli.InvocationActionVersion).Long("--version")
	token := clitest.TokenAt(0)
	origin := token.Origin()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--version", "unexpected"},
	}).Require(t,
		clitest.InspectionRejected(), clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		clitest.InvocationAction(cli.InvocationActionVersion).
			Selected(),
		clitest.InvocationAction(cli.InvocationActionVersion).Trigger(cli.InvocationActionTriggerEntry),
		clitest.InvocationAction(cli.InvocationActionVersion).
			SelectedEntry(entry),
		clitest.InvocationAction(cli.InvocationActionVersion).TriggeredBy(origin),
		entry.Kind(cli.ActionEntryFlag), token.Role(cli.TokenRoleAction), token.OwnedBy(entry), origin.Present(),
	)
}

func TestInspectionProjectsExplicitCommandSelectionPathAndCausalEntry(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	serve := clitest.Command("serve")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"serve"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), serve),
		clitest.SelectionStepsExactly(serve.CanonicalEntry().SelectionStep().Selects(clitest.RootCommand(), serve)),
		clitest.TokenAt(0).Role(cli.TokenRoleCommand),
		clitest.TokenAt(0).OwnedBy(serve.CanonicalEntry()),
		clitest.TokenAt(0).Origin().Present(),
	)
}

func TestInspectionDoesNotRejectResponseCapableApplicationWithoutResponseLexicalEntry(t *testing.T) {
	t.Parallel()
	type config = inspectionConfig
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.InspectionReady())
}

func TestResolvedProfileSelectorUsesDefaultCaseWithoutConvertingAbsentSelector(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile       string
		One, Fallback bool
	}
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("one", "one")
		values.Value("two", "two")
	})
	declare := func(root *cli.CommandBuilder[config], staticDefault bool) {
		profile := root.Values.Value(&root.Config.Profile, domain)
		if staticDefault {
			root.Values.Default(profile, "one")
		}
		root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
		root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
			cases.Case("one", func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.One).Long("one")
			})
			cases.Default(func(active *cli.CommandBuilder[config]) {
				active.Flags.Bool(&active.Config.Fallback).Long("fallback")
			})
		})
	}
	root := clitest.RootCommand()

	t.Run("resolved_unknown_selector_selects_default_case", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "profile-default", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) { declare(root, false) },
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "two", "--fallback"}}).Require(t,
			clitest.InspectionReady(),
			clitest.TokenAt(0).Role(cli.TokenRoleFlag),
			clitest.TokenAt(2).Role(cli.TokenRoleFlag),
			root.Flag("--fallback").Present(),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "two", "--one"}}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		)
	})

	t.Run("absent_selector_does_not_select_default_case", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "profile-default-absent", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) { declare(root, false) },
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidArgumentSyntax).Present()),
		)
		request := cli.InspectionRequest{Args: []string{"--fallback"}}
		clitest.Inspect(t.Context(), app, request).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidArgumentSyntax).Present()),
		)
		// With no selected profile, the default branch is not effective.
		// An absent declaration is distinct from an unobserved effective flag.
		inspection, err := app.Inspect(t.Context(), request)
		if err == nil {
			t.Fatal("expected rejected profile selection")
		}
		for _, spelling := range inspection.FlagSpellings {
			if spelling.Spelling.Text == "--fallback" {
				t.Fatal("unselected default profile exposes its flag")
			}
		}
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--profile", "one", "--one"}}).Require(t,
			clitest.InspectionReady(),
			root.Flag("--one").Present(),
		)
	})

	t.Run("permitted_static_default_selects_explicit_case_not_default_case", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name: "profile-default-producer", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) { declare(root, true) },
		}
		app := clitest.Compile(t, definition)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
			clitest.InspectionReady(),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--one"}}).Require(t,
			clitest.InspectionReady(),
			root.Flag("--one").Present(),
		)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--fallback"}}).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		)
	})
}

func TestInspectionExposesOnlySelectedProfileDeclarations(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Common  bool
		Alpha   bool
		Beta    bool
	}
	definition := cli.Definition[config]{
		Name: "profile-inspection",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("a", "a")
				builder.Value("b", "b")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "a")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Flags.Bool(&root.Config.Common).Long("common")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(active *cli.CommandBuilder[config]) {
					active.Dialect.CommandMatching(cli.NameMatchingExact)
					active.Flags.Bool(&active.Config.Alpha).Long("alpha")
					active.Subcommands.Command(cli.Command[config]{Name: "alpha-child"})
				})
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
					active.Flags.Bool(&active.Config.Beta).Long("beta")
					active.Subcommands.Command(cli.Command[config]{Name: "beta-child"})
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	flagNames := func(inspection cli.Inspection, command cli.CommandID) map[string]bool {
		names := map[string]bool{}
		for _, id := range inspection.Commands[command].Flags {
			for _, spellingID := range inspection.Flags[id].Spellings {
				names[inspection.FlagSpellings[spellingID].Spelling.Text] = true
			}
		}
		return names
	}
	schema := clitest.Schema(app).Schema()
	schemaRoot := schema.Commands[schema.Root]
	schemaFlags := map[string]bool{}
	for _, id := range schemaRoot.Flags {
		for _, spellingID := range schema.Flags[id].Spellings {
			schemaFlags[schema.FlagSpellings[spellingID].Spelling.Text] = true
		}
	}
	if !schemaFlags["--alpha"] || !schemaFlags["--beta"] || !schemaFlags["--common"] {
		t.Fatalf("Schema profile flags = %v, want both alternatives plus common", schemaFlags)
	}
	staticChildren := map[string]bool{}
	for _, id := range schemaRoot.Children {
		staticChildren[schema.Commands[id].Name] = true
	}
	if !staticChildren["alpha-child"] || !staticChildren["beta-child"] {
		t.Fatalf("Schema profile commands = %v, want both alternatives", staticChildren)
	}
	checkCommandClosure := func(in cli.Inspection, selectedName string) {
		root := in.Commands[in.Selection.Command.Root]
		selectedChild, commonCompletion := false, false
		for _, childID := range root.Children {
			child, ok := in.Commands[childID]
			if !ok {
				t.Fatalf("Inspection child %v has no command record", childID)
			}
			switch child.Name {
			case selectedName:
				selectedChild = true
			case "completion":
				commonCompletion = true
			default:
				t.Fatalf("Inspection selected %s has unexpected child %q", selectedName, child.Name)
			}
		}
		if !selectedChild || !commonCompletion || len(root.Children) != 2 {
			t.Fatalf("Inspection selected %s children = %v, want selected child and common completion", selectedName, root.Children)
		}
		if len(in.CommandOrder) != len(in.Commands) {
			t.Fatalf("Inspection command order = %v, commands = %v", in.CommandOrder, in.Commands)
		}
		for _, id := range in.CommandOrder {
			if _, ok := in.Commands[id]; !ok {
				t.Fatalf("Inspection CommandOrder references absent command %v", id)
			}
		}
		for id, command := range in.Commands {
			for _, entryID := range command.CommandEntries {
				if _, ok := in.CommandEntries[entryID]; !ok {
					t.Fatalf("command %v references inactive command entry %v", id, entryID)
				}
			}
			for _, flagID := range command.Flags {
				if _, ok := in.Flags[flagID]; !ok {
					t.Fatalf("command %v references inactive flag %v", id, flagID)
				}
			}
			for _, formID := range command.ArgumentForms {
				if _, ok := in.ArgumentForms[formID]; !ok {
					t.Fatalf("command %v references inactive argument form %v", id, formID)
				}
			}
			for _, policyID := range command.SignalPolicies {
				if _, ok := in.SignalPolicies[policyID]; !ok {
					t.Fatalf("command %v references inactive signal policy %v", id, policyID)
				}
			}
		}
		for id, flag := range in.Flags {
			for _, spellingID := range flag.Spellings {
				if _, ok := in.FlagSpellings[spellingID]; !ok {
					t.Fatalf("flag %v references inactive spelling %v", id, spellingID)
				}
			}
		}
		for id, form := range in.ArgumentForms {
			for _, termID := range form.Terms {
				if _, ok := in.ArgumentTerms[termID]; !ok {
					t.Fatalf("argument form %v references inactive term %v", id, termID)
				}
			}
		}
		for _, entry := range in.CommandEntries {
			if _, ok := in.Commands[entry.Parent]; !ok {
				t.Fatalf("Inspection entry references absent parent %v", entry.Parent)
			}
			for _, target := range entry.TargetPath {
				if _, ok := in.Commands[target]; !ok {
					t.Fatalf("Inspection entry references absent target %v", target)
				}
			}
		}
	}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "a"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v err=%v", inspection.Status, err)
	}
	names := flagNames(inspection, inspection.Selection.Command.Root)
	if !names["--alpha"] || names["--beta"] || !names["--common"] {
		t.Fatalf("Inspection profile flags = %v, want alpha+common only", names)
	}
	checkCommandClosure(inspection, "alpha-child")
	rootCommand := inspection.Commands[inspection.Selection.Command.Root]
	if rootCommand.Dialect == nil || rootCommand.Dialect.CommandMatching != cli.NameMatchingExact {
		t.Fatalf("Inspection profile a dialect = %#v, want exact command matching", rootCommand.Dialect)
	}
	other, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "b"}})
	if err != nil || other.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect profile b: status=%v err=%v", other.Status, err)
	}
	otherNames := flagNames(other, other.Selection.Command.Root)
	if !otherNames["--beta"] || otherNames["--alpha"] || !otherNames["--common"] {
		t.Fatalf("Inspection profile b flags = %v, want beta+common only", otherNames)
	}
	checkCommandClosure(other, "beta-child")
	otherRoot := other.Commands[other.Selection.Command.Root]
	if otherRoot.Dialect == nil || otherRoot.Dialect.CommandMatching != cli.NameMatchingUniquePrefix {
		t.Fatalf("Inspection profile b dialect = %#v, want unique-prefix command matching", otherRoot.Dialect)
	}
}

func TestInspectionExposesSelectedGrammarProfileIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Alpha   bool
		Beta    bool
	}
	definition := cli.Definition[config]{
		Name: "profile-identity",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("a", "a")
				builder.Value("b", "b")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "a")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Alpha).Long("alpha")
				})
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Beta).Long("beta")
				})
			})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app).Schema()
	rootSchema := schema.Commands[schema.Root]
	if rootSchema.Profiles == nil {
		t.Fatal("fixture root has no grammar profiles")
	}
	var alpha, beta cli.GrammarProfileID
	for id, profile := range rootSchema.Profiles.Profiles {
		switch profile.Value {
		case "a":
			alpha = id
		case "b":
			beta = id
		}
	}
	if alpha == 0 || beta == 0 || alpha == beta {
		t.Fatalf("profile identities = a:%v b:%v", alpha, beta)
	}

	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "b"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v err=%v", inspection.Status, err)
	}
	rootID := inspection.Selection.Command.Root
	rootInspection, ok := inspection.Commands[rootID]
	if !ok {
		t.Fatalf("selected root %v is absent from Inspection.Commands", rootID)
	}
	if rootInspection.Profile != beta {
		t.Fatalf("selected root profile = %v, want nonzero case %v", rootInspection.Profile, beta)
	}
	for id, command := range inspection.Commands {
		if id == rootID {
			continue
		}
		if command.Profile != 0 {
			t.Fatalf("unselected command %v profile = %v, want zero", id, command.Profile)
		}
	}

	alphaInspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", "a"}})
	if err != nil || alphaInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect(--profile a) status=%v err=%v", alphaInspection.Status, err)
	}
	if got := alphaInspection.Commands[alphaInspection.Selection.Command.Root].Profile; got != alpha {
		t.Fatalf("selected root profile = %v, want nonzero case %v", got, alpha)
	}
}

func TestInspectionDefaultCandidatesPreserveAuthoredOrderAcrossCompiles(t *testing.T) {
	t.Parallel()
	type config struct{ Selector string }
	definition := cli.Definition[config]{
		Name: "default-order",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			first := cli.Command[struct{}]{Name: "first"}
			root.Subcommands.Command(first).DefaultWhen(root.When.Matches(selector, "a"))
			second := cli.Command[struct{}]{Name: "second"}
			root.Subcommands.Command(second).DefaultWhen(root.When.Matches(selector, ".*"))
		},
	}
	want := []string{"first", "second"}
	for attempt := range 32 {
		app := inspectionMustCompilePublic(t, definition)
		inspection, _ := app.Inspect(t.Context(), cli.InspectionRequest{})
		rootID := inspection.Selection.Command.Root
		root, ok := inspection.Commands[rootID]
		if !ok {
			t.Fatalf("attempt %d: selected root %v is absent from Inspection.Commands", attempt, rootID)
		}
		if root.DefaultSelection.Outcome != cli.DefaultCommandSelectionAmbiguous {
			t.Fatalf("attempt %d: default outcome = %v, want ambiguous", attempt, root.DefaultSelection.Outcome)
		}
		candidates := root.DefaultSelection.Candidates
		if !slices.Equal(candidates, root.CommandDefaults) {
			t.Fatalf("attempt %d: candidates %v differ from authored CommandDefaults %v", attempt, candidates, root.CommandDefaults)
		}
		names := make([]string, len(candidates))
		for index, id := range candidates {
			record, ok := inspection.CommandDefaults[id]
			if !ok {
				t.Fatalf("attempt %d: candidate %v is absent from CommandDefaults", attempt, id)
			}
			target, ok := inspection.Commands[record.Target]
			if !ok {
				t.Fatalf("attempt %d: candidate %v target %v is absent", attempt, id, record.Target)
			}
			names[index] = target.Name
		}
		if !slices.Equal(names, want) {
			t.Fatalf("attempt %d: candidate target order = %v, want authored order %v", attempt, names, want)
		}
	}
}
