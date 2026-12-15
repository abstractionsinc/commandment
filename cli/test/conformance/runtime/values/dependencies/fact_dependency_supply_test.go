package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A dependency value read during ordinary run settlement must trigger fact
// supply before the derived destination is computed, not only during provider
// namespace materialization.
func TestRunSettlesFactDependencyBeforeDerivedValue(t *testing.T) {
	t.Parallel()
	type config struct {
		Fact    string
		Derived string
	}
	var fact cli.Destination[config, string]
	var got config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			fact = root.Facts.Resolve(&root.Config.Fact, func(context.Context, *config, cli.Dependencies) (string, error) {
				return "resolved", nil
			}).Destination()
			root.Values.Derive(
				&root.Config.Derived,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
					value, _ := dependencies.Get(fact)
					return value, nil
				}).From(fact),
			)
		},
		Run: func(_ context.Context, config *config) error {
			got = *config
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	facts := []cli.FactProvider{cli.FactsFor[config](func(_ context.Context, supply *cli.FactSupply[config]) error {
		supply.Set(fact, "supplied")
		return nil
	})}
	if err := app.Run(t.Context(), cli.RunRequest{Facts: facts}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got.Fact != "supplied" || got.Derived != "supplied" {
		t.Fatalf("config = %+v, want supplied fact and derived value", got)
	}
}
