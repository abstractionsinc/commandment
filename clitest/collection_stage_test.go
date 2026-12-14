package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCollectionProofRequiresCompletedStage(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	ready := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	proofApp := proofBoundaryProviderApplication(t)
	failed := clitest.Inspect(ctx, proofApp, cli.InspectionRequest{})
	root := clitest.RootCommand()
	admission := clitest.ExecutionAdmission()
	admissionChecks := []clitest.InspectionExpectation{admission.MiddlewareExactly(), admission.SignalPoliciesExactly(), admission.SignalEndpointsExactly()}
	defaultChecks := []clitest.InspectionExpectation{root.DefaultCandidatesExactly(), root.ApplicableDefaultsExactly(), root.BlockedDefaultsExactly()}
	formChecks := []clitest.InspectionExpectation{root.MatchingArgumentFormsExactly(), root.BlockedArgumentFormsExactly(), root.FailedArgumentFormsExactly()}
	i, err := ready.Inspection()
	r := i.Commands[i.CommandOrder[0]]
	if err != nil {
		t.Fatal("invalid completed stage premise (check 1): err is non-nil, want nil")
	}
	if i.ExecutionAdmission.Status != cli.ExecutionAdmissionReady {
		t.Fatalf("invalid completed stage premise (check 2): i.ExecutionAdmission.Status = %v, want %v", i.ExecutionAdmission.Status, cli.ExecutionAdmissionReady)
	}
	if r.DefaultSelection.Outcome != cli.DefaultCommandSelectionNone {
		t.Fatal("invalid completed stage premise (check 3): r.DefaultSelection.Outcome != cli.DefaultCommandSelectionNone = true, want false")
	}
	if r.ArgumentFormSelection.Outcome != cli.ArgumentFormSelectionNoForms {
		t.Fatal("invalid completed stage premise (check 4): r.ArgumentFormSelection.Outcome != cli.ArgumentFormSelectionNoForms = true, want false")
	}

	ready.Require(t, admissionChecks...)
	ready.Require(t, defaultChecks...)
	ready.Require(t, formChecks...)
	f, err := failed.Inspection()
	if err == nil {
		t.Fatal("invalid blocked stage premise (check 1): err is nil, want non-nil")
	}
	if f.Truncated {
		t.Fatal("invalid blocked stage premise (check 2): f.Truncated = true, want false")
	}
	if f.ExecutionAdmission.Status != cli.ExecutionAdmissionBlocked {
		t.Fatalf("invalid blocked stage premise (check 3): f.ExecutionAdmission.Status = %v, want %v", f.ExecutionAdmission.Status, cli.ExecutionAdmissionBlocked)
	}
	if f.Commands[f.CommandOrder[0]].DefaultSelection.Outcome != cli.DefaultCommandSelectionUnknown {
		t.Fatal("invalid blocked stage premise (check 4): f.Commands[f.CommandOrder[0]].DefaultSelection.Outcome != cli.DefaultCommandSelectionUnknown = true, want false")
	}

	// A bypassed default and an unrelated grammar failure are separately
	// observable NotEvaluated states, not completed empty evaluations.
	selectionDefinition := cli.Definition[struct{}]{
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
				Declare: func(leaf *cli.CommandBuilder[struct{}]) {
					leaf.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) { form.Literal("fixed") })
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	selectionApp := clitest.Compile(t, selectionDefinition)
	request := cli.InspectionRequest{
		Args: []string{"leaf", "fixed"},
	}
	bypassed := clitest.Inspect(ctx, selectionApp, request)
	b, err := bypassed.Inspection()
	if err != nil {
		t.Fatal("invalid bypassed default premise (check 1): err is non-nil, want nil")
	}
	if b.Truncated {
		t.Fatal("invalid bypassed default premise (check 2): b.Truncated = true, want false")
	}
	if len(b.Commands[b.CommandOrder[0]].CommandDefaults) != 1 {
		t.Fatalf("invalid bypassed default premise (check 3): len(b.Commands[b.CommandOrder[0]].CommandDefaults) = %d, want %d", len(b.Commands[b.CommandOrder[0]].CommandDefaults), 1)
	}
	if b.Commands[b.CommandOrder[0]].DefaultSelection.Outcome != cli.DefaultCommandSelectionNotEvaluated {
		t.Fatal("invalid bypassed default premise (check 4): b.Commands[b.CommandOrder[0]].DefaultSelection.Outcome != cli.DefaultCommandSelectionNotEvaluated = true, want false")
	}

	bypassed.Require(t, root.DefaultSelectionOutcome(cli.DefaultCommandSelectionNotEvaluated))
	rejectedRequest := cli.InspectionRequest{
		Args: []string{"leaf", "--unknown"},
	}
	rejected := clitest.Inspect(ctx, selectionApp, rejectedRequest)
	x, err := rejected.Inspection()
	leaf := root.Command("leaf")
	if err == nil {
		t.Fatal("invalid argument stage premise (check 1): err is nil, want non-nil")
	}
	if x.Truncated {
		t.Fatal("invalid argument stage premise (check 2): x.Truncated = true, want false")
	}
	if x.Commands[x.Selection.Command.Selected].ArgumentFormSelection.Outcome != cli.ArgumentFormSelectionNotEvaluated {
		t.Fatal("invalid argument stage premise (check 3): x.Commands[x.Selection.Command.Selected].ArgumentFormSelection.Outcome != cli.ArgumentFormSelectionNotEvaluated = true, want false")
	}
	if len(x.Commands[x.Selection.Command.Selected].ArgumentForms) != 1 {
		t.Fatalf("invalid argument stage premise (check 4): len(x.Commands[x.Selection.Command.Selected].ArgumentForms) = %d, want %d", len(x.Commands[x.Selection.Command.Selected].ArgumentForms), 1)
	}

	grammarFailure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	rejected.Require(t, grammarFailure, leaf.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionNotEvaluated))
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
	failed.Require(t, failure)
}

func TestProtectedCompletionRetainsSensitivityAndPublicSiblings(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:     "secret",
						Sensitive: true,
					}, {
						Value: "ordinary",
					}},
					Groups: []cli.CompletionGroup{{
						ID:        "private",
						Label:     "private-label",
						Sensitive: true,
					}, {
						ID: "public",
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Item)
			completion := flag.CompleteBy(complete)
			completion.Long("item")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--item", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(completion.Items) != 2 {
		t.Fatalf("got %d completion items, want 2", len(completion.Items))
	}
	if len(completion.Groups) != 2 {
		t.Fatalf("got %d completion groups, want 2", len(completion.Groups))
	}
	protectedItem, publicItem, protectedGroup, publicGroup := -1, -1, -1, -1
	for j, item := range completion.Items {
		if item.Sensitive {
			protectedItem = j
		} else if item.Value == "ordinary" {
			publicItem = j
		}
	}
	for j, group := range completion.Groups {
		if group.Sensitive {
			protectedGroup = j
		} else if group.ID == "public" {
			publicGroup = j
		}
	}
	if protectedItem < 0 {
		t.Fatal("missing protected item")
	}
	if publicItem < 0 {
		t.Fatal("missing public item")
	}
	if protectedGroup < 0 {
		t.Fatal("missing protected group")
	}
	if publicGroup < 0 {
		t.Fatal("missing public group")
	}
	item := clitest.CompletionItemAt(protectedItem)
	ordinary := clitest.CompletionItemAt(publicItem)
	group := clitest.CompletionGroupAt(protectedGroup)
	ordinaryGroup := clitest.CompletionGroupAt(publicGroup)
	publicChecks := []clitest.CompletionExpectation{
		item.Sensitive(),
		group.Sensitive(),
		ordinary.Value("ordinary"),
		ordinary.Description(""),
		ordinary.Detail(""),
		ordinary.SearchTermsExactly(),
		ordinary.CommitCharactersExactly(),
		ordinaryGroup.Label(""),
	}
	proof.Require(t, publicChecks...)
}
