package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSequenceConstructorsSettleTypedValues(t *testing.T) {
	t.Parallel()
	type config struct{ Items []string }
	for _, test := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
		args    []string
	}{
		{"flag", func(b *cli.CommandBuilder[config]) { b.Flags.Strings(&b.Config.Items).Long("item") }, []string{"--item", "a", "--item", "b"}},
		{"argument", func(b *cli.CommandBuilder[config]) {
			b.Arguments.Strings(&b.Config.Items, "item", cli.Count.ZeroOrMore())
		}, []string{"a", "b"}},
		{"form", func(b *cli.CommandBuilder[config]) {
			b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Strings(&f.Config.Items, "item", cli.Count.ZeroOrMore()) })
		}, []string{"a", "b"}},
		{"typed flag", func(b *cli.CommandBuilder[config]) {
			v := b.Values.Sequence(&b.Config.Items, cli.Value.String())
			b.Flags.Sequence(v).Long("item")
		}, []string{"--item", "a", "--item", "b"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: test.declare, Run: func(_ context.Context, c *config) error {
				calls++
				got = slices.Clone(c.Items)
				if len(c.Items) > 0 {
					c.Items[0] = "changed"
				}
				return nil
			}}
			app := clitest.Compile(t, definition)
			for range 2 {
				if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil || !slices.Equal(got, []string{"a", "b"}) {
					t.Fatalf("Run items=%q, err=%v", got, err)
				}
			}
			if err := app.Run(t.Context(), cli.RunRequest{}); err != nil || len(got) != 0 || calls != 3 {
				t.Fatalf("empty items=%q calls=%d err=%v", got, calls, err)
			}
		})
	}
}
