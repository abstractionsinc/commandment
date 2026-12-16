package clitest_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestTruncatedJoinedDiagnosticsReportRetainsUnknownFlag(t *testing.T) {
	t.Parallel()
	app := failureBasicApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	_, err := inspection.Inspection()
	if err == nil {
		t.Fatal("expected real unknown-flag failure")
	}
	chain := errors.New("terminal cause")
	for range 4096 {
		chain = &diagnosticDiscoveryError{
			next: chain,
		}
	}
	joinedFailure := errors.Join(err, chain)
	proof := clitest.Diagnostics(joinedFailure)
	report := proof.Report()
	if !report.Truncated {
		t.Fatal("invalid truncated diagnostic premise (check 1): report.Truncated = false, want true")
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("invalid truncated diagnostic premise (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
	}
	if report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag {
		t.Fatalf("invalid truncated diagnostic premise (check 3): report.Diagnostics[0].Code = %v, want %v", report.Diagnostics[0].Code, cli.DiagnosticUnknownFlag)
	}
}

func failureBasicApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
	}
	return clitest.Compile(t, definition)
}

func TestEmptyRequireAndClosedExpectationContract(t *testing.T) {
	t.Parallel()
	assertClosedExpectationFailureContract(t)

	app := failureBasicApplication(t)
	schema := clitest.Schema(app)
	schema.Require(t)
	rootSchema := clitest.Schema(app)
	rootSchema.Require(t, clitest.RootCommand().Exists())
}

func assertClosedExpectationFailureContract(t *testing.T) {
	t.Helper()
	interfaces := []reflect.Type{
		reflect.TypeFor[clitest.SchemaExpectation](),
		reflect.TypeFor[clitest.InspectionExpectation](),
		reflect.TypeFor[clitest.CompletionExpectation](),
		reflect.TypeFor[clitest.ReferenceExpectation](),
		reflect.TypeFor[clitest.DiagnosticReportExpectation](),
	}
	for _, interfaceType := range interfaces {
		var closed bool
		for method := range interfaceType.Methods() {
			if method.PkgPath != "" {
				closed = true
				break
			}
		}
		if !closed {
			t.Fatalf("%s exposes only exported methods, so an external implementation could be constructed", interfaceType)
		}
	}
}

type failureApplicationError struct {
	detail string
}

func (err *failureApplicationError) Error() string { return err.detail }

func TestInspectionRetainsApplicationErrorIdentity(t *testing.T) {
	t.Parallel()
	applicationFailure := &failureApplicationError{
		detail: "application-owned provider failure",
	}
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error {
				return applicationFailure
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	_, retained := proof.Inspection()
	if !errors.Is(retained, applicationFailure) {
		t.Fatalf("application error identity was rewritten: %v", retained)
	}
	typed, ok := errors.AsType[*failureApplicationError](retained)
	if !ok || typed != applicationFailure {
		t.Fatal("application error type identity was rewritten")
	}
}
