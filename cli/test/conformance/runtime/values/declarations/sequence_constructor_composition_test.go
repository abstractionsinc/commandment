package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Every typed sequence constructor composes a dynamic element domain and
// settles empty and nonempty invocations independently.
func TestSequenceConstructorsComposeDynamicDomain(t *testing.T) {
	t.Parallel()
	type config struct{ Items []string }
	for _, test := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
		args    []string
	}{
		{
			name: "generic flag",
			declare: func(b *cli.CommandBuilder[config]) {
				dest := b.Values.Sequence(&b.Config.Items, dynamicStringDomain(b))
				b.Flags.Sequence(dest).Long("item")
			},
			args: []string{"--item", "yes", "--item", "yes"},
		},
		{
			name: "convenience flag",
			declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.Strings(&b.Config.Items).Long("item")
			},
			args: []string{"--item", "a", "--item", "b"},
		},
		{
			name: "generic argument",
			declare: func(b *cli.CommandBuilder[config]) {
				dest := b.Values.Sequence(&b.Config.Items, dynamicStringDomain(b))
				b.Arguments.Sequence(dest, "item", cli.Count.ZeroOrMore())
			},
			args: []string{"yes", "yes"},
		},
		{
			name: "convenience argument",
			declare: func(b *cli.CommandBuilder[config]) {
				b.Arguments.Strings(&b.Config.Items, "item", cli.Count.ZeroOrMore())
			},
			args: []string{"a", "b"},
		},
		{
			name: "generic form",
			declare: func(b *cli.CommandBuilder[config]) {
				dest := b.Values.Sequence(&b.Config.Items, dynamicStringDomain(b))
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Sequence(dest, "item", cli.Count.ZeroOrMore())
				})
			},
			args: []string{"yes", "yes"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			var got []string
			definition := cli.Definition[config]{Name: "tool", Declare: test.declare, Run: func(_ context.Context, c *config) error {
				calls++
				got = slices.Clone(c.Items)
				if len(c.Items) > 0 {
					c.Items[0] = "changed"
				}
				return nil
			}}
			app := clitest.Compile(t, definition)
			if err := app.Run(t.Context(), cli.RunRequest{Args: slices.Clone(test.args)}); err != nil {
				t.Fatal(err)
			}
			want := []string{"a", "b"}
			if test.name == "generic flag" || test.name == "generic argument" || test.name == "generic form" {
				want = []string{"accepted", "accepted"}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("%s items=%v want=%v", test.name, got, want)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: slices.Clone(test.args)}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("%s second invocation mutated items=%v want=%v", test.name, got, want)
			}
			if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
				t.Fatal(err)
			}
			if len(got) != 0 || calls != 3 {
				t.Fatalf("%s empty invocation items=%v calls=%d", test.name, got, calls)
			}
		})
	}
}

func dynamicStringDomain[C any](b *cli.CommandBuilder[C]) cli.ValueDomain[string] {
	return b.Values.Domain(func(_ context.Context, _ *C, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
		domain.Value("yes", "accepted")
		return nil
	})
}

// Generic and convenience typed sequence declarations both accept provider Set
// and Load contributions, including explicit empty sequences, without losing
// typed values across separate invocations.
func TestSequenceConstructorsComposeDefaultProviders(t *testing.T) {
	t.Parallel()
	type config struct{ Items []string }
	for _, test := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config], *cli.Destination[config, []string])
		supply  func(*cli.DefaultSupply[config], cli.Destination[config, []string]) error
		want    []string
	}{
		{
			name: "generic flag set nonempty",
			declare: func(b *cli.CommandBuilder[config], dest *cli.Destination[config, []string]) {
				*dest = b.Values.Sequence(&b.Config.Items, cli.Value.String())
				b.Flags.Sequence(*dest).Long("item")
			},
			supply: func(supply *cli.DefaultSupply[config], dest cli.Destination[config, []string]) error {
				supply.Set(dest, []string{"base"})
				return nil
			},
			want: []string{"base"},
		},
		{
			name: "generic flag set empty",
			declare: func(b *cli.CommandBuilder[config], dest *cli.Destination[config, []string]) {
				*dest = b.Values.Sequence(&b.Config.Items, cli.Value.String())
				b.Flags.Sequence(*dest).Long("item")
			},
			supply: func(supply *cli.DefaultSupply[config], dest cli.Destination[config, []string]) error {
				supply.Set(dest, []string{})
				return nil
			},
			want: []string{},
		},
		{
			name: "convenience flag load nonempty",
			declare: func(b *cli.CommandBuilder[config], dest *cli.Destination[config, []string]) {
				*dest = b.Values.Sequence(&b.Config.Items, cli.Value.String())
				b.Flags.Strings(&b.Config.Items).Long("item")
			},
			supply: func(supply *cli.DefaultSupply[config], dest cli.Destination[config, []string]) error {
				supply.Load(dest, func(context.Context) ([]string, error) { return []string{"loaded"}, nil })
				return nil
			},
			want: []string{"loaded"},
		},
		{
			name: "convenience argument load empty",
			declare: func(b *cli.CommandBuilder[config], dest *cli.Destination[config, []string]) {
				*dest = b.Values.Sequence(&b.Config.Items, cli.Value.String())
				b.Arguments.Strings(&b.Config.Items, "item", cli.Count.ZeroOrMore())
			},
			supply: func(supply *cli.DefaultSupply[config], dest cli.Destination[config, []string]) error {
				supply.Load(dest, func(context.Context) ([]string, error) { return []string{}, nil })
				return nil
			},
			want: []string{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var dest cli.Destination[config, []string]
			var got []string
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(b *cli.CommandBuilder[config]) {
					test.declare(b, &dest)
				},
				Run: func(_ context.Context, c *config) error {
					calls++
					got = slices.Clone(c.Items)
					if len(c.Items) > 0 {
						c.Items[0] = "changed"
					}
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			defaults := []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
				return test.supply(supply, dest)
			})}
			for range 2 {
				got = nil
				if err := app.Run(t.Context(), cli.RunRequest{Defaults: defaults}); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, test.want) {
					t.Fatalf("%s items=%v want=%v", test.name, got, test.want)
				}
			}
			got = nil
			explicit := []string{"--item", "explicit"}
			request := cli.RunRequest{Args: explicit, Defaults: defaults}
			if test.name == "convenience argument load empty" {
				request.Args = []string{"explicit"}
			}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, []string{"explicit"}) {
				t.Fatalf("%s explicit override items=%v", test.name, got)
			}
			if calls != 3 {
				t.Fatalf("%s calls=%d", test.name, calls)
			}
		})
	}
}
