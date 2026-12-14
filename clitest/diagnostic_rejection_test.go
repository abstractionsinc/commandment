package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type inputRejectionConfig struct{ Value string }

func inputRejectionObservation(t *testing.T, sensitive bool) (clitest.DiagnosticsResult, cli.InputSpan) {
	t.Helper()

	parse := func(_ context.Context, tokens []string) (string, error) {
		if tokens[0] == "ok" {
			return tokens[0], nil
		}
		if sensitive {
			span2 := cli.Rejection.At(0, 1, 2)
			expected2 := cli.Rejection.Expected("alpha", "beta")
			protection := cli.Rejection.Sensitive()
			message := cli.Rejection.Message("choice", "sensitive choice", span2, expected2, protection)
			return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
		}
		span3 := cli.Rejection.At(0, 1, 2)
		expected3 := cli.Rejection.Expected("alpha", "beta")
		message := cli.Rejection.Message("choice", "invalid choice", span3, expected3)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	declare := func(root *cli.CommandBuilder[inputRejectionConfig]) {
		value := root.Values.String(&root.Config.Value)
		language := cli.TokenLanguage[string]{
			Name:   "choice",
			Count:  cli.Count.Exactly(1),
			Parse:  parse,
			Format: format,
		}
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[inputRejectionConfig]) {
			form.Tokens(value, "choice", language)
		})
	}
	definition := cli.Definition[inputRejectionConfig]{
		Name:    "tool",
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"bad"},
	}
	ctx := t.Context()
	inspection, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("Inspect() error = nil, want structured rejection")
	}
	if len(inspection.Tokens) != 1 {
		t.Fatalf("Inspection token count = %d, want 1", len(inspection.Tokens))
	}
	origin, ok := inspection.Origins[inspection.Tokens[0].Origin]
	if !ok {
		t.Fatalf("Inspection token origin %v is absent", inspection.Tokens[0].Origin)
	}
	expectedSpan := cli.InputSpan{
		Source: origin.Span.Source,
		Entry:  origin.Span.Entry,
		Start: cli.InputPosition{
			Offset: origin.Span.Start.Offset + 1,
		},
		End: cli.InputPosition{
			Offset: origin.Span.Start.Offset + 2,
		},
	}

	diagnostics := clitest.Diagnostics(err)
	return diagnostics, expectedSpan
}

func TestDiagnosticRejectionRelationPreservesStructuredExactness(t *testing.T) {
	t.Parallel()

	diagnostics, expectedSpan := inputRejectionObservation(t, false)
	locator := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection()
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		locator.Code(cli.InputRejectionCode("choice")),
		locator.ExpectedExactly("alpha", "beta"),
		locator.SpansExactly(expectedSpan),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)

	sensitiveDiagnostics, sensitiveSpan := inputRejectionObservation(t, true)
	diagnosticReportExpectations2 := []clitest.DiagnosticReportExpectation{
		locator.Code(cli.InputRejectionCode("choice")),
		locator.SpansExactly(sensitiveSpan),
	}
	sensitiveDiagnostics.Require(t, diagnosticReportExpectations2...)

	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	ctx := t.Context()
	_, unknownFlagErr := app.Inspect(ctx, request)
	if unknownFlagErr == nil {
		t.Fatal("Inspect() error = nil, want unknown flag")
	}
	proof2 := clitest.Diagnostics(unknownFlagErr)
	diagnosticReportExpectations3 := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).Rejection().DoesNotExist(),
	}
	proof2.Require(t, diagnosticReportExpectations3...)
}

func TestDiagnosticRejectionExpectedExactlySnapshotsCallerSlice(t *testing.T) {
	t.Parallel()

	expected := []string{"alpha", "beta"}
	expectation := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().ExpectedExactly(expected...)
	expected[0] = "mutated"
	diagnostics, _ := inputRejectionObservation(t, false)

	diagnostics.Require(t, expectation)
}

func TestDiagnosticsResultReportDetachesInputRejectionDetail(t *testing.T) {
	t.Parallel()

	diagnostics, expectedSpan := inputRejectionObservation(t, false)
	first := diagnostics.Report()
	if len(first.Diagnostics) != 1 || first.Diagnostics[0].Rejection == nil {
		t.Fatalf("first Report() = %#v", first)
	}
	first.Diagnostics[0].Rejection.Code = "mutated"
	first.Diagnostics[0].Rejection.Expected[0] = "mutated"
	first.Diagnostics[0].Rejection.Spans[0].Start.Offset = 99
	first.Diagnostics[0].Rejection.Expected = append(first.Diagnostics[0].Rejection.Expected, "extra")

	second := diagnostics.Report()
	observed := second.Diagnostics[0].Rejection
	if observed.Code != "choice" {
		t.Fatal("second Report() rejection (check 1): observed.Code != \"choice\" = true, want false")
	}
	if len(observed.Expected) != 2 {
		t.Fatalf("second Report() rejection (check 2): len(observed.Expected) = %d, want %d", len(observed.Expected), 2)
	}
	if observed.Expected[0] != "alpha" {
		t.Fatal("second Report() rejection (check 3): observed.Expected[0] != \"alpha\" = true, want false")
	}
	if observed.Expected[1] != "beta" {
		t.Fatal("second Report() rejection (check 4): observed.Expected[1] != \"beta\" = true, want false")
	}

	if len(observed.Spans) != 1 || observed.Spans[0] != expectedSpan {
		t.Fatalf("second Report() spans = %#v, want %#v", observed.Spans, []cli.InputSpan{expectedSpan})
	}
}

// Structured input rejection is a parser-operated relationship, not text
// parsing by the test frontend. The complete expected-fragment and span
// collections are observable only when the rejection is not sensitive.
func TestDiagnosticRejectionExactnessAndSensitiveRedaction(t *testing.T) {
	t.Parallel()
	plain := diagnosticRejectionApplication(t, false)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	plainInspection := clitest.Inspect(ctx, plain, request)
	plainReport, err := plainInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real rejection diagnostic (check 1): err is nil, want non-nil")
	}
	if len(plainReport.Diagnostics) != 1 {
		t.Fatalf("expected one real rejection diagnostic (check 2): len(plainReport.Diagnostics) = %d, want %d", len(plainReport.Diagnostics), 1)
	}

	plainDiagnostic := plainReport.Diagnostics[0]
	if plainDiagnostic.Rejection == nil {
		t.Fatal("producer did not expose the expected rejection graph (check 1): plainDiagnostic.Rejection is nil, want non-nil")
	}
	if plainDiagnostic.Span == nil {
		t.Fatal("producer did not expose the expected rejection graph (check 2): plainDiagnostic.Span is nil, want non-nil")
	}
	if plainDiagnostic.InputSource == (cli.InputSourceID{}) {
		t.Fatal("producer did not expose the expected rejection graph (check 3): plainDiagnostic.InputSource == (cli.InputSourceID{}) = true, want false")
	}
	if len(plainDiagnostic.Origins) != 1 {
		t.Fatalf("producer did not expose the expected rejection graph (check 4): len(plainDiagnostic.Origins) = %d, want %d", len(plainDiagnostic.Origins), 1)
	}

	rejection := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection()
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		rejection.Code("dock-code"),
		rejection.ExpectedExactly("A1", "B2"),
		rejection.SpansExactly(plainDiagnostic.Rejection.Spans...),
		clitest.DiagnosticAt(0).Span(*plainDiagnostic.Span),
		clitest.DiagnosticAt(0).InputSource(clitest.InputSourceByID(plainDiagnostic.InputSource)),
		clitest.DiagnosticAt(0).OriginsExactly(clitest.InputOriginByID(plainDiagnostic.Origins[0])),
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)),
	}
	plainInspection.Require(t, inspectionExpectations...)
	plainDiagnostics := clitest.Diagnostics(err)
	plainDiagnostics.Require(t, clitest.DiagnosticInputGraphClosed())

	sensitive := diagnosticRejectionApplication(t, true)
	sensitiveInspectionRequest := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	sensitiveInspection := clitest.Inspect(ctx, sensitive, sensitiveInspectionRequest)
	sensitiveReport, err := sensitiveInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real sensitive rejection (check 1): err is nil, want non-nil")
	}
	if len(sensitiveReport.Diagnostics) != 1 {
		t.Fatalf("expected one real sensitive rejection (check 2): len(sensitiveReport.Diagnostics) = %d, want %d", len(sensitiveReport.Diagnostics), 1)
	}

	sensitiveDiagnostic := sensitiveReport.Diagnostics[0]
	if !sensitiveDiagnostic.Sensitive {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.Sensitive = false, want true")
	}
	if !sensitiveDiagnostic.InputRedacted {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.InputRedacted = false, want true")
	}
	if sensitiveDiagnostic.Rejection == nil || len(sensitiveDiagnostic.Rejection.Expected) != 0 {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.Rejection == nil || len(sensitiveDiagnostic.Rejection.Expected) != 0 = true, want false")
	}

	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Sensitive(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).InputRedacted(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().Code("dock-code"),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().SpansExactly(sensitiveDiagnostic.Rejection.Spans...),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Span(*sensitiveDiagnostic.Span),
	}
	sensitiveInspection.Require(t, inspectionExpectations2...)
}

func diagnosticRejectionApplication(t *testing.T, sensitive bool) cli.Application {
	t.Helper()
	type configuration struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		if sensitive {
			rejectionSpan := cli.Rejection.At(0, 0, 2)
			expectedValues := cli.Rejection.Expected("SECRET-A", "SECRET-B")
			sensitivity := cli.Rejection.Sensitive()
			message := cli.Rejection.Message("dock-code", "SECRET-MESSAGE", rejectionSpan, expectedValues, sensitivity)
			return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
		}
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("A1", "B2")
		message := cli.Rejection.Message("dock-code", "invalid dock code", rejectionSpan, expectedValues)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	language := cli.TokenLanguage[string]{
		Name:   "dock-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, language).Long("code")
		},
	}
	return clitest.Compile(t, definition)
}
