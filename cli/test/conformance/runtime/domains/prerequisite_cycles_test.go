package conformance

import (
	"context"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDomainPrerequisiteCycles(t *testing.T) {
	t.Parallel()
	type config struct {
		Base   string
		First  string
		Second string
	}
	for _, cycle := range []bool{false, true} {
		name := "acyclic"
		if cycle {
			name = "cyclic"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			definition := cli.Definition[config]{
				Name: "proof",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[config]) {
					base := b.Values.String(&b.Config.Base)
					firstDomain := b.Values.Domain(func(_ context.Context, c *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						calls = append(calls, "first:"+c.Base)
						d.Value("one", "one")
						return nil
					}, base)
					first := b.Values.Value(&b.Config.First, firstDomain)
					secondDomain := b.Values.Domain(func(_ context.Context, c *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						calls = append(calls, "second:"+c.First)
						d.Value("two", "two")
						return nil
					}, first)
					second := b.Values.Value(&b.Config.Second, secondDomain)
					if cycle {
						b.Values.ComputedDefault(base, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							calls = append(calls, "compute")
							return "base", nil
						}).From(second))
					} else {
						b.Values.Default(base, "base")
					}
					b.Flags.ValueFor(first).Long("first")
					b.Flags.ValueFor(second).Long("second")
				},
				Run: func(context.Context, *config) error { return nil },
			}
			app, err := cli.Compile(definition)
			if cycle {
				if err == nil || len(calls) != 0 {
					t.Fatalf("cycle: err=%v calls=%v", err, calls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			request := cli.RunRequest{
				Args: []string{"--second", "two", "--first", "one"},
			}
			if err = app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(calls, []string{"first:base", "second:one"}) {
				t.Fatalf("calls=%v", calls)
			}
		})
	}
}
