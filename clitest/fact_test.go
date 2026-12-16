package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A resolved fact is a value destination with a resolver-backed schema fact.
// FactByID, the command fact order and the fact's resolved value agree across
// Schema, Reference and Inspection.
func TestValueFactByIDAndFactProperties(t *testing.T) {
	t.Parallel()
	app := valueFactApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.CommandOrder[0]]
	if len(root.Facts) != 1 {
		t.Fatalf("root facts/values (check 1): len(root.Facts) = %d, want %d", len(root.Facts), 1)
	}
	if len(root.Values) != 1 {
		t.Fatal("root facts/values (check 2): len(root.Values) != 1 = true, want false")
	}

	factID := root.Facts[0]
	base := clitest.RootCommand().Flag("--base").Value()
	fact := clitest.FactByID(factID)
	missing := clitest.FactByID(factID + 1000)
	schemaExpectations := []clitest.SchemaExpectation{
		fact.Exists(),
		fact.HasResolver(),
		fact.DependenciesExactly(base),
		fact.Value().Kind(cli.ValueDestinationFactResolved),
		fact.Value().DependenciesExactly(base),
		clitest.RootCommand().FactAt(0).Exists(),
		missing.DoesNotExist(),
	}
	schemaResult.Require(t, schemaExpectations...)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		fact.Exists(),
		fact.Available(),
		fact.DependenciesExactly(base),
	}
	reference.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--base", "alpha"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		fact.Exists(),
		fact.DependenciesExactly(base),
		fact.Value().Resolved(),
		fact.Value().ContributedBy(cli.ValueProducerKindResolvedFact),
		fact.Value().ProducerAt(0).DependenciesExactly(base),
		clitest.RootCommand().FactAt(0).Value().Resolved(),
	}
	proof.Require(t, inspectionExpectations...)
}

func valueFactApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Base, Fact string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			base := root.Values.String(&root.Config.Base)
			root.Flags.ValueFor(base).Long("base")
			resolve := func(_ context.Context, _ *configuration, dependencies cli.Dependencies) (string, error) {
				value, _ := dependencies.Get(base)
				return "fact:" + value, nil
			}
			root.Facts.Resolve(&root.Config.Fact, resolve).From(base)
		},
	}
	return clitest.Compile(t, definition)
}

// A fact's value identity is only legitimate after the fact relation itself
// is established. An ordinary scalar does not acquire fact ownership.
func TestFactValueRelationRequiresFact(t *testing.T) {
	t.Parallel()
	type config struct{ Path, Fact string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).Long("path")
			resolve := func(context.Context, *config, cli.Dependencies) (string, error) { return "actual-fact", nil }
			root.Facts.Resolve(&root.Config.Fact, resolve)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--path", "alpha"},
	}
	proof := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	rootRecord := s.Commands[s.Root]
	i, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid fact relation premise (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid fact relation premise (check 2): i.Truncated = true, want false")
	}
	if len(rootRecord.Facts) != 1 {
		t.Fatalf("invalid fact relation premise (check 3): len(rootRecord.Facts) = %d, want %d", len(rootRecord.Facts), 1)
	}
	if len(rootRecord.Flags) != 1 {
		t.Fatalf("invalid fact relation premise (check 4): len(rootRecord.Flags) = %d, want %d", len(rootRecord.Flags), 1)
	}
	if len(i.Tokens) != 2 {
		t.Fatal("invalid fact relation premise (check 5): len(i.Tokens) != 2 = true, want false")
	}

	factID, scalarID := rootRecord.Facts[0], s.Flags[rootRecord.Flags[0]].Destination
	if scalarID == 0 {
		t.Fatal("invalid distinct scalar/fact premise (check 1): scalarID == 0 = true, want false")
	}
	if factID == scalarID {
		t.Fatal("invalid distinct scalar/fact premise (check 2): factID == scalarID = true, want false")
	}
	if i.Tokens[1].Destination != scalarID {
		t.Fatal("invalid distinct scalar/fact premise (check 3): i.Tokens[1].Destination != scalarID = true, want false")
	}

	fact := clitest.FactByID(factID).Value()
	scalar := clitest.ValueByID(scalarID)
	falseFact := clitest.FactByID(scalarID).Value()
	expectations := []clitest.SchemaExpectation{
		fact.Exists(),
		scalar.Exists(),
		falseFact.DoesNotExist(),
	}
	schema.Require(t, expectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		fact.Exists(),
		scalar.Exists(),
		falseFact.DoesNotExist(),
	}
	reference.Require(t, referenceExpectations...)
	proofExpectations := []clitest.InspectionExpectation{
		scalar.Text("alpha"),
		falseFact.NotObserved(),
		clitest.TokenAt(1).OwnedBy(scalar),
	}
	proof.Require(t, proofExpectations...)
}
