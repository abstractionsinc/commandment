package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDomainConfigurationExcludesTransitivePrerequisites(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C string }
	computeCalls, domainCalls, runCalls := 0, 0, 0
	definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
		a := root.Values.String(&root.Config.A)
		root.Flags.ValueFor(a).Long("a")
		b := root.Values.String(&root.Config.B)
		root.Values.ComputedDefault(b, cli.Value.ComputedBy(func(_ context.Context, c *config, _ cli.Dependencies) (string, error) {
			computeCalls++
			if *c != (config{A: "alpha"}) {
				t.Errorf("computed config=%+v", *c)
			}
			return c.A + "-derived", nil
		}).From(a))
		domain := root.Values.Domain(func(_ context.Context, c *config, d cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
			domainCalls++
			if *c != (config{B: "alpha-derived"}) {
				t.Errorf("domain config=%+v", *c)
			}
			if value, ok := d.Get(b); !ok || value != "alpha-derived" {
				t.Errorf("B Get=%q %v", value, ok)
			}
			if _, ok := d.Get(a); ok {
				t.Error("transitive Get exposed")
			}
			if _, ok := d.State(a); ok {
				t.Error("transitive State exposed")
			}
			builder.Value("yes", "yes")
			return nil
		}, b)
		c := root.Values.Value(&root.Config.C, domain)
		root.Flags.ValueFor(c).Long("c")
	}, Run: func(_ context.Context, c *config) error {
		runCalls++
		if *c != (config{A: "alpha", B: "alpha-derived", C: "yes"}) {
			t.Errorf("execution config=%+v", *c)
		}
		return nil
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	_ = app.Schema()
	if domainCalls != 0 || computeCalls != 0 {
		t.Fatal("static demand")
	}
	if err = app.Run(t.Context(), cli.RunRequest{Args: []string{"--a", "alpha", "--c", "yes"}}); err != nil {
		t.Fatal(err)
	}
	if computeCalls != 1 || domainCalls != 1 || runCalls != 1 {
		t.Fatalf("calls=%d/%d/%d", computeCalls, domainCalls, runCalls)
	}
}
