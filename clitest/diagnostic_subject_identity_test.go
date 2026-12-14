package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
