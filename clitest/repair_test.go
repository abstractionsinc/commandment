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

// A real rejected token language with a multi-token replacement publishes an
// entry edit, not a text edit, because the argument source is entry-oriented.
// The authored replacement tokens are the expected entries; the rejected value
// is authored as argv entry 1, independent of the entry-edit field under test.
func TestProducedRepairEntryEditCoordinates(t *testing.T) {
	t.Parallel()

	report := producedRepairDiagnostics(t, "A1", "B2")
	produced := report.Report()
	if produced.Truncated {
		t.Fatal("invalid produced repair premise (check 1): produced.Truncated = true, want false")
	}
	if len(produced.Repairs) != 1 {
		t.Fatalf("invalid produced repair premise (check 2): len(produced.Repairs) = %d, want %d", len(produced.Repairs), 1)
	}
	if len(produced.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid produced repair premise (check 3): len(produced.Repairs[0].Sources) = %d, want %d", len(produced.Repairs[0].Sources), 1)
	}

	source := produced.Repairs[0].Sources[0]
	if len(source.TextEdits) != 0 {
		t.Fatal("multi-token repair did not publish one entry edit (check 1): len(source.TextEdits) != 0 = true, want false")
	}
	if len(source.EntryEdits) != 1 {
		t.Fatalf("multi-token repair did not publish one entry edit (check 2): len(source.EntryEdits) = %d, want %d", len(source.EntryEdits), 1)
	}

	edit := source.EntryEdits[0]
	if edit.Start != 1 || edit.End != 2 {
		t.Fatalf("entry edit does not cover the authored rejected value entry: %+v", edit)
	}
	expectedEntries := []cli.InputReplacement{{{
		Literal: "A1",
	}}, {{
		Literal: "B2",
	}}}
	if len(edit.Entries) != len(expectedEntries) {
		t.Fatalf("entry edit replacement entries differ from authored tokens (check 1): len(edit.Entries) = %d, want %d", len(edit.Entries), len(expectedEntries))
	}
	if edit.Entries[0][0].Literal != "A1" {
		t.Fatal("entry edit replacement entries differ from authored tokens (check 2): edit.Entries[0][0].Literal != \"A1\" = true, want false")
	}
	if edit.Entries[1][0].Literal != "B2" {
		t.Fatal("entry edit replacement entries differ from authored tokens (check 3): edit.Entries[1][0].Literal != \"B2\" = true, want false")
	}

	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).Present(),
		clitest.RepairAt(0).ProducerKindsExactly(clitest.InputSourceByID(source.Source)),
		clitest.InputSourceByID(source.Source).Kind(cli.InputKindArguments),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(0),
		clitest.RepairAt(0).SourceAt(0).EntryEditCount(1),
		clitest.RepairAt(0).SourceAt(0).EntryEditAt(0).Range(1, 2),
		clitest.RepairAt(0).SourceAt(0).EntryEditAt(0).EntriesExactly(expectedEntries...),
	}
	report.Require(t, diagnosticReportExpectations...)
}

// Edit-coordinate closure is symmetric: a text-edit repair has no entry edit,
// and an entry-edit repair has no text edit.
func TestProducedRepairEditClosure(t *testing.T) {
	t.Parallel()

	entryEdit := producedRepairDiagnostics(t, "A1", "B2")
	entryReport := entryEdit.Report()
	textEdit := producedRepairDiagnostics(t, "A1")
	textReport := textEdit.Report()
	if len(entryReport.Repairs) != 1 {
		t.Fatalf("invalid repair closure premise: entry (check 1): len(entryReport.Repairs) = %d, want %d", len(entryReport.Repairs), 1)
	}
	if len(entryReport.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid repair closure premise: entry (check 2): len(entryReport.Repairs[0].Sources) = %d, want %d", len(entryReport.Repairs[0].Sources), 1)
	}
	if len(entryReport.Repairs[0].Sources[0].EntryEdits) != 1 {
		t.Fatalf("invalid repair closure premise: entry (check 3): len(entryReport.Repairs[0].Sources[0].EntryEdits) = %d, want %d", len(entryReport.Repairs[0].Sources[0].EntryEdits), 1)
	}
	if len(entryReport.Repairs[0].Sources[0].TextEdits) != 0 {
		t.Fatal("invalid repair closure premise: entry (check 4): len(entryReport.Repairs[0].Sources[0].TextEdits) != 0 = true, want false")
	}
	if len(textReport.Repairs) != 1 {
		t.Fatal("invalid repair closure premise: entry (check 5): len(textReport.Repairs) != 1 = true, want false")
	}
	if len(textReport.Repairs[0].Sources) != 1 {
		t.Fatal("invalid repair closure premise: entry (check 6): len(textReport.Repairs[0].Sources) != 1 = true, want false")
	}
	if len(textReport.Repairs[0].Sources[0].TextEdits) != 1 {
		t.Fatal("invalid repair closure premise: entry (check 7): len(textReport.Repairs[0].Sources[0].TextEdits) != 1 = true, want false")
	}
	if len(textReport.Repairs[0].Sources[0].EntryEdits) != 0 {
		t.Fatal("invalid repair closure premise: entry (check 8): len(textReport.Repairs[0].Sources[0].EntryEdits) != 0 = true, want false")
	}

	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).SourceAt(0).EntryEditCount(0),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
	}
	textEdit.Require(t, diagnosticReportExpectations...)
}

// A real produced repair is the external authority for repair presence,
// ordered producer sources, and edit counts. The current token-rejection
// producer never sets PreservesMeaning or Sensitive
// (cli/input_rejection.go:652-655 constructs only Title and Sources, and
// attachNormalizedInputRejectionRepair returns early for sensitive diagnostics
// at :568-570), so those two positives are producer-blocked. The reachable
// negative is asserted here; the impossible positive is not synthesized.
func TestProducedRepairPropertiesAndSourceRelations(t *testing.T) {
	t.Parallel()

	report := producedRepairDiagnostics(t, "A1")
	produced := report.Report()
	if len(produced.Repairs) != 1 || len(produced.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid produced repair premise: %+v", produced.Repairs)
	}
	repair := produced.Repairs[0]
	sourceID := repair.Sources[0].Source
	if sourceID == (cli.InputSourceID{}) {
		t.Fatalf("produced repair lacks a source identity: %+v", repair)
	}
	if repair.PreservesMeaning {
		t.Fatal("producer unexpectedly set repair meaning/sensitivity (check 1): repair.PreservesMeaning = true, want false")
	}
	if repair.Sensitive {
		t.Fatal("producer unexpectedly set repair meaning/sensitivity (check 2): repair.Sensitive = true, want false")
	}

	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).Present(),
		clitest.DiagnosticAt(0).RepairCount(1),
		clitest.RepairAt(0).ProducerKindsExactly(clitest.InputSourceByID(sourceID)),
		clitest.RepairAt(0).Source(clitest.InputSourceByID(sourceID)).TextEditCount(1),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
		clitest.InputSourceByID(sourceID).Kind(cli.InputKindArguments),
	}
	report.Require(t, diagnosticReportExpectations...)

	failure := dockCodeRepairError(t, "A1")
	testFailure := dockCodeRepairError(t, "B2")
	joinedFailure := errors.Join(failure, testFailure)
	pair := clitest.Diagnostics(joinedFailure)
	pairReport := pair.Report()
	if len(pairReport.Repairs) != 2 {
		t.Fatalf("invalid two-repair premise (check 1): len(pairReport.Repairs) = %d, want %d", len(pairReport.Repairs), 2)
	}
	if len(pairReport.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid two-repair premise (check 2): len(pairReport.Repairs[0].Sources) = %d, want %d", len(pairReport.Repairs[0].Sources), 1)
	}
	if len(pairReport.Repairs[1].Sources) != 1 {
		t.Fatalf("invalid two-repair premise (check 3): len(pairReport.Repairs[1].Sources) = %d, want %d", len(pairReport.Repairs[1].Sources), 1)
	}

	secondSourceID := pairReport.Repairs[1].Sources[0].Source
	if secondSourceID == (cli.InputSourceID{}) || secondSourceID == sourceID {
		t.Fatalf("two-repair premise lacks distinct source identities: %+v", pairReport.Repairs)
	}
	diagnosticReportExpectations2 := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
		clitest.RepairAt(1).SourceAt(0).TextEditCount(1),
	}
	pair.Require(t, diagnosticReportExpectations2...)

	definition := cli.Definition[struct{}]{
		Name: "repair-absence",
	}
	unknownApp := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--missing"},
	}
	_, unknownErr := unknownApp.Inspect(ctx, request)
	if unknownErr == nil {
		t.Fatal("unknown flag unexpectedly produced a successful inspection")
	}
	diagnostics := clitest.Diagnostics(unknownErr)
	if observed := diagnostics.Report(); len(observed.Diagnostics) != 1 || len(observed.Diagnostics[0].RepairIndexes) != 0 {
		t.Fatalf("invalid diagnostic-without-repair premise: %+v", observed.Diagnostics)
	}
}

func producedRepairDiagnostics(t *testing.T, replacement ...string) clitest.DiagnosticsResult {
	t.Helper()

	type configuration struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		span := cli.Rejection.At(0, 0, 2)
		replacement2 := cli.Rejection.ReplaceWith(replacement...)
		message := cli.Rejection.Message("dock-code", "invalid dock code", span, replacement2)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	language := cli.TokenLanguage[string]{
		Name:   "dock-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, language).Long("code")
		},
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("rejected token language unexpectedly produced a successful inspection")
	}
	wrappedFailure := fmt.Errorf("inspect rejected repair: %w", err)
	result := clitest.Diagnostics(wrappedFailure)
	if report := result.Report(); report.Truncated {
		t.Fatalf("produced repair report is truncated: %+v", report)
	}
	return result
}

func TestProducedRepairTextEditSpan(t *testing.T) {
	t.Parallel()

	failure := repairError(t, "A1")
	report := clitest.Diagnostics(failure)
	produced := report.Report()
	if len(produced.Repairs) != 1 {
		t.Fatalf("invalid produced repair premise (check 1): len(produced.Repairs) = %d, want %d", len(produced.Repairs), 1)
	}
	if len(produced.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid produced repair premise (check 2): len(produced.Repairs[0].Sources) = %d, want %d", len(produced.Repairs[0].Sources), 1)
	}
	if len(produced.Repairs[0].Sources[0].TextEdits) != 1 {
		t.Fatal("invalid produced repair premise (check 3): len(produced.Repairs[0].Sources[0].TextEdits) != 1 = true, want false")
	}

	edit := produced.Repairs[0].Sources[0].TextEdits[0]
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).Present(),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
		clitest.RepairAt(0).SourceAt(0).EntryEditCount(0),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Span(edit.Span),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Replacement(cli.InputReplacement{{
			Literal: "A1",
		}}),
	}
	report.Require(t, diagnosticReportExpectations...)
}

func repairError(t *testing.T, replacement string) error {
	t.Helper()
	type config struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		span2 := cli.Rejection.At(0, 0, 2)
		replacement2 := cli.Rejection.ReplaceWith(replacement)
		message := cli.Rejection.Message("def-code", "invalid def code", span2, replacement2)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	rejected := cli.TokenLanguage[string]{
		Name:   "def-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "def-repair",
		// Inspect evaluates value analysis only when the selected command is
		// runnable. Without a Run handler a non-runnable root selects automatic
		// Help and returns before parsing the flag value
		// (see grammarScanner.automaticHelp in cli/availability.go and inspectApplication in cli/inspection.go).
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, rejected).Long("code")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected token language")
	}
	return fmt.Errorf("inspect rejected def repair: %w", err)
}
