package conformance

import (
	"context"
	"math"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDeferredKeyDeclarationValidity(t *testing.T) {
	t.Parallel()
	type config struct{ M map[float64]string }
	for _, route := range []string{"fixed", "implicit", "default", "shortcut"} {
		for _, valueDomain := range []string{"plain", "static", "dynamic"} {
			for _, malformed := range []bool{false, true} {
				name := "valid"
				if malformed {
					name = "nan"
				}
				t.Run(route+"/"+valueDomain+"/"+name, func(t *testing.T) {
					t.Parallel()
					calls := 0
					key := 1.0
					if malformed {
						key = math.NaN()
					}
					definition := cli.Definition[config]{Name: "proof", Declare: func(b *cli.CommandBuilder[config]) {
						keys := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[float64]) error {
							calls++
							d.Value("one", 1)
							return nil
						})
						values := cli.Value.String()
						switch valueDomain {
						case "static":
							values = cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("ok", "value") })
						case "dynamic":
							values = b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
								calls++
								d.Value("ok", "value")
								return nil
							})
						}
						dest := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(keys, values))
						input := map[float64]string{key: "value"}
						switch route {
						case "fixed":
							b.Flags.Keyed(dest).Long("fixed").FixedValue(input)
						case "implicit":
							b.Flags.Keyed(dest).Long("implicit").ImplicitValue(input)
						case "default":
							b.Values.Default(dest, input)
						case "shortcut":
							b.Subcommands.Command(cli.Command[struct{}]{Name: "child", Declare: func(child *cli.CommandBuilder[struct{}]) {
								child.Shortcut(cli.CommandShortcut{Name: "quick"}).Default(dest, input)
							}})
						}
					}, Run: func(context.Context, *config) error { return nil }}
					app, err := cli.Compile(definition)
					if calls != 0 {
						t.Fatalf("Compile demanded domain: %d", calls)
					}
					if malformed {
						if err == nil {
							t.Fatal("accepted non-reflexive key")
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					_ = app.Schema()
					if calls != 0 {
						t.Fatalf("Schema demanded domain: %d", calls)
					}
				})
			}
		}
	}
}

func TestDeferredKeyProviderValidity(t *testing.T) {
	t.Parallel()
	type config struct{ M map[float64]string }
	for _, malformed := range []bool{false, true} {
		name := "valid"
		if malformed {
			name = "nan"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var domainCalls, providers atomic.Int64
			key := 1.0
			if malformed {
				key = math.NaN()
			}
			definition := cli.Definition[struct{}]{Name: "proof", Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					providers.Add(1)
					batch.Command(cli.Command[config]{Name: "dynamic", Declare: func(b *cli.CommandBuilder[config]) {
						d := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[float64]) error {
							domainCalls.Add(1)
							d.Value("one", 1)
							return nil
						})
						dest := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(d, cli.Value.String()))
						b.Flags.Keyed(dest).Long("fixed").FixedValue(map[float64]string{key: "value"})
					}})
					return nil
				})
				root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
					providers.Add(1)
					batch.Command(cli.Command[struct{}]{Name: "peer"})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"peer"}})
			counts := make(map[cli.CommandProviderOutcome]int)
			for _, provider := range inspection.CommandProviders {
				counts[provider.Outcome]++
				if provider.Outcome == cli.CommandProviderOutcomeInvalid && len(provider.CommandEntries) != 0 {
					t.Fatal("invalid batch published entries")
				}
			}
			if providers.Load() != 2 || domainCalls.Load() != 0 {
				t.Fatalf("providers=%d domain=%d", providers.Load(), domainCalls.Load())
			}
			if malformed {
				if err == nil || counts[cli.CommandProviderOutcomeInvalid] != 1 || counts[cli.CommandProviderOutcomeAccepted] != 1 {
					t.Fatalf("err=%v outcomes=%v", err, counts)
				}
				return
			}
			if err != nil || counts[cli.CommandProviderOutcomeAccepted] != 2 {
				t.Fatalf("err=%v outcomes=%v", err, counts)
			}
		})
	}
}
