package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationPropertiesAcrossOperations(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Tags    []string
		Target  string
		Opaque  struct{ N int }
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			opaque := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[struct{ N int }]())
			root.Values.Default(opaque, struct{ N int }{
				N: 1,
			})
			profile := root.Values.String(&root.Config.Profile)
			flag := root.Flags.ValueFor(profile)
			flag.Long("profile")
			flag.Description("profile selector")
			flag.ValueName("profile")
			flag.Occurrences(cli.Count.Exactly(1)).Placement(cli.FlagPlacementSubtree)
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Values.Environment(tags, "TOOL_TAGS").Elements(",")
			root.Arguments.String(&root.Config.Target, "target").Description("target service")
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("--profile")
	target := root.Argument("target")
	env := root.Environment("TOOL_TAGS")
	value := flag.Value()
	opaque := root.ValueAt(0)
	cases := []struct {
		name    string
		correct clitest.DeclarationExpectation
	}{
		{
			name:    "occurrences",
			correct: flag.Occurrences(cli.Count.Exactly(1)),
		},
		{
			name:    "values-per-occurrence",
			correct: flag.ValuesPerOccurrence(cli.Count.Exactly(1)),
		},
		{
			name:    "placement",
			correct: flag.Placement(cli.FlagPlacementSubtree),
		},
		{
			name:    "value-name",
			correct: flag.ValueName("profile"),
		},
		{
			name:    "flag-description",
			correct: flag.Description("profile selector"),
		},
		{
			name:    "hyphen-values",
			correct: target.HyphenValues(cli.HyphenValueDisallow),
		},
		{
			name:    "term-description",
			correct: target.Description("target service"),
		},
		{
			name:    "delimiter",
			correct: env.Delimiter(","),
		},
		{
			name:    "no-type",
			correct: opaque.NoType(),
		},
		{
			name:    "kind",
			correct: value.Kind(cli.ValueDestinationScalar),
		},
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "api"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	for _, c := range cases {
		schema.Require(t, c.correct)
		reference.Require(t, c.correct)
		inspection.Require(t, c.correct)
	}
}
