package clitest_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseFilesZeroValueIsValidAndMissingRoutesFailDeterministically(t *testing.T) {
	t.Parallel()
	var files clitest.ResponseFiles
	request := cli.ResponseFileRequest{
		Path: "missing",
	}
	access := files.Access()
	ctx := t.Context()
	if _, err := access.Load(ctx, request); err == nil || !strings.Contains(err.Error(), "no configured route") {
		t.Fatalf("Load() error = %v, want missing route failure", err)
	}
}

func TestResponseFilesMatchesExactLoadRoutesAndSnapshotsAtAccess(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileRequest{
		Path: "./args.txt",
		Base: "/workspace",
	}
	response := cli.ResponseFile{
		Key:         "logical-key",
		Revision:    cli.Revision("r1"),
		Location:    "/workspace/args.txt",
		IncludeBase: "/workspace",
		Content:     []byte("--flag value"),
		Sensitive:   true,
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads:    map[cli.ResponseFileRequest]cli.ResponseFile{request: response},
		Requests: &requests,
	}
	access := files.Access()

	response.Content[0] = 'X'
	files.Loads[request] = cli.ResponseFile{
		Content: []byte("changed"),
	}

	ctx := t.Context()
	got, err := access.Load(ctx, request)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if string(got.Content) != "--flag value" {
		t.Fatal("Load() (check 1): string(got.Content) != the exact authored sensitive file content = true, want false")
	}
	if got.Key != "logical-key" {
		t.Fatal("Load() (check 2): got.Key != the authored logical file key = true, want false")
	}
	if !got.Sensitive {
		t.Fatal("Load() (check 3): got.Sensitive = false, want true")
	}

	got.Content[0] = 'Y'
	again, err := access.Load(ctx, request)
	if err != nil {
		t.Fatalf("second Load() error = %v", err)
	}
	if string(again.Content) != "--flag value" {
		t.Fatalf("mutating returned response changed snapshot: %q", again.Content)
	}

	wantRequests := []cli.ResponseFileRequest{request, request}
	observed := requests.Loads()
	if !slices.Equal(observed, wantRequests) {
		t.Fatalf("Loads() = %#v, want %#v", observed, wantRequests)
	}
	observed[0].Path = "mutated"
	if got := requests.Loads()[0].Path; got != request.Path {
		t.Fatalf("mutating Loads result changed recorder: %q", got)
	}
}

func TestResponseFilesDoesNotNormalizeOrInventLoadRoutes(t *testing.T) {
	t.Parallel()
	registered := cli.ResponseFileRequest{
		Path: "./args.txt",
		Base: "/workspace",
	}
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{registered: {
			Content: []byte("ok"),
		}},
	}
	lookup := cli.ResponseFileRequest{
		Path: "args.txt",
		Base: "/workspace",
	}
	access := files.Access()
	ctx := t.Context()
	if _, err := access.Load(ctx, lookup); err == nil || !strings.Contains(err.Error(), "no configured route") {
		t.Fatalf("non-exact Load() error = %v, want missing route failure", err)
	}
}

func TestResponseFilesPreservesConfiguredFailures(t *testing.T) {
	t.Parallel()
	loadRequest := cli.ResponseFileRequest{
		Path: "broken.txt",
	}
	completionRequest := cli.ResponseFileCompletionRequest{
		Path: "broken",
	}
	loadErr := errors.New("load failed")
	completionErr := errors.New("completion failed")
	files := clitest.ResponseFiles{
		LoadErrors:       map[cli.ResponseFileRequest]error{loadRequest: loadErr},
		CompletionErrors: map[cli.ResponseFileCompletionRequest]error{completionRequest: completionErr},
	}
	access := files.Access()
	ctx := t.Context()
	if _, err := access.Load(ctx, loadRequest); err != loadErr { //nolint:errorlint,err113 // The configured error must retain exact identity.
		t.Fatalf("Load() error = %v, want %v", err, loadErr)
	}
	if _, err := access.Complete(ctx, completionRequest); err != completionErr { //nolint:errorlint,err113 // The configured error must retain exact identity.
		t.Fatalf("Complete() error = %v, want %v", err, completionErr)
	}
}

func TestResponseFilesRejectsInvalidDeclarationsAtAccess(t *testing.T) {
	t.Parallel()
	loadRequest := cli.ResponseFileRequest{
		Path: "load",
	}
	completionRequest := cli.ResponseFileCompletionRequest{
		Path: "complete",
	}
	loadFailure := errors.New("failure")
	completionFailure := errors.New("failure")
	tests := []struct {
		name  string
		files clitest.ResponseFiles
		want  string
	}{
		{
			name: "load conflict",
			files: clitest.ResponseFiles{
				Loads:      map[cli.ResponseFileRequest]cli.ResponseFile{loadRequest: {}},
				LoadErrors: map[cli.ResponseFileRequest]error{loadRequest: loadFailure},
			},
			want: "response-file request has both a response and an error",
		},
		{
			name: "nil load error",
			files: clitest.ResponseFiles{
				LoadErrors: map[cli.ResponseFileRequest]error{loadRequest: nil},
			},
			want: "response-file failure is nil",
		},
		{
			name: "completion conflict",
			files: clitest.ResponseFiles{
				Completions:      map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{completionRequest: {}},
				CompletionErrors: map[cli.ResponseFileCompletionRequest]error{completionRequest: completionFailure},
			},
			want: "response-file completion request has both a contribution and an error",
		},
		{
			name: "nil completion error",
			files: clitest.ResponseFiles{
				CompletionErrors: map[cli.ResponseFileCompletionRequest]error{completionRequest: nil},
			},
			want: "response-file completion failure is nil",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				got := recover()
				err, ok := got.(error)
				if !ok || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("Access() panic = %v, want %v", got, test.want)
				}
			}()
			_ = test.files.Access()
		})
	}
}

func TestResponseFilesSnapshotsCompletionContributionDeeply(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileCompletionRequest{
		Path:   "ar",
		Base:   "/workspace",
		Cursor: 2,
	}
	replace := &cli.CompletionRange{
		Start: 0,
		End:   2,
	}
	native := &cli.CompletionNativeIntent{
		Kind: cli.CompletionNativeFiles,
		Mode: cli.CompletionNativeAlways,
	}
	contribution := cli.CompletionContribution{
		Replace: replace,
		Candidates: []cli.CompletionCandidate{{
			Value:            "args.txt",
			Replacement:      []string{"args.txt"},
			SearchTerms:      []string{"args", "txt"},
			CommitCharacters: []rune{'/'},
		}},
		Groups: []cli.CompletionGroup{{
			ID:    "files",
			Label: "Files",
		}},
		Messages: []cli.CompletionMessage{{
			Kind: cli.CompletionMessageInformation,
			Text: "message",
		}},
		Native: native,
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Completions: map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{request: contribution},
		Requests:    &requests,
	}
	access := files.Access()

	replace.Start = 99
	native.Kind = cli.CompletionNativeHosts
	contribution.Candidates[0].Replacement[0] = "mutated"
	contribution.Groups[0].Label = "Mutated"

	ctx := t.Context()
	got, err := access.Complete(ctx, request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if got.Replace == nil || got.Replace.Start != 0 {
		t.Fatal("Complete(): got.Replace == nil || got.Replace.Start != 0 = true, want false")
	}
	if got.Native == nil || got.Native.Kind != cli.CompletionNativeFiles {
		t.Fatal("Complete(): got.Native == nil || got.Native.Kind != cli.CompletionNativeFiles = true, want false")
	}
	if got.Candidates[0].Replacement[0] != "args.txt" {
		t.Fatal("Complete(): got.Candidates[0].Replacement[0] != \"args.txt\" = true, want false")
	}
	if got.Groups[0].Label != "Files" {
		t.Fatal("Complete(): got.Groups[0].Label != \"Files\" = true, want false")
	}

	got.Candidates[0].Replacement[0] = "changed-result"
	again, err := access.Complete(ctx, request)
	if err != nil {
		t.Fatal("second Complete() (check 1): err is non-nil, want nil")
	}
	if again.Candidates[0].Replacement[0] != "args.txt" {
		t.Fatal("second Complete() (check 2): again.Candidates[0].Replacement[0] != \"args.txt\" = true, want false")
	}

	if got := requests.Completions(); !slices.Equal(got, []cli.ResponseFileCompletionRequest{request, request}) {
		t.Fatalf("Completions() = %#v", got)
	}
}

func TestResponseFilesRecordsCanceledRequests(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileRequest{
		Path: "args.txt",
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{request: {
			Content: []byte("ignored"),
		}},
		Requests: &requests,
	}
	testCtx := t.Context()
	ctx, cancel := context.WithCancel(testCtx)
	cancel()
	got, err := files.Access().Load(ctx, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Load() error = %v, want %v", err, context.Canceled)
	}
	if got.Key != "" {
		t.Fatal("Load() (check 1): got.Key != \"\" = true, want false")
	}
	if got.Revision != (cli.InputRevision{}) {
		t.Fatal("Load() (check 2): got.Revision != (cli.InputRevision{}) = true, want false")
	}
	if got.Location != "" {
		t.Fatal("Load() (check 3): got.Location != \"\" = true, want false")
	}
	if got.IncludeBase != "" {
		t.Fatal("Load() (check 4): got.IncludeBase != \"\" = true, want false")
	}
	if got.Sensitive {
		t.Fatal("Load() (check 5): got.Sensitive = true, want false")
	}
	if len(got.Content) != 0 {
		t.Fatal("Load() (check 6): len(got.Content) != 0 = true, want false")
	}

	if observed := requests.Loads(); !slices.Equal(observed, []cli.ResponseFileRequest{request}) {
		t.Fatalf("Loads() = %#v", observed)
	}
}

func TestResponseFileRequestsConcurrentRecordingIsRaceSafe(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileRequest{
		Path: "args.txt",
		Base: "/workspace",
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{request: {
			Content: []byte("ok"),
		}},
		Requests: &requests,
	}
	access := files.Access()

	const count = 128
	var wg sync.WaitGroup
	wg.Add(count)
	errs := make(chan error, count)
	for range count {
		go func() {
			defer wg.Done()
			ctx := t.Context()
			file, err := access.Load(ctx, request)
			if err == nil && string(file.Content) != "ok" {
				err = errors.New("unexpected response content")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Load() error = %v", err)
		}
	}
	loads := requests.Loads()
	if got := len(loads); got != count {
		t.Fatalf("Loads count = %d, want %d", got, count)
	}
}

func TestResponseFileInstancesRetainSeparateRoutesAndHistories(t *testing.T) {
	t.Parallel()
	var firstRequests clitest.ResponseFileRequests
	var secondRequests clitest.ResponseFileRequests
	firstFiles := clitest.ResponseFiles{
		Requests: &firstRequests,
	}
	secondFiles := clitest.ResponseFiles{
		Requests: &secondRequests,
	}
	firstRequest := cli.ResponseFileRequest{
		Path: "first",
	}
	secondRequest := cli.ResponseFileRequest{
		Path: "second",
	}
	firstFile := cli.ResponseFile{
		Content: []byte("one"),
	}
	secondFile := cli.ResponseFile{
		Content: []byte("two"),
	}
	firstFiles.Loads = map[cli.ResponseFileRequest]cli.ResponseFile{firstRequest: firstFile}
	secondFiles.Loads = map[cli.ResponseFileRequest]cli.ResponseFile{secondRequest: secondFile}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		firstAccess := firstFiles.Access()
		ctx := t.Context()
		file, err := firstAccess.Load(ctx, firstRequest)
		if err != nil || string(file.Content) != "one" {
			t.Errorf("first fixture = %q, %v", file.Content, err)
		}
	}()
	go func() {
		defer wg.Done()
		secondAccess := secondFiles.Access()
		ctx := t.Context()
		file, err := secondAccess.Load(ctx, secondRequest)
		if err != nil || string(file.Content) != "two" {
			t.Errorf("second fixture = %q, %v", file.Content, err)
		}
	}()
	wg.Wait()
	firstLoads := firstRequests.Loads()
	if len(firstLoads) != 1 {
		observedFirstLoads := firstRequests.Loads()
		observedSecondLoads := secondRequests.Loads()
		t.Fatalf("fixture logs crossed: first load count = %d, want 1; second load count = %d", len(observedFirstLoads), len(observedSecondLoads))
	}
	secondLoads := secondRequests.Loads()
	if len(secondLoads) != 1 {
		observedFirstLoads := firstRequests.Loads()
		observedSecondLoads := secondRequests.Loads()
		t.Fatalf("fixture logs crossed: second load count = %d, want 1; first load count = %d", len(observedSecondLoads), len(observedFirstLoads))
	}
}
