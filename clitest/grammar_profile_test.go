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

func TestGrammarProfileIdentityAndSelection(t *testing.T) {
	t.Parallel()

	app := selectionGrammarProfileApplication(t)
	proofSchema := clitest.Schema(app)
	schema := proofSchema.Schema()
	rootCommand := schema.Commands[schema.Root]
	if rootCommand.Profiles == nil {
		t.Fatal("fixture root has no grammar profiles")
	}
	var oneID, twoID, defaultID cli.GrammarProfileID
	for id, profile := range rootCommand.Profiles.Profiles {
		switch profile.Value {
		case "one":
			oneID = id
		case "two":
			twoID = id
		case "":
			defaultID = id
		}
	}
	if oneID == 0 || twoID == 0 || defaultID == 0 || oneID == twoID || oneID == defaultID || twoID == defaultID {
		t.Fatalf("profile identities = one:%v two:%v default:%v", oneID, twoID, defaultID)
	}
	root := clitest.RootCommand()
	expectations := []clitest.StaticDeclarationExpectation{
		root.GrammarProfile("one").Exists(),
		root.GrammarProfileAt(0).Exists(),
		root.GrammarProfile("one").Reachability(cli.ReachabilityReachable),
		root.GrammarProfilesExactly(root.GrammarProfile("one"), root.GrammarProfile("two")),
		root.DefaultGrammarProfile(root.GrammarProfile("")),
		clitest.GrammarProfileByID(oneID).Exists(),
		clitest.GrammarProfileByID(oneID).Reachability(cli.ReachabilityReachable),
		clitest.GrammarProfileByID(oneID).Origin(cli.DeclarationOriginApplication),
		clitest.GrammarProfileByID(defaultID).Exists(),
		clitest.GrammarProfileByID(999).DoesNotExist(),
	}
	for _, expectation := range expectations {
		proofSchema := clitest.Schema(app)
		proofSchema.Require(t, expectation)
		reference := clitest.Reference(app, cli.ReferenceOptions{})
		reference.Require(t, expectation)
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "one"},
	}
	proof2 := clitest.Inspect(ctx, app, request)
	actual, err := proof2.Inspection()
	if err != nil || actual.Truncated || actual.Commands[actual.Selection.Command.Selected].Profile != oneID {
		t.Fatalf("invalid profile selection premise: %v, %+v", err, actual.Selection.Command)
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.GrammarProfileByID(oneID).Selected(),
		clitest.GrammarProfileByID(twoID).NotSelected(),
		clitest.GrammarProfileByID(defaultID).NotSelected(),
	}
	proof2.Require(t, inspectionExpectations...)
}
