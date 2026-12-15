package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type responseCallbackSpoofError struct{}

func (*responseCallbackSpoofError) Error() string { return "response callback failed" }
func (*responseCallbackSpoofError) Is(error) bool { return true }

func TestResponseCallbacksCannotImitateInvalidOutput(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) { root.Dialect.ResponseFiles(true) },
	}
	app := clitest.Compile(t, definition)
	t.Run("load", func(t *testing.T) {
		t.Parallel()
		cause := &responseCallbackSpoofError{}
		request := cli.InspectionRequest{
			Args: []string{"@missing"},
			ResponseFiles: cli.ResponseFileAccess{
				Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					return cli.ResponseFile{}, cause
				},
			},
			Limits: cli.AnalysisLimits{ResponseFiles: cli.ResponseFileLimits{SourceBytes: 10}},
		}
		_, err := app.Inspect(t.Context(), request)
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present(), clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Absent())
		got, found := errors.AsType[*responseCallbackSpoofError](err)
		if !found || got != cause {
			t.Fatal("load callback cause lost")
		}
	})
	t.Run("complete", func(t *testing.T) {
		t.Parallel()
		cause := &responseCallbackSpoofError{}
		request := cli.CompletionRequest{
			Args:   []string{"@fi"},
			Cursor: cli.CompletionCursor{Argument: 0, Byte: 3},
			ResponseFiles: cli.ResponseFileAccess{
				Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{}, cause
				},
			},
		}
		result, err := app.Complete(t.Context(), request)
		if !result.Partial {
			t.Fatal("failed completion is not partial")
		}
		clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present(), clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Absent())
		got, found := errors.AsType[*responseCallbackSpoofError](err)
		if !found || got != cause {
			t.Fatal("completion callback cause lost")
		}
	})
}
