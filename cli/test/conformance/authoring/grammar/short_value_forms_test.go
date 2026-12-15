package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestAssignedShortValueAndImplicitClusterOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		I, T, D, V bool
		Output     string
	}
	for _, test := range []struct {
		name     string
		cluster  cli.ShortFlagClustering
		args     []string
		want     config
		rejected bool
	}{
		{"assigned", cli.ShortFlagClusteringDisabled, []string{"-o=JSON"}, config{Output: "JSON"}, false},
		{"joined", cli.ShortFlagClusteringDisabled, []string{"-oJSON"}, config{Output: "JSON"}, false},
		{"assigned literal equals", cli.ShortFlagClusteringDisabled, []string{"-o==JSON"}, config{Output: "=JSON"}, false},
		{"cluster assigned", cli.ShortFlagClusteringEnabled, []string{"-vo=JSON"}, config{V: true, Output: "JSON"}, false},
		{"cluster joined", cli.ShortFlagClusteringEnabled, []string{"-voJSON"}, config{V: true, Output: "JSON"}, false},
		{"cluster assigned literal equals", cli.ShortFlagClusteringEnabled, []string{"-o==JSON"}, config{Output: "=JSON"}, false},
		{"implicit cluster", cli.ShortFlagClusteringEnabled, []string{"-itd"}, config{I: true, T: true, D: true}, false},
		{"explicit terminal member", cli.ShortFlagClusteringEnabled, []string{"-ti=false"}, config{T: true}, false},
		{"explicit rejection", cli.ShortFlagClusteringEnabled, []string{"-ti=invalid"}, config{}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ShortFlagClustering(test.cluster)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.I)).Short('i').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.T)).Short('t').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.D)).Short('d').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.Bool(&b.Config.V).Short('v').FixedValue(true)
				b.Flags.String(&b.Config.Output).Short('o').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined, cli.FlagValueFormSeparate)
			}, Run: func(_ context.Context, c *config) error { calls++; got = *c; return nil }}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: test.args})
			if test.rejected {
				if err == nil || calls != 0 {
					t.Fatalf("rejection err=%v calls=%d", err, calls)
				}
				return
			}
			if err != nil || calls != 1 || got != test.want {
				t.Fatalf("got=%+v want=%+v calls=%d err=%v", got, test.want, calls, err)
			}
		})
	}
}
