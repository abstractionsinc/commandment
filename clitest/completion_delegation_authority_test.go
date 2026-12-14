package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProtectedDelegationRetainsOnlyAuthorizedFacts(t *testing.T) {
	t.Parallel()
	type config struct{ Rest []string }
	const argument = "protected-delegation-argument"
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			text := cli.Value.String()
			rest := root.Values.Sequence(&root.Config.Rest, text)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				delegate := func(_ context.Context, _ *config, req cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
					args := append([]string(nil), req.Args...)
					delegation := cli.CompletionDelegation{
						Args:      args,
						Cursor:    req.Cursor,
						Sensitive: true,
					}
					return delegation, nil
				}
				arity := cli.Count.ZeroOrMore()
				term := form.Remainder(rest, "rest", arity)
				term.DelegateCompletionBy(delegate)
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{argument},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     len(argument),
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Delegation: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if completion.Delegation == nil {
		t.Fatal("missing delegation")
	}
	if !completion.Delegation.Sensitive {
		t.Fatal("delegation is not sensitive")
	}
	wantArgs := []string{argument}
	if !slices.Equal(completion.Delegation.Args, wantArgs) {
		t.Fatal("unexpected delegation arguments")
	}
	if completion.Delegation.Cursor != request.Cursor {
		t.Fatalf("unexpected delegation cursor: %+v", completion.Delegation.Cursor)
	}
	if completion.Partial {
		t.Fatal("delegation is partial")
	}
	if completion.Truncated {
		t.Fatal("delegation is truncated")
	}
	if len(completion.Items) != 0 {
		t.Fatalf("delegation published %d items, want none", len(completion.Items))
	}
	if len(completion.NativeRequests) != 0 {
		t.Fatalf("delegation published %d native requests, want none", len(completion.NativeRequests))
	}
	delegation := clitest.CompletionDelegation()
	publicChecks := []clitest.CompletionExpectation{
		delegation.Present(),
		delegation.Sensitive(),
		delegation.ArgsExactly(argument),
		delegation.Cursor(request.Cursor),
		clitest.CompletionItemsExactly(),
		clitest.CompletionNativeRequestsExactly(),
	}
	proof.Require(t, publicChecks...)
}

func TestArgumentCompletionTargetCoordinates(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			cmd := cli.Command[config]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[config]) {
					value := child.Values.String(&child.Config.Item)
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Literal("choose")
						complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							contribution := cli.CompletionContribution{
								Candidates: []cli.CompletionCandidate{{
									Value: "alpha",
								}},
							}
							return contribution, nil
						}
						term := form.ValueFor(value, "item")
						term.CompleteBy(complete)
					})
				},
			}
			root.Subcommands.Command(cmd)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"serve", "choose", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if completion.Partial {
		t.Fatal("completion is partial")
	}
	if completion.Truncated {
		t.Fatal("completion is truncated")
	}
	if len(completion.Targets) != 1 {
		t.Fatalf("got %d completion targets, want 1", len(completion.Targets))
	}
	observedTarget := completion.Targets[0]
	if observedTarget.Name != "item" {
		t.Fatalf("target name: got %q, want item", observedTarget.Name)
	}
	if observedTarget.TermIndex != 1 {
		t.Fatalf("term index: got %d, want 1", observedTarget.TermIndex)
	}
	if observedTarget.ArgumentFormID == 0 {
		t.Fatal("target lacks argument-form identity")
	}
	path := []string{"serve"}
	if !slices.Equal(observedTarget.CommandPath, path) {
		t.Fatalf("command path: got %v, want %v", observedTarget.CommandPath, path)
	}
	if observedTarget.Command != completion.Selection.Selected {
		t.Fatalf("target command: got %v, want selected %v", observedTarget.Command, completion.Selection.Selected)
	}
	if len(completion.Selection.Steps) != 1 {
		t.Fatalf("got %d selection steps, want 1", len(completion.Selection.Steps))
	}
	step := completion.Selection.Steps[0]
	if step.Kind != cli.CommandSelectionStepEntry {
		t.Fatalf("selection step kind: got %v, want entry", step.Kind)
	}
	if step.Entry == 0 {
		t.Fatalf("selection step lacks entry identity")
	}
	if step.Input == (cli.InputOriginID{}) {
		t.Fatalf("selection step lacks input identity")
	}
	selectedPath := []cli.CommandID{completion.Selection.Root, completion.Selection.Selected}
	if !slices.Equal(completion.Selection.Path, selectedPath) {
		t.Fatalf("selection path: got %v, want %v", completion.Selection.Path, selectedPath)
	}
	origin, ok := completion.Origins[step.Input]
	if !ok {
		t.Fatalf("missing selection input %v", step.Input)
	}
	if origin.Span.Source == (cli.InputSourceID{}) {
		t.Fatal("selection input lacks a source identity")
	}
	if !slices.Equal(step.Commands, completion.Selection.Path) {
		t.Fatalf("step commands: got %v, want %v", step.Commands, completion.Selection.Path)
	}
	source, ok := completion.Sources[origin.Span.Source]
	if !ok {
		t.Fatalf("missing argument source %v", origin.Span.Source)
	}
	if source.Kind != cli.InputKindArguments {
		t.Fatalf("source kind: got %v, want arguments", source.Kind)
	}
	root := clitest.CommandByID(completion.Selection.Root)
	child := clitest.CommandByID(completion.Selection.Selected)
	entry := clitest.CommandEntryByID(step.Entry)
	input := clitest.InputOriginByID(step.Input)
	var wrongInput cli.InputOriginID
	for id, candidate := range completion.Origins {
		if id == step.Input {
			continue
		}
		if candidate.Span.Source != origin.Span.Source {
			continue
		}
		if candidate.Span.Entry == origin.Span.Entry {
			continue
		}
		wrongInput = id
		break
	}
	if wrongInput == (cli.InputOriginID{}) {
		t.Fatal("missing distinct argument origin")
	}
	inputSource := clitest.InputSourceByID(origin.Span.Source)
	target := clitest.CompletionTargetAt(0)
	pathExpectation := target.CommandPathExactly(path...)
	path[0] = "mutated"
	relative := clitest.Command("serve")
	form := clitest.ArgumentFormByID(observedTarget.ArgumentFormID)
	relativeTarget := target.On(relative)
	formTarget := target.On(form)
	targetChecks := []clitest.CompletionExpectation{
		pathExpectation,
		target.OnSelectedCommand(),
		relativeTarget.Present(),
		target.Name("item"),
		target.TermIndex(1),
		formTarget.Present(),
		target.ValueIdentityPresent(),
	}
	proof.Require(t, targetChecks...)
	selection := entry.SelectionStep()
	from := selection.From(input)
	selected := from.Selects(root, child)
	selectionChecks := []clitest.CompletionExpectation{
		pathExpectation,
		child.Selected(),
		entry.Selected(),
		clitest.SelectionPathExactly(root, child),
		clitest.SelectionStepsExactly(selected),
		input.Present(),
		input.Span(origin.Span),
		inputSource.Present(),
		inputSource.Kind(cli.InputKindArguments),
	}
	proof.Require(t, selectionChecks...)
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"serve", "choose", "alpha"},
	}
	inspection := clitest.Inspect(ctx, app, inspectionRequest)
	observedInspection, err := inspection.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	if len(observedInspection.Selection.Command.Steps) != 1 {
		t.Fatalf("got %d inspection selection steps, want 1", len(observedInspection.Selection.Command.Steps))
	}
	inspectionStep := observedInspection.Selection.Command.Steps[0]
	if inspectionStep.Entry != step.Entry {
		t.Fatalf("inspection entry: got %v, want %v", inspectionStep.Entry, step.Entry)
	}
	inspectionOrigin := inspectionStep.Input
	inspectionSpan := observedInspection.Origins[inspectionOrigin].Span
	rootLocator := clitest.RootCommand()
	inspectionInput := clitest.InputOriginByID(inspectionOrigin)
	inspectionSource := clitest.InputSourceByID(inspectionSpan.Source)
	inspectionFrom := selection.From(inspectionInput)
	inspectionSelected := inspectionFrom.Selects(root, child)
	inspectionChecks := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		rootLocator.Selected(),
		relative.Selected(),
		clitest.SelectionPathExactly(rootLocator, relative),
		clitest.SelectionStepsExactly(inspectionSelected),
		inspectionInput.Span(inspectionSpan),
		inspectionSource.Kind(cli.InputKindArguments),
	}
	inspection.Require(t, inspectionChecks...)
}
