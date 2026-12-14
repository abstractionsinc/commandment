package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Diagnostic discovery has its own completeness, independent of both item
// truncation and the partial status of a failed Completion operation.
func TestCompletionDiagnosticCompleteness(t *testing.T) {
	t.Parallel()
	type config struct{ Alpha, Beta, Gamma bool }
	first := errors.New("first provider failure")
	second := errors.New("second provider failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Alpha).Long("alpha")
			root.Flags.Bool(&root.Config.Beta).Long("beta")
			root.Flags.Bool(&root.Config.Gamma).Long("gamma")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return first }
			root.Subcommands.CommandsFrom(provideCommands)
			rootProvideCommands := func(context.Context, *cli.CommandBatch[config]) error { return second }
			root.Subcommands.CommandsFrom(rootProvideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	base := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	ctx := t.Context()
	full := clitest.Complete(ctx, app, base)
	limitedRequest := base
	limitedRequest.Limits.Diagnostics = 1
	limited := clitest.Complete(ctx, app, limitedRequest)
	itemRequest := base
	itemRequest.Limit = 1
	itemLimited := clitest.Complete(ctx, app, itemRequest)
	for _, tc := range []struct {
		proof                     clitest.CompletionResult
		count                     int
		truncated, itemsTruncated bool
	}{{
		proof:          full,
		count:          2,
		truncated:      false,
		itemsTruncated: false,
	}, {
		proof:          limited,
		count:          1,
		truncated:      true,
		itemsTruncated: false,
	}, {
		proof:          itemLimited,
		count:          2,
		truncated:      false,
		itemsTruncated: true,
	}} {
		c, err := tc.proof.Completion()
		if !errors.Is(err, first) {
			t.Fatal("invalid diagnostic completeness premise (check 1): !errors.Is(err, first) = true, want false")
		}
		if !errors.Is(err, second) {
			t.Fatal("invalid diagnostic completeness premise (check 2): !errors.Is(err, second) = true, want false")
		}
		if !c.Partial {
			t.Fatal("invalid diagnostic completeness premise (check 3): c.Partial = false, want true")
		}
		if c.DiagnosticsTruncated != tc.truncated {
			t.Fatal("invalid diagnostic completeness premise (check 4): c.DiagnosticsTruncated != tc.truncated = true, want false")
		}
		if c.Truncated != tc.itemsTruncated {
			t.Fatal("invalid diagnostic completeness premise (check 5): c.Truncated != tc.itemsTruncated = true, want false")
		}
		if len(c.Diagnostics) != tc.count {
			t.Fatalf("invalid diagnostic completeness premise (check 6): len(c.Diagnostics) = %d, want %d", len(c.Diagnostics), tc.count)
		}

		for _, d := range c.Diagnostics {
			if d.Code != cli.DiagnosticCommandProviderFailure {
				t.Fatalf("unexpected diagnostic code: %v", d.Code)
			}
		}
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticCommandProviderFailure))
	full.Require(t, failure, clitest.CompletionPartial(), clitest.CompletionNotTruncated(), clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)))
	itemLimited.Require(t, failure, clitest.CompletionPartial(), clitest.CompletionTruncated(), clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)))
	limitedExpectations := []clitest.CompletionExpectation{
		failure,
		clitest.CompletionPartial(),
		clitest.CompletionNotTruncated(),
		clitest.DiagnosticsTruncated(),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticCommandProviderFailure),
	}
	limited.Require(t, limitedExpectations...)
}
