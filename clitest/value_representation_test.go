package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A canonical representation is a distinct observation from the presence of a
// candidate. An opaque destination publishes a resolved scalar candidate with
// no representation, so text and token equality are Disproved rather than
// silently empty. A sensitive resolved fact retains a redacted value.
func TestCanonicalMissingCandidateRepresentationAndSensitiveFact(t *testing.T) {
	t.Parallel()
	type opaque struct{ N int }
	type opaqueConfig struct{ Opaque opaque }
	run := func(context.Context, *opaqueConfig) error { return nil }
	definition := cli.Definition[opaqueConfig]{
		Name: "reporting",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[opaqueConfig]) {
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
		},
	}
	opaqueApp := clitest.Compile(t, definition)
	ctx := t.Context()
	opaqueProof := clitest.Inspect(ctx, opaqueApp, cli.InspectionRequest{})
	opaqueInspection, err := opaqueProof.Inspection()
	if err != nil {
		t.Fatal("invalid opaque candidate premise: status (check 1): err is non-nil, want nil")
	}
	if opaqueInspection.Truncated {
		t.Fatal("invalid opaque candidate premise: status (check 2): opaqueInspection.Truncated = true, want false")
	}
	if opaqueInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid opaque candidate premise: status (check 3): opaqueInspection.Status = %v, want %v", opaqueInspection.Status, cli.InspectionStatusReady)
	}

	opaqueValue := clitest.RootCommand().ValueAt(0)
	opaqueCandidate := opaqueValue.CandidateAt(0)
	candidateRecord := opaqueInspection.ValueCandidates[opaqueInspection.Values[opaqueInspection.Commands[opaqueInspection.CommandOrder[0]].Values[0]].Candidates[0]]
	if candidateRecord.Representation != nil {
		t.Fatalf("opaque candidate unexpectedly has a canonical representation: %+v", candidateRecord.Representation)
	}
	opaqueProof.Require(t, opaqueValue.Resolved(), opaqueCandidate.Disposition(cli.ValueCandidateDispositionEffective))

	type factConfig struct{ Base, Fact string }
	const protectedBase = "private-base"
	factDefinitionRun := func(context.Context, *factConfig) error { return nil }
	factDefinition := cli.Definition[factConfig]{
		Name: "reporting",
		Run:  factDefinitionRun,
		Declare: func(root *cli.CommandBuilder[factConfig]) {
			base := root.Values.String(&root.Config.Base)
			root.Flags.ValueFor(base).Long("base")
			resolve := func(_ context.Context, _ *factConfig, dependencies cli.Dependencies) (string, error) {
				value, _ := dependencies.Get(base)
				return "fact:" + value, nil
			}
			root.Facts.Resolve(&root.Config.Fact, resolve).From(base).Sensitive()
		},
	}
	factApp := clitest.Compile(t, factDefinition)
	request := cli.InspectionRequest{
		Args: []string{"--base", protectedBase},
	}
	factProof := clitest.Inspect(ctx, factApp, request)
	fact := clitest.RootCommand().FactAt(0)
	factInspection, err := factProof.Inspection()
	if err != nil {
		t.Fatal("invalid sensitive fact premise: status (check 1): err is non-nil, want nil")
	}
	if factInspection.Truncated {
		t.Fatal("invalid sensitive fact premise: status (check 2): factInspection.Truncated = true, want false")
	}
	if factInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid sensitive fact premise: status (check 3): factInspection.Status = %v, want %v", factInspection.Status, cli.InspectionStatusReady)
	}

	factProof.Require(t, fact.Value().Resolved(), fact.Value().Sensitive(), fact.Value().Redacted())
}
