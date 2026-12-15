package conformance

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderPublicationOwnsCancellationPhase(t *testing.T) {
	t.Parallel()
	for _, caller := range []error{context.Canceled, context.DeadlineExceeded, errors.New("caller cancellation")} {
		for _, independent := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/%t", caller, independent), func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				failure := errors.New("independent provider failure")
				definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						batch.Command(cli.Command[struct{}]{Name: "staged"})
						cancel(caller)
						if independent {
							return failure
						}
						return nil
					})
				}}
				app := clitest.Compile(t, definition)
				request := cli.InspectionRequest{}
				inspection, err := app.Inspect(ctx, request)
				if !errors.Is(err, caller) || errors.Is(err, failure) != independent {
					t.Fatalf("cause preservation: %v", err)
				}
				want, code := cli.CommandProviderOutcomeCanceled, cli.DiagnosticCommandProviderCancellation
				if independent {
					want, code = cli.CommandProviderOutcomeFailed, cli.DiagnosticCommandProviderFailure
				}
				if len(inspection.CommandProviders) != 1 || len(inspection.Diagnostics) != 1 || inspection.Diagnostics[0].Code != code {
					t.Fatalf("inspection=%+v", inspection)
				}
				for _, provider := range inspection.CommandProviders {
					if provider.Outcome != want || len(provider.CommandEntries) != 0 {
						t.Fatalf("provider=%+v", provider)
					}
				}
			})
		}
	}
}

func TestProviderDiagnosticBudgetRetainsAllCauses(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 3} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			causes := make([]error, n)
			for i := range causes {
				causes[i] = fmt.Errorf("provider failure %d", i)
			}
			definition := cli.Definition[struct{}]{Name: "tool", Declare: func(root *cli.CommandBuilder[struct{}]) {
				for _, cause := range causes {
					root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error { return cause })
				}
			}}
			app := clitest.Compile(t, definition)
			limits := cli.AnalysisLimits{Diagnostics: 1}
			check := func(err error) {
				t.Helper()
				report := cli.Diagnostics(err)
				if len(report.Diagnostics) != 1 || report.Truncated != (n > 1) {
					t.Fatalf("report=%+v", report)
				}
				for _, cause := range causes {
					if !errors.Is(err, cause) {
						t.Fatalf("lost cause %v", cause)
					}
				}
			}
			inspectRequest := cli.InspectionRequest{Limits: limits}
			inspection, err := app.Inspect(t.Context(), inspectRequest)
			check(err)
			if len(inspection.Diagnostics) != 1 || inspection.Truncated != (n > 1) {
				t.Fatalf("inspection diagnostics=%v truncated=%t", inspection.Diagnostics, inspection.Truncated)
			}
			completionRequest := cli.CompletionRequest{Args: []string{"s"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 1}, Limits: limits}
			completion, err := app.Complete(t.Context(), completionRequest)
			check(err)
			if len(completion.Diagnostics) != 1 || completion.DiagnosticsTruncated != (n > 1) || completion.Truncated {
				t.Fatalf("completion=%+v", completion)
			}
			runRequest := cli.RunRequest{Limits: limits}
			check(app.Run(t.Context(), runRequest))
		})
	}
}
