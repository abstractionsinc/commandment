package clitest_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Compile-time positive applicability controls for the exact accepted public
// API. These are not runtime type assertions: each declaration fails to build
// if the result, locator, interface, generic constraint or method set changes.
var (
	_ clitest.SchemaExpectation            = clitest.LocalizationExactly(cli.Localization{})
	_ clitest.InspectionExpectation        = clitest.InspectionReady()
	_ clitest.CompletionExpectation        = clitest.CompletionItemAt(0).Present()
	_ clitest.ReferenceExpectation         = clitest.EffectiveLocale("en")
	_ clitest.DiagnosticReportExpectation  = clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()
	_ clitest.DeclarationExpectation       = clitest.RootCommand().Exists()
	_ clitest.StaticDeclarationExpectation = clitest.RootCommand().Exists()
	_ clitest.DeclarationIdentityLocator   = clitest.Command("x").CanonicalEntry()
	_ clitest.CompletionTargetSubject      = clitest.RootCommand()
	_ clitest.HelpCommandGroupEntry        = clitest.Command("x").CanonicalEntry()
	_ clitest.HelpPresentationExpectation  = clitest.HelpCommandGroup("").Exists()
	_ clitest.FailureExpectation           = clitest.FailsWith()
	_ clitest.ConformanceCase              = clitest.SchemaCase{}

	// Notice.On admits exactly these nine closed NoticeSubject locator kinds.
	_ clitest.NoticeSubject = clitest.CommandLocator{}
	_ clitest.NoticeSubject = clitest.CommandEntryLocator{}
	_ clitest.NoticeSubject = clitest.ActionEntryLocator{}
	_ clitest.NoticeSubject = clitest.FlagLocator{}
	_ clitest.NoticeSubject = clitest.FlagSpellingLocator{}
	_ clitest.NoticeSubject = clitest.ArgumentFormLocator{}
	_ clitest.NoticeSubject = clitest.ArgumentTermLocator{}
	_ clitest.NoticeSubject = clitest.EnvironmentInputLocator{}
	_ clitest.NoticeSubject = clitest.ValueDomainEntryLocator{}

	_ interface {
		Loads() []cli.ResponseFileRequest
	} = (*clitest.ResponseFileRequests)(nil)
	_ interface{ Opened() <-chan struct{} } = (*clitest.SignalSourceControl[string])(nil)

	// Generic instantiations pin the accepted constraints.
	_ = clitest.Compile[struct{}]
	_ = clitest.CompileFails[struct{}]
	_ = clitest.SignalSource[string]
	_ = clitest.SignalWatchSource[string]
	_ = clitest.ResolveDeclaration[clitest.CommandEntryLocator]
)

func TestAPIPositiveApplicability(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "api-applicability",
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	schema.Require(t, clitest.RootCommand().Exists())
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection.Require(t, clitest.InspectionReady())
}

var (
	_ func(*clitest.SignalSourceControl[string], context.Context, int) (string, bool, error)                                = (*clitest.SignalSourceControl[string]).Reraises
	_ func(*clitest.SignalWatchSourceControl[string], context.Context, int) (string, bool, error)                           = (*clitest.SignalWatchSourceControl[string]).Reraises
	_ func(*clitest.SignalWatchSourceControl[string], context.Context, int) (clitest.SignalWatchState[string], bool, error) = (*clitest.SignalWatchSourceControl[string]).WatchStates

	_ clitest.CompletionExpectation = clitest.CompletionItem("serve").Declaration(clitest.CommandEntryByID(1))
	_ clitest.CompletionExpectation = clitest.CompletionItem("--help").Declaration(clitest.ActionEntryByID(2))
	_ clitest.CompletionExpectation = clitest.CompletionItem("--verbose").Declaration(clitest.FlagSpellingByID(3))
	_ clitest.CompletionExpectation = clitest.CompletionItem("start").Declaration(clitest.ArgumentTermByID(4))
	_ clitest.CompletionExpectation = clitest.CompletionItem("prod").Declaration(clitest.ValueDomainEntryByID(5))

	_ clitest.ConformanceCase = clitest.InspectionCase{}
	_ clitest.ConformanceCase = (*clitest.InspectionCase)(nil)
	_ clitest.ConformanceCase = clitest.CompletionCase{}
	_ clitest.ConformanceCase = (*clitest.CompletionCase)(nil)
	_ clitest.ConformanceCase = clitest.SchemaCase{}
	_ clitest.ConformanceCase = (*clitest.SchemaCase)(nil)
	_ clitest.ConformanceCase = clitest.ReferenceCase{}
	_ clitest.ConformanceCase = (*clitest.ReferenceCase)(nil)
	_ clitest.ConformanceCase = clitest.LocalizationCase{}
	_ clitest.ConformanceCase = (*clitest.LocalizationCase)(nil)
	_                         = clitest.Conformance{
		clitest.InspectionCase{},
		clitest.CompletionCase{},
		clitest.SchemaCase{},
		clitest.ReferenceCase{},
		clitest.LocalizationCase{},
	}

	_ clitest.DiagnosticSubject       = clitest.FlagByID(cli.FlagID(1))
	_ clitest.ValueProducerLocator    = clitest.ValueByID(cli.ValueID(1)).ProducerAt(0)
	_ clitest.CompletionTargetLocator = clitest.CompletionItemAt(0).TargetAt(0)
	_ clitest.HelpCommandGroupEntry   = clitest.CommandEntryByID(cli.CommandEntryID(1))
	_ clitest.HelpCommandGroupEntry   = clitest.RootCommand().ProviderAt(0)

	_ func(clitest.SchemaResult, testing.TB, ...clitest.SchemaExpectation) = clitest.SchemaResult.Require
	_ func() clitest.InspectionExpectation                                 = clitest.InspectionReady
	_ func(cli.FlagID) clitest.FlagLocator                                 = clitest.FlagByID
	_ func(cli.ValueID) clitest.ValueLocator                               = clitest.ValueByID
	_ func(clitest.ArgumentFormLocator) clitest.InspectionExpectation      = clitest.ArgumentFormLocator.Selected
	_ func(clitest.InvocationActionLocator) clitest.InspectionExpectation  = clitest.InvocationActionLocator.Selected
	_ func(clitest.FactLocator) clitest.ReferenceExpectation               = clitest.FactLocator.Available
)

func TestHelpCommandGroupEntryIsClosedToLegalLocatorFamilies(t *testing.T) {
	t.Parallel()

	var unrelated any = clitest.FlagByID(cli.FlagID(1))
	if _, ok := unrelated.(clitest.HelpCommandGroupEntry); ok {
		t.Fatal("unrelated locator unexpectedly implements HelpCommandGroupEntry")
	}
}

func TestConformancePointerCaseFormsAreAdmittedAtPublicBoundary(t *testing.T) {
	t.Parallel()
	cases := []clitest.ConformanceCase{
		&clitest.InspectionCase{},
		&clitest.CompletionCase{},
		&clitest.SchemaCase{},
		&clitest.ReferenceCase{},
		&clitest.LocalizationCase{},
	}
	_ = clitest.Conformance(cases)
}

type consumerInspectionMatcher struct{}

//nolint:unused // Deliberately mirrors the closed package-private method spelling from an external package.
func (consumerInspectionMatcher) inspectionExpectation() {}

func TestConsumerCannotImplementClosedExpectationInterface(t *testing.T) {
	t.Parallel()
	var candidate any = consumerInspectionMatcher{}
	if _, ok := candidate.(clitest.InspectionExpectation); ok {
		t.Fatal("consumer-defined matcher unexpectedly implements closed InspectionExpectation")
	}
}

func TestClosedExpectationFamiliesPreserveOperationApplicability(t *testing.T) {
	t.Parallel()
	var inspectionOnly any = clitest.InspectionReady()
	if _, ok := inspectionOnly.(clitest.CompletionExpectation); ok {
		t.Fatal("InspectionReady unexpectedly applies to Completion")
	}

	var selection any = clitest.RootCommand().Selected()
	if _, ok := selection.(clitest.InspectionExpectation); !ok {
		t.Fatal("selection expectation lost Inspection applicability")
	}
	if _, ok := selection.(clitest.CompletionExpectation); !ok {
		t.Fatal("selection expectation lost Completion applicability")
	}
}

// TestValueExpectationAxesPreserveOperationApplicability keeps static declaration truth disjoint from Inspection observation and effective truth.
func TestValueExpectationAxesPreserveOperationApplicability(t *testing.T) {
	t.Parallel()
	staticCases := []struct {
		name        string
		expectation any
	}{
		{
			name:        "Exists",
			expectation: clitest.ValueByID(1).Exists(),
		},
		{
			name:        "DoesNotExist",
			expectation: clitest.ValueByID(1).DoesNotExist(),
		},
		{
			name:        "DeclaredSensitive",
			expectation: clitest.ValueByID(1).DeclaredSensitive(),
		},
	}
	for _, test := range staticCases {
		name := test.name
		expectation := test.expectation
		if _, ok := expectation.(clitest.StaticDeclarationExpectation); !ok {
			t.Fatalf("%s no longer implements StaticDeclarationExpectation", name)
		}
		if _, ok := expectation.(clitest.InspectionExpectation); ok {
			t.Fatalf("%s unexpectedly implements InspectionExpectation", name)
		}
	}

	inspectionCases := []struct {
		name        string
		expectation any
	}{
		{
			name:        "Observed",
			expectation: clitest.ValueByID(1).Observed(),
		},
		{
			name:        "NotObserved",
			expectation: clitest.ValueByID(1).NotObserved(),
		},
		{
			name:        "Sensitive",
			expectation: clitest.ValueByID(1).Sensitive(),
		},
	}
	for _, test := range inspectionCases {
		name := test.name
		expectation := test.expectation
		if _, ok := expectation.(clitest.InspectionExpectation); !ok {
			t.Fatalf("%s no longer implements InspectionExpectation", name)
		}
		if _, ok := expectation.(clitest.StaticDeclarationExpectation); ok {
			t.Fatalf("%s unexpectedly implements StaticDeclarationExpectation", name)
		}
	}
}

// TestTokenAtPublicCoordinate preserves TokenAt as the positive public spelling for an authoritative token-order coordinate.
func TestTokenAtPublicCoordinate(t *testing.T) {
	t.Parallel()
	var expectation any = clitest.TokenAt(0).Role(cli.TokenRoleCommand)
	if _, ok := expectation.(clitest.InspectionExpectation); !ok {
		t.Fatal("TokenAt coordinate did not produce an InspectionExpectation")
	}
}

// The testdata/api_contract fixtures encode the closed public API boundary.
// They must remain failing compiles; a change that opens a closed marker,
// generic constraint, pointer method set or applicability split must fail this
// durable gate rather than pass silently. The oracle binds the exact fixture
// path and compiler reason on one diagnostic row; a matching reason from an
// unrelated error in the same invocation is not acceptance.
func TestAPIContractNegativeFixtures(t *testing.T) {
	t.Parallel()
	working, err := os.Getwd()
	if err != nil {
		t.Fatalf("locate clitest working directory: %v", err)
	}
	moduleRoot := filepath.Dir(working)
	for _, fixture := range []struct {
		name   string
		reason string
	}{
		{
			name:   "closed_marker",
			reason: "does not implement clitest.SchemaExpectation",
		},
		{
			name:   "generic_constraint",
			reason: "does not satisfy comparable",
		},
		{
			name:   "generic_constraint_locator",
			reason: "does not satisfy clitest.DeclarationIdentityLocator",
		},
		{
			name:   "pointer_method_set",
			reason: "does not implement",
		},
		{
			name:   "prohibited_assignment",
			reason: "does not implement clitest.InspectionExpectation",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			output, exit := buildAPIContractFixture(t, moduleRoot, fixture.name)
			if exit != 1 {
				t.Fatalf("API contract fixture %q exited %d, want 1:\n%s", fixture.name, exit, output)
			}
			if !compilerDiagnosticBinds(output, "clitest/testdata/api_contract/"+fixture.name+"/", fixture.reason) {
				t.Fatalf("API contract fixture %q failed without fixture-bound %q:\n%s", fixture.name, fixture.reason, output)
			}
			if strings.Contains(output, fixture.name+"/../") {
				t.Fatalf("API contract fixture %q matched an unrelated neighboring path:\n%s", fixture.name, output)
			}
		})
	}
}

// TestAPIContractPositiveControl is the compile control for the gate above. The
// same toolchain, module and package graph must accept the lawful forms so the
// negative fixtures prove a deliberate contract rather than a broken build.
func TestAPIContractPositiveControl(t *testing.T) {
	t.Parallel()
	working, err := os.Getwd()
	if err != nil {
		t.Fatalf("locate clitest working directory: %v", err)
	}
	moduleRoot := filepath.Dir(working)
	output, exit := buildAPIContractFixture(t, moduleRoot, "positive_control")
	if exit != 0 {
		t.Fatalf("API contract positive control exited %d, want 0:\n%s", exit, output)
	}
}

func buildAPIContractFixture(t *testing.T, moduleRoot, name string) (string, int) {
	t.Helper()
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 120*time.Second)
	defer cancel()
	tempDir := t.TempDir()
	outputPath := filepath.Join(tempDir, "fixture")
	//nolint:gosec // The test intentionally invokes the local Go toolchain to prove a fixture compile outcome.
	command := exec.CommandContext(ctx, "go", "build", "-o", outputPath, "./clitest/testdata/api_contract/"+name)
	command.Dir = moduleRoot
	environment := os.Environ()
	command.Env = append(environment, "GOPROXY=off", "GOWORK=off") //nolint:gocritic // os.Environ is staged before the command receives its appended environment.
	output, buildErr := command.CombinedOutput()
	if ctx.Err() != nil {
		contextErr := ctx.Err()
		t.Fatalf("API contract fixture %q exceeded the compiler watchdog: %v\n%s", name, contextErr, output)
	}
	if buildErr == nil {
		return string(output), 0
	}
	exited, ok := errors.AsType[*exec.ExitError](buildErr)
	if !ok {
		t.Fatalf("API contract fixture %q did not complete through the compiler: %v\n%s", name, buildErr, output)
	}
	exitCode := exited.ExitCode()
	return string(output), exitCode
}

// compilerDiagnosticBinds requires one output row to name both the fixture
// whose source is being diagnosed and the intended compiler relationship.
// Independent matching across unrelated rows does not satisfy the gate.
func compilerDiagnosticBinds(output, fixturePath, reason string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(line, fixturePath) && strings.Contains(line, reason) {
			return true
		}
	}
	return false
}
