package clitest_test

import (
	"context"
	"errors"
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

// These proofs use only consumer-facing APIs. The source law additionally
// requires that each selector carry only one private coordinate, which is
// established by the source-shape check in the assignment return.
func TestCoordinateFamiliesRetainExactAndScopedIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) {
				form.Literal("serve")
			})
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "leaf",
			}).Default()
			provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
				return nil
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	proofSchema := clitest.Schema(app)
	schema := proofSchema.Schema()
	if len(schema.CommandOrder) == 0 {
		t.Fatal("missing root command")
	}
	root := schema.Commands[schema.CommandOrder[0]]
	if len(root.ArgumentForms) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 1): len(root.ArgumentForms) = %d, want %d", len(root.ArgumentForms), 1)
	}
	if len(root.CommandDefaults) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 2): len(root.CommandDefaults) = %d, want %d", len(root.CommandDefaults), 1)
	}
	if len(root.CommandProviders) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 3): len(root.CommandProviders) = %d, want %d", len(root.CommandProviders), 1)
	}

	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		clitest.ArgumentFormByID(root.ArgumentForms[0]).Exists(),
		clitest.RootCommand().ArgumentFormAt(0).Exists(),
		clitest.CommandDefaultByID(root.CommandDefaults[0]).Exists(),
		clitest.RootCommand().DefaultAt(0).Exists(),
		clitest.CommandProviderByID(root.CommandProviders[0]).Exists(),
		clitest.RootCommand().ProviderAt(0).Exists(),
	}
	schema2.Require(t, schemaExpectations...)
}

func TestSelectionAndDiagnosticOriginIdentityPremises(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *struct{}) error { return nil }
			command := cli.Command[struct{}]{
				Name: "serve",
				Run:  run,
			}
			root.Subcommands.Command(command).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	defaultProof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	c, completionErr := completion.Completion()
	if completionErr != nil {
		t.Fatal("invalid completion default premise (check 1): completionErr is non-nil, want nil")
	}
	if c.Truncated {
		t.Fatal("invalid completion default premise (check 2): c.Truncated = true, want false")
	}
	if c.Partial {
		t.Fatal("invalid completion default premise (check 3): c.Partial = true, want false")
	}
	if len(c.Selection.Steps) != 1 {
		t.Fatalf("invalid completion default premise (check 4): len(c.Selection.Steps) = %d, want %d", len(c.Selection.Steps), 1)
	}
	if c.Selection.Steps[0].Kind != cli.CommandSelectionStepDefault {
		t.Fatalf("invalid completion default premise (check 5): c.Selection.Steps[0].Kind = %v, want %v", c.Selection.Steps[0].Kind, cli.CommandSelectionStepDefault)
	}
	if c.Selection.Steps[0].Default == 0 {
		t.Fatal("invalid completion default premise (check 6): c.Selection.Steps[0].Default == 0 = true, want false")
	}

	explicitRequest := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	explicit := clitest.Inspect(ctx, app, explicitRequest)
	d, err := defaultProof.Inspection()
	e, explicitErr := explicit.Inspection()
	if err != nil {
		t.Fatal("invalid selection premise (check 1): err is non-nil, want nil")
	}
	if explicitErr != nil {
		t.Fatal("invalid selection premise (check 2): explicitErr is non-nil, want nil")
	}
	if len(d.Selection.Command.Steps) != 1 {
		t.Fatalf("invalid selection premise (check 3): len(d.Selection.Command.Steps) = %d, want %d", len(d.Selection.Command.Steps), 1)
	}
	if len(e.Selection.Command.Steps) != 1 {
		t.Fatalf("invalid selection premise (check 4): len(e.Selection.Command.Steps) = %d, want %d", len(e.Selection.Command.Steps), 1)
	}
	if d.Selection.Command.Steps[0].Default == 0 {
		t.Fatal("invalid selection premise (check 5): d.Selection.Command.Steps[0].Default == 0 = true, want false")
	}
	if e.Selection.Command.Steps[0].Entry == 0 {
		t.Fatal("invalid selection premise (check 6): e.Selection.Command.Steps[0].Entry == 0 = true, want false")
	}
	if e.Selection.Command.Steps[0].Input == (cli.InputOriginID{}) {
		t.Fatal("invalid selection premise (check 7): e.Selection.Command.Steps[0].Input == (cli.InputOriginID{}) = true, want false")
	}

	explicitStep := clitest.CommandEntryByID(e.Selection.Command.Steps[0].Entry).SelectionStep()
	explicit.Require(t, clitest.SelectionStepsExactly(explicitStep.From(clitest.TokenAt(0).Origin())))
	badRequest := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	bad := clitest.Inspect(ctx, app, badRequest)
	_, badErr := bad.Inspection()
	if badErr == nil {
		t.Fatal("invalid diagnostic premise")
	}
	diagnostics := clitest.Diagnostics(badErr)
	diagnostics.Require(t, clitest.DiagnosticAt(0).Present())
}

func TestFailedProviderLeavesDefaultSelectionUnknown(t *testing.T) {
	t.Parallel()
	app := proofBoundaryProviderApplication(t)
	request := cli.InspectionRequest{}
	result := clitest.Inspect(t.Context(), app, request)
	inspection, err := result.Inspection()
	if err == nil || inspection.Truncated || len(inspection.CommandOrder) == 0 {
		t.Fatalf("want failed untruncated inspection with a root, got error %v, truncated %t, commands %d",
			err, inspection.Truncated, len(inspection.CommandOrder))
	}
	root := inspection.Commands[inspection.CommandOrder[0]]
	if root.NamespaceCompleteness != cli.CommandNamespaceIncomplete ||
		len(root.CommandDefaults) != 1 ||
		root.DefaultSelection.Outcome != cli.DefaultCommandSelectionUnknown {
		t.Fatalf("namespace %v, defaults %d, selection %v, want incomplete, one, unknown",
			root.NamespaceCompleteness, len(root.CommandDefaults), root.DefaultSelection.Outcome)
	}
	if _, exists := inspection.Values[cli.ValueID(77)]; exists {
		t.Fatal("unexpected observed value 77")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()
	result.Require(t, clitest.FailsWith(diagnostic))
}

func proofBoundaryProviderApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			leaf := cli.Command[configuration]{
				Name: "leaf",
			}
			root.Subcommands.Command(leaf).Default()
			provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return errors.New("provider failed to resolve command namespace")
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	return clitest.Compile(t, definition)
}

func TestDefaultSelectionLocatorParity(t *testing.T) {
	t.Parallel()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			leaf := cli.Command[configuration]{
				Name: "leaf",
			}
			root.Subcommands.Command(leaf).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("expected completed default-command selection (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("expected completed default-command selection (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.CommandDefaults) != 1 {
		t.Fatalf("expected one default: %+v", root)
	}
	byID := clitest.CommandDefaultByID(root.CommandDefaults[0]).Selected()
	byIndex := clitest.RootCommand().DefaultAt(0).Selected()
	proof.Require(t, byID, byIndex)
}

// A failed provider can leave the command namespace incomplete without
// truncating the artifact. Do not treat either condition as the other.
func TestIncompleteNamespacePreservesNestedProofStatus(t *testing.T) {
	t.Parallel()
	app := func(failing bool) cli.Application {
		definition := cli.Definition[struct{}]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				if failing {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
						return errors.New("namespace provider failure")
					}
					root.Subcommands.CommandsFrom(provideCommands)
				}
			},
		}
		return clitest.Compile(t, definition)
	}
	partialApp := app(true)
	ctx := t.Context()
	partial := clitest.Inspect(ctx, partialApp, cli.InspectionRequest{})
	observation, err := partial.Inspection()
	rootID := partialApp.Schema().Root
	if err == nil {
		t.Fatal("invalid incomplete namespace premise (check 1): err is nil, want non-nil")
	}
	if observation.Truncated {
		t.Fatal("invalid incomplete namespace premise (check 2): observation.Truncated = true, want false")
	}
	if observation.Commands[rootID].NamespaceCompleteness == cli.CommandNamespaceComplete {
		t.Fatal("invalid incomplete namespace premise (check 3): observation.Commands[rootID].NamespaceCompleteness == cli.CommandNamespaceComplete = true, want false")
	}

	completeApp := app(false)
	complete := clitest.Inspect(ctx, completeApp, cli.InspectionRequest{})
	observedComplete, err := complete.Inspection()
	if err != nil {
		t.Fatal("invalid complete namespace premise (check 1): err is non-nil, want nil")
	}
	if observedComplete.Commands[completeApp.Schema().Root].NamespaceCompleteness != cli.CommandNamespaceComplete {
		t.Fatal("invalid complete namespace premise (check 2): observedComplete.Commands[completeApp.Schema().Root].NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
	}

	root := clitest.RootCommand()
	condition := root.ConditionAt(0).Expression()
	shortcut := root.Shortcut("alias")
	complete.Require(t, condition.DoesNotExist(), shortcut.DoesNotExist())
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	partial.Require(t, failure)
}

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
