package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompileReturnsRealApplicationAndRunsDeclarationOnce(t *testing.T) {
	t.Parallel()
	var calls int
	definition := cli.Definition[struct{}]{
		Name: "compile-success",
		Declare: func(_ *cli.CommandBuilder[struct{}]) {
			calls++
		},
	}
	app := clitest.Compile(t, definition)
	if calls != 1 {
		t.Fatalf("declaration calls = %d, want 1", calls)
	}
	schema := clitest.Schema(app)
	schema.Require(t, clitest.RootCommand().Exists())
}

func TestCompileFailsReturnsDiagnosticsResultAndRunsDeclarationOnce(t *testing.T) {
	t.Parallel()
	var calls int
	definition := cli.Definition[struct{}]{
		Name: "compile-rejection",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			calls++
			root.Arguments.Form(nil)
		},
	}
	proof := clitest.CompileFails(t, definition)
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present(),
	}
	proof.Require(t, diagnosticReportExpectations...)
	if calls != 1 {
		t.Fatalf("declaration calls = %d, want 1", calls)
	}
}
