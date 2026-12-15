package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The transitive missing leaf is a required Fact, not the computed value
// which consumes it. Its different public diagnostic code disambiguates it.
func TestTypedCausalLeaf(t *testing.T) {
	t.Parallel()
	for _, keyed := range []bool{false, true} {
		for _, supply := range []bool{false, true} {
			t.Run(fmt.Sprintf("keyed=%t/supply=%t", keyed, supply), func(t *testing.T) {
				t.Parallel()
				type config struct {
					Fact, Intermediate, Seed, Target string
					Map                              map[string]string
				}
				cause := errors.New("independent domain failure")
				var leaf cli.Destination[config, string]
				var failed, computed, callback int
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
					leaf = r.Facts.Require(&r.Config.Fact)
					inter := r.Values.String(&r.Config.Intermediate)
					r.Values.ComputedDefault(inter, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { computed++; return "ready", nil }).From(leaf))
					bad := r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						failed++
						return cause
					})
					if keyed {
						good := r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
							callback++
							b.Value("choice", "choice")
							return nil
						}, inter)
						m := r.Values.Keyed(&r.Config.Map, cli.Value.Keyed(bad, good))
						r.Flags.Keyed(m).Long("target")
					} else {
						seed := r.Values.Value(&r.Config.Seed, bad)
						r.Flags.ValueFor(seed).Long("seed")
						r.Flags.String(&r.Config.Target).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							callback++
							return cli.CompletionContribution{}, nil
						}).From(seed, inter).Long("target")
					}
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
				}
				var args []string
				if !keyed {
					args = append(args, "--seed=bad")
				}
				args = append(args, "--target", "cho")
				request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: 3}, Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}}}
				if supply {
					request.Facts = []cli.FactProvider{cli.FactsFor[config](func(_ context.Context, s *cli.FactSupply[config]) error { s.Set(leaf, "present"); return nil })}
				}
				result, err := app.Complete(t.Context(), request)
				wantCallback := boolCount(keyed && supply)
				if !result.Partial || causeOccurrences(err, cause) != 1 || failed != 1 || computed != boolCount(supply) || callback != wantCallback || len(result.Items) != wantCallback || wantCallback == 1 && result.Items[0].Value != "choice" {
					t.Errorf("result=%+v err=%v calls failed=%d computed=%d callback=%d", result, err, failed, computed, callback)
				}
				for _, ds := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
					got := map[cli.DiagnosticCode]int{}
					for _, d := range ds {
						got[d.Code]++
					}
					if len(ds) != 1+boolCount(!supply) || got[cli.DiagnosticMissingFact] != boolCount(!supply) || got[cli.DiagnosticValueDomainProvisionFailure] != 1 {
						t.Errorf("diagnostics=%v", got)
					}
				}
			})
		}
	}
}
