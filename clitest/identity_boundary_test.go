package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestUnknownDeclarationIDDoesNotExistAcrossOperations(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	absent := clitest.CommandByID(999999).DoesNotExist()
	schema.Require(t, absent)
	reference.Require(t, absent)
	inspection.Require(t, absent)
}

// A fact's value identity is only legitimate after the fact relation itself
// is established. An ordinary scalar does not acquire fact ownership.
func TestFactValueRelationRequiresFact(t *testing.T) {
	t.Parallel()
	type config struct{ Path, Fact string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).Long("path")
			resolve := func(context.Context, *config, cli.Dependencies) (string, error) { return "actual-fact", nil }
			root.Facts.Resolve(&root.Config.Fact, resolve)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--path", "alpha"},
	}
	proof := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	rootRecord := s.Commands[s.Root]
	i, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid fact relation premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid fact relation premise (check 2): i.Truncated = true, want false")
	}
	if len(rootRecord.Facts) != 1 {
		t.Fatalf("invalid fact relation premise (check 3): len(rootRecord.Facts) = %d, want %d", len(rootRecord.Facts), 1)
	}
	if len(rootRecord.Flags) != 1 {
		t.Fatalf("invalid fact relation premise (check 4): len(rootRecord.Flags) = %d, want %d", len(rootRecord.Flags), 1)
	}
	if len(i.Tokens) != 2 {
		t.Fatal("invalid fact relation premise (check 5): len(i.Tokens) != 2 = true, want false")
	}

	factID, scalarID := rootRecord.Facts[0], s.Flags[rootRecord.Flags[0]].Destination
	if scalarID == 0 {
		t.Fatal("invalid distinct scalar/fact premise (check 1): scalarID == 0 = true, want false")
	}
	if factID == scalarID {
		t.Fatal("invalid distinct scalar/fact premise (check 2): factID == scalarID = true, want false")
	}
	if i.Tokens[1].Destination != scalarID {
		t.Fatal("invalid distinct scalar/fact premise (check 3): i.Tokens[1].Destination != scalarID = true, want false")
	}

	fact := clitest.FactByID(factID).Value()
	scalar := clitest.ValueByID(scalarID)
	falseFact := clitest.FactByID(scalarID).Value()
	expectations := []clitest.SchemaExpectation{
		fact.Exists(),
		scalar.Exists(),
		falseFact.DoesNotExist(),
	}
	schema.Require(t, expectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		fact.Exists(),
		scalar.Exists(),
		falseFact.DoesNotExist(),
	}
	reference.Require(t, referenceExpectations...)
	proofExpectations := []clitest.InspectionExpectation{
		scalar.Text("alpha"),
		falseFact.NotObserved(),
		clitest.TokenAt(1).OwnedBy(scalar),
	}
	proof.Require(t, proofExpectations...)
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
