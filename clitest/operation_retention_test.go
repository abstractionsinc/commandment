package clitest_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestOperationRetainsObservationWithoutProviderReplay(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var providerCalls atomic.Int64
	var completionCalls atomic.Int64
	run := func(context.Context, *config) error { return nil }
	//nolint:unparam // The public callback contract fixes this result signature.
	completeValue := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		completionCalls.Add(1)
		contribution := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{{
				Value: "alpha",
			}},
		}
		return contribution, nil
	}
	advisory := cli.Advisory{
		Code:     "expectation",
		Severity: cli.NoticeSeverityInformation,
		Message:  "expectation",
	}
	//nolint:unparam // The public callback contract fixes this result signature.
	provideCommands := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		providerCalls.Add(1)
		child := cli.Command[config]{
			Name: "child",
			Run:  run,
		}
		batch.Command(child)
		return nil
	}
	declare := func(root *cli.CommandBuilder[config]) {
		root.Flags.String(&root.Config.Value).CompleteBy(completeValue).Long("value")
		root.Advisory.Always(advisory)
		root.Subcommands.CommandsFrom(provideCommands)
	}
	definition := cli.Definition[config]{
		Name:    "expectation-spine",
		Run:     run,
		Declare: declare,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	inspectionRequest := cli.InspectionRequest{
		Args: []string{"child"},
	}
	ctx := t.Context()
	inspectionResult := clitest.Inspect(ctx, app, inspectionRequest)
	inspection, err := inspectionResult.Inspection()
	if err != nil {
		t.Fatal("clitest.Inspect = status (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("clitest.Inspect = status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	if providerCalls.Load() != 1 {
		observedCount := providerCalls.Load()
		t.Fatalf("provider calls for one clitest.Inspect = %d, want 1", observedCount)
	}
	selected := inspection.Selection.Command.Selected
	if selected == 0 {
		t.Fatalf("selection = %#v", inspection.Selection)
	}
	expectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.CommandByID(selected).Selected(),
		clitest.ExecutionAdmission().Ready(),
	}
	inspectionResult.Require(t, expectations...)
	if providerCalls.Load() != 1 {
		observedCount := providerCalls.Load()
		t.Fatalf("expectation reran provider: %d", observedCount)
	}

	// A later operation can materialize fresh operation-local state without
	// changing the retained observation from the first result.
	firstSelection := inspection.Selection.Command.Selected
	freshInspectionRequest := cli.InspectionRequest{
		Args: []string{"child"},
	}
	testCtx := t.Context()
	freshInspection := clitest.Inspect(testCtx, app, freshInspectionRequest)
	_, _ = freshInspection.Inspection()
	retained, _ := inspectionResult.Inspection()
	if retained.Selection.Command.Selected != firstSelection {
		t.Fatalf("retained inspection changed across later operation: %#v", retained.Selection)
	}

	valueInspectionRequest := cli.InspectionRequest{
		Args: []string{"--value", "alpha"},
	}
	valueResult := clitest.Inspect(ctx, app, valueInspectionRequest)
	valueInspection, err := valueResult.Inspection()
	if err != nil {
		t.Fatalf("clitest.Inspect(value): %v", err)
	}
	var valueID cli.ValueID
	for _, flag := range valueInspection.Flags {
		for _, spellingID := range flag.Spellings {
			if valueInspection.FlagSpellings[spellingID].Spelling.Text == "--value" {
				valueID = flag.Destination
			}
		}
	}
	if valueID == 0 {
		t.Fatal("value destination not projected")
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.ValueByID(valueID).Resolved(),
		clitest.Notice(cli.NoticeAdvisory).Advisory("expectation").Present(),
		clitest.TokenAt(0).MatchedSpelling("--value"),
	}
	valueResult.Require(t, inspectionExpectations...)

	completionRequest := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	completionResult := clitest.Complete(ctx, app, completionRequest)
	completion, err := completionResult.Completion()
	if err != nil {
		observedCount := completionCalls.Load()
		t.Fatalf("clitest.Complete: operation returned an error; call count = %d", observedCount)
	}
	callsBeforeFailure := completionCalls.Load()
	if callsBeforeFailure != 1 {
		observedCount := completionCalls.Load()
		t.Fatalf("clitest.Complete: call count = %d, want 1; failure observation = %d", callsBeforeFailure, observedCount)
	}

	expectation := clitest.CompletionItem("alpha").Present()
	completionResult.Require(t, expectation, clitest.CompletionTargetAt(0).Present())
	if len(completion.Items) != 1 {
		t.Fatalf("unexpected completion item count: %d", len(completion.Items))
	}
	completion.Items[0].Value = "caller mutation"
	completionResult.Require(t, expectation, clitest.CompletionItem("caller mutation").Absent())
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			completionResult.Require(t, expectation, clitest.CompletionTargetAt(0).Present())
			if completionCalls.Load() != 1 {
				observedCount := completionCalls.Load()
				t.Fatalf("concurrent reuse reran completion callback: %d", observedCount)
			}
		})
	}
	if completionCalls.Load() != 1 {
		observedCount := completionCalls.Load()
		t.Fatalf("expectation reran completion callback: %d", observedCount)
	}

	schemaResult := clitest.Schema(app)
	if len(schemaResult.Schema().Commands) == 0 {
		t.Fatal("clitest.Schema returned no commands")
	}
	schemaResult.Require(t, clitest.RootCommand().Exists())

	referenceResult := clitest.Reference(app, cli.ReferenceOptions{})
	if _, err := referenceResult.Reference(); err != nil {
		t.Fatalf("clitest.Reference: %v", err)
	}
	referenceResult.Require(t, clitest.RootCommand().Exists())
}
