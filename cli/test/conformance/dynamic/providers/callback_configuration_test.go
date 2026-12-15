package conformance

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// The settlement union is not a provider's read authority.
func TestProviderConfigurationUsesOwnDependencies(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, Optional string }
	for _, reverse := range []bool{false, true} {
		name := "forward"
		if reverse {
			name = "reverse"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var calls [3]atomic.Int32
			var retained [3]*config
			definition := cli.Definition[config]{Name: "proof", Declare: func(root *cli.CommandBuilder[config]) {
				a := root.Values.String(&root.Config.A)
				root.Flags.ValueFor(a).Long("a")
				b := root.Values.String(&root.Config.B)
				root.Flags.ValueFor(b).Long("b")
				optional := root.Values.String(&root.Config.Optional)
				root.Flags.ValueFor(optional).Long("optional")
				first := func(_ context.Context, batch *cli.CommandBatch[config]) error {
					calls[0].Add(1)
					retained[0] = batch.Config
					if *batch.Config != (config{A: "alpha"}) {
						t.Errorf("A config=%+v", *batch.Config)
					}
					if value, ok := batch.Dependencies.Get(a); !ok || value != "alpha" {
						t.Errorf("A Get=%q %v", value, ok)
					}
					if _, ok := batch.Dependencies.Get(b); ok {
						t.Error("peer Get exposed")
					}
					if _, ok := batch.Dependencies.State(b); ok {
						t.Error("peer State exposed")
					}
					if _, ok := batch.Dependencies.Get(optional); ok {
						t.Error("absent optional Get exposed")
					}
					batch.Command(cli.Command[struct{}]{Name: "first", Run: func(context.Context, *struct{}) error { return nil }})
					return nil
				}
				second := func(_ context.Context, batch *cli.CommandBatch[config]) error {
					calls[1].Add(1)
					retained[1] = batch.Config
					if *batch.Config != (config{B: "bravo"}) {
						t.Errorf("B config=%+v", *batch.Config)
					}
					if value, ok := batch.Dependencies.Get(b); !ok || value != "bravo" {
						t.Errorf("B Get=%q %v", value, ok)
					}
					if _, ok := batch.Dependencies.State(a); ok {
						t.Error("peer State exposed")
					}
					batch.Command(cli.Command[struct{}]{Name: "second"})
					return nil
				}
				none := func(_ context.Context, batch *cli.CommandBatch[config]) error {
					calls[2].Add(1)
					retained[2] = batch.Config
					if *batch.Config != (config{}) {
						t.Errorf("zero-dependency config=%+v", *batch.Config)
					}
					if _, ok := batch.Dependencies.State(a); ok {
						t.Error("zero-dependency State exposed")
					}
					batch.Command(cli.Command[struct{}]{Name: "third"})
					return nil
				}
				if reverse {
					root.Subcommands.CommandsFrom(none)
					root.Subcommands.CommandsFrom(second, b)
					root.Subcommands.CommandsFrom(first, a, optional.OptionalDependency())
				} else {
					root.Subcommands.CommandsFrom(first, a, optional.OptionalDependency())
					root.Subcommands.CommandsFrom(second, b)
					root.Subcommands.CommandsFrom(none)
				}
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			_ = app.Schema()
			for i := range calls {
				if calls[i].Load() != 0 {
					t.Fatal("static projection demanded provider")
				}
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--a", "alpha", "--b", "bravo", "first"}}); err != nil {
				t.Fatal(err)
			}
			for i := range calls {
				if calls[i].Load() != 1 {
					t.Fatalf("provider %d calls=%d", i, calls[i].Load())
				}
			}
			if *retained[0] != (config{A: "alpha"}) || *retained[1] != (config{B: "bravo"}) || *retained[2] != (config{}) {
				t.Fatal("retained configuration changed")
			}
			if retained[0] == retained[1] || retained[0] == retained[2] || retained[1] == retained[2] {
				t.Fatal("shared configuration")
			}
		})
	}
}

// A zero-dependency peer does not acquire a snapshot of the settled union.
// Measure a differential rather than freezing the total number of snapshots
// needed by ordinary settlement and execution.
func TestProviderWithoutDependenciesDoesNotSnapshotPeerValues(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	snapshotsFor := func(t *testing.T, extra bool) int32 {
		t.Helper()
		var snapshots atomic.Int32
		var extraCalls atomic.Int32
		definition := cli.Definition[config]{Name: "proof", Declare: func(root *cli.CommandBuilder[config]) {
			codec := cli.ValueCodec[string]{Name: "tracked", Parse: func(s string) (string, error) { return s, nil }, Format: func(s string) string { return s }, Snapshot: func(s string) string { snapshots.Add(1); return s }}
			v := root.Values.Value(&root.Config.Value, codec)
			root.Flags.ValueFor(v).Long("value")
			root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[config]) error {
				if b.Config.Value != "ready" {
					t.Errorf("authorized value=%q", b.Config.Value)
				}
				b.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
				return nil
			}, v)
			if extra {
				root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[config]) error {
					extraCalls.Add(1)
					if b.Config.Value != "" {
						t.Error("unauthorized value")
					}
					return nil
				})
			}
		}}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatal(err)
		}
		snapshots.Store(0)
		if err = app.Run(t.Context(), cli.RunRequest{Args: []string{"--value", "ready", "child"}}); err != nil {
			t.Fatal(err)
		}
		if extra && extraCalls.Load() != 1 {
			t.Fatalf("extra provider calls=%d", extraCalls.Load())
		}
		return snapshots.Load()
	}
	plain, extra := snapshotsFor(t, false), snapshotsFor(t, true)
	if plain == 0 || plain != extra {
		t.Fatalf("snapshot counts without/with zero-dependency peer=%d/%d", plain, extra)
	}
}
