package conformance

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestFixedShortcutSelectsDirectProviderDeclaration(t *testing.T) { //nolint:tparallel // Subtests share provider and handler call counters and compare deltas sequentially.
	t.Parallel()
	calls, runs := 0, 0
	testDefinition := cli.Definition[struct{}]{Name: "tool", Declare: func(r *cli.CommandBuilder[struct{}]) {
		r.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[struct{}]) error {
			calls++
			b.Command(cli.Command[struct{}]{Name: "outer", Declare: func(c *cli.CommandBuilder[struct{}]) {
				c.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"inner"}})
				c.Subcommands.Command(cli.Command[struct{}]{Name: "inner", Run: func(context.Context, *struct{}) error { runs++; return nil }})
			}})
			return nil
		})
	}}
	a := clitest.Compile(t, testDefinition)
	for _, args := range [][]string{{"outer", "inner"}, {"quick"}} { //nolint:paralleltest // Shares provider and handler call counters; parallel execution would race.
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			before := runs
			c := calls
			e := a.Run(t.Context(), cli.RunRequest{Args: args})
			t.Logf("err=%v provider=%d handler=%d", e, calls-c, runs-before)
			if e != nil || runs-before != 1 || calls-c != 1 {
				t.Fatalf("Run(%v) error=%v, provider calls=%d, handler calls=%d; want one call each", args, e, calls-c, runs-before)
			}
		})
	}
}
