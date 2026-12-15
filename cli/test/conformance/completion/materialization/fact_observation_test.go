package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Profile selection can resolve a field before the first fact-supply demand.
// Aliases inherit one declaration, a shortcut changes the selector before a
// fixed suffix. Neither the authoring callback nor the fact provider changes.
func TestFactChangedObservation(t *testing.T) {
	t.Parallel()
	type root struct{}
	type child struct{ Mode, Fact, Probe, Done string }
	var seen []string
	var declarations int
	var fact cli.Destination[child, string]
	definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
		r.Subcommands.Command(cli.Command[root]{Name: "serve", Declare: func(p *cli.CommandBuilder[root]) {
			p.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"--probe=yes", "--done=yes"}})
			p.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: func(c *cli.CommandBuilder[child]) {
				declarations++
				lang := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("a", "a"); b.Value("b", "b") })
				mode := c.Values.Value(&c.Config.Mode, lang)
				c.Values.Default(mode, "a")
				c.Flags.ValueFor(mode).Occurrences(cli.Count.Optional()).Long("mode")
				c.Profiles.Switch(mode, func(cases *cli.GrammarProfileCases[child, string]) {
					cases.Case("a", func(*cli.CommandBuilder[child]) {})
					cases.Case("b", func(*cli.CommandBuilder[child]) {})
				})
				fact = c.Facts.Require(&c.Config.Fact)
				c.Flags.String(&c.Config.Probe).Long("probe")
				done := c.Flags.String(&c.Config.Done)
				done.Long("done")
				done.AvailableWhen(c.When.Equal(fact, "a"))
				c.Shortcut(cli.CommandShortcut{Name: "al-other", Args: []string{"--mode=b"}})
			}})
		}})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("compile %v %+v", err, cli.Diagnostics(err))
	}
	provider := cli.FactsFor(func(_ context.Context, s *cli.FactSupply[child]) error {
		seen = append(seen, s.Config.Mode)
		if s.Config.Fact != "" || s.Config.Probe != "" || s.Config.Done != "" {
			t.Errorf("unexpected fields %+v", s.Config)
		}
		value := "a"
		if s.Config.Mode == "b" {
			value = "b"
		}
		s.Set(fact, value)
		return nil
	})
	for _, name := range []string{"alpha", "alpine", "al-other"} {
		seen = nil
		request := cli.InspectionRequest{Args: []string{"quick", name}, Facts: []cli.FactProvider{provider}}
		_, e := app.Inspect(t.Context(), request)

		want := ""
		if name == "al-other" {
			want = "b"
		}
		if !slices.Equal(seen, []string{want}) || (e != nil) != (want == "b") {
			t.Fatalf("independent oracle mismatch %s", name)
		}

	}
	seen = nil
	request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, Facts: []cli.FactProvider{provider}}
	got, err := app.Complete(t.Context(), request)
	var items []string
	for _, i := range got.Items {
		items = append(items, i.Value)
	}

	if declarations != 1 || err != nil || got.Partial || !slices.Contains(items, "alpha") || !slices.Contains(items, "alpine") || slices.Contains(items, "al-other") || len(seen) != 2 || !slices.Contains(seen, "") || !slices.Contains(seen, "b") {
		t.Fatal("different fact Config branch proof did not preserve independent truth")
	}
}
