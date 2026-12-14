package clitest_test

import (
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// The environment producer publishes its exact declaration, source, origin,
// tier, and rejected-candidate disposition. Rule failures publish stable Rule
// identity and operand literals without a second rule implementation.
func TestDiagnosticEnvironmentAndRuleFacts(t *testing.T) {
	t.Parallel()
	environmentApp := diagnosticEnvironmentApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Env: cli.Env{{
			Name:  "TOOL_NUMBER",
			Value: "not-an-int",
		}},
	}
	environmentInspection := clitest.Inspect(ctx, environmentApp, request)
	environmentReport, err := environmentInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real environment-value diagnostic (check 1): err is nil, want non-nil")
	}
	if len(environmentReport.Diagnostics) != 1 {
		t.Fatalf("expected one real environment-value diagnostic (check 2): len(environmentReport.Diagnostics) = %d, want %d", len(environmentReport.Diagnostics), 1)
	}

	environmentDiagnostic := environmentReport.Diagnostics[0]
	environmentID := environmentDiagnostic.Declaration.EnvironmentInput
	if environmentID == 0 {
		t.Fatal("producer did not expose an environment declaration/source/origin (check 1): environmentID == 0 = true, want false")
	}
	if environmentDiagnostic.InputSource == (cli.InputSourceID{}) {
		t.Fatal("producer did not expose an environment declaration/source/origin (check 2): environmentDiagnostic.InputSource == (cli.InputSourceID{}) = true, want false")
	}
	if len(environmentDiagnostic.Origins) != 1 {
		t.Fatalf("producer did not expose an environment declaration/source/origin (check 3): len(environmentDiagnostic.Origins) = %d, want %d", len(environmentDiagnostic.Origins), 1)
	}

	environmentSubject := clitest.EnvironmentInputByID(environmentID)
	environmentSource := clitest.InputSourceByID(environmentDiagnostic.InputSource)
	environmentOrigin := clitest.InputOriginByID(environmentDiagnostic.Origins[0])
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).On(environmentSubject).Present()),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).ProducerKind(cli.ValueProducerKindEnvironment),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Tier(cli.ResolutionTierEnvironment),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Disposition(cli.ValueCandidateDispositionRejected),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).InputSource(clitest.InputSource(cli.InputKindEnvironment)),
		environmentSource.Kind(cli.InputKindEnvironment),
		environmentOrigin.Present(),
		environmentOrigin.Source().Kind(cli.InputKindEnvironment),
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue).On(environmentSubject)),
	}
	environmentInspection.Require(t, inspectionExpectations...)
	ruleApp := diagnosticRuleApplication(t)
	ruleInspectionRequest := cli.InspectionRequest{
		Args: []string{"--path", "risky"},
	}
	ruleInspection := clitest.Inspect(ctx, ruleApp, ruleInspectionRequest)
	ruleReport, err := ruleInspection.Inspection()
	if err == nil {
		t.Fatal("expected one real rule diagnostic (check 1): err is nil, want non-nil")
	}
	if len(ruleReport.Diagnostics) != 1 {
		t.Fatalf("expected one real rule diagnostic (check 2): len(ruleReport.Diagnostics) = %d, want %d", len(ruleReport.Diagnostics), 1)
	}

	ruleDiagnostic := ruleReport.Diagnostics[0]
	if ruleDiagnostic.Rule == nil || len(ruleDiagnostic.Rule.Operands) != 1 {
		t.Fatal("producer did not expose rule operands and literal: ruleDiagnostic.Rule == nil || len(ruleDiagnostic.Rule.Operands) != 1 = true, want false")
	}
	if ruleDiagnostic.Rule.Operands[0].Literal == nil {
		t.Fatal("producer did not expose rule operands and literal: ruleDiagnostic.Rule.Operands[0].Literal is nil, want non-nil")
	}

	literal := *ruleDiagnostic.Rule.Operands[0].Literal
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRuleViolation).Present()),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).RuleIdentityPresent(),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).RuleKind(cli.RuleEqual),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).Violation(cli.ViolationInvalid),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).RuleOperandCount(1),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).RuleOperandAt(0).Literal().Type(literal.Type),
		clitest.Diagnostic(cli.DiagnosticRuleViolation).RuleOperandAt(0).Literal().Text("safe"),
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticRuleViolation)),
	}
	ruleInspection.Require(t, inspectionExpectations2...)
}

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

func diagnosticEnvironmentApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Number int }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			number := root.Values.Int(&root.Config.Number)
			root.Values.Environment(number, "TOOL_NUMBER")
		},
	}
	return clitest.Compile(t, definition)
}

func diagnosticRuleApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Path string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			path := root.Values.String(&root.Config.Path)
			root.Flags.ValueFor(path).Long("path")
			root.Rule.Equal(path, "safe")
		},
	}
	return clitest.Compile(t, definition)
}
