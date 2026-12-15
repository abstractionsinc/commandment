package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestDistinctDomainObservation(t *testing.T) {
	t.Parallel()
	type root struct{}
	type child struct {
		Mode, Seed, Early, Done string
		Map                     map[string]string
	}
	var observations []string
	var retained []cli.ValueState
	var handled []child
	definition := cli.Definition[root]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[root]) {
		r.Subcommands.Command(cli.Command[root]{Name: "serve", Declare: func(p *cli.CommandBuilder[root]) {
			p.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"--map=k=v", "--done=yes"}})
			p.Subcommands.Command(cli.Command[child]{Name: "alpha", Aliases: cli.Aliases("alpine"), Declare: func(c *cli.CommandBuilder[child]) {
				mode := c.Values.String(&c.Config.Mode)
				c.Flags.ValueFor(mode).Long("mode")
				c.Values.Default(mode, "base")
				values := c.Values.Domain(func(_ context.Context, conf *child, d cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
					v, ok := d.Get(mode)
					state, present := d.State(mode)
					if !ok || conf.Mode != v || !present || state.State() != cli.ResolutionStateResolved {
						t.Errorf("mode observation %q %t config=%+v", v, ok, conf)
					}
					observations = append(observations, v)
					retained = append(retained, state)
					b.Value("v", v)
					return nil
				}, mode)
				// Keep the key language ordinary; only the value domain is under test.
				seed := c.Values.Value(&c.Config.Seed, values)
				c.Flags.ValueFor(seed).Long("seed")
				early := c.Flags.String(&c.Config.Early)
				early.Long("early")
				early.AvailableWhen(c.When.Equal(seed, "special"))
				m := c.Values.Keyed(&c.Config.Map, cli.Value.Keyed(cli.Value.String(), values))
				c.Flags.Keyed(m).Long("map")
				done := c.Flags.String(&c.Config.Done)
				done.Long("done")
				done.AvailableWhen(c.When.Resolved(m))
				c.Shortcut(cli.CommandShortcut{Name: "al-key", Args: []string{"--mode=special", "--seed=v", "--early=yes"}})
			}, Run: func(_ context.Context, cfg *child) error { handled = append(handled, *cfg); return nil }})
		}})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
	}
	for _, tc := range []struct{ name, want string }{{"alpha", "base"}, {"alpine", "base"}, {"al-key", "special"}} {
		observations = nil
		got, e := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"quick", tc.name}})

		if e != nil || got.Status != cli.InspectionStatusReady || !slices.Equal(observations, []string{tc.want}) {
			t.Fatalf("independent observation %s did not settle", tc.name)
		}
		observations = nil
		handled = nil
		e = app.Run(t.Context(), cli.RunRequest{Args: []string{"quick", tc.name}})
		if e != nil || len(handled) != 1 || handled[0].Mode != tc.want || handled[0].Map["k"] != tc.want || !slices.Equal(observations, []string{tc.want}) {
			t.Fatalf("independent run %s: handled=%+v obs=%v err=%v", tc.name, handled, observations, e)
		}
	}
	observations = nil
	retained = nil
	request := cli.CompletionRequest{Args: []string{"quick", "al"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 2}, Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource}}
	got, err := app.Complete(t.Context(), request)
	var items []string
	for _, i := range got.Items {
		items = append(items, i.Value)
	}

	if err != nil || got.Partial || !slices.Equal(items, []string{"alpha", "alpine", "al-key"}) {
		t.Fatal("not all sibling proofs settled")
	}
	if !slices.Equal(observations, []string{"base", "special"}) {
		t.Fatal("distinct authorized observations were not evaluated exactly once")
	}
	if len(retained) != 2 {
		t.Fatalf("retained state count=%d", len(retained))
	}
	for i, st := range retained {
		if st.State() != cli.ResolutionStateResolved || len(st.Contributors()) != 1 {
			t.Fatalf("state %d invalid: %+v", i, st)
		}
		var want cli.ValueProducerKind = cli.ValueProducerKindStaticDefault
		if i == 1 {
			want = cli.ValueProducerKindFlag
		}
		if st.Contributors()[0].ProducerKind() != want {
			t.Errorf("state %d contributor=%v want %v", i, st.Contributors()[0].ProducerKind(), want)
		}
	}
}
