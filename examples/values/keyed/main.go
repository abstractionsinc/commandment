package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/abstractionsinc/commandment/cli"
)

type config struct {
	Labels map[string]string
}

var errLabelSyntax = errors.New("label must use key=value syntax")

var definition = cli.Definition[config]{
	Name: "alienctl",
	Declare: func(cb *cli.CommandBuilder[config]) {
		labels := cb.Values.Keyed(
			&cb.Config.Labels,
			cli.Value.Keyed(
				cli.Value.String(),
				cli.Value.String(),
			),
		)
		cb.Flags.KeyedEntries(labels, parseLabels).Long("labels")
	},
	Run: func(_ context.Context, cfg *config) error {
		for _, key := range slices.Sorted(maps.Keys(cfg.Labels)) {
			fmt.Printf("%s=%s\n", key, cfg.Labels[key])
		}
		return nil
	},
}

func parseLabels(text string) ([]cli.KeyedEntryText, error) {
	entries := make([]cli.KeyedEntryText, 0, strings.Count(text, ",")+1)
	for part := range strings.SplitSeq(text, ",") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			return nil, fmt.Errorf("%w: %q", errLabelSyntax, part)
		}
		entries = append(entries, cli.KeyedEntryText{
			Key:      key,
			Value:    value,
			HasValue: true,
		})
	}
	return entries, nil
}

func main() {
	app, err := cli.Compile(definition)
	if err != nil {
		_ = cli.WriteError(os.Stderr, err)
		os.Exit(1)
	}
	if err := app.RunFromProcess(context.Background()); err != nil {
		_ = cli.WriteError(os.Stderr, err)
		os.Exit(cli.ExitCode(err))
	}
}
