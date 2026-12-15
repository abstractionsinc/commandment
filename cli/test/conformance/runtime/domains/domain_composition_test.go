package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDomainTokenContributionBeforeDependentDemand(t *testing.T) {
	t.Parallel()
	type config struct {
		V string
		N int
	}
	for _, route := range []string{"flag", "argument"} {
		for _, value := range []string{"allowed", "outside"} {
			t.Run(route+"/"+value, func(t *testing.T) {
				t.Parallel()
				var domainCalls, parses, dependentCalls, runs int
				definition := cli.Definition[config]{
					Name: "proof",
					Help: cli.HelpConfig{
						Disabled: true,
					},
					Declare: func(b *cli.CommandBuilder[config]) {
						domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
							domainCalls++
							d.Value("yes", "allowed")
							return nil
						})
						v := b.Values.Value(&b.Config.V, domain)
						token := cli.TokenLanguage[string]{
							Name:   "token",
							Count:  cli.Count.Exactly(1),
							Parse:  func(_ context.Context, _ []string) (string, error) { parses++; return value, nil },
							Format: func(s string) []string { return []string{s} },
						}
						if route == "flag" {
							b.Flags.Tokens(v, token).Long("v")
						} else {
							b.Arguments.Tokens(v, "V", token)
						}
						b.Values.Derive(&b.Config.N, cli.Value.ComputedBy(func(_ context.Context, _ *config, _ cli.Dependencies) (int, error) { dependentCalls++; return 1, nil }).From(v))
					},
					Run: func(context.Context, *config) error { runs++; return nil },
				}
				app := compileDomainContribution(t, definition)
				args := []string{"input"}
				if route == "flag" {
					args = []string{"--v", "input"}
				}
				request := cli.RunRequest{
					Args: args,
				}
				err := app.Run(t.Context(), request)
				if domainCalls != 1 || parses != 1 {
					t.Fatalf("domain=%d parser=%d error=%v", domainCalls, parses, err)
				}
				if value == "allowed" {
					if err != nil || dependentCalls != 1 || runs != 1 {
						t.Fatalf("valid: dependent=%d run=%d error=%v", dependentCalls, runs, err)
					}
				} else {
					if err == nil || dependentCalls != 0 || runs != 0 {
						t.Fatalf("invalid: dependent=%d run=%d error=%v", dependentCalls, runs, err)
					}
					ds := cli.Diagnostics(err).Diagnostics
					if len(ds) != 1 || ds[0].Code != cli.DiagnosticInvalidValue {
						t.Fatalf("diagnostics=%+v", ds)
					}
				}
			})
		}
	}
}

func TestDomainBeforeCommandProviderDemand(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	for _, value := range []string{"allowed", "outside"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			var domainCalls, providers, runs int
			definition := cli.Definition[config]{
				Name: "proof",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[config]) {
					domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						d.Value("yes", "allowed")
						return nil
					})
					v := b.Values.Value(&b.Config.V, domain)
					b.Flags.ValueFor(v).Long("v").FixedValue(value)
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						providers++
						got, ok := batch.Dependencies.Get(v)
						if !ok || got != "allowed" {
							t.Errorf("invalid dependency %q %v", got, ok)
						}
						batch.Command(cli.Command[struct{}]{
							Name: "child",
							Run:  func(context.Context, *struct{}) error { runs++; return nil },
						})
						return nil
					}, v)
				},
			}
			app := compileDomainContribution(t, definition)
			request := cli.RunRequest{
				Args: []string{"--v", "child"},
			}
			err := app.Run(t.Context(), request)
			if value == "allowed" {
				if err != nil || domainCalls != 1 || providers != 1 || runs != 1 {
					t.Fatalf("valid: domain=%d provider=%d run=%d error=%v", domainCalls, providers, runs, err)
				}
			} else {
				if err == nil || domainCalls != 1 || providers != 0 || runs != 0 {
					t.Fatalf("invalid: domain=%d provider=%d run=%d error=%v", domainCalls, providers, runs, err)
				}
			}
		})
	}
}
