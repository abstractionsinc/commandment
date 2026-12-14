package clitest_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func selectionApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extsel",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "status",
			})
		},
	}
	return clitest.Compile(t, definition)
}

func incompleteSelectionApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extsel-incomplete",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				return os.ErrDeadlineExceeded
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	return clitest.Compile(t, definition)
}

func actionApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name:    "extaction",
		Release: cli.Release.Ordered("v2.0.0", "v2.0.0"),
	}
	return clitest.Compile(t, definition)
}

func defaultApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extdefault",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			}).Default()
		},
	}
	return clitest.Compile(t, definition)
}

func conditionalDefaultApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Selector string }
	definition := cli.Definition[config]{
		Name: "extconditional",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			root.Subcommands.Command(cli.Command[config]{
				Name: "first",
			}).DefaultWhen(root.When.Matches(selector, "a"))
			root.Subcommands.Command(cli.Command[config]{
				Name: "second",
			}).DefaultWhen(root.When.Matches(selector, "b"))
		},
	}
	return clitest.Compile(t, definition)
}

func blockedDefaultApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Gate string }
	definition := cli.Definition[config]{
		Name: "extblocked",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "off")
			command := cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.AvailableWhen(child.When.Equal(gate, "on"))
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	return clitest.Compile(t, definition)
}

func ambiguousDefaultApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Selector string }
	definition := cli.Definition[config]{
		Name: "extambiguous",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			root.Subcommands.Command(cli.Command[config]{
				Name: "first",
			}).DefaultWhen(root.When.Matches(selector, "a"))
			root.Subcommands.Command(cli.Command[config]{
				Name: "second",
			}).DefaultWhen(root.When.Matches(selector, ".*"))
		},
	}
	return clitest.Compile(t, definition)
}

func argumentFormsApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ First, Second string }
	definition := cli.Definition[config]{
		Name: "extforms",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(first, "first") })
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.ValueFor(second, "second") })
		},
	}
	return clitest.Compile(t, definition)
}

func literalFormApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "extliteral",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("fixed") })
		},
	}
	return clitest.Compile(t, definition)
}

func selectionGrammarProfileApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct {
		Profile string
		Verbose bool
	}
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("one", "one")
		values.Value("two", "two")
	})
	definition := cli.Definition[config]{
		Name: "extprofile",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "one")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[config]) {
					active.Subcommands.Command(cli.Command[config]{
						Name: "alpha",
					})
				})
				cases.Case("two", func(active *cli.CommandBuilder[config]) {
					active.Subcommands.Command(cli.Command[config]{
						Name: "beta",
					})
				})
				cases.Default(func(active *cli.CommandBuilder[config]) {
					active.Flags.Bool(&active.Config.Verbose).Long("verbose")
				})
			})
		},
	}
	return clitest.Compile(t, definition)
}

func shortcutApplication(t *testing.T) cli.Application {
	t.Helper()
	type rootConfig struct{}
	type childConfig struct{ Mode, Name string }
	definition := cli.Definition[rootConfig]{
		Name: "extshortcut",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			command := cli.Command[childConfig]{
				Name: "serve",
				Declare: func(serve *cli.CommandBuilder[childConfig]) {
					mode := serve.Values.String(&serve.Config.Mode)
					name := serve.Values.String(&serve.Config.Name)
					serve.Flags.ValueFor(mode).Long("mode")
					shortcut := serve.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--mode", "fast"},
					})
					shortcut.Default(name, "safe")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func TestSelectionPathStepsAndCommandFacts(t *testing.T) {
	t.Parallel()

	app := selectionApplication(t)
	root := clitest.RootCommand()
	serve := clitest.Command("serve")
	status := clitest.Command("status")
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(root, serve),
		clitest.SelectionStepsExactly(serve.CanonicalEntry().SelectionStep().Selects(root, serve)),
		serve.Selected(),
		status.NotSelected(),
	}
	proof.Require(t, inspectionExpectations2...)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if selection := inspection.Selection.Command; len(selection.Path) != 2 || inspection.Commands[selection.Selected].Name != "serve" {
		t.Fatalf("selection path = %#v", selection)
	}
	{
		steps := inspection.Selection.Command.Steps
		if len(steps) != 1 {
			t.Fatalf("selection steps (check 1): len(steps) = %d, want %d", len(steps), 1)
		}
		if steps[0].Kind != cli.CommandSelectionStepEntry {
			t.Fatalf("selection steps (check 2): steps[0].Kind = %v, want %v", steps[0].Kind, cli.CommandSelectionStepEntry)
		}
		if len(steps[0].Commands) != 2 {
			t.Fatalf("selection steps (check 3): len(steps[0].Commands) = %d, want %d", len(steps[0].Commands), 2)
		}
	}

	incomplete := incompleteSelectionApplication(t)
	incompleteProof := clitest.Inspect(ctx, incomplete, cli.InspectionRequest{
		Args: []string{"serve"},
	})
	incompleteProof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()),
	)
}

func TestSelectionActionFacts(t *testing.T) {
	t.Parallel()

	app := actionApplication(t)
	root := clitest.RootCommand()
	versionEntry := root.ActionEntries(cli.InvocationActionVersion).Long("--version")
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--version"},
	}
	version := clitest.Inspect(ctx, app, request)
	inspectionExpectations4 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionVersion).Selected(),
		clitest.InvocationAction(cli.InvocationActionVersion).Trigger(cli.InvocationActionTriggerEntry),
		clitest.InvocationAction(cli.InvocationActionVersion).SelectedEntry(versionEntry),
		clitest.InvocationAction(cli.InvocationActionVersion).TriggeredBy(clitest.TokenAt(0).Origin()),
		clitest.InvocationAction(cli.InvocationActionHelp).NotSelected(),
	}
	version.Require(t, inspectionExpectations4...)
	inspection, err := version.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if inspection.Selection.Action.Entry == 0 {
		t.Fatal("version action (check 1): inspection.Selection.Action.Entry == 0 = true, want false")
	}
	if inspection.Selection.Action.Input == (cli.InputOriginID{}) {
		t.Fatal("version action (check 2): inspection.Selection.Action.Input == (cli.InputOriginID{}) = true, want false")
	}

	proof5Request := cli.InspectionRequest{
		Args: []string{"--help"},
	}
	proof5 := clitest.Inspect(ctx, app, proof5Request)
	inspectionExpectations5 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.InvocationAction(cli.InvocationActionHelp).Trigger(cli.InvocationActionTriggerEntry),
		clitest.InvocationAction(cli.InvocationActionVersion).NotSelected(),
	}
	proof5.Require(t, inspectionExpectations5...)
	proof6Request := cli.InspectionRequest{
		Args: []string{"help"},
	}
	proof6 := clitest.Inspect(ctx, app, proof6Request)
	inspectionExpectations6 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.InvocationAction(cli.InvocationActionHelp).Trigger(cli.InvocationActionTriggerCommand),
	}
	proof6.Require(t, inspectionExpectations6...)
}

func TestSelectionDefaultOutcomes(t *testing.T) {
	t.Parallel()

	conditional := conditionalDefaultApplication(t)
	root := clitest.RootCommand()
	first := clitest.Command("first")
	schema2 := clitest.Schema(conditional)
	schemaExpectations := []clitest.SchemaExpectation{
		root.DefaultsExactly(root.DefaultAt(0), root.DefaultAt(1)),
		root.DefaultAt(0).Target(first),
		root.DefaultAt(0).Exists(),
		root.DefaultAt(0).Reachability(cli.ReachabilityUnknown),
		root.DefaultAt(0).Origin(cli.DeclarationOriginApplication),
		root.DefaultAt(0).Condition().Exists(),
		root.DefaultAt(0).Condition().Pattern("a"),
		root.DefaultAt(1).Condition().Pattern("b"),
	}
	schema2.Require(t, schemaExpectations...)
	reference := clitest.Reference(conditional, cli.ReferenceOptions{})
	expectations := []clitest.ReferenceExpectation{
		root.DefaultAt(0).Target(first),
		root.DefaultAt(0).Exists(),
		root.DefaultAt(0).Reachability(cli.ReachabilityUnknown),
	}
	reference.Require(t, expectations...)
	ctx := t.Context()
	conditionalProof := clitest.Inspect(ctx, conditional, cli.InspectionRequest{})
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.DefaultAt(0).Target(first),
		root.DefaultAt(0).Exists(),
		root.DefaultAt(0).Reachability(cli.ReachabilityUnknown),
		clitest.SelectionPathExactly(root, first),
		clitest.SelectionStepsExactly(root.DefaultAt(0).SelectionStep().Selects(root, first)),
		root.DefaultSelectionOutcome(cli.DefaultCommandSelectionSelected),
	}
	conditionalProof.Require(t, inspectionExpectations3...)
	inspection, err := conditionalProof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	conditionalRoot := inspection.Commands[inspection.Selection.Command.Root]
	var satisfiedID, unsatisfiedID cli.CommandDefaultID
	for id, commandDefault := range inspection.CommandDefaults {
		if commandDefault.Parent != conditionalRoot.ID {
			continue
		}
		switch commandDefault.ConditionOutcome {
		case cli.EvaluationOutcomeSatisfied:
			satisfiedID = id
		case cli.EvaluationOutcomeUnsatisfied:
			unsatisfiedID = id
		case cli.EvaluationOutcomeUnknown, cli.EvaluationOutcomeSkipped, cli.EvaluationOutcomeFailed:
			// The fixture declares only satisfied and unsatisfied conditions; every
			// other evaluation outcome is not a conditional default candidate.
		}
	}
	if satisfiedID == 0 {
		t.Fatal("conditional defaults (check 1): satisfiedID == 0 = true, want false")
	}
	if unsatisfiedID == 0 {
		t.Fatal("conditional defaults (check 2): unsatisfiedID == 0 = true, want false")
	}

	{
		got := conditionalRoot.DefaultSelection
		if got.Outcome != cli.DefaultCommandSelectionSelected {
			t.Fatal("conditional default selection (check 1): got.Outcome != cli.DefaultCommandSelectionSelected = true, want false")
		}
		if len(got.Candidates) != 2 {
			t.Fatalf("conditional default selection (check 2): len(got.Candidates) = %d, want %d", len(got.Candidates), 2)
		}
		if len(got.Applicable) != 1 {
			t.Fatalf("conditional default selection (check 3): len(got.Applicable) = %d, want %d", len(got.Applicable), 1)
		}
		if len(got.Blocked) != 0 {
			t.Fatalf("conditional default selection (check 4): len(got.Blocked) = %d, want %d", len(got.Blocked), 0)
		}
		if got.Selected != satisfiedID {
			t.Fatal("conditional default selection (check 5): got.Selected != satisfiedID = true, want false")
		}
		if !slices.Contains(got.Candidates, satisfiedID) {
			t.Fatal("conditional default selection (check 6): !slices.Contains(got.Candidates, satisfiedID) = true, want false")
		}
		if !slices.Contains(got.Candidates, unsatisfiedID) {
			t.Fatal("conditional default selection (check 7): !slices.Contains(got.Candidates, unsatisfiedID) = true, want false")
		}
	}

	inspectionExpectations4 := []clitest.InspectionExpectation{
		clitest.CommandDefaultByID(satisfiedID).Selected(),
		clitest.CommandDefaultByID(satisfiedID).ConditionOutcome(cli.EvaluationOutcomeSatisfied),
		clitest.CommandDefaultByID(unsatisfiedID).NotSelected(),
		clitest.CommandDefaultByID(unsatisfiedID).ConditionOutcome(cli.EvaluationOutcomeUnsatisfied),
	}
	conditionalProof.Require(t, inspectionExpectations4...)
	// An explicit command bypasses default selection; the aggregate outcome
	// distinguishes bypass from evaluated-with-none.
	request := cli.InspectionRequest{
		Args: []string{"first"},
	}
	proof4 := clitest.Inspect(ctx, conditional, request)
	inspectionExpectations5 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.DefaultSelectionOutcome(cli.DefaultCommandSelectionNotEvaluated),
	}
	proof4.Require(t, inspectionExpectations5...)

	blocked := blockedDefaultApplication(t)
	proof5 := clitest.Inspect(ctx, blocked, cli.InspectionRequest{})
	inspectionExpectations6 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticBlockedCommandDefault).Present()),
		root.DefaultSelectionOutcome(cli.DefaultCommandSelectionBlocked),
		root.DefaultCandidatesExactly(root.DefaultAt(0)),
		root.ApplicableDefaultsExactly(root.DefaultAt(0)),
		root.BlockedDefaultsExactly(root.DefaultAt(0)),
		root.DefaultAt(0).NotSelected(),
	}
	proof5.Require(t, inspectionExpectations6...)

	ambiguous := ambiguousDefaultApplication(t)
	ambiguousProof := clitest.Inspect(ctx, ambiguous, cli.InspectionRequest{})
	inspectionExpectations7 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Present()),
		root.DefaultSelectionOutcome(cli.DefaultCommandSelectionAmbiguous),
	}
	ambiguousProof.Require(t, inspectionExpectations7...)
	ambiguousInspection, ambiguousErr := ambiguousProof.Inspection()
	if ambiguousErr == nil {
		t.Fatal("ambiguous Inspection() status (check 1): ambiguousErr is nil, want non-nil")
	}
	if ambiguousInspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("ambiguous Inspection() status (check 2): ambiguousInspection.Status = %v, want %v", ambiguousInspection.Status, cli.InspectionStatusRejected)
	}

	ambiguousRoot := ambiguousInspection.Commands[ambiguousInspection.Selection.Command.Root]
	{
		got := ambiguousRoot.DefaultSelection
		if got.Outcome != cli.DefaultCommandSelectionAmbiguous {
			t.Fatal("ambiguous default selection (check 1): got.Outcome != cli.DefaultCommandSelectionAmbiguous = true, want false")
		}
		if len(got.Candidates) != 2 {
			t.Fatalf("ambiguous default selection (check 2): len(got.Candidates) = %d, want %d", len(got.Candidates), 2)
		}
		if len(got.Applicable) != 2 {
			t.Fatalf("ambiguous default selection (check 3): len(got.Applicable) = %d, want %d", len(got.Applicable), 2)
		}
		if len(got.Blocked) != 0 {
			t.Fatalf("ambiguous default selection (check 4): len(got.Blocked) = %d, want %d", len(got.Blocked), 0)
		}
		if got.Selected != 0 {
			t.Fatal("ambiguous default selection (check 5): got.Selected != 0 = true, want false")
		}
	}

	for _, id := range ambiguousRoot.DefaultSelection.Candidates {
		inspectionExpectations8 := []clitest.InspectionExpectation{
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Present()),
			clitest.CommandDefaultByID(id).NotSelected(),
		}
		ambiguousProof.Require(t, inspectionExpectations8...)
	}

	plain := defaultApplication(t)
	plainSchema := clitest.Schema(plain)
	plainRef := clitest.Reference(plain, cli.ReferenceOptions{})
	plainProof := clitest.Inspect(ctx, plain, cli.InspectionRequest{})
	plainRaw := plainSchema.Schema()
	plainRoot := plainRaw.Commands[plainRaw.Root]
	if len(plainRoot.CommandDefaults) != 1 {
		t.Fatalf("invalid unconditional default premise: %+v", plainRoot.CommandDefaults)
	}
	plainDefault := plainRaw.CommandDefaults[plainRoot.CommandDefaults[0]]
	if plainDefault.Parent != plainRaw.Root || plainRaw.Commands[plainDefault.Target].Name != "serve" {
		t.Fatalf("invalid exact default target premise: %+v", plainDefault)
	}
	plainSchema.Require(t, clitest.CommandDefaultByID(plainDefault.ID).Target(clitest.CommandByID(plainDefault.Target)))
	for _, check := range []clitest.DeclarationExpectation{root.DefaultAt(0).Exists(), root.DefaultAt(0).Target(clitest.Command("serve")), root.DefaultAt(0).Reachability(cli.ReachabilityReachable), root.DefaultAt(0).Origin(cli.DeclarationOriginApplication)} {
		plainSchema.Require(t, check)
		plainRef.Require(t, check)
		plainProof.Require(t, check)
	}
	plainSchema.Require(t, root.DefaultsExactly(root.DefaultAt(0)))
	inspectionExpectations9 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.DefaultSelectionOutcome(cli.DefaultCommandSelectionSelected),
		root.DefaultAt(0).ConditionOutcome(cli.EvaluationOutcomeUnknown),
		root.DefaultAt(0).Selected(),
	}
	plainProof.Require(t, inspectionExpectations9...)
}

func TestSelectionArgumentFormOutcomes(t *testing.T) {
	t.Parallel()

	ambiguous := argumentFormsApplication(t)
	root := clitest.RootCommand()
	first, second := root.ArgumentFormAt(0), root.ArgumentFormAt(1)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"value"},
	}
	proof3 := clitest.Inspect(ctx, ambiguous, request)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionAmbiguous),
		root.MatchingArgumentFormsExactly(first, second),
		first.Outcome(cli.ArgumentFormOutcomeMatched),
		second.Outcome(cli.ArgumentFormOutcomeMatched),
	}
	proof3.Require(t, inspectionExpectations2...)

	literal := literalFormApplication(t)
	literalForm := root.ArgumentFormAt(0)
	proof4Request := cli.InspectionRequest{
		Args: []string{"fixed"},
	}
	proof4 := clitest.Inspect(ctx, literal, proof4Request)
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionSelected),
		root.MatchingArgumentFormsExactly(literalForm),
	}
	proof4.Require(t, inspectionExpectations3...)
	proof5Request := cli.InspectionRequest{
		Args: []string{"other"},
	}
	proof5 := clitest.Inspect(ctx, literal, proof5Request)
	inspectionExpectations4 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnexpectedArgument).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionNoMatch),
		root.MatchingArgumentFormsExactly(),
	}
	proof5.Require(t, inspectionExpectations4...)
	proof6Request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	proof6 := clitest.Inspect(ctx, literal, proof6Request)
	inspectionExpectations5 := []clitest.InspectionExpectation{
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionNotEvaluated),
	}
	proof6.Require(t, inspectionExpectations5...)
}

func TestGrammarProfileIdentityAndSelection(t *testing.T) {
	t.Parallel()

	app := selectionGrammarProfileApplication(t)
	proofSchema := clitest.Schema(app)
	schema := proofSchema.Schema()
	rootCommand := schema.Commands[schema.Root]
	if rootCommand.Profiles == nil {
		t.Fatal("fixture root has no grammar profiles")
	}
	var oneID, twoID, defaultID cli.GrammarProfileID
	for id, profile := range rootCommand.Profiles.Profiles {
		switch profile.Value {
		case "one":
			oneID = id
		case "two":
			twoID = id
		case "":
			defaultID = id
		}
	}
	if oneID == 0 || twoID == 0 || defaultID == 0 || oneID == twoID || oneID == defaultID || twoID == defaultID {
		t.Fatalf("profile identities = one:%v two:%v default:%v", oneID, twoID, defaultID)
	}
	root := clitest.RootCommand()
	expectations := []clitest.StaticDeclarationExpectation{
		root.GrammarProfile("one").Exists(),
		root.GrammarProfileAt(0).Exists(),
		root.GrammarProfile("one").Reachability(cli.ReachabilityReachable),
		root.GrammarProfilesExactly(root.GrammarProfile("one"), root.GrammarProfile("two")),
		root.DefaultGrammarProfile(root.GrammarProfile("")),
		clitest.GrammarProfileByID(oneID).Exists(),
		clitest.GrammarProfileByID(oneID).Reachability(cli.ReachabilityReachable),
		clitest.GrammarProfileByID(oneID).Origin(cli.DeclarationOriginApplication),
		clitest.GrammarProfileByID(defaultID).Exists(),
		clitest.GrammarProfileByID(999).DoesNotExist(),
	}
	for _, expectation := range expectations {
		proofSchema := clitest.Schema(app)
		proofSchema.Require(t, expectation)
		reference := clitest.Reference(app, cli.ReferenceOptions{})
		reference.Require(t, expectation)
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "one"},
	}
	proof2 := clitest.Inspect(ctx, app, request)
	actual, err := proof2.Inspection()
	if err != nil || actual.Truncated || actual.Commands[actual.Selection.Command.Selected].Profile != oneID {
		t.Fatalf("invalid profile selection premise: %v, %+v", err, actual.Selection.Command)
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.GrammarProfileByID(oneID).Selected(),
		clitest.GrammarProfileByID(twoID).NotSelected(),
		clitest.GrammarProfileByID(defaultID).NotSelected(),
	}
	proof2.Require(t, inspectionExpectations...)
}

func TestSelectionCommandShortcutLocatorsAndValues(t *testing.T) {
	t.Parallel()

	app := shortcutApplication(t)
	root := clitest.RootCommand()
	serve := clitest.Command("serve")
	quick := root.Shortcut("quick")
	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		quick.ShortcutDefaultCount(1),
		quick.ShortcutDefaultAt(0).Destination(serve.ValueAt(1)),
		quick.ShortcutDefaultAt(0).Value().Scalar().Text("safe"),
	}
	schema2.Require(t, schemaExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(root, serve),
		clitest.SelectionStepsExactly(quick.SelectionStep().Selects(root, serve)),
		quick.Selected(),
	}
	proof.Require(t, inspectionExpectations...)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	{
		steps := inspection.Selection.Command.Steps
		if len(steps) != 1 {
			t.Fatalf("shortcut selection step (check 1): len(steps) = %d, want %d", len(steps), 1)
		}
		if steps[0].Entry == 0 {
			t.Fatal("shortcut selection step (check 2): steps[0].Entry == 0 = true, want false")
		}
		if steps[0].Kind != cli.CommandSelectionStepEntry {
			t.Fatalf("shortcut selection step (check 3): steps[0].Kind = %v, want %v", steps[0].Kind, cli.CommandSelectionStepEntry)
		}
	}
}
