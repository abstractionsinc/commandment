package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
