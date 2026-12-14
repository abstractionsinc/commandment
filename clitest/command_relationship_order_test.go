package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Distinct authored declarations establish order. Exact ID coordinates and
// semantic coordinates must identify the same records in each artifact.
func TestCommandRelationshipOrder(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second, FirstFact, SecondFact string }
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Values.Default(first, "one")
			root.Values.Default(second, "two")
			root.Flags.ValueFor(first).Long("first")
			root.Flags.ValueFor(second).Long("second")
			resolve := func(context.Context, *config, cli.Dependencies) (string, error) { return "fact-one", nil }
			root.Facts.Resolve(&root.Config.FirstFact, resolve)
			resolveForFixture := func(context.Context, *config, cli.Dependencies) (string, error) { return "fact-two", nil }
			root.Facts.Resolve(&root.Config.SecondFact, resolveForFixture)
			command := cli.Command[config]{
				Name: "alpha",
				Run:  run,
			}
			root.Subcommands.Command(command)
			betaCommand := cli.Command[config]{
				Name: "beta",
				Run:  run,
			}
			root.Subcommands.Command(betaCommand)
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return nil }
			root.Subcommands.CommandsFrom(provideCommands)
			successfulProvideCommands := func(context.Context, *cli.CommandBatch[config]) error { return nil }
			root.Subcommands.CommandsFrom(successfulProvideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"alpha"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	r, refErr := reference.Reference()
	i, err := inspection.Inspection()
	sc, rc, ic := s.Commands[s.Root], r.Commands[s.Root], i.Commands[s.Root]
	if err != nil {
		t.Fatal("invalid relationship premise (check 1): err is non-nil, want nil")
	}
	if refErr != nil {
		t.Fatal("invalid relationship premise (check 2): refErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid relationship premise (check 3): i.Truncated = true, want false")
	}
	if ic.NamespaceCompleteness != cli.CommandNamespaceComplete {
		t.Fatal("invalid relationship premise (check 4): ic.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
	}

	if len(sc.Values) != 2 {
		t.Fatal("unexpected authored collection counts: values (check 1): len(sc.Values) != 2 = true, want false")
	}
	if len(sc.Facts) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 2): len(sc.Facts) = %d, want %d", len(sc.Facts), 2)
	}
	if len(sc.CommandProviders) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 3): len(sc.CommandProviders) = %d, want %d", len(sc.CommandProviders), 2)
	}
	if len(sc.Children) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 4): len(sc.Children) = %d, want %d", len(sc.Children), 2)
	}
	if len(sc.CommandEntries) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 5): len(sc.CommandEntries) = %d, want %d", len(sc.CommandEntries), 2)
	}
	if len(sc.Flags) != 2 {
		t.Fatalf("unexpected authored collection counts: values (check 6): len(sc.Flags) = %d, want %d", len(sc.Flags), 2)
	}

	if len(rc.Values) != 2 {
		t.Fatal("reference or inspection omitted authored relationships (check 1): len(rc.Values) != 2 = true, want false")
	}
	if len(ic.Values) != 2 {
		t.Fatal("reference or inspection omitted authored relationships (check 2): len(ic.Values) != 2 = true, want false")
	}
	if len(rc.Facts) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 3): len(rc.Facts) = %d, want %d", len(rc.Facts), 2)
	}
	if len(ic.Facts) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 4): len(ic.Facts) = %d, want %d", len(ic.Facts), 2)
	}
	if len(rc.CommandProviders) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 5): len(rc.CommandProviders) = %d, want %d", len(rc.CommandProviders), 2)
	}
	if len(ic.CommandProviders) != 2 {
		t.Fatalf("reference or inspection omitted authored relationships (check 6): len(ic.CommandProviders) = %d, want %d", len(ic.CommandProviders), 2)
	}

	root := clitest.RootCommand()
	alpha, beta := root.Command("alpha"), root.Command("beta")
	first := root.Flag("--first")
	second := root.Flag("--second")
	flags := []clitest.FlagLocator{first, second}
	retainedFlags := root.FlagsExactly(flags...)
	flags[0] = clitest.FlagLocator{}
	positive := []clitest.DeclarationExpectation{
		root.Exists(),
		clitest.CommandByID(s.Root).Exists(),
		clitest.CommandByID(999999).DoesNotExist(),
		root.ChildrenExactly(alpha, beta),
		root.ChildrenExactly(clitest.CommandByID(sc.Children[0]), clitest.CommandByID(sc.Children[1])),
		root.EntriesExactly(root.EntryAt(0), root.EntryAt(1)),
		retainedFlags,
		root.FlagsExactly(clitest.FlagByID(sc.Flags[0]), clitest.FlagByID(sc.Flags[1])),
		root.ValuesExactly(root.ValueAt(0), root.ValueAt(1)),
		root.ValuesExactly(clitest.ValueByID(sc.Values[0]), clitest.ValueByID(sc.Values[1])),
		root.FactsExactly(root.FactAt(0), root.FactAt(1)),
		root.FactsExactly(clitest.FactByID(sc.Facts[0]), clitest.FactByID(sc.Facts[1])),
		root.ProvidersExactly(root.ProviderAt(0), root.ProviderAt(1)),
		root.ProvidersExactly(clitest.CommandProviderByID(sc.CommandProviders[0]), clitest.CommandProviderByID(sc.CommandProviders[1])),
		root.ArgumentFormsExactly(),
	}
	for _, expectation := range positive {
		schema.Require(t, expectation)
		reference.Require(t, expectation)
		inspection.Require(t, expectation)
	}
}
