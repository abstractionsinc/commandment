package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRelationalValueDeclarationProperties(t *testing.T) {
	t.Parallel()
	type config struct {
		Flag               int
		Term, Fact, Public string
		Environment        bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.ValueFor(root.Values.Int(&root.Config.Flag).Sensitive()).Required().Long("flag")
			term := root.Values.String(&root.Config.Term).Sensitive()
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("set"); form.ValueFor(term, "term") })
			root.Values.Environment(root.Values.Bool(&root.Config.Environment).Sensitive(), "TOOL_ENV")
			root.Facts.Require(&root.Config.Fact).Sensitive()
			root.Flags.String(&root.Config.Public).Long("public")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	s := schema.Schema()
	r, err := reference.Reference()
	if err != nil {
		t.Fatal("invalid declaration premise (check 1): err is non-nil, want nil")
	}
	if len(s.Commands[s.Root].Facts) != 1 {
		t.Fatalf("invalid declaration premise (check 2): len(s.Commands[s.Root].Facts) = %d, want %d", len(s.Commands[s.Root].Facts), 1)
	}
	if len(s.Commands[s.Root].ArgumentForms) != 1 {
		t.Fatalf("invalid declaration premise (check 3): len(s.Commands[s.Root].ArgumentForms) = %d, want %d", len(s.Commands[s.Root].ArgumentForms), 1)
	}
	if len(s.EnvironmentInputs) != 1 {
		t.Fatalf("invalid declaration premise (check 4): len(s.EnvironmentInputs) = %d, want %d", len(s.EnvironmentInputs), 1)
	}

	root := clitest.RootCommand()
	command := s.Commands[s.Root]
	if len(command.Flags) != 2 {
		t.Fatalf("invalid relational declaration cardinality (check 1): len(command.Flags) = %d, want %d", len(command.Flags), 2)
	}
	if len(command.Values) != 4 {
		t.Fatal("invalid relational declaration cardinality (check 2): len(command.Values) != 4 = true, want false")
	}
	if len(s.ArgumentForms[command.ArgumentForms[0]].Terms) != 2 {
		t.Fatalf("invalid relational declaration cardinality (check 3): len(s.ArgumentForms[command.ArgumentForms[0]].Terms) = %d, want %d", len(s.ArgumentForms[command.ArgumentForms[0]].Terms), 2)
	}

	flag := command.Flags[0]
	literal, term := s.ArgumentForms[command.ArgumentForms[0]].Terms[0], s.ArgumentForms[command.ArgumentForms[0]].Terms[1]
	var environment cli.EnvironmentInputID
	for id, entry := range s.EnvironmentInputs {
		if entry.Name == "TOOL_ENV" {
			environment = id
		}
	}
	fact := command.Facts[0]
	if environment == 0 {
		t.Fatal("invalid authored declaration identity (check 1): environment == 0 = true, want false")
	}
	if s.ArgumentTerms[term].Name != "term" {
		t.Fatal("invalid authored declaration identity (check 2): s.ArgumentTerms[term].Name != \"term\" = true, want false")
	}
	if s.ArgumentTerms[literal].Literal != "set" {
		t.Fatal("invalid authored declaration identity (check 3): s.ArgumentTerms[literal].Literal != \"set\" = true, want false")
	}
	if s.ArgumentTerms[literal].Destination != 0 {
		t.Fatal("invalid authored declaration identity (check 4): s.ArgumentTerms[literal].Destination != 0 = true, want false")
	}

	locators := []clitest.ValueLocator{
		clitest.FlagByID(flag).Value(), clitest.ArgumentTermByID(term).Value(), clitest.EnvironmentInputByID(environment).Value(), clitest.FactByID(fact).Value(),
	}
	named := []clitest.ValueLocator{root.Flag("--flag").Value(), root.Argument("term").Value(), root.Environment("TOOL_ENV").Value(), root.FactAt(0).Value()}
	ids := []cli.ValueID{s.Flags[flag].Destination, s.ArgumentTerms[term].Destination, s.EnvironmentInputs[environment].Destination, fact}
	kinds := []cli.ValueDestinationKind{cli.ValueDestinationScalar, cli.ValueDestinationScalar, cli.ValueDestinationScalar, cli.ValueDestinationFactRequired}
	types := []cli.ValueType{{
		Kind: cli.ValueKindInt,
	}, {
		Kind: cli.ValueKindString,
	}, {
		Kind: cli.ValueKindBool,
	}}
	seen := make(map[cli.ValueID]bool)
	for index, id := range ids {
		value, ok := s.Values[id]
		if id == 0 {
			t.Fatal("invalid distinct value premise at (check 1): id == 0 = true, want false")
		}
		if seen[id] {
			t.Fatal("invalid distinct value premise at (check 2): seen[id] = true, want false")
		}
		if !ok {
			t.Fatal("invalid distinct value premise at (check 3): ok = false, want true")
		}
		if value.Kind != kinds[index] {
			t.Fatal("invalid distinct value premise at (check 4): value.Kind != kinds[index] = true, want false")
		}
		if !value.Sensitive {
			t.Fatal("invalid distinct value premise at (check 5): value.Sensitive = false, want true")
		}

		seen[id] = true
		for _, locator := range []clitest.ValueLocator{locators[index], named[index]} {
			schema.Require(t, locator.Kind(kinds[index]))
			reference.Require(t, locator.Kind(kinds[index]))
			if index < len(types) {
				if !value.HasType || value.Type != types[index] {
					t.Fatalf("invalid value type premise: %+v", value)
				}
				schema.Require(t, locator.Type(types[index]))
				reference.Require(t, locator.Type(types[index]))
			}
		}
	}
	// The producer declares five distinct values. Structural flag requirement
	// and fact kind are not the independent oracle for ValueSchema.Required.
	if len(s.Values) != 5 {
		t.Fatal("invalid value count: schema (check 1): len(s.Values) != 5 = true, want false")
	}
	if len(r.Values) != 5 {
		t.Fatal("invalid value count: schema (check 2): len(r.Values) != 5 = true, want false")
	}

	var sensitive int
	for id, value := range s.Values {
		if value.Sensitive {
			sensitive++
		}
		if value.Required != r.Values[id].Required {
			t.Fatal("unexpected value projection for (check 1): value.Required != r.Values[id].Required = true, want false")
		}
		if !r.Values[id].Available {
			t.Fatal("unexpected value projection for (check 2): r.Values[id].Available = false, want true")
		}
		if !r.Values[id].Visible {
			t.Fatal("unexpected value projection for (check 3): r.Values[id].Visible = false, want true")
		}
		if value.Sensitive != r.Values[id].Sensitive {
			t.Fatal("unexpected value projection for (check 4): value.Sensitive != r.Values[id].Sensitive = true, want false")
		}
	}
	if sensitive != 4 {
		t.Fatalf("want four distinct sensitive declarations, got %d", sensitive)
	}
	for index, value := range locators {
		schema.Require(t, value.Exists(), value.DeclaredSensitive())
		expectations := []clitest.ReferenceExpectation{
			value.Exists(),
			value.DeclaredSensitive(),
			value.Available(),
			value.Visible(),
		}
		reference.Require(t, expectations...)
		if s.Values[ids[index]].Required {
			schema.Require(t, value.Required())
			reference.Require(t, value.Required())
		}
	}
	for _, value := range []clitest.ValueLocator{root.Flag("--missing").Value(), root.Argument("missing").Value(), root.Environment("MISSING").Value(), clitest.FlagByID(999999).Value(), clitest.ArgumentTermByID(999999).Value(), clitest.EnvironmentInputByID(999999).Value(), clitest.FactByID(999999).Value()} {
		schema.Require(t, value.DoesNotExist())
		reference.Require(t, value.DoesNotExist())
	}
	// A literal term has no value coordinate. It is a real declaration,
	// but its value relationship cannot name an existing identity or prove
	// absence through an invalid coordinate.
	literalTerms := []clitest.ArgumentTermLocator{clitest.ArgumentTermByID(literal), root.ArgumentFormAt(0).Literal("set")}
	for _, term := range literalTerms {
		schema.Require(t, term.Exists())
		reference.Require(t, term.Exists())
	}
}

// A value's effective reference visibility follows its owning command's
// visibility, while availability is a separate fact. Missing value and fact
// identities in a complete static projection are disproved, not unknown.
func TestValueReferenceVisibilityAndMissingIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Public, Hidden string }
	run := func(ctx context.Context, _ *config) error { return ctx.Err() }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			command := cli.Command[config]{
				Name:   "hidden",
				Hidden: true,
				Declare: func(hidden *cli.CommandBuilder[config]) {
					hidden.Flags.String(&hidden.Config.Hidden).Long("hidden")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	visibleAll := clitest.Reference(app, options)
	public := clitest.RootCommand().Flag("--public").Value()
	hidden := clitest.Command("hidden").Flag("--hidden").Value()
	missingValue := clitest.ValueByID(cli.ValueID(900000))
	missingFact := clitest.FactByID(cli.ValueID(900000))
	expectations := []clitest.SchemaExpectation{
		public.Exists(),
		hidden.Exists(),
		missingValue.DoesNotExist(),
		missingFact.DoesNotExist(),
	}
	schema.Require(t, expectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		public.Available(),
		public.Visible(),
		hidden.DoesNotExist(),
		missingValue.DoesNotExist(),
		missingFact.DoesNotExist(),
	}
	reference.Require(t, referenceExpectations...)
	visibleAll.Require(t, hidden.Available(), hidden.Visible())
}
