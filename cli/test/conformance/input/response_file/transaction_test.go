package conformance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestExpandResponseArgumentsSharesSiblingSnapshotIdentityTransactionally(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	calls := 0
	access := cli.ResponseFileAccess{
		Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
			calls++
			file := cli.ResponseFile{
				Key:      r.Path,
				Revision: cli.Revision("r1"),
				Content:  []byte(r.Path),
			}
			return file, nil
		},
	}
	one := clitest.InputSourceByKey(cli.InputKindResponseFile, "one")
	two := clitest.InputSourceByKey(cli.InputKindResponseFile, "two")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args:          []string{"@one", "@two"},
		ResponseFiles: access,
	}).Require(
		t,
		clitest.InspectionReady(),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile, one, two),
	)
	if calls != 2 {
		t.Fatalf("loads=%d, want 2", calls)
	}
}

func TestCompleteRejectsLateInvalidResponseFileContributionAtomically(t *testing.T) {
	t.Parallel()
	type config = responseFileConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: func(root *cli.CommandBuilder[config]) { root.Dialect.ResponseFiles(true) },
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args: []string{"@pre"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     4,
		},
		ResponseFiles: cli.ResponseFileAccess{
			Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
				replace := cli.CompletionRange{
					Start: 1,
					End:   3,
				}
				contribution := cli.CompletionContribution{
					Replace: &replace,
					Candidates: []cli.CompletionCandidate{{
						Value:   "prefix",
						GroupID: "group",
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "group",
						Label: "Group",
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageKind(99),
						Text: "invalid",
					}},
					Spacing:   cli.CompletionSpacingNoSpace,
					Truncated: true,
				}
				return contribution, nil
			},
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
			Capabilities: cli.CompletionClientCapabilities{
				Groups:   true,
				Messages: true,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 0,
			Start:    1,
			End:      4,
		}),
		clitest.CompletionSpacing(cli.CompletionSpacingDefault),
		clitest.CompletionObservedItemsExactly(),
		clitest.CompletionObservedGroupsExactly(),
		clitest.CompletionObservedMessagesExactly(),
		clitest.CompletionObservedNativeRequestsExactly(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionNoRefreshOnInput(),
	)
	completion, _ := proof.Completion()
	if !slices.ContainsFunc(completion.Targets, func(target cli.CompletionTarget) bool {
		return target.Kind == cli.CompletionTargetResponseFile
	}) {
		t.Fatalf("Completion.Targets = %#v, want response-file target", completion.Targets)
	}
}

func TestResponseFileRepeatedIncludesValidateEachSnapshot(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	for _, tc := range []struct {
		name      string
		mutate    string
		wantError bool
	}{
		{
			name:      "stable",
			mutate:    "",
			wantError: false,
		}, {
			name:      "content",
			mutate:    "content",
			wantError: true,
		}, {
			name:      "revision",
			mutate:    "revision",
			wantError: true,
		}, {
			name:      "location",
			mutate:    "location",
			wantError: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := []string{}
			loader := cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				calls = append(calls, request.Path)
				if request.Path == "root" {
					return cli.ResponseFile{
						Key:     "root",
						Content: []byte("@same @same"),
					}, nil
				}
				response := cli.ResponseFile{
					Key:      "same",
					Revision: cli.Revision("r1"),
					Location: "logical",
					Content:  []byte("--name ok"),
				}
				if len(calls) == 3 {
					switch tc.mutate {
					case "content":
						response.Content = []byte("--name changed")
					case "revision":
						response.Revision = cli.Revision("r2")
					case "location":
						response.Location = "changed"
					}
				}
				return response, nil
			}}
			inspectionRequest := cli.InspectionRequest{
				Args:          []string{"@root"},
				ResponseFiles: loader,
			}
			result, err := app.Inspect(t.Context(), inspectionRequest)
			if got := strings.Join(calls, ","); got != "root,same,same" {
				t.Fatalf("load callbacks=%s", got)
			}
			if tc.wantError {
				if err == nil {
					t.Fatal("contradictory snapshot accepted")
				}
				found := false
				for _, d := range cli.Diagnostics(err).Diagnostics {
					if d.Code == cli.DiagnosticInvalidResponseFileSource {
						found = true
					}
				}
				if !found {
					t.Fatalf("inconsistent source error=%v", err)
				}
				return
			}
			if err != nil || result.Status != cli.InspectionStatusReady {
				t.Fatalf("stable repeated snapshot: status=%v err=%v", result.Status, err)
			}
		})
	}
}

func TestResponseFileCancellationPreservesSecondLoaderFailure(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	canceled := errors.New("cancel during nested response load")
	failed := errors.New("late loader failure")
	calls := 0
	request := cli.InspectionRequest{Args: []string{"@first"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls++
		if calls == 2 {
			cancel(canceled)
			return cli.ResponseFile{}, failed
		}
		return cli.ResponseFile{
			Key:     r.Path,
			Content: []byte("@second"),
		}, nil
	}}}
	_, err := app.Inspect(ctx, request)
	if calls != 2 || !errors.Is(err, canceled) || !errors.Is(err, failed) {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestResponseFileHostCallbackReceivesUnmodifiedContext(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	ctx := context.WithValue(t.Context(), struct{ label string }{
		label: "host",
	}, "present")
	payload := []byte("--name before")
	calls := 0
	access := cli.ResponseFileAccess{Load: func(received context.Context, _ cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls++
		if received != ctx {
			t.Error("host loader context was replaced")
		}
		return cli.ResponseFile{
			Key:      "file",
			Content:  payload,
			Revision: cli.Revision("r1"),
			// This test owns context and snapshot identity. A public response
			// keeps the snapshotted text observable; sensitive-source token
			// redaction is proved by the following test.
			Sensitive: false,
		}, nil
	}}
	request := cli.InspectionRequest{
		Args:          []string{"@file"},
		ResponseFiles: access,
	}
	result, err := app.Inspect(ctx, request)
	if err != nil || result.Status != cli.InspectionStatusReady || calls != 1 {
		t.Fatalf("inspection=%v calls=%d err=%v", result.Status, calls, err)
	}
	payload[0] = 'X'
	// A subsequent inspect observes the new host content, whereas the previous
	// immutable inspection retains the original accepted token and its origin.
	found := false
	for _, token := range result.Tokens {
		if token.Text == "before" {
			found = true
		}
		if token.Text == "X-name" {
			t.Fatal("accepted inspection adopted later host mutation")
		}
	}
	if !found {
		t.Fatalf("accepted inspection lacks snapshotted value token: %+v", result.Tokens)
	}
}

// A sensitive response source protects every derived public token. The
// snapshot and mutation contract uses a public response in the preceding test.
func TestSensitiveResponseFileRedactsDerivedInspectionTokens(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	request := cli.InspectionRequest{
		Args: []string{"@file"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{
				Key:       "file",
				Content:   []byte("--name private-response-canary"),
				Revision:  cli.Revision("r1"),
				Sensitive: true,
			}, nil
		}},
	}
	result, err := app.Inspect(t.Context(), request)
	if err != nil || result.Status != cli.InspectionStatusReady {
		t.Fatalf("inspection=%v err=%v", result.Status, err)
	}
	redacted := 0
	for _, token := range result.Tokens {
		if strings.Contains(token.Text, "private-response-canary") || strings.Contains(token.Text, "--name") {
			t.Fatalf("sensitive response token disclosed: %+v", token)
		}
		if token.Redacted {
			redacted++
		}
	}
	if redacted == 0 {
		t.Fatalf("sensitive response produced no redacted derived token: %+v", result.Tokens)
	}
}
