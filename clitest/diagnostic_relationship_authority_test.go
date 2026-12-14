package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticAndOriginRelationshipAuthority(t *testing.T) {
	t.Parallel()

	type config struct {
		A, B int
		Text string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.A).Long("a")
			root.Flags.Int(&root.Config.B).Long("b")
			flag := root.Flags.String(&root.Config.Text)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.0.0",
				RemovedIn:    "2.0.0",
			})
			current := flag.Long("new")
			old.ReplacedBy(current)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old=x"},
	}
	complete := clitest.Inspect(ctx, app, request)
	rawComplete, completeErr := complete.Inspection()
	if completeErr == nil {
		t.Fatal("removed flag premise (check 1): completeErr is nil, want non-nil")
	}
	if rawComplete.Truncated {
		t.Fatal("removed flag premise (check 2): rawComplete.Truncated = true, want false")
	}
	if len(rawComplete.Diagnostics) != 1 {
		t.Fatalf("removed flag premise (check 3): len(rawComplete.Diagnostics) = %d, want %d", len(rawComplete.Diagnostics), 1)
	}
	if rawComplete.Diagnostics[0].Code != cli.DiagnosticRemovedFlag {
		t.Fatalf("removed flag premise (check 4): rawComplete.Diagnostics[0].Code = %v, want %v", rawComplete.Diagnostics[0].Code, cli.DiagnosticRemovedFlag)
	}
	if rawComplete.Diagnostics[0].Replacement == nil {
		t.Fatal("removed flag premise (check 5): rawComplete.Diagnostics[0].Replacement is nil, want non-nil")
	}

	report := clitest.Diagnostics(completeErr)
	if len(report.Report().Diagnostics) != 1 {
		t.Fatalf("detached diagnostic")
	}
	truncatedRequest := cli.InspectionRequest{
		Args: []string{"--a", "x", "--b", "y"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("truncated diagnostic premise (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("truncated diagnostic premise (check 2): rawTruncated.Truncated = false, want true")
	}
	if len(rawTruncated.Diagnostics) != 1 {
		t.Fatalf("truncated diagnostic premise (check 3): len(rawTruncated.Diagnostics) = %d, want %d", len(rawTruncated.Diagnostics), 1)
	}

	var candidate cli.ValueCandidateID
	for id, c := range rawTruncated.ValueCandidates {
		if len(c.DiagnosticIndexes) > 0 {
			candidate = id
			break
		}
	}
	if candidate == 0 {
		t.Fatalf("truncated candidate detail")
	}
	readyRequest := cli.InspectionRequest{
		Args: []string{"--new=x"},
	}
	ready := clitest.Inspect(ctx, app, readyRequest)
	rawReady, readyErr := ready.Inspection()
	if readyErr != nil {
		t.Fatal("ready tokens (check 1): readyErr is non-nil, want nil")
	}
	if rawReady.Truncated {
		t.Fatal("ready tokens (check 2): rawReady.Truncated = true, want false")
	}
	if len(rawReady.Tokens) == 0 {
		t.Fatal("ready tokens (check 3): len(rawReady.Tokens) == 0 = true, want false")
	}
}
