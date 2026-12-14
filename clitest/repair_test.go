package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A real rejected token language with ReplaceWith publishes one structured
// repair. The repair coordinate and its source/edit relationships are read
// through the produced DiagnosticReport rather than reconstructed from prose.
func TestRepairGraphFromProducedDiagnostics(t *testing.T) {
	t.Parallel()
	failure := dockCodeRepairError(t, "A1")
	report := clitest.Diagnostics(failure)
	produced := report.Report()
	if len(produced.Repairs) != 1 || len(produced.Repairs[0].Sources) != 1 {
		t.Fatalf("expected one produced repair with one source: %+v", produced.Repairs)
	}
	sourceID := produced.Repairs[0].Sources[0].Source
	expectations := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Present(),
		clitest.RepairsExactly(clitest.RepairAt(0)),
		clitest.RepairAt(0).Present(),
		clitest.RepairAt(0).ProducerKindsExactly(clitest.InputSourceByID(sourceID)),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
		clitest.RepairAt(0).SourceAt(0).EntryEditCount(0),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Replacement(cli.InputReplacement{{
			Literal: "A1",
		}}),
	}
	report.Require(t, expectations...)
}

func dockCodeRepairError(t *testing.T, replacement string) error {
	t.Helper()
	type configuration struct {
		Code string
	}
	parse := func(context.Context, []string) (string, error) {
		span := cli.Rejection.At(0, 0, 2)
		replacement2 := cli.Rejection.ReplaceWith(replacement)
		message := cli.Rejection.Message("dock-code", "invalid dock code", span, replacement2)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	rejected := cli.TokenLanguage[string]{
		Name:   "dock-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, rejected).Long("code")
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected the rejected token language to produce a diagnostic")
	}
	return fmt.Errorf("inspect rejected repair: %w", err)
}

// A retained repair is positive evidence, not evidence that public discovery
// exhausted the error graph. The two distinct real producer repairs also give
// a complete-report order control independent of the exact-collection evaluator.
func TestRepairCollectionCompleteAndTruncatedDiscovery(t *testing.T) {
	t.Parallel()
	first := dockCodeRepairError(t, "A1")
	second := dockCodeRepairError(t, "B2")
	joinedFailure := errors.Join(first, second)
	complete := clitest.Diagnostics(joinedFailure)
	{
		report := complete.Report()
		if report.Truncated {
			t.Fatal("invalid complete repair premise: truncated (check 1): report.Truncated = true, want false")
		}
		if len(report.Repairs) != 2 {
			t.Fatalf("invalid complete repair premise: truncated (check 2): len(report.Repairs) = %d, want %d", len(report.Repairs), 2)
		}
	}

	firstRepair := clitest.RepairAt(0)
	secondRepair := clitest.RepairAt(1)
	repairs := []clitest.RepairLocator{firstRepair, secondRepair}
	exact := clitest.RepairsExactly(repairs...)
	repairs[0] = clitest.RepairLocator{}

	firstSource := firstRepair.SourceAt(0)
	secondSource := secondRepair.SourceAt(0)
	firstEdit := firstSource.TextEditAt(0)
	secondEdit := secondSource.TextEditAt(0)
	firstReplacement := cli.InputReplacement{{
		Literal: "A1",
	}}
	secondReplacement := cli.InputReplacement{{
		Literal: "B2",
	}}
	firstText := firstEdit.Replacement(firstReplacement)
	secondText := secondEdit.Replacement(secondReplacement)
	complete.Require(t, exact, firstText, secondText)
	failure := errors.New("ordinary failure")
	diagnostics := clitest.Diagnostics(failure)
	diagnostics.Require(t, clitest.RepairsExactly())

	deep := second
	for range 4096 {
		deep = fmt.Errorf("wrapper: %w", deep)
	}
	empty := clitest.Diagnostics(deep)
	firstJoinedFailure := errors.Join(first, deep)
	partial := clitest.Diagnostics(firstJoinedFailure)
	{
		report := empty.Report()
		if !report.Truncated {
			t.Fatal("invalid empty partial repair premise: truncated (check 1): report.Truncated = false, want true")
		}
		if len(report.Repairs) != 0 {
			t.Fatalf("invalid empty partial repair premise: truncated (check 2): len(report.Repairs) = %d, want %d", len(report.Repairs), 0)
		}
	}

	{
		report := partial.Report()
		if !report.Truncated {
			t.Fatal("invalid nonempty partial repair premise: truncated (check 1): report.Truncated = false, want true")
		}
		if len(report.Repairs) != 1 {
			t.Fatalf("invalid nonempty partial repair premise: truncated (check 2): len(report.Repairs) = %d, want %d", len(report.Repairs), 1)
		}
	}

	empty.Require(t, clitest.DiagnosticsTruncated())
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.DiagnosticsTruncated(),
		clitest.RepairAt(0).Present(),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Replacement(cli.InputReplacement{{
			Literal: "A1",
		}}),
	}
	partial.Require(t, diagnosticReportExpectations...)
}
