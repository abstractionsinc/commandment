package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Exact attached-diagnostic membership is a value-owned fact, not the global
// diagnostic list: it uses the value's own DiagnosticIndexes.
func TestAttachedDiagnosticExactnessAndTruncatedUnsettledPremises(t *testing.T) {
	t.Parallel()

	proof, complete := attachedDiagnosticProof(t, 2)
	if complete.Truncated {
		t.Fatal("invalid complete attached-diagnostic premise: truncated (check 1): complete.Truncated = true, want false")
	}
	if len(complete.Diagnostics) < 2 {
		t.Fatal("invalid complete attached-diagnostic premise: truncated (check 2): len(complete.Diagnostics) < 2 = true, want false")
	}

	var valueID cli.ValueID
	var valueIndexes []int
	for id, value := range complete.Values {
		if len(value.DiagnosticIndexes) != 0 && value.State != cli.ResolutionStateUnknown {
			valueID, valueIndexes = id, value.DiagnosticIndexes
			break
		}
	}
	var candidateID cli.ValueCandidateID
	var candidateIndexes []int
	for id, candidate := range complete.ValueCandidates {
		if len(candidate.DiagnosticIndexes) != 0 {
			candidateID, candidateIndexes = id, candidate.DiagnosticIndexes
			break
		}
	}
	if valueID == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 1): valueID == 0 = true, want false")
	}
	if len(valueIndexes) == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 2): len(valueIndexes) == 0 = true, want false")
	}
	if candidateID == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 3): candidateID == 0 = true, want false")
	}
	if len(candidateIndexes) == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 4): len(candidateIndexes) == 0 = true, want false")
	}

	truncatedProof, truncated := attachedDiagnosticProof(t, 1)
	if !truncated.Truncated {
		t.Fatal("invalid truncated attached-diagnostic premise (check 1): truncated.Truncated = false, want true")
	}
	if len(truncated.Diagnostics) == 0 {
		t.Fatal("invalid truncated attached-diagnostic premise (check 2): len(truncated.Diagnostics) == 0 = true, want false")
	}

	var truncatedValueID cli.ValueID
	var truncatedValueIndexes []int
	for id, value := range truncated.Values {
		if len(value.DiagnosticIndexes) != 0 {
			truncatedValueID, truncatedValueIndexes = id, value.DiagnosticIndexes
			break
		}
	}
	if truncatedValueID == 0 || len(truncatedValueIndexes) == 0 {
		t.Fatalf("truncated producer did not retain an attached value diagnostic: %+v", truncated.Values)
	}

	ctx := t.Context()
	app := attachedDiagnosticApplication(t)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	unsettledProof := clitest.Inspect(ctx, app, request)
	unsettled, unsettledErr := unsettledProof.Inspection()
	if unsettledErr == nil {
		t.Fatal("unknown flag unexpectedly produced a successful inspection")
	}
	var unsettledValueID cli.ValueID
	for id, value := range unsettled.Values {
		if value.State == cli.ResolutionStateUnknown {
			unsettledValueID = id
			break
		}
	}
	if unsettledValueID == 0 {
		t.Fatalf("rejected inspection did not expose an unsettled value: %+v", unsettled.Values)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		clitest.ValueByID(valueID).DiagnosticsExactly(clitest.DiagnosticAt(valueIndexes[0])),
		clitest.ValueCandidateByID(candidateID).DiagnosticsExactly(clitest.DiagnosticAt(candidateIndexes[0])),
	}
	proof.Require(t, inspectionExpectations...)
	truncatedProof.Require(t, failure)
	unsettledProof.Require(t, failure)
}

func attachedDiagnosticProof(t *testing.T, diagnosticLimit int) (clitest.InspectionResult, cli.Inspection) {
	t.Helper()
	app := attachedDiagnosticApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--alpha", "x", "--beta", "y"},
		Limits: cli.AnalysisLimits{
			Diagnostics: diagnosticLimit,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid flag values unexpectedly produced a successful inspection")
	}
	return proof, inspection
}

func attachedDiagnosticApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Alpha, Beta int }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "attached-diagnostics",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.Int(&root.Config.Alpha).Long("alpha")
			root.Flags.Int(&root.Config.Beta).Long("beta")
		},
	}
	return clitest.Compile(t, definition)
}
