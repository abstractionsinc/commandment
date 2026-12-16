package clitest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestOrdinaryErrorProducesCompleteEmptyDiagnosticsReport(t *testing.T) {
	t.Parallel()

	failure := errors.New("ordinary complete failure")
	empty := clitest.Diagnostics(failure)
	observed := empty.Report()
	if observed.Truncated {
		t.Fatal("invalid empty report premise (check 1): observed.Truncated = true, want false")
	}
	if len(observed.Diagnostics) != 0 {
		t.Fatalf("invalid empty report premise (check 2): len(observed.Diagnostics) = %d, want %d", len(observed.Diagnostics), 0)
	}
	if len(observed.Sources) != 0 {
		t.Fatalf("invalid empty report premise (check 3): len(observed.Sources) = %d, want %d", len(observed.Sources), 0)
	}
	if len(observed.Origins) != 0 {
		t.Fatalf("invalid empty report premise (check 4): len(observed.Origins) = %d, want %d", len(observed.Origins), 0)
	}
	if len(observed.Repairs) != 0 {
		t.Fatalf("invalid empty report premise (check 5): len(observed.Repairs) = %d, want %d", len(observed.Repairs), 0)
	}
}

func TestDiagnosticDetailAbsence(t *testing.T) {
	t.Parallel()

	unknown := unknownFlagDiagnostics(t)
	unknownReport, unknownErr := unknown.Inspection()
	if unknownErr == nil {
		t.Fatal("unknown flag unexpectedly produced a successful inspection")
	}
	if len(unknownReport.Diagnostics) != 1 {
		t.Fatalf("unknown flag diagnostics = %+v, want one", unknownReport.Diagnostics)
	}
	if unknownReport.Diagnostics[0].Rule != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 1): unknownReport.Diagnostics[0].Rule is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].SignalAction != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 2): unknownReport.Diagnostics[0].SignalAction is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].SignalOverflow != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 3): unknownReport.Diagnostics[0].SignalOverflow is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].NoticeDelivery != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 4): unknownReport.Diagnostics[0].NoticeDelivery is non-nil, want nil")
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).SignalOverflow().DoesNotExist(),
	}
	unknown.Require(t, inspectionExpectations...)

	provider := proofBoundaryProviderApplication(t)
	ctx := t.Context()
	providerResult := clitest.Inspect(ctx, provider, cli.InspectionRequest{})
	providerReport, err := providerResult.Inspection()
	if err == nil {
		t.Fatal("failed provider unexpectedly succeeded")
	}
	var providerDiagnostic cli.Diagnostic
	for _, diagnostic := range providerReport.Diagnostics {
		if diagnostic.Code == cli.DiagnosticCommandProviderFailure {
			providerDiagnostic = diagnostic
			break
		}
	}
	if providerDiagnostic.Code == "" || providerDiagnostic.Span != nil {
		t.Fatalf("provider diagnostic premise = %+v, want a spanless diagnostic", providerDiagnostic)
	}
	providerResult.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
	diagnostics := clitest.Diagnostics(unknownErr)
	{
		report := diagnostics.Report()
		if len(report.Diagnostics) != 1 {
			t.Fatalf("unknown flag unexpectedly carries provider output, replacement, or exit code (check 1): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
		}
		if report.Diagnostics[0].ProviderOutput != nil {
			t.Fatal("unknown flag unexpectedly carries provider output, replacement, or exit code (check 2): report.Diagnostics[0].ProviderOutput is non-nil, want nil")
		}
		if report.Diagnostics[0].Replacement != nil {
			t.Fatal("unknown flag unexpectedly carries provider output, replacement, or exit code (check 3): report.Diagnostics[0].Replacement is non-nil, want nil")
		}
		if report.Diagnostics[0].ExitCode != 0 {
			t.Fatalf("unknown flag unexpectedly carries provider output, replacement, or exit code (check 4): report.Diagnostics[0].ExitCode = %v, want %v", report.Diagnostics[0].ExitCode, 0)
		}
	}
}

func unknownFlagDiagnostics(t *testing.T) clitest.InspectionResult {
	t.Helper()

	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	return clitest.Inspect(ctx, app, request)
}

func TestNoticeDeliveryStructuredFailure(t *testing.T) {
	t.Parallel()

	cause := errors.New("authored notice delivery failure")
	result, delivered := noticeDeliveryDiagnostics(t, cause)
	diagnostic := clitest.Diagnostic(cli.DiagnosticNoticeDeliveryFailure)
	// A failed delivery names the delivered Notice's stable machine Code, not
	// the application AdvisoryCode that the Notice carries separately. The
	// delivered Notice supplies code and path; the producer fixes index 0 and
	// the analysis phase for this single advisory attempt.
	expected := cli.NoticeDeliveryFailure{
		Index:       0,
		Phase:       cli.NoticePhaseAnalysis,
		Code:        delivered.Code,
		CommandPath: append([]string(nil), delivered.CommandPath...),
	}
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		diagnostic.Present(),
		diagnostic.NoticeDeliveryFailure(expected),
		diagnostic.NoticeDelivery().Index(0),
		diagnostic.NoticeDelivery().Phase(cli.NoticePhaseAnalysis),
		diagnostic.NoticeDelivery().Code(cli.NoticeAdvisory),
		diagnostic.NoticeDelivery().CommandPathExactly("serve"),
		clitest.DiagnosticsExactly(diagnostic),
	}
	result.Require(t, diagnosticReportExpectations...)

	snapshotExpected := expected
	snapshotExpected.CommandPath = append([]string(nil), expected.CommandPath...)
	snapshot := diagnostic.NoticeDeliveryFailure(snapshotExpected)
	snapshotExpected.CommandPath[0] = "mutated-after-construction"
	result.Require(t, snapshot)
}

func noticeDeliveryDiagnostics(t *testing.T, cause error) (clitest.DiagnosticsResult, cli.Notice) {
	t.Helper()

	type rootConfiguration struct{}
	type childConfiguration struct{}
	definition := cli.Definition[rootConfiguration]{
		Name: "notice",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			run := func(context.Context, *childConfiguration) error { return nil }
			command := cli.Command[childConfiguration]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfiguration]) {
					child.Advisory.Always(cli.Advisory{
						Code:     "warning",
						Severity: cli.NoticeSeverityWarning,
						Message:  "warning",
					})
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	var delivered cli.Notice
	ctx := t.Context()
	notify := func(_ context.Context, notice cli.Notice) error {
		delivered = notice
		return cause
	}
	request := cli.RunRequest{
		Args:   []string{"serve"},
		Notify: notify,
	}
	err := app.Run(ctx, request)
	if err == nil {
		t.Fatal("notice delivery failure unexpectedly succeeded")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("notice delivery lost the application cause: %v", err)
	}
	// Independent premise: the failed attempt delivered an advisory Notice
	// whose application classification "warning" is AdvisoryCode while Code is
	// the stable machine class NoticeAdvisory. The structured failure detail
	// must reproduce the delivered code/path, not the declaration code.
	if delivered.Code != cli.NoticeAdvisory {
		t.Fatalf("invalid notice delivery premise (check 1): delivered.Code = %v, want %v", delivered.Code, cli.NoticeAdvisory)
	}
	if delivered.AdvisoryCode != cli.AdvisoryCode("warning") {
		t.Fatal("invalid notice delivery premise (check 2): delivered.AdvisoryCode != cli.AdvisoryCode(\"warning\") = true, want false")
	}
	if len(delivered.CommandPath) != 1 {
		t.Fatalf("invalid notice delivery premise (check 3): len(delivered.CommandPath) = %d, want %d", len(delivered.CommandPath), 1)
	}
	if delivered.CommandPath[0] != "serve" {
		t.Fatal("invalid notice delivery premise (check 4): delivered.CommandPath[0] != \"serve\" = true, want false")
	}

	diagnostics := clitest.Diagnostics(err)
	return diagnostics, delivered
}

func TestDiagnosticSubjectTypedCoordinates(t *testing.T) {
	t.Parallel()

	value := invalidFlagValueDiagnostics(t)
	valueReport := value.Report()
	var valueDiagnostic cli.Diagnostic
	for _, diagnostic := range valueReport.Diagnostics {
		if diagnostic.Code == cli.DiagnosticInvalidValue && diagnostic.Declaration.Kind != cli.DeclarationKindUnknown {
			valueDiagnostic = diagnostic
			break
		}
	}
	if valueDiagnostic.Command == 0 {
		t.Fatalf("value diagnostic lacks a command identity: %+v", valueDiagnostic)
	}
	valueLocator := clitest.Diagnostic(cli.DiagnosticInvalidValue)
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		valueLocator.Present(),
		valueLocator.On(clitest.CommandByID(valueDiagnostic.Command)).Present(),
		valueLocator.On(clitest.CommandByID(valueDiagnostic.Command + 1000)).Absent(),
	}
	value.Require(t, diagnosticReportExpectations...)
	switch valueDiagnostic.Declaration.Kind {
	case cli.DeclarationKindFlagSpelling:
		spelling := valueDiagnostic.Declaration.FlagSpelling
		if spelling == 0 {
			t.Fatalf("value diagnostic lacks a flag-spelling identity: %+v", valueDiagnostic)
		}
		diagnosticReportExpectations2 := []clitest.DiagnosticReportExpectation{
			valueLocator.On(clitest.FlagSpellingByID(spelling)).Present(),
			valueLocator.On(clitest.FlagByID(cli.FlagID(spelling))).Absent(),
		}
		value.Require(t, diagnosticReportExpectations2...)
	case cli.DeclarationKindFlag:
		flag := valueDiagnostic.Declaration.Flag
		if flag == 0 {
			t.Fatalf("value diagnostic lacks a flag identity: %+v", valueDiagnostic)
		}
		diagnosticReportExpectations3 := []clitest.DiagnosticReportExpectation{
			valueLocator.On(clitest.FlagByID(flag)).Present(),
			valueLocator.On(clitest.FlagSpellingByID(cli.FlagSpellingID(flag))).Absent(),
		}
		value.Require(t, diagnosticReportExpectations3...)
	default:
		t.Fatalf("value diagnostic does not carry a flag declaration: %+v", valueDiagnostic.Declaration)
	}

	path := unknownFlagOnChildDiagnostics(t)
	pathReport := path.Report()
	var pathDiagnostic cli.Diagnostic
	for _, diagnostic := range pathReport.Diagnostics {
		if diagnostic.Code == cli.DiagnosticUnknownFlag {
			pathDiagnostic = diagnostic
			break
		}
	}
	if pathDiagnostic.Command == 0 || len(pathDiagnostic.CommandPath) == 0 {
		t.Fatalf("grammar diagnostic lacks command coordinates: %+v", pathDiagnostic)
	}
	otherPath := append([]string(nil), pathDiagnostic.CommandPath...)
	otherPath[len(otherPath)-1] = "not-the-selected-command"
	pathLocator := clitest.Diagnostic(cli.DiagnosticUnknownFlag)
	diagnosticReportExpectations4 := []clitest.DiagnosticReportExpectation{
		pathLocator.Present(),
		pathLocator.On(clitest.Command(pathDiagnostic.CommandPath...)).Present(),
		pathLocator.On(clitest.Command(otherPath...)).Absent(),
		pathLocator.On(clitest.CommandByID(pathDiagnostic.Command)).Present(),
		pathLocator.On(clitest.CommandByID(pathDiagnostic.Command + 1000)).Absent(),
	}
	path.Require(t, diagnosticReportExpectations4...)

	provider := rootProviderFailureDiagnostics(t)
	providerReport := provider.Report()
	providerIndex := -1
	var providerDiagnostic cli.Diagnostic
	for index, diagnostic := range providerReport.Diagnostics {
		if diagnostic.Code != cli.DiagnosticCommandProviderFailure ||
			diagnostic.Command == 0 || diagnostic.Provider == 0 {
			continue
		}
		if cli.CommandID(diagnostic.Provider) == diagnostic.Command {
			continue
		}
		providerIndex = index
		providerDiagnostic = diagnostic
		break
	}
	if providerIndex < 0 {
		t.Fatalf("provider fixtures did not expose distinct command and provider identities: %+v", providerReport.Diagnostics)
	}
	providerLocator := clitest.DiagnosticAt(providerIndex)
	diagnosticReportExpectations5 := []clitest.DiagnosticReportExpectation{
		providerLocator.On(clitest.CommandByID(providerDiagnostic.Command)).Present(),
		providerLocator.On(clitest.CommandProviderByID(providerDiagnostic.Provider)).Present(),
		providerLocator.On(clitest.CommandByID(cli.CommandID(providerDiagnostic.Provider))).Absent(),
		providerLocator.On(clitest.CommandProviderByID(cli.CommandProviderID(providerDiagnostic.Command))).Absent(),
		providerLocator.On(clitest.FlagByID(cli.FlagID(providerDiagnostic.Provider))).Absent(),
		clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).On(clitest.CommandProviderByID(providerDiagnostic.Provider)).Present(),
	}
	provider.Require(t, diagnosticReportExpectations5...)
}

func invalidFlagValueDiagnostics(t *testing.T) clitest.DiagnosticsResult {
	t.Helper()

	type rootConfiguration struct{}
	type childConfiguration struct{ Count int }
	definition := cli.Definition[rootConfiguration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			run := func(context.Context, *childConfiguration) error { return nil }
			command := cli.Command[childConfiguration]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfiguration]) {
					child.Flags.Int(&child.Config.Count).Long("count")
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve", "--count", "not-an-integer"},
	}
	result := clitest.Inspect(ctx, app, request)
	_, err := result.Inspection()
	if err == nil {
		t.Fatal("invalid flag value unexpectedly produced a successful inspection")
	}
	return clitest.Diagnostics(err)
}

func unknownFlagOnChildDiagnostics(t *testing.T) clitest.DiagnosticsResult {
	t.Helper()

	type rootConfiguration struct{}
	type childConfiguration struct{}
	definition := cli.Definition[rootConfiguration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			root.Subcommands.Command(cli.Command[childConfiguration]{
				Name: "serve",
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve", "--unknown"},
	}
	result := clitest.Inspect(ctx, app, request)
	_, err := result.Inspection()
	if err == nil {
		t.Fatal("unknown child flag unexpectedly produced a successful inspection")
	}
	return clitest.Diagnostics(err)
}

// Action-conflict diagnostics name the conflicting ActionEntry declarations.
// Their shared code is deliberately ambiguous until the subject is fixed.
func TestDiagnosticActionEntrySubjectCoordinates(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.0.0"),
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--help", "--version"},
	}
	proof := clitest.Inspect(ctx, app, request)
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid action-conflict premise (check 1): err is nil, want non-nil")
	}
	if report.Truncated {
		t.Fatal("invalid action-conflict premise (check 2): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 2 {
		t.Fatalf("invalid action-conflict premise (check 3): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 2)
	}

	entries := make([]cli.ActionEntryID, 0, len(report.Diagnostics))
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code != cli.DiagnosticActionConflict {
			t.Fatalf("action-conflict diagnostic lost its ActionEntry identity (check 1): diagnostic.Code = %v, want %v", diagnostic.Code, cli.DiagnosticActionConflict)
		}
		if diagnostic.Declaration.Kind != cli.DeclarationKindActionEntry {
			t.Fatalf("action-conflict diagnostic lost its ActionEntry identity (check 2): diagnostic.Declaration.Kind = %v, want %v", diagnostic.Declaration.Kind, cli.DeclarationKindActionEntry)
		}
		if diagnostic.Declaration.ActionEntry == 0 {
			t.Fatal("action-conflict diagnostic lost its ActionEntry identity (check 3): diagnostic.Declaration.ActionEntry == 0 = true, want false")
		}

		entries = append(entries, diagnostic.Declaration.ActionEntry)
	}
	if entries[0] == entries[1] {
		t.Fatalf("conflicting actions share an identity: %v", entries)
	}
	first, second := clitest.ActionEntryByID(entries[0]), clitest.ActionEntryByID(entries[1])
	const foreign = cli.ActionEntryID(999999)
	locator := clitest.Diagnostic(cli.DiagnosticActionConflict)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		locator.On(first).Present(),
		locator.On(second).Present(),
		locator.On(clitest.ActionEntryByID(foreign)).Absent(),
		locator.On(clitest.FlagByID(cli.FlagID(entries[0]))).Absent(),
		clitest.DiagnosticsExactly(locator.On(first), locator.On(second)),
	}
	proof.Require(t, inspectionExpectations...)
}

// A missing positional argument names its ArgumentTerm declaration even when
// the diagnostic subject is only the display term.
func TestDiagnosticArgumentTermSubjectCoordinates(t *testing.T) {
	t.Parallel()

	type configuration struct{ Pair string }
	parse := func(_ context.Context, tokens []string) (string, error) {
		return tokens[0] + tokens[1], nil
	}
	format := func(value string) []string { return []string{value} }
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			pair := root.Values.String(&root.Config.Pair)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Tokens(pair, "pair", language)
			})
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid missing-argument premise (check 1): err is nil, want non-nil")
	}
	if report.Truncated {
		t.Fatal("invalid missing-argument premise (check 2): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid missing-argument premise (check 3): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}

	diagnostic := report.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticMissingValue {
		t.Fatalf("missing-argument diagnostic lost its ArgumentTerm identity (check 1): diagnostic.Code = %v, want %v", diagnostic.Code, cli.DiagnosticMissingValue)
	}
	if diagnostic.Declaration.Kind != cli.DeclarationKindArgumentTerm {
		t.Fatalf("missing-argument diagnostic lost its ArgumentTerm identity (check 2): diagnostic.Declaration.Kind = %v, want %v", diagnostic.Declaration.Kind, cli.DeclarationKindArgumentTerm)
	}
	if diagnostic.Declaration.ArgumentTerm == 0 {
		t.Fatal("missing-argument diagnostic lost its ArgumentTerm identity (check 3): diagnostic.Declaration.ArgumentTerm == 0 = true, want false")
	}

	term := clitest.ArgumentTermByID(diagnostic.Declaration.ArgumentTerm)
	locator := clitest.Diagnostic(cli.DiagnosticMissingValue)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(locator.Present()),
		locator.On(term).Present(),
		locator.On(clitest.ArgumentTermByID(cli.ArgumentTermID(999999))).Absent(),
		locator.On(clitest.FlagByID(cli.FlagID(diagnostic.Declaration.ArgumentTerm))).Absent(),
		clitest.DiagnosticsExactly(locator.On(term)),
	}
	proof.Require(t, inspectionExpectations...)
}

// A lifecycle rejection names the removed ValueDomainEntry even though the
// diagnostic subject is the rejected input text.
func TestDiagnosticValueDomainEntrySubjectCoordinates(t *testing.T) {
	t.Parallel()

	type configuration struct{ Values []string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("active", "active")
				values.Value("retired", "retired").Release(cli.ReleaseLifecycle{
					RemovedIn: "2.0.0",
				})
			})
			sequence := root.Values.Sequence(&root.Config.Values, domain)
			root.Flags.Sequence(sequence).DelimitedBy(",").Long("v")
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--v", "retired"},
	}
	proof := clitest.Inspect(ctx, app, request)
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid removed-value premise (check 1): err is nil, want non-nil")
	}
	if report.Truncated {
		t.Fatal("invalid removed-value premise (check 2): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid removed-value premise (check 3): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}

	diagnostic := report.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticRemovedValue {
		t.Fatalf("removed-value diagnostic lost its ValueDomainEntry identity (check 1): diagnostic.Code = %v, want %v", diagnostic.Code, cli.DiagnosticRemovedValue)
	}
	if diagnostic.Declaration.Kind != cli.DeclarationKindValueDomainEntry {
		t.Fatalf("removed-value diagnostic lost its ValueDomainEntry identity (check 2): diagnostic.Declaration.Kind = %v, want %v", diagnostic.Declaration.Kind, cli.DeclarationKindValueDomainEntry)
	}
	if diagnostic.Declaration.ValueDomainEntry == 0 {
		t.Fatal("removed-value diagnostic lost its ValueDomainEntry identity (check 3): diagnostic.Declaration.ValueDomainEntry == 0 = true, want false")
	}

	entry := clitest.ValueDomainEntryByID(diagnostic.Declaration.ValueDomainEntry)
	locator := clitest.Diagnostic(cli.DiagnosticRemovedValue)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(locator.Present()),
		locator.On(entry).Present(),
		locator.On(clitest.ValueDomainEntryByID(cli.ValueDomainEntryID(999999))).Absent(),
		locator.On(clitest.ArgumentTermByID(cli.ArgumentTermID(diagnostic.Declaration.ValueDomainEntry))).Absent(),
		clitest.DiagnosticsExactly(locator.On(entry)),
	}
	proof.Require(t, inspectionExpectations...)
}

func rootProviderFailureDiagnostics(t *testing.T) clitest.DiagnosticsResult {
	t.Helper()

	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return errors.New("first root provider failed")
			}
			root.Subcommands.CommandsFrom(provideCommands)
			rootProvideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return errors.New("second root provider failed")
			}
			root.Subcommands.CommandsFrom(rootProvideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	result := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	_, err := result.Inspection()
	if err == nil {
		t.Fatal("root provider failures unexpectedly produced a successful inspection")
	}
	return clitest.Diagnostics(err)
}

func TestIncompleteDiagnosticCollectionAuthority(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("expected unknown flag failure")
	}
	complete := clitest.Diagnostics(err)
	complete.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	chain := errors.New("terminal cause")
	for range 4096 {
		chain = &diagnosticDiscoveryError{
			next: chain,
		}
	}
	joinedFailure := errors.Join(err, chain)
	partial := clitest.Diagnostics(joinedFailure)
	report := partial.Report()
	if !report.Truncated {
		t.Fatal("invalid retained diagnostic premise (check 1): report.Truncated = false, want true")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid retained diagnostic premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag {
		t.Fatalf("invalid retained diagnostic premise (check 3): report.Diagnostics[0].Code = %v, want %v", report.Diagnostics[0].Code, cli.DiagnosticUnknownFlag)
	}

	partial.Require(t, clitest.DiagnosticAt(0).Code(cli.DiagnosticUnknownFlag), clitest.DiagnosticsTruncated())
}

func TestProtectedRejectionRetainsSensitivityAndAbsence(t *testing.T) {
	t.Parallel()
	type configuration struct{ Secret string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("valid", "valid") })
			secret := root.Values.Value(&root.Config.Secret, domain).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--secret", "OBSERVED_SECRET"},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("expected domain rejection")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid protected diagnostic premise (check 1): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if !report.Diagnostics[0].Sensitive {
		t.Fatal("invalid protected diagnostic premise (check 2): report.Diagnostics[0].Sensitive = false, want true")
	}
	if report.Diagnostics[0].Rejection != nil {
		t.Fatal("invalid protected diagnostic premise (check 3): report.Diagnostics[0].Rejection is non-nil, want nil")
	}

	chain := errors.New("terminal cause")
	for range 4096 {
		chain = &diagnosticDiscoveryError{
			next: chain,
		}
	}
	joinedFailure := errors.Join(err, chain)
	proof := clitest.Diagnostics(joinedFailure)
	{
		raw := proof.Report()
		if !raw.Truncated {
			t.Fatal("invalid truncated report (check 1): raw.Truncated = false, want true")
		}
		if len(raw.Diagnostics) != 1 {
			t.Fatalf("invalid truncated report (check 2): len(raw.Diagnostics) = %d, want %d", len(raw.Diagnostics), 1)
		}
	}

	proof.Require(t, clitest.DiagnosticAt(0).Sensitive(), clitest.DiagnosticAt(0).Rejection().DoesNotExist())
}

// Diagnostic discovery has its own completeness, independent of both item
// truncation and the partial status of a failed Completion operation.
func TestCompletionDiagnosticCompleteness(t *testing.T) {
	t.Parallel()
	type config struct{ Alpha, Beta, Gamma bool }
	first := errors.New("first provider failure")
	second := errors.New("second provider failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Alpha).Long("alpha")
			root.Flags.Bool(&root.Config.Beta).Long("beta")
			root.Flags.Bool(&root.Config.Gamma).Long("gamma")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error { return first }
			root.Subcommands.CommandsFrom(provideCommands)
			rootProvideCommands := func(context.Context, *cli.CommandBatch[config]) error { return second }
			root.Subcommands.CommandsFrom(rootProvideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	base := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	ctx := t.Context()
	full := clitest.Complete(ctx, app, base)
	limitedRequest := base
	limitedRequest.Limits.Diagnostics = 1
	limited := clitest.Complete(ctx, app, limitedRequest)
	itemRequest := base
	itemRequest.Limit = 1
	itemLimited := clitest.Complete(ctx, app, itemRequest)
	for _, tc := range []struct {
		proof                     clitest.CompletionResult
		count                     int
		truncated, itemsTruncated bool
	}{{
		proof:          full,
		count:          2,
		truncated:      false,
		itemsTruncated: false,
	}, {
		proof:          limited,
		count:          1,
		truncated:      true,
		itemsTruncated: false,
	}, {
		proof:          itemLimited,
		count:          2,
		truncated:      false,
		itemsTruncated: true,
	}} {
		c, err := tc.proof.Completion()
		if !errors.Is(err, first) {
			t.Fatal("invalid diagnostic completeness premise (check 1): !errors.Is(err, first) = true, want false")
		}
		if !errors.Is(err, second) {
			t.Fatal("invalid diagnostic completeness premise (check 2): !errors.Is(err, second) = true, want false")
		}
		if !c.Partial {
			t.Fatal("invalid diagnostic completeness premise (check 3): c.Partial = false, want true")
		}
		if c.DiagnosticsTruncated != tc.truncated {
			t.Fatal("invalid diagnostic completeness premise (check 4): c.DiagnosticsTruncated != tc.truncated = true, want false")
		}
		if c.Truncated != tc.itemsTruncated {
			t.Fatal("invalid diagnostic completeness premise (check 5): c.Truncated != tc.itemsTruncated = true, want false")
		}
		if len(c.Diagnostics) != tc.count {
			t.Fatalf("invalid diagnostic completeness premise (check 6): len(c.Diagnostics) = %d, want %d", len(c.Diagnostics), tc.count)
		}

		for _, d := range c.Diagnostics {
			if d.Code != cli.DiagnosticCommandProviderFailure {
				t.Fatalf("unexpected diagnostic code: %v", d.Code)
			}
		}
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticCommandProviderFailure))
	full.Require(t, failure, clitest.CompletionPartial(), clitest.CompletionNotTruncated(), clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)))
	itemLimited.Require(t, failure, clitest.CompletionPartial(), clitest.CompletionTruncated(), clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)))
	limitedExpectations := []clitest.CompletionExpectation{
		failure,
		clitest.CompletionPartial(),
		clitest.CompletionNotTruncated(),
		clitest.DiagnosticsTruncated(),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticCommandProviderFailure),
	}
	limited.Require(t, limitedExpectations...)
}

func TestDiagnosticAndNoticeCoordinateFilters(t *testing.T) {
	t.Parallel()
	diagnostics, _ := inputRejectionObservation(t, false)
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Present(),
		clitest.DiagnosticAt(0).Present(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().Code(cli.InputRejectionCode("choice")),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)

	advisory := cli.Advisory{
		Code:     "coordinate-check",
		Severity: cli.NoticeSeverityInformation,
		Message:  "coordinate-check",
	}
	type config struct{ Value string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).Long("value")
			root.Advisory.Always(advisory)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--value", "alpha"},
	}
	observation := clitest.Inspect(ctx, app, request)
	inspection, err := observation.Inspection()
	if err != nil {
		t.Fatal("unexpected notice observation (check 1): err is non-nil, want nil")
	}
	if len(inspection.Notices) != 1 {
		t.Fatalf("unexpected notice observation (check 2): len(inspection.Notices) = %d, want %d", len(inspection.Notices), 1)
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.Notice(cli.NoticeAdvisory).Advisory("coordinate-check").Present(),
		clitest.NoticeAt(0).Advisory("coordinate-check").Present(),
		clitest.NoticesExactly(clitest.NoticeAt(0)),
	}
	observation.Require(t, inspectionExpectations...)
}

func TestDiagnosticLimitTruncatesInspectionDiagnostics(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated premise: truncated (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("invalid truncated premise: truncated (check 2): observed.Truncated = false, want true")
	}
	if len(observed.Diagnostics) != 1 {
		t.Fatalf("invalid truncated premise: truncated (check 3): len(observed.Diagnostics) = %d, want %d", len(observed.Diagnostics), 1)
	}

	proof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}

func TestValidDiagnosticCoordinatesObserveAbsenceOnCleanInspection(t *testing.T) {
	t.Parallel()
	type C struct{}
	run := func(context.Context, *C) error { return nil }
	definition := cli.Definition[C]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	insp := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	i, e := insp.Inspection()
	if e != nil {
		t.Fatal("bad premise: err (check 1): e is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("bad premise: err (check 2): i.Truncated = true, want false")
	}
	if len(i.Diagnostics) != 0 {
		t.Fatalf("bad premise: err (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 0)
	}

	insp.Require(t, clitest.DiagnosticAt(0).On(clitest.Command("absent")).Absent(), clitest.DiagnosticAt(0).On(clitest.RootCommand()).Absent())
}

func TestUnknownFlagInspectionFailsWithDiagnosticAtZero(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--missing"},
	}
	proof := clitest.Inspect(ctx, app, request)
	if _, err := proof.Inspection(); err == nil {
		t.Fatal("expected real unknown-flag failure")
	}
	proof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}

func TestDiagnosticCommandEntrySubjectIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[struct{}]{
				Name: "old",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "2.0.0",
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	entries := schema.Commands[schema.Root].CommandEntries
	if len(entries) != 1 || entries[0] == 0 {
		t.Fatal("invalid command-entry premise")
	}
	id := entries[0]
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"old"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid removed-entry premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedCommand {
			t.Fatalf("invalid removed-entry premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedCommand)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: id,
		}) {
			t.Fatal("invalid removed-entry premise (check 3): ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindCommandEntry,    CommandEntry: id,   }) = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedCommand)
	exact := diagnostic.On(clitest.CommandEntryByID(id))
	foreign := diagnostic.On(clitest.CommandEntryByID(id + 1000))
	proof.Require(t, clitest.FailsWith(exact.Present()), foreign.Absent(), clitest.DiagnosticsExactly(exact))
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

func TestDiagnosticArgumentFormSubjectIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	cause := errors.New("form parser failure")
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			value := root.Values.String(&root.Config.Text)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				parse := func(context.Context, []string) (string, error) { return "", cause }
				format := func(text string) []string { return []string{text} }
				language := cli.TokenLanguage[string]{
					Name:   "text",
					Count:  cli.Count.Exactly(1),
					Parse:  parse,
					Format: format,
				}
				form.Tokens(value, "text", language)
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	forms := schema.Commands[schema.Root].ArgumentForms
	if len(forms) != 1 || forms[0] == 0 {
		t.Fatal("invalid authored argument-form premise")
	}
	id := forms[0]
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"text"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if !errors.Is(err, cause) {
		t.Fatal("expected nontruncated original parser failure, got (check 1): !errors.Is(err, cause) = true, want false")
	}
	if observed.Truncated {
		t.Fatal("expected nontruncated original parser failure, got (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid failed-form premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticInputParserFailure {
			t.Fatalf("invalid failed-form premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticInputParserFailure)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: id,
		}) {
			t.Fatal("invalid failed-form premise (check 3): ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindArgumentForm,    ArgumentForm: id,   }) = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticInputParserFailure)
	exact := diagnostic.On(clitest.ArgumentFormByID(id))
	foreign := diagnostic.On(clitest.ArgumentFormByID(id + 1000))
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(exact.Present()),
		diagnostic.On(clitest.RootCommand().ArgumentFormAt(0)).Present(),
		foreign.Absent(),
		clitest.DiagnosticsExactly(exact),
	}
	proof.Require(t, expectations...)
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

func TestDiagnosticDefaultSubjectIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Gate string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Flags.ValueFor(gate).Long("gate")
			root.Subcommands.Command(cli.Command[configuration]{
				Name: "child",
			}).Default().AvailableWhen(root.When.Resolved(gate))
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	defaults := schema.Commands[schema.Root].CommandDefaults
	if len(defaults) != 1 || defaults[0] == 0 {
		t.Fatal("invalid authored default premise")
	}
	id := defaults[0]
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid blocked-default premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticBlockedCommandDefault {
			t.Fatalf("invalid blocked-default premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticBlockedCommandDefault)
		}
		if ds[0].Default != id {
			t.Fatal("invalid blocked-default premise (check 3): ds[0].Default != id = true, want false")
		}
		if ds[0].Command != schema.Root {
			t.Fatal("invalid blocked-default premise (check 4): ds[0].Command != schema.Root = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticBlockedCommandDefault)
	exact := diagnostic.On(clitest.CommandDefaultByID(id))
	relative := diagnostic.On(clitest.RootCommand().DefaultAt(0))
	foreign := diagnostic.On(clitest.CommandDefaultByID(id + 1000))
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(exact.Present()),
		relative.Present(),
		foreign.Absent(),
		clitest.DiagnosticsExactly(exact),
	}
	proof.Require(t, expectations...)
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

func TestDiagnosticGraphClosesCrossSourceRejection(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			value := root.Values.String(&root.Config.Value)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				parse := func(_ context.Context, tokens []string) (string, error) {
					span := cli.Rejection.Across(0, 0, 1, len(tokens[1]))
					err := cli.Rejection.Message("cross", "invalid pair", span)
					return "", err
				}
				format := func(value string) []string { return []string{value, "second"} }
				arity := cli.Count.Exactly(2)
				language := cli.TokenLanguage[string]{
					Name:   "cross",
					Count:  arity,
					Parse:  parse,
					Format: format,
				}
				form.Tokens(value, "value", language)
			})
		},
	}
	app := clitest.Compile(t, definition)
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:     request.Path,
			Content: []byte("ZZ"),
		}
		return response, nil
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"@first", "@second"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("cross-source input was not rejected")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(report.Diagnostics))
	}
	if report.Diagnostics[0].Rejection == nil {
		t.Fatal("diagnostic lacks a rejection")
	}
	if len(report.Diagnostics[0].Rejection.Spans) != 2 {
		t.Fatalf("got %d rejection spans, want 2", len(report.Diagnostics[0].Rejection.Spans))
	}
	spans := report.Diagnostics[0].Rejection.Spans
	if spans[0].Source == spans[1].Source {
		t.Fatalf("rejection spans share source %v", spans[0].Source)
	}
	if spans[0].Source == (cli.InputSourceID{}) {
		t.Fatal("first rejection span lacks source identity")
	}
	if spans[1].Source == (cli.InputSourceID{}) {
		t.Fatal("second rejection span lacks source identity")
	}
	for _, span := range spans {
		source, ok := report.Sources[span.Source]
		if !ok {
			t.Fatalf("missing report-local source %v", span.Source)
		}
		if source.ID != span.Source {
			t.Fatalf("source ID: got %v, want %v", source.ID, span.Source)
		}
		if span.Start.Offset != 0 {
			t.Fatalf("rejection start offset: got %d, want 0", span.Start.Offset)
		}
		if span.End.Offset != 2 {
			t.Fatalf("rejection end offset: got %d, want 2", span.End.Offset)
		}
	}
	proof := clitest.Diagnostics(err)
	diagnostic := clitest.DiagnosticAt(0)
	rejection := diagnostic.Rejection()
	graphChecks := []clitest.DiagnosticReportExpectation{
		clitest.DiagnosticInputGraphClosed(),
		rejection.Code("cross"),
		rejection.SpansExactly(spans...),
	}
	proof.Require(t, graphChecks...)
}

func TestDiagnosticProviderOutputIdentity(t *testing.T) {
	t.Parallel()
	for _, protected := range []bool{false, true} {
		name := "public"
		if protected {
			name = "protected"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := cli.CommandProviderOutputLocator{
				Index:    1,
				Kind:     cli.CommandEntryAlias,
				Key:      "source-key",
				Location: "source-location",
			}
			if protected {
				want = cli.CommandProviderOutputLocator{
					Kind:     cli.CommandEntryShortcut,
					Redacted: true,
				}
			}
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[struct{}]) error {
						if protected {
							b.Shortcut(cli.CommandPath{"absent"}, cli.CommandShortcut{
								Name: "broken",
								Args: []string{"--help"},
							}, cli.Source.Key("secret-provider-key"), cli.Source.Location("secret-provider-location"), cli.Source.Sensitive())
						} else {
							b.Command(cli.Command[struct{}]{
								Name: "discarded",
							})
							b.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{
								Name: "broken",
							}, cli.Source.Key("source-key"), cli.Source.Location("source-location"))
						}
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch)
			check := func(ds []cli.Diagnostic) {
				t.Helper()
				if len(ds) != 1 {
					t.Fatalf("invalid provider output premise: len(ds) = %d, want %d", len(ds), 1)
				}
				if ds[0].Code != cli.DiagnosticInvalidCommandBatch {
					t.Fatalf("invalid provider output premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticInvalidCommandBatch)
				}
				if ds[0].Provider == 0 {
					t.Fatal("invalid provider output premise: ds[0].Provider == 0 = true, want false")
				}
				if ds[0].ProviderOutput == nil || *ds[0].ProviderOutput != want {
					t.Fatal("invalid provider output premise: ds[0].ProviderOutput == nil || *ds[0].ProviderOutput != want = true, want false")
				}
			}
			ctx := t.Context()
			request := cli.InspectionRequest{
				Args: []string{"missing"},
			}
			inspection := clitest.Inspect(ctx, app, request)
			i, err := inspection.Inspection()
			if err == nil {
				t.Fatal("expected complete rejected provider inspection (check 1): err is nil, want non-nil")
			}
			if i.Truncated {
				t.Fatal("expected complete rejected provider inspection (check 2): i.Truncated = true, want false")
			}

			check(i.Diagnostics)
			inspection.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ProviderOutput(want))
			completionRequest := cli.CompletionRequest{
				Args: []string{""},
				Cursor: cli.CompletionCursor{
					Argument: 0,
				},
			}
			completion := clitest.Complete(ctx, app, completionRequest)
			c, completionErr := completion.Completion()
			if completionErr == nil {
				t.Fatal("expected rejected provider completion with complete diagnostics (check 1): completionErr is nil, want non-nil")
			}
			if c.DiagnosticsTruncated {
				t.Fatal("expected rejected provider completion with complete diagnostics (check 2): c.DiagnosticsTruncated = true, want false")
			}

			check(c.Diagnostics)
			completion.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ProviderOutput(want))
			for _, failure := range []error{err, completionErr} {
				detached := clitest.Diagnostics(failure)
				check(detached.Report().Diagnostics)
				detached.Require(t, diagnostic.ProviderOutput(want))
			}
		})
	}
}

func TestDiagnosticRefinementRetainsIndependentCoordinates(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			reject := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, nil }
			root.Rule.Check("required", reject)
			root.Rule.Check("conflict", reject)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	err := app.Run(ctx, cli.RunRequest{})
	if err == nil {
		t.Fatal("expected two rule violations")
	}
	report := cli.Diagnostics(err)
	if report.Truncated {
		t.Fatal("invalid violation premise (check 1): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 2 {
		t.Fatalf("invalid violation premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 2)
	}
	if report.Diagnostics[0].Code != cli.DiagnosticRuleViolation {
		t.Fatalf("invalid violation premise (check 3): report.Diagnostics[0].Code = %v, want %v", report.Diagnostics[0].Code, cli.DiagnosticRuleViolation)
	}
	if report.Diagnostics[1].Code != cli.DiagnosticRuleViolation {
		t.Fatalf("invalid violation premise (check 4): report.Diagnostics[1].Code = %v, want %v", report.Diagnostics[1].Code, cli.DiagnosticRuleViolation)
	}

	result := clitest.Diagnostics(err)
	retained := result.Report()
	if retained.Truncated != report.Truncated {
		t.Fatal("retained report differs from producer (check 1): retained.Truncated != report.Truncated = true, want false")
	}
	if len(retained.Diagnostics) != len(report.Diagnostics) {
		t.Fatalf("retained report differs from producer (check 2): len(retained.Diagnostics) = %d, want %d", len(retained.Diagnostics), len(report.Diagnostics))
	}
	if retained.Diagnostics[0].Code != report.Diagnostics[0].Code {
		t.Fatal("retained report differs from producer (check 3): retained.Diagnostics[0].Code != report.Diagnostics[0].Code = true, want false")
	}
	if retained.Diagnostics[1].Code != report.Diagnostics[1].Code {
		t.Fatal("retained report differs from producer (check 4): retained.Diagnostics[1].Code != report.Diagnostics[1].Code = true, want false")
	}

	base := clitest.Diagnostic(cli.DiagnosticRuleViolation)
	required := base.Rule("required")
	conflict := base.Rule("conflict")
	result.Require(t, required.Present(), conflict.Present(), clitest.DiagnosticsExactly(required, conflict))
	report.Diagnostics[0].Code = cli.DiagnosticCode("mutated")
	retained.Diagnostics[1].Code = cli.DiagnosticCode("mutated")
	{
		again := result.Report()
		if len(again.Diagnostics) != 2 {
			t.Fatalf("retained report changed after extraction (check 1): len(again.Diagnostics) = %d, want %d", len(again.Diagnostics), 2)
		}
		if again.Diagnostics[0].Code != cli.DiagnosticRuleViolation {
			t.Fatalf("retained report changed after extraction (check 2): again.Diagnostics[0].Code = %v, want %v", again.Diagnostics[0].Code, cli.DiagnosticRuleViolation)
		}
		if again.Diagnostics[1].Code != cli.DiagnosticRuleViolation {
			t.Fatalf("retained report changed after extraction (check 3): again.Diagnostics[1].Code = %v, want %v", again.Diagnostics[1].Code, cli.DiagnosticRuleViolation)
		}
	}

	result.Require(t, required.Present(), conflict.Present(), required.Code(cli.DiagnosticRuleViolation))
}

// A real policy-evaluation failure carries an advisory coordinate rather than
// a rule coordinate. Refinement must preserve the other coordinate tests.
func TestAdvisoryDiagnosticCoordinates(t *testing.T) {
	t.Parallel()
	cause := errors.New("advisory evaluation failed")
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			detect := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, cause }
			root.Advisory.Detect(detect, cli.Advisory{
				Code:     "failed",
				Severity: cli.NoticeSeverityWarning,
				Message:  "failed",
			})
		},
	}
	app := clitest.Compile(t, definition)
	rootID := app.Schema().Root
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	observed, inspectErr := inspection.Inspection()
	err := app.Run(ctx, cli.RunRequest{})
	report := cli.Diagnostics(err)
	if !errors.Is(inspectErr, cause) {
		t.Fatal("invalid advisory failure premise (check 1): !errors.Is(inspectErr, cause) = true, want false")
	}
	if !errors.Is(err, cause) {
		t.Fatal("invalid advisory failure premise (check 2): !errors.Is(err, cause) = true, want false")
	}
	if observed.Truncated {
		t.Fatal("invalid advisory failure premise (check 3): observed.Truncated = true, want false")
	}
	if report.Truncated {
		t.Fatal("invalid advisory failure premise (check 4): report.Truncated = true, want false")
	}
	if rootID == 0 {
		t.Fatal("invalid advisory failure premise (check 5): rootID == 0 = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, report.Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid advisory diagnostic (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticAdvisoryEvaluationFailure {
			t.Fatalf("invalid advisory diagnostic (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticAdvisoryEvaluationFailure)
		}
		if ds[0].AdvisoryCode != "failed" {
			t.Fatal("invalid advisory diagnostic (check 3): ds[0].AdvisoryCode != \"failed\" = true, want false")
		}
		if ds[0].Rule != nil {
			t.Fatal("invalid advisory diagnostic (check 4): ds[0].Rule is non-nil, want nil")
		}
		if ds[0].Command != rootID {
			t.Fatal("invalid advisory diagnostic (check 5): ds[0].Command != rootID = true, want false")
		}
	}
	result := clitest.Diagnostics(err)
	base := clitest.Diagnostic(cli.DiagnosticAdvisoryEvaluationFailure)
	refined := base.Advisory("failed").On(clitest.CommandByID(rootID))
	good := []clitest.OutcomeExpectation{base.Present(), refined.Present(), refined.Code(cli.DiagnosticAdvisoryEvaluationFailure), base.Advisory("other").Absent(), base.Advisory("failed").On(clitest.CommandByID(rootID + 1)).Absent(), refined.Rule("wrong").Absent()}
	failure := clitest.FailsWith(refined.Present())
	for _, e := range good {
		inspection.Require(t, failure, e)
		result.Require(t, e)
	}
}

type inputRejectionConfig struct{ Value string }

func inputRejectionObservation(t *testing.T, sensitive bool) (clitest.DiagnosticsResult, cli.InputSpan) {
	t.Helper()

	parse := func(_ context.Context, tokens []string) (string, error) {
		if tokens[0] == "ok" {
			return tokens[0], nil
		}
		if sensitive {
			span2 := cli.Rejection.At(0, 1, 2)
			expected2 := cli.Rejection.Expected("alpha", "beta")
			protection := cli.Rejection.Sensitive()
			message := cli.Rejection.Message("choice", "sensitive choice", span2, expected2, protection)
			return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
		}
		span3 := cli.Rejection.At(0, 1, 2)
		expected3 := cli.Rejection.Expected("alpha", "beta")
		message := cli.Rejection.Message("choice", "invalid choice", span3, expected3)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	declare := func(root *cli.CommandBuilder[inputRejectionConfig]) {
		value := root.Values.String(&root.Config.Value)
		language := cli.TokenLanguage[string]{
			Name:   "choice",
			Count:  cli.Count.Exactly(1),
			Parse:  parse,
			Format: format,
		}
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[inputRejectionConfig]) {
			form.Tokens(value, "choice", language)
		})
	}
	definition := cli.Definition[inputRejectionConfig]{
		Name:    "tool",
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"bad"},
	}
	ctx := t.Context()
	inspection, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("Inspect() error = nil, want structured rejection")
	}
	if len(inspection.Tokens) != 1 {
		t.Fatalf("Inspection token count = %d, want 1", len(inspection.Tokens))
	}
	origin, ok := inspection.Origins[inspection.Tokens[0].Origin]
	if !ok {
		t.Fatalf("Inspection token origin %v is absent", inspection.Tokens[0].Origin)
	}
	expectedSpan := cli.InputSpan{
		Source: origin.Span.Source,
		Entry:  origin.Span.Entry,
		Start: cli.InputPosition{
			Offset: origin.Span.Start.Offset + 1,
		},
		End: cli.InputPosition{
			Offset: origin.Span.Start.Offset + 2,
		},
	}

	diagnostics := clitest.Diagnostics(err)
	return diagnostics, expectedSpan
}

func TestDiagnosticRejectionRelationPreservesStructuredExactness(t *testing.T) {
	t.Parallel()

	diagnostics, expectedSpan := inputRejectionObservation(t, false)
	locator := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection()
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		locator.Code(cli.InputRejectionCode("choice")),
		locator.ExpectedExactly("alpha", "beta"),
		locator.SpansExactly(expectedSpan),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)

	sensitiveDiagnostics, sensitiveSpan := inputRejectionObservation(t, true)
	diagnosticReportExpectations2 := []clitest.DiagnosticReportExpectation{
		locator.Code(cli.InputRejectionCode("choice")),
		locator.SpansExactly(sensitiveSpan),
	}
	sensitiveDiagnostics.Require(t, diagnosticReportExpectations2...)

	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	ctx := t.Context()
	_, unknownFlagErr := app.Inspect(ctx, request)
	if unknownFlagErr == nil {
		t.Fatal("Inspect() error = nil, want unknown flag")
	}
	proof2 := clitest.Diagnostics(unknownFlagErr)
	diagnosticReportExpectations3 := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).Rejection().DoesNotExist(),
	}
	proof2.Require(t, diagnosticReportExpectations3...)
}

func TestDiagnosticRejectionExpectedExactlySnapshotsCallerSlice(t *testing.T) {
	t.Parallel()

	expected := []string{"alpha", "beta"}
	expectation := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().ExpectedExactly(expected...)
	expected[0] = "mutated"
	diagnostics, _ := inputRejectionObservation(t, false)

	diagnostics.Require(t, expectation)
}

func TestDiagnosticsResultReportDetachesInputRejectionDetail(t *testing.T) {
	t.Parallel()

	diagnostics, expectedSpan := inputRejectionObservation(t, false)
	first := diagnostics.Report()
	if len(first.Diagnostics) != 1 || first.Diagnostics[0].Rejection == nil {
		t.Fatalf("first Report() = %#v", first)
	}
	first.Diagnostics[0].Rejection.Code = "mutated"
	first.Diagnostics[0].Rejection.Expected[0] = "mutated"
	first.Diagnostics[0].Rejection.Spans[0].Start.Offset = 99
	first.Diagnostics[0].Rejection.Expected = append(first.Diagnostics[0].Rejection.Expected, "extra")

	second := diagnostics.Report()
	observed := second.Diagnostics[0].Rejection
	if observed.Code != "choice" {
		t.Fatal("second Report() rejection (check 1): observed.Code != \"choice\" = true, want false")
	}
	if len(observed.Expected) != 2 {
		t.Fatalf("second Report() rejection (check 2): len(observed.Expected) = %d, want %d", len(observed.Expected), 2)
	}
	if observed.Expected[0] != "alpha" {
		t.Fatal("second Report() rejection (check 3): observed.Expected[0] != \"alpha\" = true, want false")
	}
	if observed.Expected[1] != "beta" {
		t.Fatal("second Report() rejection (check 4): observed.Expected[1] != \"beta\" = true, want false")
	}

	if len(observed.Spans) != 1 || observed.Spans[0] != expectedSpan {
		t.Fatalf("second Report() spans = %#v, want %#v", observed.Spans, []cli.InputSpan{expectedSpan})
	}
}

// Structured input rejection is a parser-operated relationship, not text
// parsing by the test frontend. The complete expected-fragment and span
// collections are observable only when the rejection is not sensitive.
func TestDiagnosticRejectionExactnessAndSensitiveRedaction(t *testing.T) {
	t.Parallel()
	plain := diagnosticRejectionApplication(t, false)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	plainInspection := clitest.Inspect(ctx, plain, request)
	plainReport, err := plainInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real rejection diagnostic (check 1): err is nil, want non-nil")
	}
	if len(plainReport.Diagnostics) != 1 {
		t.Fatalf("expected one real rejection diagnostic (check 2): len(plainReport.Diagnostics) = %d, want %d", len(plainReport.Diagnostics), 1)
	}

	plainDiagnostic := plainReport.Diagnostics[0]
	if plainDiagnostic.Rejection == nil {
		t.Fatal("producer did not expose the expected rejection graph (check 1): plainDiagnostic.Rejection is nil, want non-nil")
	}
	if plainDiagnostic.Span == nil {
		t.Fatal("producer did not expose the expected rejection graph (check 2): plainDiagnostic.Span is nil, want non-nil")
	}
	if plainDiagnostic.InputSource == (cli.InputSourceID{}) {
		t.Fatal("producer did not expose the expected rejection graph (check 3): plainDiagnostic.InputSource == (cli.InputSourceID{}) = true, want false")
	}
	if len(plainDiagnostic.Origins) != 1 {
		t.Fatalf("producer did not expose the expected rejection graph (check 4): len(plainDiagnostic.Origins) = %d, want %d", len(plainDiagnostic.Origins), 1)
	}

	rejection := clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection()
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		rejection.Code("dock-code"),
		rejection.ExpectedExactly("A1", "B2"),
		rejection.SpansExactly(plainDiagnostic.Rejection.Spans...),
		clitest.DiagnosticAt(0).Span(*plainDiagnostic.Span),
		clitest.DiagnosticAt(0).InputSource(clitest.InputSourceByID(plainDiagnostic.InputSource)),
		clitest.DiagnosticAt(0).OriginsExactly(clitest.InputOriginByID(plainDiagnostic.Origins[0])),
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)),
	}
	plainInspection.Require(t, inspectionExpectations...)
	plainDiagnostics := clitest.Diagnostics(err)
	plainDiagnostics.Require(t, clitest.DiagnosticInputGraphClosed())

	sensitive := diagnosticRejectionApplication(t, true)
	sensitiveInspectionRequest := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	sensitiveInspection := clitest.Inspect(ctx, sensitive, sensitiveInspectionRequest)
	sensitiveReport, err := sensitiveInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real sensitive rejection (check 1): err is nil, want non-nil")
	}
	if len(sensitiveReport.Diagnostics) != 1 {
		t.Fatalf("expected one real sensitive rejection (check 2): len(sensitiveReport.Diagnostics) = %d, want %d", len(sensitiveReport.Diagnostics), 1)
	}

	sensitiveDiagnostic := sensitiveReport.Diagnostics[0]
	if !sensitiveDiagnostic.Sensitive {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.Sensitive = false, want true")
	}
	if !sensitiveDiagnostic.InputRedacted {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.InputRedacted = false, want true")
	}
	if sensitiveDiagnostic.Rejection == nil || len(sensitiveDiagnostic.Rejection.Expected) != 0 {
		t.Fatal("sensitive rejection did not retain safe structure only: sensitiveDiagnostic.Rejection == nil || len(sensitiveDiagnostic.Rejection.Expected) != 0 = true, want false")
	}

	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Sensitive(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).InputRedacted(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().Code("dock-code"),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().SpansExactly(sensitiveDiagnostic.Rejection.Spans...),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Span(*sensitiveDiagnostic.Span),
	}
	sensitiveInspection.Require(t, inspectionExpectations2...)
}

func diagnosticRejectionApplication(t *testing.T, sensitive bool) cli.Application {
	t.Helper()
	type configuration struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		if sensitive {
			rejectionSpan := cli.Rejection.At(0, 0, 2)
			expectedValues := cli.Rejection.Expected("SECRET-A", "SECRET-B")
			sensitivity := cli.Rejection.Sensitive()
			message := cli.Rejection.Message("dock-code", "SECRET-MESSAGE", rejectionSpan, expectedValues, sensitivity)
			return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
		}
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("A1", "B2")
		message := cli.Rejection.Message("dock-code", "invalid dock code", rejectionSpan, expectedValues)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	language := cli.TokenLanguage[string]{
		Name:   "dock-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, language).Long("code")
		},
	}
	return clitest.Compile(t, definition)
}

func TestDiagnosticAndOriginRelationshipAuthority(t *testing.T) {
	t.Parallel()

	type config struct {
		A, B int
		Text string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.A).Long("a")
			root.Flags.Int(&root.Config.B).Long("b")
			flag := root.Flags.String(&root.Config.Text)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.0.0",
				RemovedIn:    "2.0.0",
			})
			current := flag.Long("new")
			old.ReplacedBy(current)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old=x"},
	}
	complete := clitest.Inspect(ctx, app, request)
	rawComplete, completeErr := complete.Inspection()
	if completeErr == nil {
		t.Fatal("removed flag premise (check 1): completeErr is nil, want non-nil")
	}
	if rawComplete.Truncated {
		t.Fatal("removed flag premise (check 2): rawComplete.Truncated = true, want false")
	}
	if len(rawComplete.Diagnostics) != 1 {
		t.Fatalf("removed flag premise (check 3): len(rawComplete.Diagnostics) = %d, want %d", len(rawComplete.Diagnostics), 1)
	}
	if rawComplete.Diagnostics[0].Code != cli.DiagnosticRemovedFlag {
		t.Fatalf("removed flag premise (check 4): rawComplete.Diagnostics[0].Code = %v, want %v", rawComplete.Diagnostics[0].Code, cli.DiagnosticRemovedFlag)
	}
	if rawComplete.Diagnostics[0].Replacement == nil {
		t.Fatal("removed flag premise (check 5): rawComplete.Diagnostics[0].Replacement is nil, want non-nil")
	}

	report := clitest.Diagnostics(completeErr)
	if len(report.Report().Diagnostics) != 1 {
		t.Fatalf("detached diagnostic")
	}
	truncatedRequest := cli.InspectionRequest{
		Args: []string{"--a", "x", "--b", "y"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("truncated diagnostic premise (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("truncated diagnostic premise (check 2): rawTruncated.Truncated = false, want true")
	}
	if len(rawTruncated.Diagnostics) != 1 {
		t.Fatalf("truncated diagnostic premise (check 3): len(rawTruncated.Diagnostics) = %d, want %d", len(rawTruncated.Diagnostics), 1)
	}

	var candidate cli.ValueCandidateID
	for id, c := range rawTruncated.ValueCandidates {
		if len(c.DiagnosticIndexes) > 0 {
			candidate = id
			break
		}
	}
	if candidate == 0 {
		t.Fatalf("truncated candidate detail")
	}
	readyRequest := cli.InspectionRequest{
		Args: []string{"--new=x"},
	}
	ready := clitest.Inspect(ctx, app, readyRequest)
	rawReady, readyErr := ready.Inspection()
	if readyErr != nil {
		t.Fatal("ready tokens (check 1): readyErr is non-nil, want nil")
	}
	if rawReady.Truncated {
		t.Fatal("ready tokens (check 2): rawReady.Truncated = true, want false")
	}
	if len(rawReady.Tokens) == 0 {
		t.Fatal("ready tokens (check 3): len(rawReady.Tokens) == 0 = true, want false")
	}
}

func TestDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			flag := root.Flags.String(&root.Config.Text)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.0.0",
				RemovedIn:    "2.0.0",
			})
			current := flag.Long("new")
			old.ReplacedBy(current)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var old, current cli.FlagSpellingID
	for id, spelling := range schema.FlagSpellings {
		switch spelling.Spelling.Text {
		case "--old":
			old = id
		case "--new":
			current = id
		}
	}
	if old == 0 || current == 0 || old == current {
		t.Fatal("invalid replacement declaration premise")
	}
	want := cli.DeclarationIdentity{
		Kind:         cli.DeclarationKindFlagSpelling,
		FlagSpelling: current,
	}
	if replacement := schema.FlagSpellings[old].Replacement; replacement == nil || replacement.Target != want {
		t.Fatal("invalid catalog replacement premise")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedFlag)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old=x"},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if i.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): i.Truncated = true, want false")
	}

	check := func(ds []cli.Diagnostic) {
		t.Helper()
		if len(ds) != 1 {
			t.Fatalf("invalid diagnostic replacement premise: len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedFlag {
			t.Fatalf("invalid diagnostic replacement premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedFlag)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: old,
		}) {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindFlagSpelling,    FlagSpelling: old,   }) = true, want false")
		}
		if ds[0].Replacement == nil || ds[0].Replacement.Target != want {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Replacement == nil || ds[0].Replacement.Target != want = true, want false")
		}
	}
	check(i.Diagnostics)
	check(cli.Diagnostics(err).Diagnostics)
	proof.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ReplacedBy(clitest.FlagSpellingByID(current)))
	detached := clitest.Diagnostics(err)
	detached.Require(t, diagnostic.ReplacedBy(clitest.FlagSpellingByID(current)))
}

func TestProtectedDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
				current := d.Value("current", "typed-current")
				old := d.Alias("private-migration-old", current).Release(cli.ReleaseLifecycle{
					DeprecatedIn: "1.0.0",
					RemovedIn:    "2.0.0",
				})
				old.ReplacedBy(current)
			})
			root.Flags.ValueFor(root.Values.Value(&root.Config.Text, domain).Sensitive()).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var old, current cli.ValueDomainEntryID
	for id, entry := range schema.ValueDomainEntries {
		switch entry.Name {
		case "private-migration-old":
			old = id
		case "current":
			current = id
		}
	}
	if old == 0 || current == 0 || old == current {
		t.Fatal("invalid replacement declaration premise")
	}
	want := cli.DeclarationIdentity{
		Kind:             cli.DeclarationKindValueDomainEntry,
		ValueDomainEntry: current,
	}
	if replacement := schema.ValueDomainEntries[old].Replacement; replacement == nil || replacement.Target != want {
		t.Fatal("invalid catalog replacement premise")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedValue)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode=private-migration-old"},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if i.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): i.Truncated = true, want false")
	}

	check := func(ds []cli.Diagnostic) {
		t.Helper()
		if len(ds) != 1 {
			t.Fatalf("invalid diagnostic replacement premise: len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedValue {
			t.Fatalf("invalid diagnostic replacement premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedValue)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: old,
		}) {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Declaration != (cli.DeclarationIdentity{    Kind:             cli.DeclarationKindValueDomainEntry,    ValueDomainEntry: old,   }) = true, want false")
		}
		if ds[0].Replacement == nil || ds[0].Replacement.Target != want {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Replacement == nil || ds[0].Replacement.Target != want = true, want false")
		}
		if !ds[0].Sensitive {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Sensitive = false, want true")
		}
	}
	check(i.Diagnostics)
	check(cli.Diagnostics(err).Diagnostics)
	proof.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ReplacedBy(clitest.ValueDomainEntryByID(current)))
	detached := clitest.Diagnostics(err)
	detached.Require(t, diagnostic.ReplacedBy(clitest.ValueDomainEntryByID(current)))
}

// A response-file decode failure carries a real positioned span whose source is
// the acquired response source. This is the positive producer for
// DiagnosticLocator.SpanPositioned and SpanSource; the spanless negative is
// owned by TestDiagnosticDetailAbsence.
func TestDiagnosticSpanPositionAndSourceFromRealResponseFailure(t *testing.T) {
	t.Parallel()

	const diagnosticCode = cli.DiagnosticInvalidResponseFile
	proof, report := responseFileDecodeFailure(t)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != diagnosticCode {
		t.Fatalf("invalid response-file failure premise: %+v", report.Diagnostics)
	}
	diagnostic := report.Diagnostics[0]
	if diagnostic.Span == nil || diagnostic.Span.Start.Line < 1 {
		t.Fatal("producer did not publish a positioned span: diagnostic.Span == nil || diagnostic.Span.Start.Line < 1 = true, want false")
	}
	if diagnostic.Span.Start.Column < 1 {
		t.Fatal("producer did not publish a positioned span: diagnostic.Span.Start.Column < 1 = true, want false")
	}

	source, ok := report.Sources[diagnostic.Span.Source]
	if !ok || source.Kind != cli.InputKindResponseFile {
		t.Fatalf("producer did not publish the span source: %+v, sources %+v", diagnostic.Span, report.Sources)
	}
	failure := clitest.FailsWith(clitest.Diagnostic(diagnosticCode).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		clitest.Diagnostic(diagnosticCode).SpanPositioned(),
		clitest.Diagnostic(diagnosticCode).SpanSource().Kind(cli.InputKindResponseFile),
		clitest.Diagnostic(diagnosticCode).Span(*diagnostic.Span),
	}
	proof.Require(t, inspectionExpectations...)
}

func responseFileDecodeFailure(t *testing.T) (clitest.InspectionResult, cli.Inspection) {
	t.Helper()

	type configuration struct{}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "span",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		// NUL is rejected by the real response-file decoder, which attaches
		// the acquired source and its decoded position to the failure.
		response := cli.ResponseFile{
			Key:     "broken",
			Content: []byte{0x00},
		}
		return response, nil
	}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args:             []string{"@broken"},
		WorkingDirectory: "/work",
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	report, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid response-file content unexpectedly succeeded")
	}
	return proof, report
}

func TestDiagnosticIndexedSubjectUsesRetainedIdentity(t *testing.T) {
	t.Parallel()
	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			reject := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil }
			root.Rule.Check("first", reject)
			root.Rule.Check("second", reject)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid indexed diagnostic premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid indexed diagnostic premise (check 2): i.Truncated = false, want true")
	}
	if len(i.Diagnostics) != 1 {
		t.Fatalf("invalid indexed diagnostic premise (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
	}

	d := i.Diagnostics[0]
	if d.Code != cli.DiagnosticRuleViolation {
		t.Fatalf("invalid diagnostic identity premise (check 1): d.Code = %v, want %v", d.Code, cli.DiagnosticRuleViolation)
	}
	if d.Command == 0 {
		t.Fatal("invalid diagnostic identity premise (check 2): d.Command == 0 = true, want false")
	}
	if d.Default != 0 {
		t.Fatal("invalid diagnostic identity premise (check 3): d.Default != 0 = true, want false")
	}
	if d.Provider != 0 {
		t.Fatal("invalid diagnostic identity premise (check 4): d.Provider != 0 = true, want false")
	}

	// Nonzero exact coordinates name identities; they do not assert catalog
	// membership. Establish that the foreign coordinates have no detail record.
	const foreign = 999999
	if _, ok := i.Commands[foreign]; ok {
		t.Fatal("foreign command has detail")
	}
	if _, ok := i.CommandDefaults[foreign]; ok {
		t.Fatal("foreign default has detail")
	}
	if _, ok := i.CommandProviders[foreign]; ok {
		t.Fatal("foreign provider has detail")
	}
	at := clitest.DiagnosticAt(0)
	failure := clitest.FailsWith(at.Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		at.On(clitest.CommandByID(d.Command)).Present(),
		at.On(clitest.RootCommand()).Present(),
		at.On(clitest.CommandByID(foreign)).Absent(),
		at.On(clitest.CommandDefaultByID(foreign)).Absent(),
		at.On(clitest.CommandProviderByID(foreign)).Absent(),
	}
	proof.Require(t, inspectionExpectations...)
	proof.Require(t, failure, at.On(clitest.RootCommand().DefaultAt(0)).Absent())
}

// An application-level failure is not a diagnostic on the root command.
// The detached report's empty command path alone cannot establish ownership.
func TestDiagnosticReportRootSubjectRequiresCommandIdentity(t *testing.T) {
	t.Parallel()
	rejected := clitest.CompileFails(t, cli.Definition[struct{}]{})
	r := rejected.Report()
	if r.Truncated {
		t.Fatal("invalid ownerless compile failure premise (check 1): r.Truncated = true, want false")
	}
	if len(r.Diagnostics) != 1 {
		t.Fatalf("invalid ownerless compile failure premise (check 2): len(r.Diagnostics) = %d, want %d", len(r.Diagnostics), 1)
	}
	if r.Diagnostics[0].Code != cli.DiagnosticInvalidDeclaration {
		t.Fatalf("invalid ownerless compile failure premise (check 3): r.Diagnostics[0].Code = %v, want %v", r.Diagnostics[0].Code, cli.DiagnosticInvalidDeclaration)
	}
	if r.Diagnostics[0].Command != 0 {
		t.Fatal("invalid ownerless compile failure premise (check 4): r.Diagnostics[0].Command != 0 = true, want false")
	}
	if len(r.Diagnostics[0].CommandPath) != 0 {
		t.Fatalf("invalid ownerless compile failure premise (check 5): len(r.Diagnostics[0].CommandPath) = %d, want %d", len(r.Diagnostics[0].CommandPath), 0)
	}

	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			check := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, nil }
			root.Rule.Check("reject", check)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	err := app.Run(ctx, cli.RunRequest{})
	if err == nil {
		t.Fatal("invalid successful Run premise")
	}
	report := clitest.Diagnostics(err)
	root := report.Report()
	if root.Truncated {
		t.Fatal("invalid root command failure premise (check 1): root.Truncated = true, want false")
	}
	if len(root.Diagnostics) != 1 {
		t.Fatalf("invalid root command failure premise (check 2): len(root.Diagnostics) = %d, want %d", len(root.Diagnostics), 1)
	}
	if root.Diagnostics[0].Code != cli.DiagnosticRuleViolation {
		t.Fatalf("invalid root command failure premise (check 3): root.Diagnostics[0].Code = %v, want %v", root.Diagnostics[0].Code, cli.DiagnosticRuleViolation)
	}
	if root.Diagnostics[0].Command == 0 {
		t.Fatal("invalid root command failure premise (check 4): root.Diagnostics[0].Command == 0 = true, want false")
	}
	if len(root.Diagnostics[0].CommandPath) != 0 {
		t.Fatalf("invalid root command failure premise (check 5): len(root.Diagnostics[0].CommandPath) = %d, want %d", len(root.Diagnostics[0].CommandPath), 0)
	}

	at := clitest.DiagnosticAt(0)
	expectations := []clitest.DiagnosticReportExpectation{
		at.On(clitest.RootCommand()).Present(),
		at.On(clitest.CommandByID(root.Diagnostics[0].Command)).Present(),
		at.On(clitest.Command("leaf")).Absent(),
	}
	report.Require(t, expectations...)
	rejectedExpectations := []clitest.DiagnosticReportExpectation{
		at.Present(),
		at.On(clitest.RootCommand()).Absent(),
		clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).On(clitest.RootCommand()).Absent(),
	}
	rejected.Require(t, rejectedExpectations...)
}

// A detached report has typed diagnostic subjects, but not the catalog that
// resolves relative declaration coordinates. Intrinsic invalidity is distinct
// from a valid coordinate whose identity is not available in this artifact.
func TestDetachedDiagnosticSubjectCoordinates(t *testing.T) {
	t.Parallel()
	proof := unknownFlagOnChildDiagnostics(t)
	report := proof.Report()
	if report.Truncated {
		t.Fatal("invalid detached diagnostic premise (check 1): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid detached diagnostic premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if report.Diagnostics[0].Command == 0 {
		t.Fatal("invalid detached diagnostic premise (check 3): report.Diagnostics[0].Command == 0 = true, want false")
	}
	if len(report.Diagnostics[0].CommandPath) != 1 {
		t.Fatalf("invalid detached diagnostic premise (check 4): len(report.Diagnostics[0].CommandPath) = %d, want %d", len(report.Diagnostics[0].CommandPath), 1)
	}
	if report.Diagnostics[0].CommandPath[0] != "serve" {
		t.Fatal("invalid detached diagnostic premise (check 5): report.Diagnostics[0].CommandPath[0] != \"serve\" = true, want false")
	}

	root := clitest.RootCommand()
	at := clitest.DiagnosticAt(0)
	expectations := []clitest.DiagnosticReportExpectation{
		at.On(root.Command("serve")).Present(),
		at.On(root).Absent(),
		at.On(clitest.CommandByID(report.Diagnostics[0].Command)).Present(),
	}
	proof.Require(t, expectations...)
}

const reasonSecret = "EXPECTED_PROTECTED_REASON_4175"

func TestDiagnosticReasonSensitivityAndPublicEquality(t *testing.T) {
	t.Parallel()
	for _, sensitive := range []bool{false, true} {
		name := "public"
		if sensitive {
			name = "sensitive"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type C struct{ Code string }
			parse := func(context.Context, []string) (string, error) {
				if sensitive {
					rejectionSpan := cli.Rejection.At(0, 0, 1)
					sensitivity := cli.Rejection.Sensitive()
					message := cli.Rejection.Message("code", "protected actual", rejectionSpan, sensitivity)
					return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
				}
				rejectionSpan := cli.Rejection.At(0, 0, 1)
				message := cli.Rejection.Message("code", "ordinary actual", rejectionSpan)
				return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
			}
			format := func(v string) []string { return []string{v} }
			language := cli.TokenLanguage[string]{
				Name:   "code",
				Count:  cli.Count.Exactly(1),
				Parse:  parse,
				Format: format,
			}
			run := func(context.Context, *C) error { return nil }
			definition := cli.Definition[C]{
				Name:    "tool",
				Declare: func(b *cli.CommandBuilder[C]) { b.Flags.Tokens(b.Values.String(&b.Config.Code), language).Long("code") },
				Run:     run,
			}
			app := clitest.Compile(t, definition)
			ctx := t.Context()
			request := cli.InspectionRequest{
				Args: []string{"--code", "x"},
			}
			res := clitest.Inspect(ctx, app, request)
			i, err := res.Inspection()
			if err == nil {
				t.Fatal("invalid real rejection premise (check 1): err is nil, want non-nil")
			}
			if len(i.Diagnostics) != 1 {
				t.Fatalf("invalid real rejection premise (check 2): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
			}
			if i.Diagnostics[0].Sensitive != sensitive {
				t.Fatal("invalid real rejection premise (check 3): i.Diagnostics[0].Sensitive != sensitive = true, want false")
			}
			if i.Diagnostics[0].InputRedacted != sensitive {
				t.Fatal("invalid real rejection premise (check 4): i.Diagnostics[0].InputRedacted != sensitive = true, want false")
			}
			if i.Diagnostics[0].Reason == reasonSecret {
				t.Fatal("invalid real rejection premise (check 5): i.Diagnostics[0].Reason == reasonSecret = true, want false")
			}

			locator := clitest.DiagnosticAt(0)
			res.Require(t, clitest.FailsWith(locator.Present()))
			if !sensitive {
				res.Require(t, clitest.FailsWith(locator.Reason(i.Diagnostics[0].Reason)))
			}
		})
	}
}

type diagnosticDiscoveryError struct{ next error }

func (*diagnosticDiscoveryError) Error() string       { return "caller cancellation cause" }
func (cause *diagnosticDiscoveryError) Unwrap() error { return cause.next }

func TestTruncatedAndCompleteEmptyDiagnosticDiscovery(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	cause := errors.New("terminal cause")
	for range 4096 {
		cause = &diagnosticDiscoveryError{
			next: cause,
		}
	}
	testCtx := t.Context()
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	_, err := inspection.Inspection()
	if err != cause { //nolint:errorlint,err113 // The sole cancellation cause must retain exact identity.
		t.Fatalf("Inspection did not retain the sole cancellation cause: %T", err)
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	partial, completionErr := completion.Completion()
	if completionErr == nil {
		t.Fatal("expected admitted partial Completion failure (check 1): completionErr is nil, want non-nil")
	}
	if !partial.Partial {
		t.Fatal("expected admitted partial Completion failure (check 2): partial.Partial = false, want true")
	}

	for _, failure := range []error{err, completionErr} {
		report := cli.Diagnostics(failure)
		if !report.Truncated {
			t.Fatal("not an empty truncated discovery (check 1): report.Truncated = false, want true")
		}
		if len(report.Diagnostics) != 0 {
			t.Fatalf("not an empty truncated discovery (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 0)
		}
	}
	// A real structured failure establishes the contrasting proof boundary.
	requestForFixture := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	diagnosticInspection := clitest.Inspect(testCtx, app, requestForFixture)
	diagnosticInspection.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()))

	ordinary, cancelOrdinary := context.WithCancelCause(testCtx)
	testFailure := errors.New("ordinary caller cancellation")
	cancelOrdinary(testFailure)
	result := clitest.Inspect(ordinary, app, cli.InspectionRequest{})
	_, ordinaryErr := result.Inspection()
	report := cli.Diagnostics(ordinaryErr)
	if ordinaryErr == nil {
		t.Fatal("not a complete empty discovery (check 1): err is nil, want non-nil")
	}
	if report.Truncated {
		t.Fatal("not a complete empty discovery (check 2): report.Truncated = true, want false")
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("not a complete empty discovery (check 3): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 0)
	}
}

func TestDiagnosticDiscoveryOriginPresenceAndEmptyReports(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	inspection, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("invalid origin fixture (check 1): err is nil, want non-nil")
	}
	if len(inspection.Origins) == 0 {
		t.Fatal("invalid origin fixture (check 2): len(inspection.Origins) == 0 = true, want false")
	}

	var id cli.InputOriginID
	for origin := range inspection.Origins {
		id = origin
		break
	}
	if id == (cli.InputOriginID{}) {
		t.Fatal("missing origin identity")
	}
	full := clitest.Diagnostics(err)
	if _, found := full.Report().Origins[id]; !found {
		t.Fatal("real error report does not retain origin")
	}
	full.Require(t, clitest.InputOriginByID(id).Present())
	cause := errors.New("terminal cause")
	for range 4096 {
		cause = &diagnosticDiscoveryError{
			next: cause,
		}
	}
	truncated := clitest.Diagnostics(cause)
	failure := errors.New("complete cause")
	complete := clitest.Diagnostics(failure)
	{
		r := truncated.Report()
		if !r.Truncated {
			t.Fatal("invalid truncated report (check 1): r.Truncated = false, want true")
		}
		if len(r.Origins) != 0 {
			t.Fatalf("invalid truncated report (check 2): len(r.Origins) = %d, want %d", len(r.Origins), 0)
		}
	}

	{
		r := complete.Report()
		if r.Truncated {
			t.Fatal("invalid complete report (check 1): r.Truncated = true, want false")
		}
		if len(r.Origins) != 0 {
			t.Fatalf("invalid complete report (check 2): len(r.Origins) = %d, want %d", len(r.Origins), 0)
		}
	}
}

func TestOrdinaryErrorProducesCompleteEmptyDiagnosticReport(t *testing.T) {
	t.Parallel()

	failure := errors.New("ordinary complete failure")
	complete := clitest.Diagnostics(failure)
	observed := complete.Report()
	if observed.Truncated {
		t.Fatal("invalid complete empty report premise (check 1): observed.Truncated = true, want false")
	}
	if len(observed.Diagnostics) != 0 {
		t.Fatalf("invalid complete empty report premise (check 2): len(observed.Diagnostics) = %d, want %d", len(observed.Diagnostics), 0)
	}
	if len(observed.Sources) != 0 {
		t.Fatalf("invalid complete empty report premise (check 3): len(observed.Sources) = %d, want %d", len(observed.Sources), 0)
	}
	if len(observed.Origins) != 0 {
		t.Fatalf("invalid complete empty report premise (check 4): len(observed.Origins) = %d, want %d", len(observed.Origins), 0)
	}
}

// A detached report has no command catalog; its path must be published by CLI.
func TestMaterializationDiagnosticCommandIdentity(t *testing.T) {
	t.Parallel()
	cause := errors.New("child provider failed")
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[struct{}]{
				Name: "leaf",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error { return cause }
					child.Subcommands.CommandsFrom(provideCommands)
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	if len(schema.Commands[schema.Root].Children) != 1 {
		t.Fatal("invalid child premise")
	}
	child := schema.Commands[schema.Root].Children[0]
	if child == 0 || child == schema.Root || !slices.Equal(schema.Commands[child].Path, []string{"leaf"}) || len(schema.Commands[child].CommandProviders) != 1 {
		t.Fatal("invalid command/provider premise")
	}
	provider := schema.Commands[child].CommandProviders[0]
	byPath := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).On(clitest.Command("leaf"))
	byID := clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).On(clitest.CommandByID(child))
	check := func(t *testing.T, owner string, diagnostics []cli.Diagnostic) {
		t.Helper()
		var count int
		for _, d := range diagnostics {
			if d.Code == cli.DiagnosticCommandProviderFailure && d.Command == child {
				count++
				if d.Provider != provider || !slices.Equal(d.CommandPath, []string{"leaf"}) {
					t.Errorf("%s: command provider %d path=%q, want %d/leaf", owner, d.Provider, d.CommandPath, provider)
				}
			}
		}
		if count != 1 {
			t.Fatalf("%s: invalid diagnostic premise count=%d", owner, count)
		}
	}
	for _, mode := range []string{"run", "inspect", "complete"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			var failure error
			switch mode {
			case "run":
				testCtx := t.Context()
				failureRequest := cli.RunRequest{
					Args: []string{"leaf", "missing"},
				}
				failure = app.Run(testCtx, failureRequest)
			case "inspect":
				request := cli.InspectionRequest{
					Args: []string{"leaf", "missing"},
				}
				ctx := t.Context()
				proof := clitest.Inspect(ctx, app, request)
				i, err := proof.Inspection()
				failure = err
				check(t, mode, i.Diagnostics)
				expectations := []clitest.InspectionExpectation{
					clitest.FailsWith(byPath.Present(), byID.Present()),
					byPath.Present(),
					byID.Present(),
				}
				proof.Require(t, expectations...)
			case "complete":
				request := cli.CompletionRequest{
					Args: []string{"leaf", ""},
					Cursor: cli.CompletionCursor{
						Argument: 1,
					},
				}
				ctx := t.Context()
				proof := clitest.Complete(ctx, app, request)
				c, err := proof.Completion()
				failure = err
				check(t, mode, c.Diagnostics)
				proofExpectations := []clitest.CompletionExpectation{
					clitest.FailsWith(byPath.Present(), byID.Present()),
					byPath.Present(),
					byID.Present(),
				}
				proof.Require(t, proofExpectations...)
			}
			if !errors.Is(failure, cause) {
				t.Fatalf("%s: invalid original cause premise: %v", mode, failure)
			}
			check(t, mode+" detached", cli.Diagnostics(failure).Diagnostics)
			detached := clitest.Diagnostics(failure)
			detached.Require(t, byPath.Present(), byID.Present())
		})
	}
}

func TestPlainAndSensitiveRejectionDiagnosticPremises(t *testing.T) {
	t.Parallel()

	t.Run("plain-rejection", func(t *testing.T) {
		t.Parallel()
		app := diagnosticRejectionApplication(t, false)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--code", "ZZ"},
		}
		proof := clitest.Inspect(ctx, app, request)
		inspection, err := proof.Inspection()
		if err == nil {
			t.Fatal("expected one real rejection diagnostic (check 1): err is nil, want non-nil")
		}
		if len(inspection.Diagnostics) != 1 {
			t.Fatalf("expected one real rejection diagnostic (check 2): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
		}
		diagnostic := inspection.Diagnostics[0]
		if diagnostic.Sensitive {
			t.Fatal("fixture must expose a nonsensitive diagnostic with empty public reason (check 1): diagnostic.Sensitive = true, want false")
		}
		if diagnostic.Reason != "" {
			t.Fatal("fixture must expose a nonsensitive diagnostic with empty public reason (check 2): diagnostic.Reason != \"\" = true, want false")
		}
		proof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
	})

	t.Run("mixed-plain-and-sensitive", func(t *testing.T) {
		t.Parallel()
		app := nestedFailureMixedApplication(t)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--plain", "ZZ", "--secret", "YY"},
		}
		proof := clitest.Inspect(ctx, app, request)
		inspection, err := proof.Inspection()
		if err == nil {
			t.Fatal("expected two actual rejection diagnostics (check 1): err is nil, want non-nil")
		}
		if len(inspection.Diagnostics) != 2 {
			t.Fatalf("expected two actual rejection diagnostics (check 2): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 2)
		}

		report := cli.Diagnostics(err)
		if report.Truncated {
			t.Fatal("expected complete retained error discovery (check 1): report.Truncated = true, want false")
		}
		if len(report.Diagnostics) != 2 {
			t.Fatalf("expected complete retained error discovery (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 2)
		}

		plainIndex, secretIndex := -1, -1
		for index, diagnostic := range report.Diagnostics {
			if diagnostic.Sensitive && diagnostic.Rejection != nil {
				secretIndex = index
			} else if !diagnostic.Sensitive && diagnostic.Message == "actual-public-reason" && diagnostic.Reason == "" {
				plainIndex = index
			}
		}
		if plainIndex < 0 {
			t.Fatal("missing authoritative plain reason or protected rejection (check 1): plainIndex < 0 = true, want false")
		}
		if secretIndex < 0 {
			t.Fatal("missing authoritative plain reason or protected rejection (check 2): secretIndex < 0 = true, want false")
		}
		proof.Require(t, clitest.FailsWith(
			clitest.DiagnosticAt(plainIndex).Present(),
			clitest.DiagnosticAt(secretIndex).Present(),
		))
	})
}

func nestedFailureMixedApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Plain, Secret string }
	parse := func(context.Context, []string) (string, error) {
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("A1", "B2")
		message := cli.Rejection.Message("plain-code", "actual-public-reason", rejectionSpan, expectedValues)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	plain := cli.TokenLanguage[string]{
		Name:   "plain-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	secretParse := func(context.Context, []string) (string, error) {
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("SECRET-A", "SECRET-B")
		sensitivity := cli.Rejection.Sensitive()
		message := cli.Rejection.Message("secret-code", "protected actual reason", rejectionSpan, expectedValues, sensitivity)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	secretFormat := func(value string) []string { return []string{value} }
	secret := cli.TokenLanguage[string]{
		Name:   "secret-code",
		Count:  cli.Count.Exactly(1),
		Parse:  secretParse,
		Format: secretFormat,
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			plainValue := root.Values.String(&root.Config.Plain)
			root.Flags.Tokens(plainValue, plain).Long("plain")
			secretValue := root.Values.String(&root.Config.Secret)
			root.Flags.Tokens(secretValue, secret).Long("secret")
		},
	}
	return clitest.Compile(t, definition)
}
