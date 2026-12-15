package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestContinuationFactObservation(t *testing.T) {
	t.Parallel()
	cause := errors.New("fact failed")
	for _, tc := range []struct {
		name             string
		distinct, failed bool
		calls            int
	}{
		{name: "aliases", calls: 1},
		{name: "independent", distinct: true, calls: 2},
		{name: "failed aliases", failed: true, calls: 1},
		{name: "independent failures", distinct: true, failed: true, calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type root struct{}
			type child struct{ Mode, Fact string }
			calls, loads := 0, 0
			definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
				r.Subcommands.Command(cli.Command[root]{Name: "serve", Declare: func(p *cli.CommandBuilder[root]) {
					p.Dialect.ResponseFiles(false)
					declare := func(c *cli.CommandBuilder[child]) {
						c.Dialect.ResponseFiles(true)
						f := c.Facts.Resolve(&c.Config.Fact, func(context.Context, *child, cli.Dependencies) (string, error) { return "ready", nil }).Destination()
						mode := c.Flags.String(&c.Config.Mode)
						mode.Long("mode")
						mode.AvailableWhen(c.When.Equal(f, "ready"))
					}
					if tc.distinct {
						p.Subcommands.Command(cli.Command[child]{Name: "alpha", Declare: declare})
						p.Subcommands.Command(cli.Command[child]{Name: "alpine", Declare: declare})
					} else {
						p.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: declare})
					}
					p.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				}})
			}}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, Facts: []cli.FactProvider{cli.FactsFor[child](func(context.Context, *cli.FactSupply[child]) error {
				calls++
				if tc.failed {
					return cause
				}
				return nil
			})}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Content: []byte("--mode tail")}, nil
			}}}
			got, err := app.Complete(t.Context(), request)
			var values []string
			for _, item := range got.Items {
				values = append(values, item.Value)
			}
			t.Logf("calls=%d loads=%d items=%v partial=%t err=%v diagnostics=%d", calls, loads, values, got.Partial, err, len(got.Diagnostics))
			if calls != tc.calls || loads != 1 {
				t.Errorf("calls %d loads %d want %d and 1", calls, loads, tc.calls)
			}
			if tc.failed {
				if !got.Partial || !errors.Is(err, cause) || len(got.Diagnostics) != tc.calls || len(values) != 0 {
					t.Fatal("failed observation was not retained exactly")
				}
				for _, diagnostic := range got.Diagnostics {
					if diagnostic.Code != cli.DiagnosticFactSupplyFailure {
						t.Fatalf("unexpected diagnostic code: %v", diagnostic.Code)
					}
				}
				if count := len(cli.Diagnostics(err).Diagnostics); count != len(got.Diagnostics) {
					t.Fatalf("returned error diagnostics=%d, artifact diagnostics=%d", count, len(got.Diagnostics))
				}
			} else if got.Partial || err != nil || len(got.Diagnostics) != 0 || !slices.Contains(values, "alpha") || !slices.Contains(values, "alpine") {
				t.Errorf("viable candidates lost")
			}
		})
	}
}
