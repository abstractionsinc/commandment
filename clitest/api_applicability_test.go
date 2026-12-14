package clitest_test

import (
	"context"
	"testing"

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
