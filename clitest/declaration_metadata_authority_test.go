package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestOriginOnValueAdvisoryAndNoticeSuppression(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "origin-coverage",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Advisory.Always(cli.Advisory{
				Code:     "advice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "advice",
			}).Subject(mode)
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{
				AdvisoryCode: "advice",
			})
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--mode").Value()
	advisory := clitest.RootCommand().Advisory("advice")
	suppression := clitest.RootCommand().NoticeSuppressionAt(0)
	origin := cli.DeclarationOriginApplication

	schema := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		value.Origin(origin),
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	schema.Require(t, schemaExpectations...)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		value.Origin(origin),
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "fast"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		advisory.Origin(origin),
		suppression.Origin(origin),
	}
	inspection.Require(t, inspectionExpectations...)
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
