package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestContinuationComputedObservation(t *testing.T) {
	t.Parallel()
	cause := errors.New("computed failure")
	for _, tc := range []struct {
		name                                 string
		distinct, failed, dependency, domain bool
		calls                                int
	}{
		{name: "aliases", calls: 1},
		{name: "dependencies", dependency: true, calls: 1},
		{name: "domain dependencies", dependency: true, domain: true, calls: 1},
		{name: "independent", distinct: true, dependency: true, calls: 2},
		{name: "independent domain dependencies", distinct: true, dependency: true, domain: true, calls: 2},
		{name: "failed aliases", failed: true, calls: 1},
		{name: "failed dependencies", failed: true, dependency: true, calls: 1},
		{name: "failed domain dependencies", failed: true, dependency: true, domain: true, calls: 1},
		{name: "independent failures", failed: true, distinct: true, dependency: true, calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type root struct{}
			type child struct{ Seed, Ready, Mode string }
			calls, loads, domains := 0, 0, 0
			definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
				r.Subcommands.Command(cli.Command[root]{Name: "serve", Declare: func(p *cli.CommandBuilder[root]) {
					p.Dialect.ResponseFiles(false)
					declare := func(c *cli.CommandBuilder[child]) {
						c.Dialect.ResponseFiles(true)
						var seed cli.Destination[child, string]
						if tc.domain {
							domain := c.Values.Domain(func(_ context.Context, _ *child, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
								domains++
								b.Value("input", "input")
								return nil
							})
							seed = c.Values.Value(&c.Config.Seed, domain)
						} else {
							seed = c.Values.String(&c.Config.Seed)
						}
						c.Flags.ValueFor(seed).Long("seed")
						ready := c.Values.String(&c.Config.Ready)
						producer := cli.Value.ComputedBy(func(_ context.Context, cfg *child, deps cli.Dependencies) (string, error) {
							calls++
							if tc.dependency {
								v, ok := deps.Get(seed)
								if !ok || v != "input" || cfg.Seed != v {
									t.Errorf("dependency %q %t config=%+v", v, ok, cfg)
								}
							}
							if tc.failed {
								return "", cause
							}
							return "ready", nil
						})
						if tc.dependency {
							producer = producer.From(seed)
						}
						c.Values.ComputedDefault(ready, producer)
						mode := c.Flags.String(&c.Config.Mode)
						mode.Long("mode")
						mode.AvailableWhen(c.When.Equal(ready, "ready"))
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
			request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Content: []byte("--seed=input --mode tail")}, nil
			}}}
			got, err := app.Complete(t.Context(), request)
			var values []string
			for _, item := range got.Items {
				values = append(values, item.Value)
			}
			t.Logf("calls=%d loads=%d items=%v partial=%t err=%v diagnostics=%d", calls, loads, values, got.Partial, err, len(got.Diagnostics))
			if tc.domain && domains != tc.calls {
				t.Errorf("domain evaluations=%d, want %d", domains, tc.calls)
			}
			if calls != tc.calls || loads != 1 {
				t.Errorf("calls %d loads %d want %d and 1", calls, loads, tc.calls)
			}
			if tc.failed {
				if !got.Partial || !errors.Is(err, cause) || len(got.Diagnostics) != tc.calls || len(values) != 0 {
					t.Fatal("failed observation was not retained exactly")
				}
				for _, diagnostic := range got.Diagnostics {
					if diagnostic.Code != cli.DiagnosticValueComputationFailure {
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
