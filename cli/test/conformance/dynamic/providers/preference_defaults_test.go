package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestBatchDefaultTargetsAnOrdinaryCommandAndYieldsToExplicitInput(t *testing.T) {
	t.Parallel()
	type config struct{ Output string }
	var got []string
	get := cli.Command[config]{
		Name: "get",
		Declare: func(cb *cli.CommandBuilder[config]) {
			output := cb.Values.String(&cb.Config.Output)
			cb.Values.Default(output, "normal")
			flag := cb.Flags.ValueFor(output)
			flag.Long("output")
			flag.Short('o')
		},
		Run: func(_ context.Context, cfg *config) error {
			got = append(got, cfg.Output)
			return nil
		},
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		target := cli.CommandPath{"get"}
		batch.DefaultFlag(target, "--output", []string{"wide"}, cli.Source.Key("kuberc:get:output"))
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(get)
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	inspection := cli.InspectionRequest{Args: []string{"get"}}
	proof := clitest.Inspect(t.Context(), app, inspection)
	proof.Require(t, clitest.InspectionReady())
	result, err := proof.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	matches := 0
	for _, candidate := range result.ValueCandidates {
		if candidate.SourceKey == "kuberc:get:output" {
			matches++
			if _, ok := result.CommandProviders[candidate.Provider]; !ok {
				t.Fatal("default has no producing provider")
			}
		}
	}
	if matches != 1 {
		t.Fatalf("found %d annotated defaults, want one", matches)
	}
	inputs := [][]string{{"get"}, {"get", "-o", "json"}, {"get", "--output=yaml"}}
	for _, args := range inputs {
		request := cli.RunRequest{
			Args: args,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run(%q) failed: %v", args, err)
		}
	}
	want := []string{"wide", "json", "yaml"}
	if !slices.Equal(got, want) {
		t.Fatalf("get outputs=%q, want %q", got, want)
	}
}

func TestInvalidBatchSpellingFailsOnlyForItsTarget(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		batch.DefaultFlag(cli.CommandPath{"get"}, "--missing", []string{"wide"})
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "get", Run: run})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "list", Run: run})
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"list"}}); err != nil {
		t.Fatal(err)
	}
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"get"}})
	clitest.Diagnostics(err).Require(t, clitest.DiagnosticAt(0).Code(cli.DiagnosticDefaultSupplyFailure))
}
