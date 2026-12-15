package conformance

import (
	"context"
	"maps"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestIncrementalComputedDefaultLifetime(t *testing.T) {
	t.Parallel()
	type config struct{ M map[string]int }
	calls := 0
	providers := 0
	var prefix map[string]int
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			computed := cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (map[string]int, error) {
				calls++
				return map[string]int{"fallback": calls}, nil
			})
			b.Values.ComputedDefault(m, computed)
			b.Flags.Keyed(m).Placement(cli.FlagPlacementSubtree).Long("map")
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providers++
				prefix, _ = batch.Dependencies.Get(m)
				batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
				return nil
			}, m)
		},
	}
	app := clitest.Compile(t, definition)
	in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--map", "a=1", "child", "--map", "b=2"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("calls=%d providers=%d prefix=%v", calls, providers, prefix)
	if !maps.Equal(prefix, map[string]int{"fallback": 1, "a": 1}) {
		t.Errorf("prefix: %v", prefix)
	}
	if calls != 1 || providers != 1 {
		t.Errorf("want one callback each, got computed %d provider %d", calls, providers)
	}
	schema := app.Schema()
	id := schema.Commands[schema.Root].Values[0]
	actual := map[string]string{}
	for _, ref := range in.Values[id].Entries {
		e := in.ValueCandidates[ref.Candidate].Entries[ref.Index]
		actual[e.Key.Representation.Text] = e.Value.Representation.Text
	}
	t.Logf("final=%v", actual)
	if !maps.Equal(actual, map[string]string{"fallback": "1", "a": "1", "b": "2"}) {
		t.Errorf("wrong final map: %v", actual)
	}
}

func TestChangedPrerequisiteProducerLifetime(t *testing.T) {
	t.Parallel()
	type config struct {
		M    map[string]int
		Size int
	}
	var calls []int
	providers := 0
	prefix := -1
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			b.Flags.Keyed(m).Placement(cli.FlagPlacementSubtree).Long("map")
			computed := cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (int, error) {
				v, _ := deps.Get(m)
				calls = append(calls, len(v))
				return len(v), nil
			}).From(m)
			size := b.Values.Derive(&b.Config.Size, computed)
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providers++
				prefix, _ = batch.Dependencies.Get(size)
				batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
				return nil
			}, size)
		},
	}
	app := clitest.Compile(t, definition)
	for range 2 {
		calls = nil
		providers = 0
		prefix = -1
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--map", "a=1", "child", "--map", "b=2"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(calls) != 2 || calls[0] != 1 || calls[1] != 2 || providers != 1 || prefix != 1 {
			t.Errorf("calls=%v providers=%d prefix=%d", calls, providers, prefix)
		}
		schema := app.Schema()
		id := schema.Commands[schema.Root].Values[1]
		v := in.Values[id]
		t.Logf("calls=%v providers=%d prefix=%d final=%+v", calls, providers, prefix, v)
		if len(v.Contributors) != 1 {
			t.Fatalf("contributors=%v", v.Contributors)
		}
		// The typed derived destination has no text representation by contract.
		// The callback trace establishes the two distinct authorized snapshots.
	}
}
