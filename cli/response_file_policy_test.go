package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestResponseFileUnlimitedDefaultsAndExactPositiveLimits(t *testing.T) {
	t.Parallel()
	contents := map[string]string{"root": "@child", "child": "aa b"}
	load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
		content, ok := contents[path]
		if !ok {
			return responseFileSnapshot{}, errors.New("unknown response source")
		}
		return responseFileSnapshot{Key: path, Content: []byte(content)}, nil
	}
	for _, tc := range []struct {
		name, content, limit string
		field                func(*ResponseFileLimits, int)
		below, exact         int
	}{
		{"depth", "@child", "depth", func(l *ResponseFileLimits, n int) { l.Depth = n }, 1, 2},
		{"source bytes", "@child", "source-bytes", func(l *ResponseFileLimits, n int) { l.SourceBytes = n }, 5, 6},
		{"total unique source bytes", "@child", "total-source-bytes", func(l *ResponseFileLimits, n int) { l.TotalSourceBytes = n }, 9, 10},
		{"total tokens", "@child", "total-tokens", func(l *ResponseFileLimits, n int) { l.TotalTokens = n }, 1, 2},
		{"token bytes", "@child", "token-bytes", func(l *ResponseFileLimits, n int) { l.TokenBytes = n }, 1, 2},
		{"include references", "@child", "include-references", func(l *ResponseFileLimits, n int) { l.IncludeReferences = n }, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, selected := range []struct {
				limit int
				fail  bool
			}{{0, false}, {tc.below, tc.below > 0}, {tc.exact, false}} {
				var limits ResponseFileLimits
				tc.field(&limits, selected.limit)
				session, err := prepareResponseFileSession(limits)
				if err != nil {
					t.Fatal(err)
				}
				expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "root"}, nil)
				if selected.fail {
					var failure *responseFileError
					if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != tc.limit {
						t.Fatalf("limit=%d: error=%v; want %s", selected.limit, err, tc.limit)
					}
					if len(session.sourceByKey) != 0 || session.includeCount != 0 {
						t.Fatalf("failed stage committed state: %+v", session)
					}
				} else if err != nil || strings.Join(expansion.TokenTexts(), " ") != "aa b" {
					t.Fatalf("limit=%d: tokens=%q error=%v", selected.limit, expansion.TokenTexts(), err)
				}
			}
		})
	}
}

func TestResponseFileAllNegativeLimitsInvalid(t *testing.T) {
	t.Parallel()
	for _, field := range []func(*ResponseFileLimits){
		func(l *ResponseFileLimits) { l.Depth = -1 },
		func(l *ResponseFileLimits) { l.SourceBytes = -1 },
		func(l *ResponseFileLimits) { l.TotalSourceBytes = -1 },
		func(l *ResponseFileLimits) { l.TotalTokens = -1 },
		func(l *ResponseFileLimits) { l.TokenBytes = -1 },
		func(l *ResponseFileLimits) { l.IncludeReferences = -1 },
	} {
		var limits ResponseFileLimits
		field(&limits)
		_, err := prepareResponseFileSession(limits)
		if !errors.Is(err, errInvalidResponseFileLimits) {
			t.Fatalf("negative limits=%+v: %v", limits, err)
		}
	}
}

func TestResponseFileUnrestrictedDeepAcyclicSourceStack(t *testing.T) {
	const depth = 4096
	t.Parallel()
	loads := 0
	load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
		loads++
		n, err := strconv.Atoi(path)
		if err != nil {
			return responseFileSnapshot{}, fmt.Errorf("parse response source depth: %w", err)
		}
		content := "leaf"
		if n+1 < depth {
			content = "@" + strconv.Itoa(n+1)
		}
		return responseFileSnapshot{Key: path, Content: []byte(content)}, nil
	}
	session, err := prepareResponseFileSession(ResponseFileLimits{})
	if err != nil {
		t.Fatal(err)
	}
	expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "0"}, nil)
	if err != nil || loads != depth || len(expansion.TokenTexts()) != 1 || expansion.TokenTexts()[0] != "leaf" {
		t.Fatalf("depth=%d loads=%d tokens=%q err=%v", depth, loads, expansion.TokenTexts(), err)
	}
	session.commit(expansion)
	if session.includeCount != depth || session.tokenCount != 1 || len(session.sourceByKey) != depth {
		t.Fatalf("deep commit: references=%d tokens=%d keys=%d", session.includeCount, session.tokenCount, len(session.sourceByKey))
	}
}

func TestResponseFileUnrestrictedRepeatedBinaryExpansion(t *testing.T) {
	t.Parallel()
	const depth = 12
	loads := 0
	load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
		loads++
		n, err := strconv.Atoi(path)
		if err != nil {
			return responseFileSnapshot{}, fmt.Errorf("parse response source depth: %w", err)
		}
		content := "leaf"
		if n < depth {
			content = "@" + strconv.Itoa(n+1) + " @" + strconv.Itoa(n+1)
		}
		return responseFileSnapshot{Key: path, Content: []byte(content)}, nil
	}
	session, err := prepareResponseFileSession(ResponseFileLimits{})
	if err != nil {
		t.Fatal(err)
	}
	expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "0"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loads != 2*(1<<depth)-1 || len(expansion.TokenTexts()) != 1<<depth || len(expansion.sources) != depth+1 {
		t.Fatalf("loads=%d tokens=%d sources=%d", loads, len(expansion.TokenTexts()), len(expansion.sources))
	}
	for _, token := range expansion.TokenTexts() {
		if token != "leaf" {
			t.Fatalf("unexpected token %q", token)
		}
	}
}

func TestResponseFileUnrestrictedLegacySizeAndTokenThresholds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, content string
		tokens        int
	}{
		{"source exceeds prior eight MiB", "#" + strings.Repeat("x", (8<<20)+1) + "\nleaf", 1},
		{"token exceeds prior one MiB", strings.Repeat("a", (1<<20)+1), 1},
		{"tokens exceed prior sixty five thousand", strings.Repeat("x ", 65537), 65537},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			load := func(context.Context, string, string) (responseFileSnapshot, error) {
				return responseFileSnapshot{Key: "file", Content: []byte(tc.content)}, nil
			}
			session, err := prepareResponseFileSession(ResponseFileLimits{})
			if err != nil {
				t.Fatal(err)
			}
			expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "file"}, nil)
			if err != nil || len(expansion.TokenTexts()) != tc.tokens {
				t.Fatalf("size=%d tokens=%d error=%v", len(tc.content), len(expansion.TokenTexts()), err)
			}
		})
	}
}

func TestResponseFileUnrestrictedCountersRejectOverflowNotAsPolicyLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		seed func(*responseFileSession)
		body string
	}{
		{"include", func(s *responseFileSession) { s.includeCount = math.MaxInt }, ""},
		{"unique bytes", func(s *responseFileSession) { s.uniqueBytes = math.MaxInt }, "x"},
		{"tokens", func(s *responseFileSession) { s.tokenCount = math.MaxInt }, "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			session, err := prepareResponseFileSession(ResponseFileLimits{})
			if err != nil {
				t.Fatal(err)
			}
			tc.seed(session)
			_, err = session.StageWithStreamRecognition(context.Background(), func(context.Context, string, string) (responseFileSnapshot, error) {
				return responseFileSnapshot{Key: "file", Content: []byte(tc.body)}, nil
			}, responseReference{Path: "file"}, nil)
			if !errors.Is(err, errResponseFileUnrepresentable) {
				t.Fatalf("overflow %s: %v", tc.name, err)
			}
			var failure *responseFileError
			if !errors.As(err, &failure) || failure.Kind == responseFileErrorLimit || len(session.sourceByKey) != 0 {
				t.Fatalf("overflow falsely enforced a policy quota or committed: %v", err)
			}
		})
	}
}

func TestResponseFileRepeatsRevalidateAndCancelWithoutPublishing(t *testing.T) {
	t.Parallel()
	var calls []string
	cause := errors.New("second load fault")
	load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
		calls = append(calls, path)
		if len(calls) == 3 {
			return responseFileSnapshot{}, cause
		}
		return responseFileSnapshot{Key: path, Content: []byte("leaf")}, nil
	}
	session, err := prepareResponseFileSession(ResponseFileLimits{})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "same"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		session.commit(expansion)
	}
	_, err = session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "same"}, nil)
	if !errors.Is(err, cause) || len(calls) != 3 || session.includeCount != 2 {
		t.Fatalf("repeat calls=%v error=%v committed=%d", calls, err, session.includeCount)
	}
}

func TestResponseFileRepeatedIncludeCallbackOrderingAndSnapshotConsistency(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, change string
		fail         bool
	}{
		{"equal", "", false},
		{"content changed", "content", true},
		{"revision changed", "revision", true},
		{"metadata changed", "location", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
				calls = append(calls, path)
				if path == "root" {
					return responseFileSnapshot{Key: path, Content: []byte("@same @same")}, nil
				}
				snapshot := responseFileSnapshot{Key: "same", Revision: "v1", Location: "source", Content: []byte("leaf")}
				if len(calls) == 3 {
					switch tc.change {
					case "content":
						snapshot.Content = []byte("different")
					case "revision":
						snapshot.Revision = "v2"
					case "location":
						snapshot.Location = "other"
					}
				}
				return snapshot, nil
			}
			session, err := prepareResponseFileSession(ResponseFileLimits{})
			if err != nil {
				t.Fatal(err)
			}
			expansion, err := session.StageWithStreamRecognition(context.Background(), load, responseReference{Path: "root"}, nil)
			if strings.Join(calls, ",") != "root,same,same" {
				t.Fatalf("required callbacks missing/reordered: %v", calls)
			}
			if tc.fail {
				if !errors.Is(err, errResponseFileContradictorySnapshot) || session.includeCount != 0 {
					t.Fatalf("inconsistent source: error=%v committed=%d", err, session.includeCount)
				}
				return
			}
			if err != nil || len(expansion.TokenTexts()) != 2 {
				t.Fatalf("tokens=%v error=%v", expansion.TokenTexts(), err)
			}
			session.commit(expansion)
			if len(session.lexemesByKey) != 2 || len(session.sourceByKey) != 2 || session.includeCount != 3 || session.uniqueBytes != len("@same @same")+len("leaf") {
				t.Fatalf("repeated key charged twice or memo missing: %+v", session)
			}
		})
	}
}

func TestResponseFileCancellationBeatsSecondLoaderError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	cause := errors.New("cancel during second load")
	loadErr := errors.New("loader failure")
	calls := 0
	load := func(_ context.Context, path, _ string) (responseFileSnapshot, error) {
		calls++
		if calls == 2 {
			cancel(cause)
			return responseFileSnapshot{}, loadErr
		}
		return responseFileSnapshot{Key: path, Content: []byte("@second")}, nil
	}
	session, err := prepareResponseFileSession(ResponseFileLimits{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = session.StageWithStreamRecognition(ctx, load, responseReference{Path: "first"}, nil)
	var failure *responseFileError
	if calls != 2 || !errors.As(err, &failure) || failure.Kind != responseFileErrorCancellation ||
		!errors.Is(err, cause) || errors.Is(err, loadErr) || session.includeCount != 0 || len(session.sourceByKey) != 0 {
		t.Fatalf("calls=%d error=%v session=%+v", calls, err, session)
	}
}

func TestResponseFilePositiveTotalSourcePreReadAndReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		limits ResponseFileLimits
		want   string
	}{
		{"only total", ResponseFileLimits{TotalSourceBytes: 3}, "total-source-bytes"},
		{"smaller total", ResponseFileLimits{SourceBytes: 8, TotalSourceBytes: 3}, "total-source-bytes"},
		{"smaller source", ResponseFileLimits{SourceBytes: 3, TotalSourceBytes: 8}, "source-bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			access := ResponseFileAccess{Load: func(context.Context, ResponseFileRequest) (ResponseFile, error) {
				return ResponseFile{Key: "source", Content: []byte("abcd")}, nil
			}}
			session, err := prepareResponseFileSession(tc.limits)
			if err != nil {
				t.Fatal(err)
			}
			_, err = session.StageWithStreamRecognition(context.Background(), responseFileLoad(access, responseFileAcquisitionLimit(tc.limits)), responseReference{Path: "source"}, nil)
			var failure *responseFileError
			if !errors.As(err, &failure) || failure.Kind != responseFileErrorLimit || failure.Limit != tc.want || session.uniqueBytes != 0 {
				t.Fatalf("limits=%+v error=%v", tc.limits, err)
			}
		})
	}
}

// An application loader must observe the original operation context. A
// selected acquisition ceiling is not an undisclosed context value.
func TestResponseFileHostCallbackReceivesUnmodifiedContext(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(context.Background(), struct{ key string }{"host"}, "present")
	access := ResponseFileAccess{
		Load: func(got context.Context, _ ResponseFileRequest) (ResponseFile, error) {
			if got != ctx {
				t.Errorf("loader context replaced to transport private configuration")
			}
			resultValue := ResponseFile{
				Key:     "source",
				Content: []byte("abc"),
			}
			return resultValue, nil
		},
	}
	if _, err := responseFileLoad(access, 4)(ctx, "path", ""); err != nil {
		t.Fatal(err)
	}
}
