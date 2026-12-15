package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestPolicyConfigurationUsesSubjectsAndDependencies(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C string }
	rules, advisories, runs := 0, 0, 0
	definition := cli.Definition[config]{Name: "proof", Declare: func(root *cli.CommandBuilder[config]) {
		a := root.Values.String(&root.Config.A)
		root.Flags.ValueFor(a).Long("a")
		b := root.Values.String(&root.Config.B)
		root.Flags.ValueFor(b).Long("b")
		c := root.Values.String(&root.Config.C)
		root.Flags.ValueFor(c).Long("c")
		root.Rule.Check("check", func(_ context.Context, cfg *config, d cli.Dependencies) (bool, error) {
			rules++
			if *cfg != (config{A: "alpha", C: "charlie"}) {
				t.Errorf("rule config=%+v", *cfg)
			}
			if _, ok := d.State(a); !ok {
				t.Error("subject State missing")
			}
			if _, ok := d.State(b); ok {
				t.Error("peer State exposed")
			}
			if value, ok := d.Get(c); !ok || value != "charlie" {
				t.Errorf("dependency Get=%q %v", value, ok)
			}
			return true, nil
		}).Subject(a).DependsOn(c)
		root.Advisory.Detect(func(_ context.Context, cfg *config, d cli.Dependencies) (bool, error) {
			advisories++
			if *cfg != (config{B: "bravo"}) {
				t.Errorf("advisory config=%+v", *cfg)
			}
			if _, ok := d.State(b); !ok {
				t.Error("subject State missing")
			}
			if _, ok := d.State(a); ok {
				t.Error("peer State exposed")
			}
			return false, nil
		}, cli.Advisory{Code: "notice", Severity: cli.NoticeSeverityWarning, Message: "notice"}).Subject(b)
	}, Run: func(_ context.Context, c *config) error {
		runs++
		if *c != (config{A: "alpha", B: "bravo", C: "charlie"}) {
			t.Errorf("execution config=%+v", *c)
		}
		return nil
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Run(t.Context(), cli.RunRequest{Args: []string{"--a", "alpha", "--b", "bravo", "--c", "charlie"}}); err != nil {
		t.Fatal(err)
	}
	if rules != 1 || advisories != 1 || runs != 1 {
		t.Fatalf("calls=%d/%d/%d", rules, advisories, runs)
	}
}
