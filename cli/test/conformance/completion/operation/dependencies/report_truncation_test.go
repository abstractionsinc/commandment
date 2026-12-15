package conformance

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Completion diagnostic truncation is one budget across every established
// materialization failure. Candidate truncation remains an independent limit.
func TestCompletionCrossPhaseDiagnosticBudget(t *testing.T) {
	t.Parallel()
	type config struct{ Needed, Alpha, Beta, Gamma bool }
	firstCause := errors.New("first provider failure")
	secondCause := errors.New("second provider failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Needed).Long("needed")
			root.Flags.Bool(&root.Config.Alpha).Long("alpha")
			root.Flags.Bool(&root.Config.Beta).Long("beta")
			root.Flags.Bool(&root.Config.Gamma).Long("gamma")
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return firstCause
			})
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error {
				return secondCause
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	base := cli.CompletionRequest{
		Args:   []string{""},
		Cursor: cli.CompletionCursor{Argument: 0},
	}
	full, fullErr := app.Complete(t.Context(), base)
	if fullErr == nil || !full.Partial {
		t.Fatalf("unbounded completion error=%v partial=%t, want partial failure", fullErr, full.Partial)
	}
	if len(full.Diagnostics) != 2 || full.DiagnosticsTruncated {
		t.Fatalf("unbounded diagnostics=%v truncated=%t, want two complete provider failures", full.Diagnostics, full.DiagnosticsTruncated)
	}
	if !errors.Is(fullErr, firstCause) || !errors.Is(fullErr, secondCause) {
		t.Fatalf("unbounded completion error=%v, want both provider causes", fullErr)
	}
	for _, diagnostic := range full.Diagnostics {
		if diagnostic.Code != cli.DiagnosticCommandProviderFailure {
			t.Fatalf("unbounded diagnostic=%+v, want provider failure", diagnostic)
		}
	}

	for _, limit := range []int{1, 2, 3} {
		t.Run("diagnostics "+strconv.Itoa(limit), func(t *testing.T) {
			t.Parallel()
			request := base
			request.Limits.Diagnostics = limit
			result, completeErr := app.Complete(t.Context(), request)
			wantCount := min(limit, len(full.Diagnostics))
			wantTruncated := len(full.Diagnostics) > limit
			if len(result.Diagnostics) != wantCount || result.DiagnosticsTruncated != wantTruncated || !result.Partial {
				t.Fatalf("limit=%d diagnostics=%v truncated=%t partial=%t, want %d/%t", limit, result.Diagnostics, result.DiagnosticsTruncated, result.Partial, wantCount, wantTruncated)
			}
			for index, diagnostic := range result.Diagnostics {
				if diagnostic.Code != full.Diagnostics[index].Code {
					t.Fatalf("limit=%d diagnostic %d code=%s, want committed prefix %s", limit, index, diagnostic.Code, full.Diagnostics[index].Code)
				}
			}
			if !errors.Is(completeErr, firstCause) || !errors.Is(completeErr, secondCause) {
				t.Fatalf("limit=%d error=%v, want independent provider causes preserved", limit, completeErr)
			}
			if result.Truncated {
				t.Fatalf("limit=%d candidate truncation raised by diagnostic limit", limit)
			}
		})
	}

	t.Run("candidate truncation independent", func(t *testing.T) {
		t.Parallel()
		request := base
		request.Limit = 1
		request.Limits.Diagnostics = len(full.Diagnostics)
		result, completeErr := app.Complete(t.Context(), request)
		if completeErr == nil {
			t.Fatal("Complete() error = nil, want provider failures")
		}
		if !result.Truncated {
			t.Fatalf("candidate limit did not truncate items: %+v", result.Items)
		}
		if result.DiagnosticsTruncated {
			t.Fatalf("candidate limit reused as diagnostic truncation: %+v", result.Diagnostics)
		}
		if len(result.Diagnostics) != len(full.Diagnostics) {
			t.Fatalf("candidate limit altered diagnostics: %v", result.Diagnostics)
		}
		if !slices.EqualFunc(result.Diagnostics, full.Diagnostics, func(left, right cli.Diagnostic) bool {
			return left.Code == right.Code
		}) {
			t.Fatalf("candidate limit altered diagnostic identity: %v", result.Diagnostics)
		}
	})
}
