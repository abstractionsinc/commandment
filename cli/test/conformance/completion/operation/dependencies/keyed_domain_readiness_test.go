package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A keyed destination can independently demand two domains. The key failure
// must not suppress the independent missing prerequisite of the value domain.
func TestKeyedDomainPeerReadiness(t *testing.T) {
	t.Parallel()
	for _, supply := range []bool{false, true} {
		name := "blocked"
		if supply {
			name = "supplied"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Dep string
				Map map[string]string
			}
			cause := errors.New("key domain failure")
			keyCalls, valueCalls := 0, 0
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
				dep := r.Values.String(&r.Config.Dep)
				r.Flags.ValueFor(dep).Long("dep")
				key := r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					keyCalls++
					return cause
				})
				val := r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
					valueCalls++
					b.Value("peer", "peer")
					return nil
				}, dep)
				dest := r.Values.Keyed(&r.Config.Map, cli.Value.Keyed(key, val))
				r.Flags.Keyed(dest).Long("map")
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
			}
			args := []string{"--map", ""}
			if supply {
				args = append([]string{"--dep", "value"}, args...)
			}
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}}
			result, err := app.Complete(t.Context(), request)
			want := 0
			if supply {
				want = 1
			}
			if keyCalls != 1 || valueCalls != want || !errors.Is(err, cause) || !result.Partial {
				t.Fatalf("calls=%d/%d result=%+v err=%v", keyCalls, valueCalls, result, err)
			}
			missing := 0
			for _, d := range result.Diagnostics {
				if d.Code == cli.DiagnosticMissingValue {
					missing++
				}
			}

			if supply {
				if missing != 0 || len(result.Items) != 1 || result.Items[0].Value != "peer" {
					t.Fatalf("supplied peer must contribute independently")
				}
			} else if missing != 1 || len(result.Items) != 0 {
				t.Fatalf("independent blocked peer must retain one missing prerequisite, got %d", missing)
			}
		})
	}
}
