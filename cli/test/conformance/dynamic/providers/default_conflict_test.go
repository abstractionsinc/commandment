package conformance

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderDefaultProofConflictPreservesIndependentBatches(t *testing.T) {
	t.Parallel()
	type config = struct{}
	for _, intrinsic := range []bool{false, true} {
		t.Run(fmt.Sprintf("intrinsic=%t", intrinsic), func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						calls.Add(1)
						batch.Command(cli.Command[config]{Name: "first"}).Default()
						if intrinsic {
							batch.Command(cli.Command[config]{Name: "duplicate-default"}).Default()
						}
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						calls.Add(1)
						batch.Command(cli.Command[config]{Name: "second"}).Default()
						return nil
					})
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						calls.Add(1)
						batch.Command(cli.Command[config]{Name: "independent"})
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			root := clitest.RootCommand()
			first := root.ProviderAt(0)
			second := root.ProviderAt(1)
			independent := root.ProviderAt(2)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"independent"}})
			wantFirst := cli.CommandProviderOutcomeRejected
			wantSecond := cli.CommandProviderOutcomeRejected
			failure := clitest.FailsWith(
				clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
				clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidCommandBatch),
				clitest.DiagnosticAt(1).Code(cli.DiagnosticInvalidCommandBatch),
			)
			if intrinsic {
				wantFirst = cli.CommandProviderOutcomeInvalid
				wantSecond = cli.CommandProviderOutcomeAccepted
				failure = clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch)))
			}
			proof.Require(t,
				failure,
				first.Outcome(wantFirst),
				first.EntriesExactly(),
				second.Outcome(wantSecond),
				independent.Outcome(cli.CommandProviderOutcomeAccepted),
				independent.EntriesExactly(root.Command("independent").CanonicalEntry()),
				root.Command("first").ObservedDoesNotExist(),
				root.Command("independent").Exists(),
			)
			if intrinsic {
				proof.Require(t, failure, second.EntriesExactly(root.Command("second").CanonicalEntry()), root.Command("second").Exists())
			} else {
				proof.Require(t, failure, second.EntriesExactly(), root.Command("second").ObservedDoesNotExist())
			}
			if calls.Load() != 3 {
				t.Fatalf("provider callbacks = %d, want 3", calls.Load())
			}
		})
	}
}
