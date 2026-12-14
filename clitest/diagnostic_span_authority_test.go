package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A response-file decode failure carries a real positioned span whose source is
// the acquired response source. This is the positive producer for
// DiagnosticLocator.SpanPositioned and SpanSource; the spanless negative is
// owned by TestDiagnosticDetailAbsence.
func TestDiagnosticSpanPositionAndSourceFromRealResponseFailure(t *testing.T) {
	t.Parallel()

	const diagnosticCode = cli.DiagnosticInvalidResponseFile
	proof, report := responseFileDecodeFailure(t)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != diagnosticCode {
		t.Fatalf("invalid response-file failure premise: %+v", report.Diagnostics)
	}
	diagnostic := report.Diagnostics[0]
	if diagnostic.Span == nil || diagnostic.Span.Start.Line < 1 {
		t.Fatal("producer did not publish a positioned span: diagnostic.Span == nil || diagnostic.Span.Start.Line < 1 = true, want false")
	}
	if diagnostic.Span.Start.Column < 1 {
		t.Fatal("producer did not publish a positioned span: diagnostic.Span.Start.Column < 1 = true, want false")
	}

	source, ok := report.Sources[diagnostic.Span.Source]
	if !ok || source.Kind != cli.InputKindResponseFile {
		t.Fatalf("producer did not publish the span source: %+v, sources %+v", diagnostic.Span, report.Sources)
	}
	failure := clitest.FailsWith(clitest.Diagnostic(diagnosticCode).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		clitest.Diagnostic(diagnosticCode).SpanPositioned(),
		clitest.Diagnostic(diagnosticCode).SpanSource().Kind(cli.InputKindResponseFile),
		clitest.Diagnostic(diagnosticCode).Span(*diagnostic.Span),
	}
	proof.Require(t, inspectionExpectations...)
}

func responseFileDecodeFailure(t *testing.T) (clitest.InspectionResult, cli.Inspection) {
	t.Helper()

	type configuration struct{}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "span",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		// NUL is rejected by the real response-file decoder, which attaches
		// the acquired source and its decoded position to the failure.
		response := cli.ResponseFile{
			Key:     "broken",
			Content: []byte{0x00},
		}
		return response, nil
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args:             []string{"@broken"},
		WorkingDirectory: "/work",
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid response-file content unexpectedly succeeded")
	}
	return proof, report
}
