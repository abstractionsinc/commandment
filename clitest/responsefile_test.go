package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseFilesLoadRoutesSnapshotExactValuesAtAccess(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileRequest{
		Path: "./args.txt",
		Base: "/workspace",
	}
	failedRequest := cli.ResponseFileRequest{
		Path: "broken.txt",
		Base: "/workspace",
	}
	loadFailure := errors.New("configured load failure")
	response := cli.ResponseFile{
		Key:         "logical-key",
		Revision:    cli.Revision("r1"),
		Location:    "/workspace/args.txt",
		IncludeBase: "/workspace/nested",
		Content:     []byte("--flag value"),
		Sensitive:   true,
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads:      map[cli.ResponseFileRequest]cli.ResponseFile{request: response},
		LoadErrors: map[cli.ResponseFileRequest]error{failedRequest: loadFailure},
		Requests:   &requests,
	}
	access := files.Access()

	response.Content[0] = 'X'
	response.Location = "/mutated"
	files.Loads[request] = cli.ResponseFile{
		Content: []byte("changed"),
	}
	delete(files.LoadErrors, failedRequest)

	ctx := t.Context()
	got, err := access.Load(ctx, request)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Key != "logical-key" {
		t.Fatal("Load() (check 1): got.Key != the authored logical file key = true, want false")
	}
	if got.Revision != cli.Revision("r1") {
		t.Fatal("Load() (check 2): got.Revision != cli.Revision(the authored file revision) = true, want false")
	}
	if got.Location != "/workspace/args.txt" {
		t.Fatal("Load() (check 3): got.Location != the authored file location = true, want false")
	}
	if got.IncludeBase != "/workspace/nested" {
		t.Fatal("Load() (check 4): got.IncludeBase != the authored include base = true, want false")
	}
	if !got.Sensitive {
		t.Fatal("Load() (check 5): got.Sensitive = false, want true")
	}
	if string(got.Content) != "--flag value" {
		t.Fatal("Load() (check 6): string(got.Content) != the exact authored sensitive file content = true, want false")
	}

	got.Content[0] = 'Y'
	again, err := access.Load(ctx, request)
	if err != nil {
		t.Fatalf("second Load() error = %v", err)
	}
	if string(again.Content) != "--flag value" {
		t.Fatalf("mutating returned content changed the retained response: %q", again.Content)
	}

	if _, err := access.Load(ctx, failedRequest); !errors.Is(err, loadFailure) {
		t.Fatalf("configured failure route error = %v, want the caller-declared error", err)
	}

	wantRequests := []cli.ResponseFileRequest{request, request, failedRequest}
	observed := requests.Loads()
	if !slices.Equal(observed, wantRequests) {
		t.Fatalf("Loads() = %#v, want exact encounter order %#v", observed, wantRequests)
	}
	observed[0].Path = "mutated"
	if gotPath := requests.Loads()[0].Path; gotPath != request.Path {
		t.Fatalf("mutating Loads() result changed the recorder: %q", gotPath)
	}
}

func TestResponseFilesCompletionRoutesSnapshotExactValuesAtAccess(t *testing.T) {
	t.Parallel()
	request := cli.ResponseFileCompletionRequest{
		Path:   "args.txt",
		Base:   "/workspace",
		Cursor: 2,
		Replace: cli.CompletionRange{
			Start: 0,
			End:   2,
		},
		Trigger: cli.CompletionTrigger{
			Kind: cli.CompletionTriggerInvoked,
		},
		Limit: 5,
	}
	failedRequest := cli.ResponseFileCompletionRequest{
		Path:   "broken",
		Base:   "/workspace",
		Cursor: 6,
	}
	completionFailure := errors.New("configured completion failure")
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
			DisplayText:      "args.txt",
			GroupID:          "files",
			Kind:             cli.CompletionCandidateFile,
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
		Completions:      map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{request: contribution},
		CompletionErrors: map[cli.ResponseFileCompletionRequest]error{failedRequest: completionFailure},
		Requests:         &requests,
	}
	access := files.Access()

	replace.Start = 99
	native.Kind = cli.CompletionNativeHosts
	contribution.Candidates[0].Replacement[0] = "mutated"
	contribution.Candidates[0].SearchTerms[0] = "mutated"
	contribution.Candidates[0].CommitCharacters[0] = '\\'
	contribution.Groups[0].Label = "Mutated"
	contribution.Messages[0].Text = "mutated"
	contribution.Truncated = true
	contribution.RefreshOnInput = true
	files.Completions[request] = cli.CompletionContribution{}
	delete(files.CompletionErrors, failedRequest)

	ctx := t.Context()
	got, err := access.Complete(ctx, request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if got.Replace == nil || got.Replace.Start != 0 {
		t.Fatal("Complete().Replace: got.Replace == nil || got.Replace.Start != 0 = true, want false")
	}
	if got.Replace.End != 2 {
		t.Fatal("Complete().Replace: got.Replace.End != 2 = true, want false")
	}

	if len(got.Candidates) != 1 {
		t.Fatalf("Complete().Candidates (check 1): len(got.Candidates) = %d, want %d", len(got.Candidates), 1)
	}
	if got.Candidates[0].Value != "args.txt" {
		t.Fatal("Complete().Candidates (check 2): got.Candidates[0].Value != \"args.txt\" = true, want false")
	}
	if !slices.Equal(got.Candidates[0].Replacement, []string{"args.txt"}) {
		t.Fatal("Complete().Candidates (check 3): !slices.Equal(got.Candidates[0].Replacement, []string{\"args.txt\"}) = true, want false")
	}
	if !slices.Equal(got.Candidates[0].SearchTerms, []string{"args", "txt"}) {
		t.Fatal("Complete().Candidates (check 4): !slices.Equal(got.Candidates[0].SearchTerms, []string{\"args\", \"txt\"}) = true, want false")
	}
	if !slices.Equal(got.Candidates[0].CommitCharacters, []rune{'/'}) {
		t.Fatal("Complete().Candidates (check 5): !slices.Equal(got.Candidates[0].CommitCharacters, []rune{'/'}) = true, want false")
	}

	if len(got.Groups) != 1 || got.Groups[0].Label != "Files" {
		t.Fatalf("Complete().Groups = %#v, want exact snapshot", got.Groups)
	}
	if len(got.Messages) != 1 {
		t.Fatal("Complete().Messages (check 1): len(got.Messages) != 1 = true, want false")
	}
	if got.Messages[0].Text != "message" {
		t.Fatal("Complete().Messages (check 2): got.Messages[0].Text != \"message\" = true, want false")
	}
	if got.Messages[0].Kind != cli.CompletionMessageInformation {
		t.Fatalf("Complete().Messages (check 3): got.Messages[0].Kind = %v, want %v", got.Messages[0].Kind, cli.CompletionMessageInformation)
	}

	if got.Native == nil || got.Native.Kind != cli.CompletionNativeFiles {
		t.Fatal("Complete().Native: got.Native == nil || got.Native.Kind != cli.CompletionNativeFiles = true, want false")
	}
	if got.Native.Mode != cli.CompletionNativeAlways {
		t.Fatal("Complete().Native: got.Native.Mode != cli.CompletionNativeAlways = true, want false")
	}

	if got.Truncated {
		t.Fatal("Complete() = truncated (check 1): got.Truncated = true, want false")
	}
	if got.RefreshOnInput {
		t.Fatal("Complete() = truncated (check 2): got.RefreshOnInput = true, want false")
	}

	got.Candidates[0].Replacement[0] = "changed-result"
	got.Replace.Start = 7
	got.Groups[0].Label = "Changed"
	got.Native.Kind = cli.CompletionNativeHosts
	again, err := access.Complete(ctx, request)
	if err != nil {
		t.Fatalf("second Complete() error = %v", err)
	}
	if again.Candidates[0].Replacement[0] != "args.txt" {
		t.Fatal("mutating returned contribution changed the retained snapshot (check 1): again.Candidates[0].Replacement[0] != \"args.txt\" = true, want false")
	}
	if again.Replace.Start != 0 {
		t.Fatal("mutating returned contribution changed the retained snapshot (check 2): again.Replace.Start != 0 = true, want false")
	}
	if again.Groups[0].Label != "Files" {
		t.Fatal("mutating returned contribution changed the retained snapshot (check 3): again.Groups[0].Label != \"Files\" = true, want false")
	}
	if again.Native.Kind != cli.CompletionNativeFiles {
		t.Fatalf("mutating returned contribution changed the retained snapshot (check 4): again.Native.Kind = %v, want %v", again.Native.Kind, cli.CompletionNativeFiles)
	}

	if _, err := access.Complete(ctx, failedRequest); !errors.Is(err, completionFailure) {
		t.Fatalf("configured completion failure error = %v, want the caller-declared error", err)
	}

	wantRequests := []cli.ResponseFileCompletionRequest{request, request, failedRequest}
	observed := requests.Completions()
	if !slices.Equal(observed, wantRequests) {
		t.Fatalf("Completions() = %#v, want exact encounter order %#v", observed, wantRequests)
	}
	observed[0].Path = "mutated"
	if gotPath := requests.Completions()[0].Path; gotPath != request.Path {
		t.Fatalf("mutating Completions() result changed the recorder: %q", gotPath)
	}
}

func TestResponseFilesZeroDeclarationIsValidAndMissingRoutesAreDeterministic(t *testing.T) {
	t.Parallel()
	var files clitest.ResponseFiles
	var requests clitest.ResponseFileRequests
	files.Requests = &requests
	access := files.Access()
	loadRequest := cli.ResponseFileRequest{
		Path: "missing.txt",
		Base: "/workspace",
	}
	completionRequest := cli.ResponseFileCompletionRequest{
		Path:   "missing",
		Base:   "/workspace",
		Cursor: 7,
	}

	ctx := t.Context()
	file, firstLoadErr := access.Load(ctx, loadRequest)
	_, secondLoadErr := access.Load(ctx, loadRequest)
	if firstLoadErr == nil {
		t.Fatal("zero declaration Load() errors (check 1): firstLoadErr is nil, want non-nil")
	}
	if secondLoadErr == nil {
		t.Fatal("zero declaration Load() errors (check 2): secondLoadErr is nil, want non-nil")
	}

	if !errors.Is(firstLoadErr, secondLoadErr) {
		t.Fatalf("zero declaration Load() errors = %v and %v, want one stable missing-route identity", firstLoadErr, secondLoadErr)
	}
	if file.Key != "" {
		t.Fatal("unmatched Load() (check 1): file.Key != \"\" = true, want false")
	}
	if file.Revision != (cli.InputRevision{}) {
		t.Fatal("unmatched Load() (check 2): file.Revision != (cli.InputRevision{}) = true, want false")
	}
	if file.Location != "" {
		t.Fatal("unmatched Load() (check 3): file.Location != \"\" = true, want false")
	}
	if file.IncludeBase != "" {
		t.Fatal("unmatched Load() (check 4): file.IncludeBase != \"\" = true, want false")
	}
	if len(file.Content) != 0 {
		t.Fatal("unmatched Load() (check 5): len(file.Content) != 0 = true, want false")
	}
	if file.Sensitive {
		t.Fatal("unmatched Load() (check 6): file.Sensitive = true, want false")
	}

	contribution, firstCompletionErr := access.Complete(ctx, completionRequest)
	_, secondCompletionErr := access.Complete(ctx, completionRequest)
	if firstCompletionErr == nil {
		t.Fatal("zero declaration Complete() errors (check 1): firstCompletionErr is nil, want non-nil")
	}
	if secondCompletionErr == nil {
		t.Fatal("zero declaration Complete() errors (check 2): secondCompletionErr is nil, want non-nil")
	}

	if !errors.Is(firstCompletionErr, secondCompletionErr) {
		t.Fatalf("zero declaration Complete() errors = %v and %v, want one stable missing-route identity", firstCompletionErr, secondCompletionErr)
	}
	if len(contribution.Candidates) != 0 {
		t.Fatalf("unmatched Complete() (check 1): len(contribution.Candidates) = %d, want %d", len(contribution.Candidates), 0)
	}
	if contribution.Replace != nil {
		t.Fatal("unmatched Complete() (check 2): contribution.Replace is non-nil, want nil")
	}
	if contribution.Native != nil {
		t.Fatal("unmatched Complete() (check 3): contribution.Native is non-nil, want nil")
	}
	if contribution.Truncated {
		t.Fatal("unmatched Complete() (check 4): contribution.Truncated = true, want false")
	}

	wantLoads := []cli.ResponseFileRequest{loadRequest, loadRequest}
	if observed := requests.Loads(); !slices.Equal(observed, wantLoads) {
		t.Fatalf("Loads() = %#v, want unmatched attempts recorded exactly", observed)
	}
	wantCompletions := []cli.ResponseFileCompletionRequest{completionRequest, completionRequest}
	if observed := requests.Completions(); !slices.Equal(observed, wantCompletions) {
		t.Fatalf("Completions() = %#v, want unmatched attempts recorded exactly", observed)
	}
}

func TestResponseFilesNeverNormalizesOrInventsRoutes(t *testing.T) {
	t.Parallel()
	registered := cli.ResponseFileRequest{
		Path: "./args.txt",
		Base: "/workspace",
	}
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{registered: {
			Key:     "args",
			Content: []byte("ok"),
		}},
	}
	access := files.Access()

	var empty clitest.ResponseFiles
	missingRequest := cli.ResponseFileRequest{
		Path: "missing.txt",
		Base: "/workspace",
	}
	missingAccess := empty.Access()
	ctx := t.Context()
	_, missingErr := missingAccess.Load(ctx, missingRequest)
	if missingErr == nil {
		t.Fatal("zero declaration Load() error = nil, want a missing-route failure")
	}

	lookups := []cli.ResponseFileRequest{
		{
			Path: "args.txt",
			Base: "/workspace",
		},
		{
			Path: "./args.txt",
			Base: "/workspace/",
		},
		{
			Path: "./args.txt",
		},
		{
			Path: ".//args.txt",
			Base: "/workspace",
		},
	}
	for _, lookup := range lookups {
		ctx := t.Context()
		file, err := access.Load(ctx, lookup)
		if err == nil {
			t.Fatalf("Load(%#v) error = nil, want no invented or normalized route", lookup)
		}
		if !errors.Is(err, missingErr) {
			t.Fatalf("Load(%#v) error = %v, want the same missing-route identity as %v", lookup, err, missingErr)
		}
		if len(file.Content) != 0 || file.Key != "" {
			t.Fatalf("Load(%#v) = %#v, want no response", lookup, file)
		}
	}

	got, err := access.Load(ctx, registered)
	if err != nil {
		t.Fatal("Load(exact registered request) (check 1): err is non-nil, want nil")
	}
	if got.Key != "args" {
		t.Fatal("Load(exact registered request) (check 2): got.Key != \"args\" = true, want false")
	}
	if string(got.Content) != "ok" {
		t.Fatal("Load(exact registered request) (check 3): string(got.Content) != \"ok\" = true, want false")
	}

	completionRequest := cli.ResponseFileCompletionRequest{
		Path:   "args.txt",
		Base:   "/workspace",
		Cursor: 8,
	}
	contribution, completionErr := access.Complete(ctx, completionRequest)
	if completionErr == nil {
		t.Fatal("Load route served Complete(), want a missing completion route failure")
	}
	if _, secondErr := access.Complete(ctx, completionRequest); !errors.Is(completionErr, secondErr) {
		t.Fatalf("Complete() errors = %v and %v, want one stable missing-route identity", completionErr, secondErr)
	}
	if len(contribution.Candidates) != 0 || contribution.Replace != nil {
		t.Fatalf("Complete() = %#v, want no contribution from a load-only declaration", contribution)
	}
}

func TestResponseFilesInvalidDeclarationsPanicAtAccess(t *testing.T) {
	t.Parallel()
	loadRequest := cli.ResponseFileRequest{
		Path: "load.txt",
	}
	completionRequest := cli.ResponseFileCompletionRequest{
		Path:   "complete",
		Cursor: 8,
	}
	loadFailure := errors.New("declared failure")
	completionFailure := errors.New("declared failure")
	tests := []struct {
		name         string
		files        clitest.ResponseFiles
		wantFragment string
	}{
		{
			name: "load success and error conflict",
			files: clitest.ResponseFiles{
				Loads:      map[cli.ResponseFileRequest]cli.ResponseFile{loadRequest: {}},
				LoadErrors: map[cli.ResponseFileRequest]error{loadRequest: loadFailure},
			},
			wantFragment: "both a response and an error",
		},
		{
			name: "nil load error",
			files: clitest.ResponseFiles{
				LoadErrors: map[cli.ResponseFileRequest]error{loadRequest: nil},
			},
			wantFragment: "failure is nil",
		},
		{
			name: "completion success and error conflict",
			files: clitest.ResponseFiles{
				Completions:      map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{completionRequest: {}},
				CompletionErrors: map[cli.ResponseFileCompletionRequest]error{completionRequest: completionFailure},
			},
			wantFragment: "both a contribution and an error",
		},
		{
			name: "nil completion error",
			files: clitest.ResponseFiles{
				CompletionErrors: map[cli.ResponseFileCompletionRequest]error{completionRequest: nil},
			},
			wantFragment: "failure is nil",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				_ = test.files.Access()
			}()
			err, ok := recovered.(error)
			if !ok || err == nil {
				t.Fatalf("Access() panic = %v, want a concrete error panic", recovered)
			}
			if !strings.Contains(err.Error(), test.wantFragment) {
				t.Fatalf("Access() panic = %q, want it to identify %q", err, test.wantFragment)
			}
		})
	}
}

func TestResponseFileRequestsPreserveEncounterOrderAcrossLoadsAndCompletions(t *testing.T) {
	t.Parallel()
	firstLoad := cli.ResponseFileRequest{
		Path: "first.txt",
	}
	secondLoad := cli.ResponseFileRequest{
		Path: "second.txt",
	}
	firstCompletion := cli.ResponseFileCompletionRequest{
		Path:   "first",
		Cursor: 5,
	}
	secondCompletion := cli.ResponseFileCompletionRequest{
		Path:   "second",
		Cursor: 6,
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			firstLoad: {
				Content: []byte("first"),
			},
			secondLoad: {
				Content: []byte("second"),
			},
		},
		Completions: map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{
			firstCompletion: {
				Candidates: []cli.CompletionCandidate{{
					Value: "first",
				}},
			},
			secondCompletion: {
				Candidates: []cli.CompletionCandidate{{
					Value: "second",
				}},
			},
		},
		Requests: &requests,
	}
	access := files.Access()

	ctx := t.Context()
	if _, err := access.Load(ctx, firstLoad); err != nil {
		t.Fatalf("first Load() error = %v", err)
	}
	if _, err := access.Complete(ctx, firstCompletion); err != nil {
		t.Fatalf("first Complete() error = %v", err)
	}
	if _, err := access.Load(ctx, secondLoad); err != nil {
		t.Fatalf("second Load() error = %v", err)
	}
	if _, err := access.Complete(ctx, secondCompletion); err != nil {
		t.Fatalf("second Complete() error = %v", err)
	}

	wantLoads := []cli.ResponseFileRequest{firstLoad, secondLoad}
	if observed := requests.Loads(); !slices.Equal(observed, wantLoads) {
		t.Fatalf("Loads() = %#v, want cross-channel encounter order %#v", observed, wantLoads)
	}
	wantCompletions := []cli.ResponseFileCompletionRequest{firstCompletion, secondCompletion}
	if observed := requests.Completions(); !slices.Equal(observed, wantCompletions) {
		t.Fatalf("Completions() = %#v, want cross-channel encounter order %#v", observed, wantCompletions)
	}

	mutatedLoads := requests.Loads()
	mutatedLoads[0].Path = "mutated"
	mutatedCompletions := requests.Completions()
	mutatedCompletions[0].Path = "mutated"
	if got := requests.Loads(); !slices.Equal(got, wantLoads) {
		t.Fatalf("mutating Loads() history changed the recorder: %#v", got)
	}
	if got := requests.Completions(); !slices.Equal(got, wantCompletions) {
		t.Fatalf("mutating Completions() history changed the recorder: %#v", got)
	}
}

func TestResponseFileRequestsConcurrentHistoriesAreLosslessAndStable(t *testing.T) {
	t.Parallel()
	const count = 64
	loadRequests := make([]cli.ResponseFileRequest, count)
	completionRequests := make([]cli.ResponseFileCompletionRequest, count)
	loads := make(map[cli.ResponseFileRequest]cli.ResponseFile, count)
	completions := make(map[cli.ResponseFileCompletionRequest]cli.CompletionContribution, count)
	for index := range count {
		loadPath := fmt.Sprintf("load-%02d.txt", index)
		loadRequest := cli.ResponseFileRequest{
			Path: loadPath,
			Base: "/workspace",
		}
		loadRequests[index] = loadRequest
		loads[loadRequest] = cli.ResponseFile{
			Key:     loadRequest.Path,
			Content: []byte(loadRequest.Path),
		}
		completionPath := fmt.Sprintf("complete-%02d", index)
		completionRequest := cli.ResponseFileCompletionRequest{
			Path:   completionPath,
			Base:   "/workspace",
			Cursor: len(fmt.Sprintf("complete-%02d", index)),
		}
		completionRequests[index] = completionRequest
		completions[completionRequest] = cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{{
				Value: completionRequest.Path,
			}},
		}
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads:       loads,
		Completions: completions,
		Requests:    &requests,
	}
	access := files.Access()

	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(2 * count)
	errs := make(chan error, 2*count)
	for index := range count {
		loadRequest := loadRequests[index]
		go func() {
			defer wait.Done()
			<-start
			ctx := t.Context()
			file, err := access.Load(ctx, loadRequest)
			if err == nil && (file.Key != loadRequest.Path || string(file.Content) != loadRequest.Path) {
				err = fmt.Errorf("Load(%#v) = %#v, want its exact route value", loadRequest, file)
			}
			errs <- err
		}()
		completionRequest := completionRequests[index]
		go func() {
			defer wait.Done()
			<-start
			ctx := t.Context()
			contribution, err := access.Complete(ctx, completionRequest)
			if err == nil && (len(contribution.Candidates) != 1 || contribution.Candidates[0].Value != completionRequest.Path) {
				err = fmt.Errorf("Complete(%#v) = %#v, want its exact route value", completionRequest, contribution)
			}
			errs <- err
		}()
	}
	close(start)
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent fixture callback error = %v", err)
		}
	}

	observedLoads := requests.Loads()
	if len(observedLoads) != count {
		t.Fatalf("Loads() length = %d, want %d lossless concurrent records", len(observedLoads), count)
	}
	seenLoads := make(map[cli.ResponseFileRequest]bool, count)
	for _, observed := range observedLoads {
		if seenLoads[observed] {
			t.Fatalf("Loads() recorded %#v more than once", observed)
		}
		seenLoads[observed] = true
		if _, declared := loads[observed]; !declared {
			t.Fatalf("Loads() recorded undeclared request %#v", observed)
		}
	}
	if len(seenLoads) != count {
		t.Fatalf("Loads() distinct requests = %d, want %d", len(seenLoads), count)
	}

	observedCompletions := requests.Completions()
	if len(observedCompletions) != count {
		t.Fatalf("Completions() length = %d, want %d lossless concurrent records", len(observedCompletions), count)
	}
	seenCompletions := make(map[cli.ResponseFileCompletionRequest]bool, count)
	for _, observed := range observedCompletions {
		if seenCompletions[observed] {
			t.Fatalf("Completions() recorded %#v more than once", observed)
		}
		seenCompletions[observed] = true
		if _, declared := completions[observed]; !declared {
			t.Fatalf("Completions() recorded undeclared request %#v", observed)
		}
	}
	if len(seenCompletions) != count {
		t.Fatalf("Completions() distinct requests = %d, want %d", len(seenCompletions), count)
	}

	if again := requests.Loads(); !slices.Equal(again, observedLoads) {
		t.Fatalf("Loads() changed order/content between synchronized observations: %#v then %#v", observedLoads, again)
	}
	if again := requests.Completions(); !slices.Equal(again, observedCompletions) {
		t.Fatalf("Completions() changed order/content between synchronized observations: %#v then %#v", observedCompletions, again)
	}
}

func TestResponseFileCanceledCallbacksPreserveCauseAndDoNotFallThrough(t *testing.T) {
	t.Parallel()
	loadRequest := cli.ResponseFileRequest{
		Path: "args.txt",
		Base: "/workspace",
	}
	completionRequest := cli.ResponseFileCompletionRequest{
		Path:   "args",
		Base:   "/workspace",
		Cursor: 4,
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{loadRequest: {
			Key:     "args",
			Content: []byte("would-succeed"),
		}},
		Completions: map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{completionRequest: {
			Candidates: []cli.CompletionCandidate{{
				Value: "would-succeed",
			}},
		}},
		Requests: &requests,
	}
	access := files.Access()

	cause := errors.New("caller abandoned the response operation")
	testCtx := t.Context()
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)

	file, loadErr := access.Load(ctx, loadRequest)
	if loadErr == nil {
		t.Fatalf("Load() error = nil, want the configured success route not to fall through")
	}
	if !errors.Is(loadErr, cause) {
		t.Fatalf("Load() error = %v, want the canceled cause %v", loadErr, cause)
	}
	if file.Key != "" || len(file.Content) != 0 {
		t.Fatalf("Load() = %#v, want no partial response on cancellation", file)
	}

	contribution, completionErr := access.Complete(ctx, completionRequest)
	if completionErr == nil {
		t.Fatalf("Complete() error = nil, want the configured success route not to fall through")
	}
	if !errors.Is(completionErr, cause) {
		t.Fatalf("Complete() error = %v, want the canceled cause %v", completionErr, cause)
	}
	if len(contribution.Candidates) != 0 || contribution.Replace != nil {
		t.Fatalf("Complete() = %#v, want no partial contribution on cancellation", contribution)
	}

	canceledCtx, cancelNow := context.WithCancel(testCtx)
	cancelNow()
	if _, err := access.Load(canceledCtx, loadRequest); !errors.Is(err, context.Canceled) {
		t.Fatalf("Load(plain canceled context) error = %v, want context.Canceled", err)
	}

	live, err := access.Load(testCtx, loadRequest)
	if err != nil {
		t.Fatal("Load(live context) (check 1): err is non-nil, want nil")
	}
	if string(live.Content) != "would-succeed" {
		t.Fatal("Load(live context) (check 2): string(live.Content) != the authored success-route content = true, want false")
	}

	wantLoads := []cli.ResponseFileRequest{loadRequest, loadRequest, loadRequest}
	if observed := requests.Loads(); !slices.Equal(observed, wantLoads) {
		t.Fatalf("Loads() = %#v, want canceled and live attempts recorded in encounter order", observed)
	}
	wantCompletions := []cli.ResponseFileCompletionRequest{completionRequest}
	if observed := requests.Completions(); !slices.Equal(observed, wantCompletions) {
		t.Fatalf("Completions() = %#v, want the canceled attempt recorded", observed)
	}
}

func TestResponseFilesDriveRealApplicationInspectAndComplete(t *testing.T) {
	t.Parallel()
	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "external-response-integration",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
	}
	app := clitest.Compile(t, definition)

	loadRequest := cli.ResponseFileRequest{
		Path: "args",
		Base: "/work",
	}
	var requests clitest.ResponseFileRequests
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{loadRequest: {
			Key:      "args",
			Revision: cli.Revision("r1"),
		}},
		Requests: &requests,
	}
	inspectionRequest := cli.InspectionRequest{
		Args:             []string{"@args"},
		WorkingDirectory: "/work",
		ResponseFiles:    files.Access(),
	}
	ctx := t.Context()
	inspectionResult := clitest.Inspect(ctx, app, inspectionRequest)
	inspection, err := inspectionResult.Inspection()
	if err != nil {
		t.Fatal("Inspect() = status (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() = status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	wantLoads := []cli.ResponseFileRequest{loadRequest}
	if observed := requests.Loads(); !slices.Equal(observed, wantLoads) {
		t.Fatalf("Inspect Loads() = %#v, want the exact application request %#v", observed, wantLoads)
	}

	completionRequest := cli.ResponseFileCompletionRequest{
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
	files.Completions = map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{completionRequest: {
		Replace: &replace,
		Candidates: []cli.CompletionCandidate{{
			Value: "file.txt",
			Kind:  cli.CompletionCandidateFile,
		}},
	}}
	completionOperationRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		WorkingDirectory: "/work",
		ResponseFiles:    files.Access(),
	}
	completionResult := clitest.Complete(ctx, app, completionOperationRequest)
	completion, err := completionResult.Completion()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(completion.Items) != 1 || completion.Items[0].Value != "file.txt" {
		t.Fatalf("Complete().Items = %#v, want the single fixture contribution", completion.Items)
	}
	wantCompletions := []cli.ResponseFileCompletionRequest{completionRequest}
	if observed := requests.Completions(); !slices.Equal(observed, wantCompletions) {
		t.Fatalf("Complete() Completions() = %#v, want the exact application request %#v", observed, wantCompletions)
	}

	missingRequest := cli.ResponseFileRequest{
		Path: "absent",
		Base: "/work",
	}
	var missingRequests clitest.ResponseFileRequests
	var missingFiles clitest.ResponseFiles
	missingFiles.Requests = &missingRequests
	request := cli.InspectionRequest{
		Args:             []string{"@absent"},
		WorkingDirectory: "/work",
		ResponseFiles:    missingFiles.Access(),
	}
	missingResult := clitest.Inspect(ctx, app, request)
	if _, missingErr := missingResult.Inspection(); missingErr == nil {
		t.Fatal("Inspect(unmatched response route) error = nil, want a deterministic application failure")
	} else {
		report := cli.Diagnostics(missingErr)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticResponseFileLoadFailure {
			t.Fatalf("Inspect(unmatched response route) diagnostics = %#v, want one %s", report.Diagnostics, cli.DiagnosticResponseFileLoadFailure)
		}
	}
	wantMissingLoads := []cli.ResponseFileRequest{missingRequest}
	if observed := missingRequests.Loads(); !slices.Equal(observed, wantMissingLoads) {
		t.Fatalf("missing Inspect Loads() = %#v, want the exact unmatched request %#v", observed, wantMissingLoads)
	}
}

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
