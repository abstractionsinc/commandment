package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

func TestCompletionTargetResolvesObservedSubjects(t *testing.T) {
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
						Value: "alpha",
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
	if completion.Targets[0].Command == 0 {
		t.Fatal("target lacks command identity")
	}
	if completion.Targets[0].ValueID == 0 {
		t.Fatal("target lacks value identity")
	}
	root := clitest.RootCommand()
	target := clitest.CompletionTargetAt(0)
	missing := clitest.CompletionTargetAt(3)
	command := clitest.CommandByID(completion.Targets[0].Command)
	value := clitest.ValueByID(completion.Targets[0].ValueID)
	rootTarget := target.On(root)
	commandTarget := target.On(command)
	valueTarget := target.On(value)
	missingRoot := missing.On(root)
	missingItem := clitest.CompletionItemAt(3)
	missingItemTarget := missingItem.TargetAt(0)
	item := clitest.CompletionItemAt(0)
	missingTarget := item.TargetAt(3)
	native := clitest.CompletionNativeRequestAt(0)
	nativeTarget := native.Target()
	positive := []clitest.CompletionExpectation{
		rootTarget.Present(),
		commandTarget.Present(),
		valueTarget.Present(),
		missingRoot.Absent(),
		missingItemTarget.Absent(),
		missingTarget.Absent(),
		nativeTarget.Absent(),
	}
	proof.Require(t, positive...)
}

func TestCompletionIndexedTargetsResolveUnderDuplicateValues(t *testing.T) {
	t.Parallel()
	proof := completionByValueDuplicate(t)
	c, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid ambiguous parent premise (check 1): err is non-nil, want nil")
	}
	if c.Partial {
		t.Fatal("invalid ambiguous parent premise (check 2): c.Partial = true, want false")
	}
	if c.Truncated {
		t.Fatal("invalid ambiguous parent premise (check 3): c.Truncated = true, want false")
	}
	if len(c.Items) != 2 {
		t.Fatalf("invalid ambiguous parent premise (check 4): len(c.Items) = %d, want %d", len(c.Items), 2)
	}
	if c.Items[0].Value != "duplicate-value-canary" {
		t.Fatal("invalid ambiguous parent premise (check 5): c.Items[0].Value != the authored duplicate candidate canary = true, want false")
	}
	if c.Items[1].Value != "duplicate-value-canary" {
		t.Fatal("invalid ambiguous parent premise (check 6): c.Items[1].Value != the authored duplicate candidate canary = true, want false")
	}
	if len(c.Groups) != 1 {
		t.Fatalf("invalid ambiguous parent premise (check 7): len(c.Groups) = %d, want %d", len(c.Groups), 1)
	}
	if c.Groups[0].ID != "group" {
		t.Fatal("invalid ambiguous parent premise (check 8): c.Groups[0].ID != \"group\" = true, want false")
	}

	group := clitest.CompletionGroup("group")
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionItemAt(0).TargetAt(0).Present(),
		clitest.CompletionItemAt(1).TargetAt(0).Present(),
		group.ItemsExactly(clitest.CompletionItemAt(0), clitest.CompletionItemAt(1)),
		clitest.CompletionItemAt(0).Group(group),
		clitest.CompletionItemAt(1).Group(group),
	}
	proof.Require(t, expectations...)
}

func TestCompletionTargetKindRefinementByValueIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:       "first",
							Description: "first description",
							GroupID:     "group",
							Recommended: true,
						}},
						Groups: []cli.CompletionGroup{{
							ID:    "group",
							Label: "Group",
						}},
					}
					return contribution, nil
				}
				term := form.ValueFor(first, "first")
				term.CompleteBy(complete)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:        "second",
							Description:  "second description",
							GroupID:      "group",
							FallbackOnly: true,
						}},
						Groups: []cli.CompletionGroup{{
							ID:    "group",
							Label: "Group",
						}},
					}
					return contribution, nil
				}
				term := form.ValueFor(second, "second")
				term.CompleteBy(complete)
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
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
	if completion.Partial {
		t.Fatal("completion is partial")
	}
	if completion.Truncated {
		t.Fatal("completion is truncated")
	}
	if len(completion.Targets) != 2 {
		t.Fatalf("got %d completion targets, want 2", len(completion.Targets))
	}
	if completion.Targets[0].Kind != cli.CompletionTargetArgument {
		t.Fatalf("first target kind: got %v, want argument", completion.Targets[0].Kind)
	}
	if completion.Targets[1].Kind != cli.CompletionTargetArgument {
		t.Fatalf("second target kind: got %v, want argument", completion.Targets[1].Kind)
	}
	if completion.Targets[0].ValueID == completion.Targets[1].ValueID {
		t.Fatalf("targets share value identity %v", completion.Targets[0].ValueID)
	}
	if len(completion.Groups) != 1 {
		t.Fatalf("got %d completion groups, want 1", len(completion.Groups))
	}
	if completion.Groups[0].ID != "group" {
		t.Fatalf("completion group ID: got %q, want group", completion.Groups[0].ID)
	}
	kind := clitest.CompletionTarget(cli.CompletionTargetArgument)
	firstValue := clitest.ValueByID(completion.Targets[0].ValueID)
	first := kind.On(firstValue)
	secondValue := clitest.ValueByID(completion.Targets[1].ValueID)
	second := kind.On(secondValue)
	firstItem := clitest.CompletionItem(completion.Targets[0].Name)
	secondItem := clitest.CompletionItem(completion.Targets[1].Name)
	recommended := clitest.CompletionItem("first")
	fallback := clitest.CompletionItem("second")
	group := clitest.CompletionGroup("group")
	positive := []clitest.CompletionExpectation{
		clitest.CompletionTargetsExactly(first, second),
		first.Name(completion.Targets[0].Name),
		second.Name(completion.Targets[1].Name),
		recommended.Present(),
		fallback.Present(),
		firstItem.TargetsExactly(first),
		secondItem.TargetsExactly(second),
		recommended.Recommended(),
		fallback.FallbackOnly(),
		clitest.CompletionGroupsExactly(group),
		recommended.Group(group),
		fallback.Group(group),
	}
	proof.Require(t, positive...)
}

func TestCompletionTargetOwnershipAcrossDefaultScope(t *testing.T) {
	t.Parallel()

	type config struct{ A, B string }
	run := func(context.Context, *config) error { return nil }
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
			root.Flags.String(&root.Config.A).Long("parent")
			command := cli.Command[config]{
				Name: "leaf",
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Flags.String(&b.Config.B).Long("child")
					b.Subcommands.Command(cli.Command[config]{
						Name: "nested",
					})
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	raw, err := completion.Completion()
	if err != nil {
		t.Fatal("complete scope (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("complete scope (check 2): raw.Truncated = true, want false")
	}
	if raw.Partial {
		t.Fatal("complete scope (check 3): raw.Partial = true, want false")
	}
	if raw.Selection.Selected == 0 {
		t.Fatal("complete scope (check 4): raw.Selection.Selected == 0 = true, want false")
	}

	otherIndex, selectedIndex := -1, -1
	for index, target := range raw.Targets {
		if target.Command != 0 && target.Command != raw.Selection.Selected {
			otherIndex = index
		}
		if target.Command == raw.Selection.Selected {
			selectedIndex = index
		}
	}
	if otherIndex < 0 {
		t.Fatal("multiple target scopes: selected (check 1): otherIndex < 0 = true, want false")
	}
	if selectedIndex < 0 {
		t.Fatal("multiple target scopes: selected (check 2): selectedIndex < 0 = true, want false")
	}

	t.Run("selected-scope-target", func(t *testing.T) {
		t.Parallel()
		completion.Require(t, clitest.CompletionTargetAt(selectedIndex).OnSelectedCommand())
	})
}

// Static Help groups project into real Completion groups, and item, target and
// observed-snapshot relations retain exact public identity. Observed-snapshot
// exactness remains valid when the producer truncates later candidates.
func TestCompletionDeclarationTargetGroupSnapshots(t *testing.T) {
	t.Parallel()
	app, _ := helpGroupApplication(t)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	ctx := t.Context()
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("completion snapshot (check 1): err is non-nil, want nil")
	}
	if len(completion.Items) != 13 {
		t.Fatalf("completion snapshot (check 2): len(completion.Items) = %d, want %d", len(completion.Items), 13)
	}
	if len(completion.Groups) != 6 {
		t.Fatalf("completion snapshot (check 3): len(completion.Groups) = %d, want %d", len(completion.Groups), 6)
	}
	if len(completion.Targets) != 3 {
		t.Fatalf("completion snapshot (check 4): len(completion.Targets) = %d, want %d", len(completion.Targets), 3)
	}

	item := func(value string) cli.CompletionItem {
		t.Helper()
		for _, candidate := range completion.Items {
			if candidate.Value == value {
				return candidate
			}
		}
		t.Fatalf("completion item %q is absent", value)
		return cli.CompletionItem{}
	}
	mainGroup := clitest.CompletionGroup(item("child").GroupID)
	adminGroup := clitest.CompletionGroup(item("reset").GroupID)
	globalGroup := clitest.CompletionGroup(item("--verbose").GroupID)
	outputGroup := clitest.CompletionGroup(item("--mode").GroupID)
	defaultCommandGroup := clitest.CompletionGroup(item("completion").GroupID)
	defaultFlagGroup := clitest.CompletionGroup(item("--free").GroupID)
	seen := map[string]bool{}
	for _, group := range completion.Groups {
		seen[group.ID] = true
	}
	if len(seen) != 6 {
		t.Fatalf("completion group identities (check 1): len(seen) = %d, want %d", len(seen), 6)
	}
	if item("child").GroupID == "" {
		t.Fatal("completion group identities (check 2): item(\"child\").GroupID == \"\" = true, want false")
	}
	if item("stop").GroupID != "" {
		t.Fatal("completion group identities (check 3): item(\"stop\").GroupID != \"\" = true, want false")
	}

	locators := make([]clitest.CompletionItemLocator, 0, len(completion.Items))
	for _, candidate := range completion.Items {
		locators = append(locators, clitest.CompletionItem(candidate.Value))
	}
	snapshots := []clitest.CompletionExpectation{
		mainGroup.ItemsExactly(clitest.CompletionItem("child"), clitest.CompletionItem("status")),
		adminGroup.ItemsExactly(clitest.CompletionItem("reset")),
		globalGroup.ItemsExactly(clitest.CompletionItem("--color"), clitest.CompletionItem("--verbose"), clitest.CompletionItem("-v")),
		outputGroup.ItemsExactly(clitest.CompletionItem("--mode")),
		defaultCommandGroup.ItemsExactly(clitest.CompletionItem("completion"), clitest.CompletionItem("help")),
		defaultFlagGroup.ItemsExactly(clitest.CompletionItem("--free"), clitest.CompletionItem("--help"), clitest.CompletionItem("-h")),
		clitest.CompletionGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
		clitest.CompletionItem("child").Group(mainGroup),
		clitest.CompletionItem("stop").Ungrouped(),
		clitest.CompletionObservedItemsExactly(locators...),
		clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
		clitest.CompletionTargetAt(0).Present(),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetCommand),
		clitest.CompletionTargetAt(1).Kind(cli.CompletionTargetFlag),
		clitest.CompletionTargetAt(2).Kind(cli.CompletionTargetLiteral),
		clitest.CompletionTargetAt(2).Spelling("stop"),
		clitest.CompletionTargetAt(2).CommandPathExactly(),
		clitest.CompletionTargetAt(0).OnSelectedCommand(),
		clitest.CompletionTarget(cli.CompletionTargetCommand).On(clitest.RootCommand()).Present(),
		clitest.CompletionItem("child").TargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionItem("stop").TargetsExactly(clitest.CompletionTargetAt(2)),
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0), clitest.CompletionTargetAt(1), clitest.CompletionTargetAt(2)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0), clitest.CompletionTargetAt(1), clitest.CompletionTargetAt(2)),
	}
	proof.Require(t, snapshots...)

	valueProofRequest := cli.CompletionRequest{
		Args: []string{"--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	valueProof := clitest.Complete(ctx, app, valueProofRequest)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionTargetAt(0).Spelling("--mode"),
		clitest.CompletionTargetAt(0).FlagValueForm(cli.FlagValueFormSeparate),
		clitest.CompletionTargetAt(0).ValueIdentityPresent(),
	}
	valueProof.Require(t, completionExpectations...)

	truncatedProofRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Limit: 1,
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	truncatedProof := clitest.Complete(ctx, app, truncatedProofRequest)
	truncated, err := truncatedProof.Completion()
	if err != nil {
		t.Fatal("truncated completion (check 1): err is non-nil, want nil")
	}
	if !truncated.Truncated {
		t.Fatal("truncated completion (check 2): truncated.Truncated = false, want true")
	}
	if len(truncated.Items) != 1 {
		t.Fatalf("truncated completion (check 3): len(truncated.Items) = %d, want %d", len(truncated.Items), 1)
	}

	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
		clitest.CompletionItemAt(0).Value("--color"),
		clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
	}
	truncatedProof.Require(t, completionExpectations2...)
}

// Nested target selection preserves the target identity and its additional
// refinement. Missing targets cannot make an invalid coordinate true.
func TestCompletionTargetIdentityRefinement(t *testing.T) {
	t.Parallel()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "alpha",
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Path)
			completion := flag.CompleteBy(complete)
			completion.Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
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
	if len(completion.Items) != 1 {
		t.Fatalf("got %d completion items, want 1", len(completion.Items))
	}
	if len(completion.Items[0].TargetIndexes) != 1 {
		t.Fatalf("got %d item target indexes, want 1", len(completion.Items[0].TargetIndexes))
	}
	if completion.Items[0].TargetIndexes[0] != 0 {
		t.Fatalf("item target index: got %d, want 0", completion.Items[0].TargetIndexes[0])
	}
	if completion.Targets[0].ArgumentFormID != 0 {
		t.Fatalf("unexpected argument-form identity %v", completion.Targets[0].ArgumentFormID)
	}
	if completion.Targets[0].ValueID == 0 {
		t.Fatal("target lacks value identity")
	}
	item := clitest.CompletionItemAt(0)
	itemTarget := item.TargetAt(0)
	actual := clitest.ValueByID(completion.Targets[0].ValueID)
	missing := clitest.CompletionTargetAt(1)
	present := itemTarget.On(actual)
	absent := missing.On(actual)
	positive := []clitest.CompletionExpectation{
		present.Present(),
		absent.Absent(),
	}
	proof.Require(t, positive...)
	native := nativeCompletionObservation(t)
	nativeCompletion, err := native.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if nativeCompletion.Partial {
		t.Fatal("native completion is partial")
	}
	if nativeCompletion.Truncated {
		t.Fatal("native completion is truncated")
	}
	if len(nativeCompletion.NativeRequests) != 1 {
		t.Fatalf("got %d native requests, want 1", len(nativeCompletion.NativeRequests))
	}
	if len(nativeCompletion.Targets) != 1 {
		t.Fatalf("got %d native completion targets, want 1", len(nativeCompletion.Targets))
	}
	if nativeCompletion.Targets[0].ValueID == 0 {
		t.Fatal("native target lacks a value identity")
	}
	nativeRequest := clitest.CompletionNativeRequestAt(0)
	nativeTarget := nativeRequest.Target()
	nativeValue := clitest.ValueByID(nativeCompletion.Targets[0].ValueID)
	nativeOnValue := nativeTarget.On(nativeValue)
	nativePresent := nativeOnValue.Present()
	native.Require(t, nativePresent)
}

// Closing the returned target slice does not close the item namespace.
func TestObservedCompletionTargetsPreserveItemAuthority(t *testing.T) {
	t.Parallel()
	partial := groupedCompletionProof(t, 1)
	artifact, err := partial.Completion()
	if err != nil {
		t.Fatal("invalid target relationship premise (check 1): err is non-nil, want nil")
	}
	if !artifact.Truncated {
		t.Fatal("invalid target relationship premise (check 2): artifact.Truncated = false, want true")
	}
	if len(artifact.Items) != 1 {
		t.Fatalf("invalid target relationship premise (check 3): len(artifact.Items) = %d, want %d", len(artifact.Items), 1)
	}
	if artifact.Items[0].Value != "alpha" {
		t.Fatal("invalid target relationship premise (check 4): artifact.Items[0].Value != \"alpha\" = true, want false")
	}
	if len(artifact.Items[0].TargetIndexes) != 1 {
		t.Fatalf("invalid target relationship premise (check 5): len(artifact.Items[0].TargetIndexes) = %d, want %d", len(artifact.Items[0].TargetIndexes), 1)
	}
	if artifact.Items[0].TargetIndexes[0] != 0 {
		t.Fatal("invalid target relationship premise (check 6): artifact.Items[0].TargetIndexes[0] != 0 = true, want false")
	}
	if len(artifact.Targets) != 1 {
		t.Fatalf("invalid target relationship premise (check 7): len(artifact.Targets) = %d, want %d", len(artifact.Targets), 1)
	}
	if artifact.Targets[0].Kind != cli.CompletionTargetFlagValue {
		t.Fatalf("invalid target relationship premise (check 8): artifact.Targets[0].Kind = %v, want %v", artifact.Targets[0].Kind, cli.CompletionTargetFlagValue)
	}

	named := clitest.CompletionItem("alpha").TargetAt(0)
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionObservedTargetsExactly(clitest.CompletionItemAt(0).TargetAt(0)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTarget(cli.CompletionTargetFlagValue)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
	}
	partial.Require(t, expectations...)
	complete := groupedCompletionProof(t, 0)
	full, err := complete.Completion()
	if err != nil {
		t.Fatal("invalid complete target premise (check 1): err is non-nil, want nil")
	}
	if full.Partial {
		t.Fatal("invalid complete target premise (check 2): full.Partial = true, want false")
	}
	if full.Truncated {
		t.Fatal("invalid complete target premise (check 3): full.Truncated = true, want false")
	}
	if len(full.Items) != 2 {
		t.Fatalf("invalid complete target premise (check 4): len(full.Items) = %d, want %d", len(full.Items), 2)
	}
	if len(full.Targets) != 1 {
		t.Fatalf("invalid complete target premise (check 5): len(full.Targets) = %d, want %d", len(full.Targets), 1)
	}

	complete.Require(t, clitest.CompletionObservedTargetsExactly(named))
}
