package conformance

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A frozen provider sees the owned prefix, but the destination must still
// settle all occurrences admitted by the selected descendant.
func TestIncrementalInheritedKeyedDependency(t *testing.T) {
	t.Parallel()
	type config struct{ M map[string]string }
	for _, custom := range []bool{false, true} {
		name := "literal"
		if custom {
			name = "decomposed"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			var observed map[string]string
			providers := 0
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
				codec := func(role string) cli.ValueCodec[string] {
					return cli.ValueCodec[string]{Name: role, Parse: func(s string) (string, error) { calls = append(calls, role+":"+s); return s, nil }, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()}
				}
				m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec("key"), codec("value")))
				if custom {
					b.Flags.KeyedEntries(m, func(s string) ([]cli.KeyedEntryText, error) {
						calls = append(calls, "decompose:"+s)
						k, v, _ := strings.Cut(s, ":")
						return []cli.KeyedEntryText{{Key: k, Value: v, HasValue: true}}, nil
					}).Placement(cli.FlagPlacementSubtree).Long("map")
				} else {
					b.Flags.Keyed(m).Placement(cli.FlagPlacementSubtree).Long("map")
				}
				b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					providers++
					got, ok := batch.Dependencies.Get(m)
					if !ok || !maps.Equal(got, map[string]string{"a": "1"}) {
						t.Errorf("provider got=%v ok=%v", got, ok)
					}
					observed = got
					batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
					return nil
				}, m)
			}}
			app := clitest.Compile(t, definition)
			args := []string{"--map", "a=1", "child", "--map", "b=2"}
			wantCalls := []string{"key:a", "value:1", "key:b", "value:2"}
			if custom {
				args = []string{"--map", "a:1", "child", "--map", "b:2"}
				wantCalls = []string{"decompose:a:1", "key:a", "value:1", "decompose:b:2", "key:b", "value:2"}
			}
			for range 2 {
				calls = nil
				providers = 0
				in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
				if err != nil {
					t.Fatalf("inspect: %v", err)
				}
				schema := app.Schema()
				id := schema.Commands[schema.Root].Values[0]
				value := in.Values[id]
				got := map[string]string{}
				for _, ref := range value.Entries {
					candidate := in.ValueCandidates[ref.Candidate]
					entry := candidate.Entries[ref.Index]
					if entry.Key.Representation == nil || entry.Value.Representation == nil || len(entry.Key.Origins) == 0 || len(entry.Value.Origins) == 0 {
						t.Fatalf("entry lacks representation or provenance: %+v", entry)
					}
					got[entry.Key.Representation.Text] = entry.Value.Representation.Text
				}
				if !maps.Equal(got, map[string]string{"a": "1", "b": "2"}) || len(value.Entries) != 2 || !slices.Equal(calls, wantCalls) || providers != 1 || !maps.Equal(observed, map[string]string{"a": "1"}) {
					t.Errorf("final=%v calls=%v providers=%d prefix=%v entries=%d", got, calls, providers, observed, len(value.Entries))
				}
			}
		})
	}
}
