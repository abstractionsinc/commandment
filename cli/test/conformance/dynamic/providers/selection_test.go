package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderShortcutSelectsTheCanonicalPathWithoutAddingInput(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	var names []string
	role := cli.Command[config]{
		Name: "role",
		Declare: func(cb *cli.CommandBuilder[config]) {
			cb.Arguments.String(&cb.Config.Name, "NAME")
		},
		Run: func(_ context.Context, cfg *config) error {
			names = append(names, cfg.Name)
			return nil
		},
	}
	create := cli.Command[struct{}]{
		Name: "create",
		Declare: func(cb *cli.CommandBuilder[struct{}]) {
			cb.Subcommands.Command(role)
		},
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		target := cli.CommandPath{"create", "role"}
		shortcut := cli.CommandShortcut{
			Name: "mkrole",
		}
		batch.Shortcut(target, shortcut, cli.Source.Key("kuberc:mkrole"))
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(create)
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	inspection := cli.InspectionRequest{
		Args: []string{"mkrole", "reader"},
	}
	path := clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("create"), clitest.Command("create", "role"))
	proof := clitest.Inspect(t.Context(), app, inspection)
	proof.Require(t, clitest.InspectionReady(), path, clitest.TokenAt(1).Text("reader"))
	request := cli.RunRequest{
		Args: []string{"mkrole", "reader"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "reader" {
		t.Fatalf("role calls=%q, want exactly [reader]", names)
	}
}

func TestDiscoverySkipsAnExactBuiltInAndRetainsTheCandidate(t *testing.T) {
	t.Parallel()
	var names []string
	discover := func(_ context.Context, batch *cli.CommandBatch[struct{}], candidate cli.CommandCandidate) error {
		names = append(names, candidate.Name)
		if candidate.Name == "fixture:index:Thing" {
			command := cli.Command[struct{}]{
				Name: "fixture:index:Thing",
			}
			batch.Command(command)
		}
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "do",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			builtin := cli.Command[struct{}]{
				Name: "show-resources",
			}
			root.Subcommands.Command(builtin)
			root.Subcommands.DiscoverFrom(discover)
		},
	}
	app := clitest.Compile(t, definition)
	builtin := cli.InspectionRequest{
		Args: []string{"show-resources"},
	}
	known := clitest.Inspect(t.Context(), app, builtin)
	known.Require(t, clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("show-resources")))
	if len(names) != 0 {
		t.Fatalf("built-in caused discovery of %q", names)
	}
	request := cli.InspectionRequest{
		Args: []string{"fixture:index:Thing"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	path := clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("fixture:index:Thing"))
	proof.Require(t, path, clitest.TokenAt(0).Text("fixture:index:Thing"))
	if len(names) != 1 || names[0] != "fixture:index:Thing" {
		t.Fatalf("discovery calls=%q, want one original candidate", names)
	}
}

func TestDiscoveryUsesOnlyAnUnownedCommandPrefix(t *testing.T) {
	t.Parallel()
	type config struct{ Output string }
	var candidates []cli.CommandCandidate
	discover := func(_ context.Context, _ *cli.CommandBatch[config], candidate cli.CommandCandidate) error {
		candidates = append(candidates, candidate)
		return nil
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Output).Long("output")
			builtin := cli.Command[struct{}]{Name: "show"}
			root.Subcommands.Command(builtin)
			root.Subcommands.DiscoverFrom(discover)
		},
	}
	app := clitest.Compile(t, definition)
	requests := []cli.CompletionRequest{
		{Args: []string{"--output", "pkg:index:X"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 11}},
		{Args: []string{"show"}, Cursor: cli.CompletionCursor{Byte: 4}},
		{Args: []string{"pkg:index:X"}, Cursor: cli.CompletionCursor{Byte: 4}},
	}
	for _, request := range requests {
		if _, err := app.Complete(t.Context(), request); err != nil {
			t.Fatalf("Complete(%q) failed: %v", request.Args, err)
		}
	}
	want := cli.CommandCandidate{Name: "pkg:", Partial: true}
	if len(candidates) != 1 || candidates[0] != want {
		t.Fatalf("discovery calls=%v, want only %v", candidates, want)
	}
}
