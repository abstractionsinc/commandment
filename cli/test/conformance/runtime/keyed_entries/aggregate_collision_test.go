package conformance

import (
	"context"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCanonicalCollisionBeforeDependentDemand(t *testing.T) {
	t.Parallel()
	type config struct{ M map[int]int }
	for _, collision := range []bool{false, true} {
		name := "distinct"
		if collision {
			name = "collision"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			codec := cli.ValueCodec[int]{
				Name:  "key",
				Parse: strconv.Atoi,
				Format: func(value int) string {
					if value == 1 || value == 2 {
						return "same"
					}
					return strconv.Itoa(value)
				},
				Snapshot: cli.Value.Assign[int](),
			}
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(b *cli.CommandBuilder[config]) {
					m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
					b.Flags.Keyed(m).Long("map")
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						calls++
						batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { return nil }})
						return nil
					}, m)
				},
			}
			app := clitest.Compile(t, definition)
			args := []string{"--map", "1=1", "--map", "3=3", "child"}
			if collision {
				args[3] = "2=2"
			}
			err := app.Run(t.Context(), cli.RunRequest{Args: args})
			if collision {
				if err == nil || calls != 0 {
					t.Fatalf("colliding map reached dependent provider: calls=%d err=%v", calls, err)
				}
				clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
			} else if err != nil || calls != 1 {
				t.Fatalf("valid map: calls=%d err=%v", calls, err)
			}
		})
	}
}
