package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A truncated Inspection retains the token prefix it observed. A property of a
// retained token remains provable.
func TestTruncatedInspectionRetainsObservedTokenPrefix(t *testing.T) {
	t.Parallel()

	truncated := boundedTokenInspection(t, true)
	truncatedReport, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("invalid truncated token premise (check 1): truncatedErr is nil, want non-nil")
	}
	if !truncatedReport.Truncated {
		t.Fatal("invalid truncated token premise (check 2): truncatedReport.Truncated = false, want true")
	}
	if len(truncatedReport.Tokens) < 2 {
		t.Fatal("invalid truncated token premise (check 3): len(truncatedReport.Tokens) < 2 = true, want false")
	}

	if truncatedReport.Tokens[0].Text != "--old" || truncatedReport.Tokens[0].Role != cli.TokenRoleFlag {
		t.Fatalf("invalid retained token premise: %+v", truncatedReport.Tokens[0])
	}
	missing := len(truncatedReport.Tokens)

	complete := boundedTokenInspection(t, false)
	completeReport, completeErr := complete.Inspection()
	if completeErr == nil {
		t.Fatal("invalid complete token premise (check 1): completeErr is nil, want non-nil")
	}
	if completeReport.Truncated {
		t.Fatal("invalid complete token premise (check 2): completeReport.Truncated = true, want false")
	}
	if len(completeReport.Tokens) != missing {
		t.Fatal("invalid complete token premise (check 3): len(completeReport.Tokens) != missing = true, want false")
	}

	prerequisite := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		prerequisite,
		clitest.TokenAt(0).Text("--old"),
		clitest.TokenAt(0).Role(cli.TokenRoleFlag),
	}
	truncated.Require(t, inspectionExpectations...)
	complete.Require(t, prerequisite)
}

func boundedTokenInspection(t *testing.T, truncated bool) clitest.InspectionResult {
	t.Helper()

	type configuration struct {
		A, B bool
		Old  string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Release: cli.Release.SemVer("2.0.0"),
		Run:     run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
			root.Flags.String(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.0.0",
				DeprecatedIn: "2.0.0",
			})
		},
	}
	request := cli.InspectionRequest{
		Args: []string{"--old", "value"},
	}
	if truncated {
		request.Limits = cli.AnalysisLimits{
			Diagnostics: 1,
		}
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	return clitest.Inspect(ctx, app, request)
}
