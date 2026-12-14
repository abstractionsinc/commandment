package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Operation expectations are contract claims over actually produced frontend
// artifacts. In particular, a mismatch is proved through Require's public
// failure report, never by inspecting an evaluator's private status enum.
func TestOperationExpectationsObserveProducedArtifacts(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("1.0.0"),
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	completion := clitest.Complete(ctx, app, completionRequest)

	observedSchema := schema.Schema()
	observedReference, referenceErr := reference.Reference()
	observedInspection, inspectionErr := inspection.Inspection()
	observedCompletion, completionErr := completion.Completion()
	if observedSchema.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced operation prerequisites: schema release (check 1): observedSchema.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if referenceErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 2): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 3): inspectionErr is non-nil, want nil")
	}
	if completionErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 4): completionErr is non-nil, want nil")
	}

	if observedReference.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced release/locale mismatch: reference (check 1): observedReference.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if observedInspection.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced release/locale mismatch: reference (check 2): observedInspection.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if observedCompletion.Locale != "en" {
		t.Fatal("produced release/locale mismatch: reference (check 3): observedCompletion.Locale != \"en\" = true, want false")
	}

	schema.Require(t, clitest.EvaluatedRelease("1.0.0"))
	reference.Require(t, clitest.EvaluatedRelease("1.0.0"), clitest.EffectiveLocale("en"))
	inspection.Require(t, clitest.EvaluatedRelease("1.0.0"), clitest.EffectiveLocale("en"))
	expectations := []clitest.CompletionExpectation{
		clitest.EffectiveLocale("en"),
		clitest.CompletionRankingAlgorithm(observedCompletion.RankingAlgorithm),
		clitest.CompletionSpacing(observedCompletion.Spacing),
	}
	completion.Require(t, expectations...)
}

func TestOperationFailureReportsRealCommandmentError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--definitely-unknown"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("unknown input unexpectedly accepted")
	}
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()))
}

type applicationOwnedError struct{ cause error }

func (err *applicationOwnedError) Error() string { return "application-owned: " + err.cause.Error() }

func (err *applicationOwnedError) Unwrap() error { return err.cause }

func TestApplicationOwnedEffectsAndErrorsRemainOrdinaryGo(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("business sentinel")
	var effects int
	run := func(context.Context, *struct{}) error {
		effects++
		failure := &applicationOwnedError{
			cause: sentinel,
		}
		return failure
	}
	definition := cli.Definition[struct{}]{
		Name: "ordinary-go-boundary",
		Run:  run,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	ctx := t.Context()
	got := app.Run(ctx, cli.RunRequest{})
	if effects != 1 {
		t.Fatalf("application effects = %d, want 1", effects)
	}
	if !errors.Is(got, sentinel) {
		t.Fatalf("errors.Is(%v, sentinel) = false", got)
	}
	typed, ok := errors.AsType[*applicationOwnedError](got)
	if !ok || typed.cause != sentinel { //nolint:errorlint,err113 // The wrapper cause must retain the exact sentinel identity.
		t.Fatal("application-owned error did not retain exact type and sentinel identity")
	}
	diagnostics := clitest.Diagnostics(got)
	if report := diagnostics.Report(); len(report.Diagnostics) != 0 {
		t.Fatalf("clitest invented Commandment diagnostics for business error: %#v", report)
	}
}
