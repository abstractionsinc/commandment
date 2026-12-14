package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// The compiled grammar-profile case order is authoritative on both Schema and
// Reference.
func TestGrammarProfileExactOrderMatchesSchemaAndReference(t *testing.T) {
	t.Parallel()

	app := grammarProfileApplication(t, "tool")

	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.Root]
	if root.Profiles == nil || len(root.Profiles.Cases) < 2 {
		t.Fatalf("compiled grammar profiles = %+v, want at least two cases", root.Profiles)
	}
	first, second := root.Profiles.Cases[0], root.Profiles.Cases[1]
	if first == second {
		t.Fatal("compiled grammar profile cases are not distinct")
	}
	root2 := clitest.RootCommand()
	profiles2 := []clitest.GrammarProfileLocator{
		clitest.GrammarProfileByID(first),
		clitest.GrammarProfileByID(second),
	}
	correct := root2.GrammarProfilesExactly(profiles2...)
	schemaResult.Require(t, correct)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, correct)
}

func TestGrammarProfileRelationshipsAcrossOperations(t *testing.T) {
	t.Parallel()

	app := profiledArgumentApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	rawSchema := schema.Schema()
	rawReference, referenceErr := reference.Reference()
	cmd := rawSchema.Commands[rawSchema.Root]
	if referenceErr != nil {
		t.Fatal("profile relation premise: referenceErr is non-nil, want nil")
	}
	if cmd.Profiles == nil || len(cmd.Profiles.Cases) != 1 {
		t.Fatal("profile relation premise: cmd.Profiles == nil || len(cmd.Profiles.Cases) != 1 = true, want false")
	}
	if len(cmd.ArgumentForms) != 1 {
		t.Fatalf("profile relation premise: len(cmd.ArgumentForms) = %d, want %d", len(cmd.ArgumentForms), 1)
	}
	if rawSchema.ArgumentForms[cmd.ArgumentForms[0]].Profile != cmd.Profiles.Default {
		t.Fatal("profile relation premise: rawSchema.ArgumentForms[cmd.ArgumentForms[0]].Profile != cmd.Profiles.Default = true, want false")
	}
	if rawReference.ArgumentForms[cmd.ArgumentForms[0]].Profile != cmd.Profiles.Default {
		t.Fatal("profile relation premise: rawReference.ArgumentForms[cmd.ArgumentForms[0]].Profile != cmd.Profiles.Default = true, want false")
	}

	root := clitest.RootCommand()
	form := root.ArgumentFormAt(0)
	fallback := root.GrammarProfile("")
	t.Run("default-schema", func(t *testing.T) {
		t.Parallel()
		schema.Require(t, root.DefaultGrammarProfile(fallback))
	})
	t.Run("form-reference", func(t *testing.T) {
		t.Parallel()
		reference.Require(t, form.GrammarProfile(fallback))
	})
}
