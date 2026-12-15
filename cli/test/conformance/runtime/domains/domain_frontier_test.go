package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Typed fixed contributions must cross effective-domain validation before any
// dependent computation can observe them. A late diagnostic is insufficient.
func TestFixedDomainFrontier(t *testing.T) {
	t.Parallel()
	type config struct {
		Scalar  string
		Seq     []string
		Map     map[string]string
		Derived int
	}
	for _, shape := range []string{"scalar", "sequence", "keyed"} {
		for _, input := range []string{"valid", "invalid"} {
			t.Run(shape+"/"+input, func(t *testing.T) {
				t.Parallel()
				domainCalls, derivedCalls, runCalls := 0, 0, 0
				value := "accepted"
				if input == "invalid" {
					value = "outside"
				}
				definition := cli.Definition[config]{
					Name: "proof",
					Help: cli.HelpConfig{
						Disabled: true,
					},
					Declare: func(b *cli.CommandBuilder[config]) {
						domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
							domainCalls++
							d.Value("yes", "accepted")
							return nil
						})
						var dep cli.Dependency
						switch shape {
						case "scalar":
							d := b.Values.Value(&b.Config.Scalar, domain)
							b.Flags.ValueFor(d).Long("v").FixedValue(value)
							dep = d
						case "sequence":
							d := b.Values.Sequence(&b.Config.Seq, domain)
							b.Flags.Sequence(d).Long("v").FixedValue([]string{value})
							dep = d
						case "keyed":
							d := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), domain))
							b.Flags.Keyed(d).Long("v").FixedValue(map[string]string{"key": value})
							dep = d
						}
						b.Values.Derive(&b.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, _ cli.Dependencies) (int, error) {
							derivedCalls++
							return 1, nil
						}).From(dep))
					},
					Run: func(context.Context, *config) error { runCalls++; return nil },
				}
				app := compileDomainContribution(t, definition)
				request := cli.RunRequest{
					Args: []string{"--v"},
				}
				err := app.Run(t.Context(), request)
				if input == "valid" {
					if err != nil || domainCalls != 1 || derivedCalls != 1 || runCalls != 1 {
						t.Fatalf("valid: domain=%d derived=%d run=%d err=%v", domainCalls, derivedCalls, runCalls, err)
					}
				} else {
					if err == nil || domainCalls != 1 || derivedCalls != 0 || runCalls != 0 {
						t.Errorf("invalid: domain=%d derived=%d run=%d err=%v", domainCalls, derivedCalls, runCalls, err)
					}
					report := cli.Diagnostics(err)
					if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticInvalidValue {
						t.Errorf("invalid diagnostics: %+v", report)
					}
				}
			})
		}
	}
}

func compileDomainContribution[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	return app
}
