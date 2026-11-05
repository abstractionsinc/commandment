package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type responseReadCount struct {
	input io.Reader
	bytes int
}

func (reader *responseReadCount) Read(p []byte) (int, error) {
	n, err := reader.input.Read(p)
	reader.bytes += n
	return n, err //nolint:wrapcheck // This recording reader must forward its underlying I/O cause unchanged.
}

func TestResponseFileBoundedReaderExactAndOverrun(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		data      string
		limit     int
		wantError bool
	}{
		{"below", "abc", 4, false},
		{"exact", "abcd", 4, false},
		{"one over", "abcde", 4, true},
		{"much over", strings.Repeat("x", 1024), 4, true},
		{"largest positive", "abcde", math.MaxInt, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := &responseReadCount{input: strings.NewReader(tc.data)}
			content, err := readResponseFileContent(reader, tc.limit)
			if tc.wantError {
				if !errors.Is(err, errResponseFileSourceBytesExceeded) || content != nil || reader.bytes != tc.limit+1 {
					t.Fatalf("content=%q err=%v acquired=%d; want overrun after exactly B+1", content, err, reader.bytes)
				}
				return
			}
			if err != nil || !bytes.Equal(content, []byte(tc.data)) || reader.bytes != len(tc.data) {
				t.Fatalf("content=%q err=%v acquired=%d", content, err, reader.bytes)
			}
		})
	}
}

type responseReadFault struct{ cause error }

func (reader responseReadFault) Read([]byte) (int, error) { return 0, reader.cause }

func TestResponseFileBoundedReaderFaultIdentity(t *testing.T) {
	t.Parallel()
	cause := errors.New("read failure")
	for _, tc := range []struct {
		name  string
		limit int
	}{
		{"body read", 4},
		{"overrun probe", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			content, err := readResponseFileContent(io.MultiReader(strings.NewReader("abc"), responseReadFault{cause}), tc.limit)
			if !errors.Is(err, cause) {
				t.Fatalf("content=%q err=%v; want injected I/O cause", content, err)
			}
		})
	}
}

func TestResponseFileAcquisitionLimitKeepsExactPositiveSelection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		source, total, want int
	}{
		{0, 0, 0},
		{3, 0, 3},
		{0, 3, 3},
		{8, 3, 3},
		{3, 8, 3},
		{math.MaxInt, 0, math.MaxInt},
		{0, math.MaxInt, math.MaxInt},
	} {
		limits := ResponseFileLimits{SourceBytes: tc.source, TotalSourceBytes: tc.total}
		input, err := snapshotInvocationInput(invocationInput{limits: AnalysisLimits{ResponseFiles: limits}})
		if err != nil || input.limits.ResponseFiles != limits || responseFileAcquisitionLimit(input.limits.ResponseFiles) != tc.want {
			t.Fatalf("source=%d total=%d selected=%d limits=%+v error=%v", tc.source, tc.total, responseFileAcquisitionLimit(input.limits.ResponseFiles), input.limits.ResponseFiles, err)
		}
	}
}

func TestResponseFileCustomLoaderPositiveBudgetBeforeCopy(t *testing.T) {
	t.Parallel()
	payload := []byte("abcdef")
	var calls int
	access := ResponseFileAccess{Load: func(ctx context.Context, request ResponseFileRequest) (ResponseFile, error) {
		calls++
		if request.Path != "one" || request.Base != "/base" || ctx.Value(responseFileSourceBudget{}) != 5 {
			t.Fatalf("request=%+v source budget=%v", request, ctx.Value(responseFileSourceBudget{}))
		}
		return ResponseFile{Key: "logical", Revision: Revision("rev"), Content: payload, Sensitive: true}, nil
	}}
	load := responseFileLoad(access, 5)
	_, err := load(context.Background(), "one", "/base")
	if !errors.Is(err, errResponseFileSourceBytesExceeded) || calls != 1 {
		t.Fatalf("over-limit callback result: error=%v, calls=%d", err, calls)
	}
	payload = payload[:5]
	session, err := prepareResponseFileSession(ResponseFileLimits{SourceBytes: 5})
	if err != nil {
		t.Fatal(err)
	}
	expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "one", Base: "/base"}, nil)
	if err != nil || expansion.sources[0].snapshot.Key != "logical" || expansion.sources[0].snapshot.Revision != "rev" || !expansion.sources[0].snapshot.Sensitive {
		t.Fatalf("accepted snapshot=%+v err=%v", expansion.sources, err)
	}
	session.commit(expansion)
	payload[0] = 'X'
	if string(session.sourceByKey["logical"].Content) != "abcde" {
		t.Fatalf("defensive content copy lost: %q", session.sourceByKey["logical"].Content)
	}
}

func TestResponseFileZeroBudgetDoesNotAdoptLegacyDefaultForAcquisition(t *testing.T) {
	t.Parallel()
	access := ResponseFileAccess{Load: func(ctx context.Context, _ ResponseFileRequest) (ResponseFile, error) {
		if ctx.Value(responseFileSourceBudget{}) != nil {
			t.Fatalf("zero/default mode received an unapproved first-party budget: %v", ctx.Value(responseFileSourceBudget{}))
		}
		return ResponseFile{Key: "one", Content: []byte("abc")}, nil
	}}
	if _, err := responseFileLoad(access, 0)(context.Background(), "one", ""); err != nil {
		t.Fatal(err)
	}
}

func TestResponseFileExplicitPositiveLimitDiagnosticAndAtomicity(t *testing.T) {
	t.Parallel()
	const limit = 4
	session, err := prepareResponseFileSession(ResponseFileLimits{SourceBytes: limit})
	if err != nil {
		t.Fatal(err)
	}
	load := responseFileLoad(ResponseFileAccess{Load: func(context.Context, ResponseFileRequest) (ResponseFile, error) {
		return ResponseFile{Key: "key", Content: []byte("abcde")}, nil
	}}, limit)
	_, err = session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "one"}, nil)
	var failure *responseFileError
	if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != "source-bytes" {
		t.Fatalf("error=%v; want source-bytes limit diagnostic", err)
	}
	if len(session.sourceByKey) != 0 || session.uniqueBytes != 0 || session.tokenCount != 0 || session.includeCount != 0 {
		t.Fatalf("failed include modified accepted session: %+v", session)
	}
}

func TestProcessResponseFileAcquisitionPositiveOverrides(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		content   []byte
		limit     int
		wantError bool
	}{
		{"exact small", []byte("abc"), 3, false},
		{"one over", []byte("abcd"), 3, true},
		{"positive above old default", bytes.Repeat([]byte{' '}, (8<<20)+1), (8 << 20) + 1, false},
		{"largest positive", []byte("abc"), math.MaxInt, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "args")
			if err := os.WriteFile(path, tc.content, 0o600); err != nil {
				t.Fatal(err)
			}
			load := responseFileLoad(ResponseFileAccess{Load: processResponseFileLoad}, tc.limit)
			snapshot, err := load(context.Background(), path, "")
			if tc.wantError {
				if !errors.Is(err, errResponseFileSourceBytesExceeded) || len(snapshot.Content) != 0 {
					t.Fatalf("snapshot=%+v err=%v", snapshot, err)
				}
			} else if err != nil || !bytes.Equal(snapshot.Content, tc.content) || snapshot.Key != path || snapshot.Location != path || snapshot.IncludeBase != filepath.Dir(path) {
				t.Fatalf("path=%s result length=%d err=%v", path, len(snapshot.Content), err)
			}
		})
	}
}

func TestProcessResponseFileCancellationAndOpenErrorIdentity(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := responseFileLoad(ResponseFileAccess{Load: processResponseFileLoad}, 3)(ctx, "nonexistent", "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
	_, err = responseFileLoad(ResponseFileAccess{Load: processResponseFileLoad}, 3)(context.Background(), filepath.Join(t.TempDir(), "absent"), "")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open failure=%v, want os.ErrNotExist", err)
	}
}

func TestResponseFileMaxIntAccountingDoesNotWrap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		content string
		limit   string
		seed    func(*responseFileSession)
	}{
		{"include counter", "", "include-references", func(s *responseFileSession) { s.includeCount = math.MaxInt }},
		{"unique-source bytes", "x", "total-source-bytes", func(s *responseFileSession) { s.uniqueBytes = math.MaxInt }},
		{"token counter", "x", "total-tokens", func(s *responseFileSession) { s.tokenCount = math.MaxInt }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			session, err := prepareResponseFileSession(ResponseFileLimits{
				Depth: 1, SourceBytes: math.MaxInt, TotalSourceBytes: math.MaxInt,
				TotalTokens: math.MaxInt, TokenBytes: math.MaxInt, IncludeReferences: math.MaxInt,
			})
			if err != nil {
				t.Fatal(err)
			}
			tc.seed(session)
			load := responseFileLoad(ResponseFileAccess{Load: func(context.Context, ResponseFileRequest) (ResponseFile, error) {
				return ResponseFile{Key: "unique", Content: []byte(tc.content)}, nil
			}}, math.MaxInt)
			_, err = session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "source"}, nil)
			var failure *responseFileError
			if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != tc.limit {
				t.Fatalf("error=%v, want limit %s", err, tc.limit)
			}
			if len(session.sourceByKey) != 0 {
				t.Fatalf("rejected expansion committed sources: %v", session.sourceByKey)
			}
		})
	}
}

func TestResponseFileRepeatedSourceDoesNotConsumeUniqueBudgetTwice(t *testing.T) {
	t.Parallel()
	limits := ResponseFileLimits{SourceBytes: 2, TotalSourceBytes: 2, IncludeReferences: math.MaxInt}
	session, err := prepareResponseFileSession(limits)
	if err != nil {
		t.Fatal(err)
	}
	load := responseFileLoad(ResponseFileAccess{Load: func(context.Context, ResponseFileRequest) (ResponseFile, error) {
		return ResponseFile{Key: "same", Revision: Revision("r1"), Content: []byte("ab")}, nil
	}}, 2)
	for range 2 {
		expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "source"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		session.commit(expansion)
	}
	if session.uniqueBytes != 2 || len(session.sourceByKey) != 1 {
		t.Fatalf("unique source state=%+v", session)
	}
}

func TestResponseFilePositiveBudgetThroughPublicFrontends(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	var ran bool
	app, err := Compile(Definition[config]{
		Name: "alienctl",
		Declare: func(root *CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.String(&root.Config.Name).Long("name")
		},
		Run: func(context.Context, *config) error { ran = true; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "args")
	const body = "--name x"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	access := ResponseFileAccess{Load: processResponseFileLoad}
	limit := AnalysisLimits{ResponseFiles: ResponseFileLimits{SourceBytes: len(body) - 1}}
	check := func(label string, err error) {
		t.Helper()
		var failure *responseFileError
		if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != "source-bytes" {
			t.Fatalf("%s err=%v; want exact source-bytes diagnostic", label, err)
		}
	}
	ctx := context.Background()
	_, err = app.Inspect(ctx, InspectionRequest{Args: []string{"@" + path}, ResponseFiles: access, Limits: limit})
	check("Inspect", err)
	err = app.Run(ctx, RunRequest{Args: []string{"@" + path}, ResponseFiles: access, Limits: limit})
	check("Run", err)
	if ran {
		t.Fatal("Run callback executed after response limit failure")
	}
	_, err = app.Complete(ctx, CompletionRequest{Args: []string{"@" + path, ""}, Cursor: CompletionCursor{Argument: 1}, ResponseFiles: access, Limits: limit})
	check("Complete", err)
	// The same source at its exact positive limit remains valid and reaches Run.
	limit.ResponseFiles.SourceBytes = len(body)
	if err := app.Run(ctx, RunRequest{Args: []string{"@" + path}, ResponseFiles: access, Limits: limit}); err != nil || !ran {
		t.Fatalf("exact positive source limit rejected: ran=%t err=%v", ran, err)
	}
}
