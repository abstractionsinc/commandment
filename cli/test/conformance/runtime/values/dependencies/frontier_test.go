package conformance

import (
	"context"
	"maps"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSupplyLifetimeAcrossFrontiers(t *testing.T) {
	t.Parallel()
	type config struct{ M map[string]int }
	for _, nested := range []bool{false, true} {
		name := "argv"
		if nested {
			name = "response"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			loads, supplies, providers := 0, 0, 0
			var prefix map[string]int
			var defaults []cli.DefaultProvider
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
				b.Flags.Keyed(m).Placement(cli.FlagPlacementSubtree).Long("map")
				defaults = []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
					supplies++
					supply.Load(m, func(context.Context) (map[string]int, error) { loads++; return map[string]int{"fallback": loads}, nil })
					return nil
				})}
				b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					providers++
					prefix, _ = batch.Dependencies.Get(m)
					batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
					return nil
				}, m)
			}}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{Args: []string{"--map", "a=1", "child", "--map", "b=2"}, Defaults: defaults}
			if nested {
				request.Args = []string{"--map", "a=1", "child", "@tail"}
				request.ResponseFiles = cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
					return cli.ResponseFile{Key: r.Path, Content: []byte("--map b=2")}, nil
				}}
			}
			in, err := app.Inspect(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			schema := app.Schema()
			id := schema.Commands[schema.Root].Values[0]
			final := map[string]string{}
			for _, ref := range in.Values[id].Entries {
				e := in.ValueCandidates[ref.Candidate].Entries[ref.Index]
				final[e.Key.Representation.Text] = e.Value.Representation.Text
			}
			t.Logf("loads=%d supplies=%d providers=%d prefix=%v final=%v", loads, supplies, providers, prefix, final)
			if loads != 1 || supplies != 1 || providers != 1 || !maps.Equal(prefix, map[string]int{"a": 1}) || !maps.Equal(final, map[string]string{"a": "1", "b": "2", "fallback": "1"}) {
				t.Fatal("wrong lifetime or settlement")
			}
		})
	}
}

func TestComputedProducerAuthorizedHistory(t *testing.T) {
	t.Parallel()
	type config struct {
		Base    string
		Derived string
	}
	count := 0
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
		base := b.Values.String(&b.Config.Base)
		b.Values.Default(base, "default")
		b.Flags.ValueFor(base).Long("base")
		b.Values.Derive(&b.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
			count++
			value, got := deps.Get(base)
			state, observed := deps.State(base)
			t.Logf("value=%q get=%v state=%v candidates=%d contributors=%d", value, got, observed, len(state.Candidates()), len(state.Contributors()))
			if !got || value != "explicit" || !observed || len(state.Candidates()) != 2 || len(state.Contributors()) != 1 {
				t.Error("missing authorized history")
			}
			return value, nil
		}).From(base))
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--base", "explicit"}}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count=%d", count)
	}
}

func TestSuppressedPrerequisiteDoesNotRepeatConsumer(t *testing.T) {
	t.Parallel()
	type config struct {
		M       map[string]int
		Base    string
		Derived string
	}
	calls, skipped, providers := 0, 0, 0
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
		m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
		b.Flags.Keyed(m).Placement(cli.FlagPlacementSubtree).Long("map")
		base := b.Values.String(&b.Config.Base)
		b.Flags.ValueFor(base).Long("base")
		b.Values.ComputedDefault(base, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { skipped++; return "computed", nil }).From(m))
		derived := b.Values.Derive(&b.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
			calls++
			v, _ := deps.Get(base)
			return v, nil
		}).From(base))
		b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
			providers++
			batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
			return nil
		}, derived)
	}}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--map", "a=1", "--base", "explicit", "child", "--map", "b=2"}})
	t.Logf("err=%v consumer=%d suppressed=%d providers=%d", err, calls, skipped, providers)
	if err != nil || calls != 1 || skipped != 0 || providers != 1 {
		t.Fatal("consumer repeated for unchanged observation")
	}
}
