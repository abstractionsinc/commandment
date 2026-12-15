package conformance

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderDashlessCollisionRejectsOnlyConflictingBatch(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	var calls atomic.Int32
	definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
		b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
		b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
		b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
			calls.Add(1)
			batch.Command(cli.Command[struct{}]{Name: "ab"})
			return nil
		})
		b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
			calls.Add(1)
			batch.Command(cli.Command[struct{}]{Name: "survivor"})
			return nil
		})
	}}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	result := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"survivor"}})
	result.Require(t, clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch))), root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeRejected), root.ProviderAt(0).EntriesExactly(), root.ProviderAt(1).Outcome(cli.CommandProviderOutcomeAccepted), root.ProviderAt(1).EntriesExactly(root.Command("survivor").CanonicalEntry()))
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}
