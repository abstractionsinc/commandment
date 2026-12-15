package conformance

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestTextualShortcutUsesFlagConversion(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct {
		Seq  []string
		Map  map[string]int
		Pair string
	}
	for _, name := range []string{"sequence", "keyed", "tokens", "explicit-tokens", "ordinary"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			providers := 0
			var actual childConfig
			definition := cli.Definition[rootConfig]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[rootConfig]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
						providers++
						child := batch.Command(cli.Command[childConfig]{
							Name: "child",
							Declare: func(b *cli.CommandBuilder[childConfig]) {
								switch name {
								case "sequence", "ordinary":
									seq := b.Values.Sequence(&b.Config.Seq, cli.Value.String())
									b.Flags.Sequence(seq).DelimitedBy(",").Long("value")
								case "keyed":
									m := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
									parser := func(text string) ([]cli.KeyedEntryText, error) {
										calls++
										return []cli.KeyedEntryText{{Key: text, Value: "7", HasValue: true}}, nil
									}
									b.Flags.KeyedEntries(m, parser).Long("value")
								case "tokens", "explicit-tokens":
									pair := b.Values.String(&b.Config.Pair)
									language := cli.TokenLanguage[string]{
										Name:  "pair",
										Count: cli.Count.Exactly(2),
										Parse: func(_ context.Context, tokens []string) (string, error) {
											calls++
											return strings.Join(tokens, ":"), nil
										},
										Format: func(value string) []string { return strings.Split(value, ":") },
									}
									b.Flags.Tokens(pair, language).Long("value")
								}
							},
							Run: func(_ context.Context, c *childConfig) error { actual = *c; return nil },
						})
						shortcut := batch.Shortcut(child, cli.CommandShortcut{Name: "quick"})
						switch name {
						case "sequence", "ordinary":
							shortcut.DefaultFlag("--value", []string{"a,b"})
						case "keyed":
							shortcut.DefaultFlag("--value", []string{"custom"})
						default:
							shortcut.DefaultFlag("--value", []string{"a", "b"})
						}
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			args := []string{"quick"}
			if name == "explicit-tokens" {
				args = append(args, "--value", "x", "y")
			}
			if name == "ordinary" {
				args = []string{"child", "--value", "a,b"}
			}
			err := app.Run(t.Context(), cli.RunRequest{Args: args})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if providers != 1 {
				t.Fatalf("providers=%d", providers)
			}
			switch name {
			case "sequence", "ordinary":
				if !reflect.DeepEqual(actual.Seq, []string{"a", "b"}) {
					t.Fatalf("sequence=%v", actual.Seq)
				}
			case "keyed":
				if !reflect.DeepEqual(actual.Map, map[string]int{"custom": 7}) || calls != 1 {
					t.Fatalf("map=%v calls=%d", actual.Map, calls)
				}
			case "tokens":
				if actual.Pair != "a:b" || calls != 1 {
					t.Fatalf("pair=%q calls=%d", actual.Pair, calls)
				}
			case "explicit-tokens":
				if actual.Pair != "x:y" || calls != 1 {
					t.Fatalf("pair=%q calls=%d", actual.Pair, calls)
				}
			}
		})
	}
}
