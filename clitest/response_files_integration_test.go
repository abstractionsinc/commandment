package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseFilesIntegratesWithInspectAndComplete(t *testing.T) {
	t.Parallel()
	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "response-integration",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Requests: &requests,
	}
	responseRequest := cli.ResponseFileRequest{
		Path: "args",
		Base: "/work",
	}
	responseFile := cli.ResponseFile{
		Key:      "args",
		Revision: cli.Revision("r1"),
	}
	files.Loads = map[cli.ResponseFileRequest]cli.ResponseFile{responseRequest: responseFile}
	responseInspectionRequest := cli.InspectionRequest{
		Args:             []string{"@args"},
		WorkingDirectory: "/work",
		ResponseFiles:    files.Access(),
	}
	ctx := t.Context()
	inspectResult := clitest.Inspect(ctx, app, responseInspectionRequest)
	inspection, err := inspectResult.Inspection()
	if err != nil {
		t.Fatal("clitest.Inspect response file = status (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("clitest.Inspect response file = status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	expectedLoadRequests := []cli.ResponseFileRequest{responseRequest}
	if got := requests.Loads(); !slices.Equal(got, expectedLoadRequests) {
		t.Fatalf("load requests = %#v", got)
	}

	request := cli.ResponseFileCompletionRequest{
		Path:   "fi",
		Base:   "/work",
		Cursor: 2,
		Replace: cli.CompletionRange{
			Start: 0,
			End:   2,
		},
		Trigger: cli.CompletionTrigger{
			Kind: cli.CompletionTriggerInvoked,
		},
	}
	replace := cli.CompletionRange{
		Start: 0,
		End:   2,
	}
	contribution := cli.CompletionContribution{
		Replace: &replace,
		Candidates: []cli.CompletionCandidate{{
			Value: "file.txt",
			Kind:  cli.CompletionCandidateFile,
		}},
	}
	files.Completions = map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{request: contribution}
	responseCompletionRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		WorkingDirectory: "/work",
		ResponseFiles:    files.Access(),
	}
	completeResult := clitest.Complete(ctx, app, responseCompletionRequest)
	completion, err := completeResult.Completion()
	if err != nil {
		t.Fatal("clitest.Complete response file (check 1): err is non-nil, want nil")
	}
	if len(completion.Items) != 1 {
		t.Fatalf("clitest.Complete response file (check 2): len(completion.Items) = %d, want %d", len(completion.Items), 1)
	}
	if completion.Items[0].Value != "file.txt" {
		t.Fatal("clitest.Complete response file (check 3): completion.Items[0].Value != \"file.txt\" = true, want false")
	}

	expectedCompletionRequests := []cli.ResponseFileCompletionRequest{request}
	if got := requests.Completions(); !slices.Equal(got, expectedCompletionRequests) {
		t.Fatalf("completion requests = %#v", got)
	}

	missing := clitest.ResponseFiles{}
	missingResponseRequest := cli.InspectionRequest{
		Args:             []string{"@missing"},
		WorkingDirectory: "/work",
		ResponseFiles:    missing.Access(),
	}
	partialResult := clitest.Inspect(ctx, app, missingResponseRequest)
	partial, partialErr := partialResult.Inspection()
	if partialErr == nil {
		t.Fatalf("missing response file unexpectedly succeeded: %#v", partial)
	}
	report := cli.Diagnostics(partialErr)
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticResponseFileLoadFailure {
		t.Fatalf("missing response file diagnostics = %#v err %v", report, partialErr)
	}
}
