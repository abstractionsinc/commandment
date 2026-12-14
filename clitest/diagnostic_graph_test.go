package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticGraphClosesCrossSourceRejection(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			value := root.Values.String(&root.Config.Value)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				parse := func(_ context.Context, tokens []string) (string, error) {
					span := cli.Rejection.Across(0, 0, 1, len(tokens[1]))
					err := cli.Rejection.Message("cross", "invalid pair", span)
					return "", err
				}
				format := func(value string) []string { return []string{value, "second"} }
				arity := cli.Count.Exactly(2)
				language := cli.TokenLanguage[string]{
					Name:   "cross",
					Count:  arity,
					Parse:  parse,
					Format: format,
				}
				form.Tokens(value, "value", language)
			})
		},
	}
	app := clitest.Compile(t, definition)
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:     request.Path,
			Content: []byte("ZZ"),
		}
		return response, nil
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"@first", "@second"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("cross-source input was not rejected")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(report.Diagnostics))
	}
	if report.Diagnostics[0].Rejection == nil {
		t.Fatal("diagnostic lacks a rejection")
	}
	if len(report.Diagnostics[0].Rejection.Spans) != 2 {
		t.Fatalf("got %d rejection spans, want 2", len(report.Diagnostics[0].Rejection.Spans))
	}
	spans := report.Diagnostics[0].Rejection.Spans
	if spans[0].Source == spans[1].Source {
		t.Fatalf("rejection spans share source %v", spans[0].Source)
	}
	if spans[0].Source == (cli.InputSourceID{}) {
		t.Fatal("first rejection span lacks source identity")
	}
	if spans[1].Source == (cli.InputSourceID{}) {
		t.Fatal("second rejection span lacks source identity")
	}
	for _, span := range spans {
		source, ok := report.Sources[span.Source]
		if !ok {
			t.Fatalf("missing report-local source %v", span.Source)
		}
		if source.ID != span.Source {
			t.Fatalf("source ID: got %v, want %v", source.ID, span.Source)
		}
		if span.Start.Offset != 0 {
			t.Fatalf("rejection start offset: got %d, want 0", span.Start.Offset)
		}
		if span.End.Offset != 2 {
			t.Fatalf("rejection end offset: got %d, want 2", span.End.Offset)
		}
	}
	proof := clitest.Diagnostics(err)
	diagnostic := clitest.DiagnosticAt(0)
	rejection := diagnostic.Rejection()
	graphChecks := []clitest.DiagnosticReportExpectation{
		clitest.DiagnosticInputGraphClosed(),
		rejection.Code("cross"),
		rejection.SpansExactly(spans...),
	}
	proof.Require(t, graphChecks...)
}
