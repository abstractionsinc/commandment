package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
