package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderCommandPreservesCustomKeyedEntries(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]int }
	var got map[string]int
	parse := func(text string) ([]cli.KeyedEntryText, error) {
		var entries []cli.KeyedEntryText
		for part := range strings.SplitSeq(text, ",") {
			key, value, found := strings.Cut(part, "=")
			if !found {
				return nil, errors.New("label must use key=value syntax")
			}
			entry := cli.KeyedEntryText{
				Key:      key,
				Value:    value,
				HasValue: true,
			}
			entries = append(entries, entry)
		}
		return entries, nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				cmd := cli.Command[config]{
					Name: "dynamic",
					Declare: func(cb *cli.CommandBuilder[config]) {
						language := cli.Value.Keyed(cli.Value.String(), cli.Value.Int())
						labels := cb.Values.Keyed(&cb.Config.Labels, language)
						cb.Flags.KeyedEntries(labels, parse).Long("labels")
					},
					Run: func(_ context.Context, cfg *config) error {
						got = cfg.Labels
						return nil
					},
				}
				batch.Command(cmd)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	request := cli.RunRequest{
		Args: []string{"dynamic", "--labels", "app=7,tier=2"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got["app"] != 7 || got["tier"] != 2 || len(got) != 2 {
		t.Fatalf("provider keyed result = %#v", got)
	}
	for _, args := range [][]string{
		{"dynamic", "--labels", "app=7,bad"},
		{"dynamic", "--labels", "app=seven"},
	} {
		got = nil
		if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err == nil {
			t.Fatalf("Run(%v) error = nil, want keyed-entry rejection", args)
		}
		if got != nil {
			t.Fatalf("Run(%v) published partial map %#v", args, got)
		}
	}
}
