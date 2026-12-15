package conformance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseFileLoadAdapterSnapshotsHostResult(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	content := []byte("--name before")
	file := cli.ResponseFile{
		Key:         "args",
		Revision:    cli.Revision("r1"),
		Location:    "/tmp/args",
		IncludeBase: "/tmp",
		Content:     content,
	}
	request := cli.InspectionRequest{
		Args: []string{"@args"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return file, nil
			},
		},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	content[0] = 'X'
	file.Key = "mutated"
	source := clitest.InputSourceByKey(cli.InputKindResponseFile, "args")
	proof.Require(
		t,
		clitest.TokenAt(2).Text("before"),
		clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile, source),
		source.Kind(cli.InputKindResponseFile),
		source.Key("args"),
		source.Location("/tmp/args"),
	)
}

func TestResponseFileCompleteHostProtocol(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "response-complete-host",
		Declare: declareResponseFileFixture,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{"@fi"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		ResponseFiles: cli.ResponseFileAccess{},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() with no response-file completer: %v", err)
	}
	if result.Partial {
		t.Fatalf("Complete() unexpectedly partial: %#v", result)
	}
}

func TestResponseFilePositionHostProtocol(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "response-position-host",
		Declare: declareResponseFileFixture,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	access := cli.ResponseFileAccess{
		Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
			file := cli.ResponseFile{
				Key:      "root",
				Location: "virtual:root",
				Content:  []byte("value\r\n\""),
			}
			return file, nil
		},
	}
	request := cli.InspectionRequest{
		Args:          []string{"@root"},
		ResponseFiles: access,
	}
	_, err = app.Inspect(t.Context(), request)
	if err == nil {
		t.Fatal("unterminated response-file quote succeeded")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticInvalidResponseFile ||
		report.Diagnostics[0].Span == nil {
		t.Fatalf("diagnostics = %#v", report)
	}
	span := report.Diagnostics[0].Span
	if span.End.Line != 2 || span.End.Column != 2 {
		t.Fatalf("CRLF source position = %#v, want line 2 column 2", span.End)
	}
}

func TestResponseFileDiagnosticCodeHostProtocol(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "response-code-host",
		Declare: declareResponseFileFixture,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("text", func(t *testing.T) {
		t.Parallel()
		request := cli.InspectionRequest{
			Args: []string{"@root"},
			ResponseFiles: cli.ResponseFileAccess{
				Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					file := cli.ResponseFile{
						Key:     "root",
						Content: []byte{0xff},
					}
					return file, nil
				},
			},
		}
		_, err := app.Inspect(t.Context(), request)
		if err == nil {
			t.Fatal("invalid UTF-8 response file succeeded")
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticInvalidResponseFile {
			t.Fatalf("diagnostics = %#v", report)
		}
	})

	t.Run("cycle", func(t *testing.T) {
		t.Parallel()
		inspectionRequest := cli.InspectionRequest{
			Args: []string{"@root"},
			ResponseFiles: cli.ResponseFileAccess{
				Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					if request.Path != "root" {
						t.Fatalf("response path = %q, want root", request.Path)
					}
					file := cli.ResponseFile{
						Key:     "root",
						Content: []byte("@root"),
					}
					return file, nil
				},
			},
		}
		_, err := app.Inspect(t.Context(), inspectionRequest)
		if err == nil {
			t.Fatal("response-file cycle succeeded")
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticResponseFileCycle {
			t.Fatalf("diagnostics = %#v", report)
		}
	})

	t.Run("cancellation", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		request := cli.InspectionRequest{
			Args: []string{"@root"},
			ResponseFiles: cli.ResponseFileAccess{
				Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					cancel()
					file := cli.ResponseFile{
						Key:     "root",
						Content: []byte("value"),
					}
					return file, nil
				},
			},
		}
		_, err := app.Inspect(ctx, request)
		if err == nil {
			t.Fatal("canceled response-file expansion succeeded")
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticResponseFileCancellation {
			t.Fatalf("diagnostics = %#v", report)
		}
	})
}

func responseFileAccess(content func(cli.ResponseFileRequest) (cli.ResponseFile, error)) cli.ResponseFileAccess {
	return cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return content(request)
	}}
}

func TestResponseFileUnrestrictedRepeatedBinaryExpansion(t *testing.T) {
	t.Parallel()
	// Depth 10 yields 2,047 includes, exceeding the former 1,024-reference limit.
	const depth = 10
	calls := 0
	app := responseFileSequenceApp(t)
	files := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls++
		n, err := strconv.Atoi(r.Path)
		if err != nil {
			return cli.ResponseFile{}, fmt.Errorf("parse response-file ordinal: %w", err)
		}
		content := "leaf"
		if n < depth {
			next := "@" + strconv.Itoa(n+1)
			content = next + " " + next
		}
		return cli.ResponseFile{
			Key:     r.Path,
			Content: []byte(content),
		}, nil
	})
	request := cli.InspectionRequest{
		Args:          []string{"@0"},
		ResponseFiles: files,
	}
	result, err := app.Inspect(t.Context(), request)
	if err != nil || result.Status != cli.InspectionStatusReady || calls != 2*(1<<depth)-1 {
		t.Fatalf("repeated binary includes calls=%d status=%v error=%v", calls, result.Status, err)
	}
	valueTokens := 0
	for _, token := range result.Tokens {
		if token.Text == "leaf" {
			valueTokens++
		}
	}
	if valueTokens != 1<<depth {
		t.Fatalf("leaf tokens=%d want %d", valueTokens, 1<<depth)
	}
}

func TestResponseFileUnrestrictedLegacySizeAndTokenThresholds(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, body string }{
		{
			name: "source exceeds prior eight MiB",
			body: "#" + strings.Repeat("x", (8<<20)+1) + "\n--name leaf",
		},
		{
			name: "token exceeds prior one MiB",
			body: "--name " + strings.Repeat("x", (1<<20)+1),
		},
		{
			name: "tokens exceed prior sixty five thousand",
			body: strings.Repeat("x ", 65537),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := responseFileSequenceApp(t)
			if tc.name != "tokens exceed prior sixty five thousand" {
				app = responseFileApp(t)
			}
			request := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{
					Key:     r.Path,
					Content: []byte(tc.body),
				}, nil
			})}
			result, err := app.Inspect(t.Context(), request)
			if err != nil || result.Status != cli.InspectionStatusReady {
				t.Fatalf("unlimited input bytes=%d status=%v error=%v", len(tc.body), result.Status, err)
			}
			if tc.name == "tokens exceed prior sixty five thousand" {
				n := 0
				for _, token := range result.Tokens {
					if token.Text == "x" {
						n++
					}
				}
				if n != 65537 {
					t.Fatalf("tokens=%d, want 65537", n)
				}
			}
		})
	}
}

func TestResponseFileRepeatedInspectionReloadsAndPreservesLoaderFailure(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	cause := errors.New("third load failed")
	n := 0
	file := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		n++
		if n == 3 {
			return cli.ResponseFile{}, cause
		}
		return cli.ResponseFile{
			Key:     r.Path,
			Content: []byte("--name okay"),
		}, nil
	})
	for i := range 2 {
		request := cli.InspectionRequest{
			Args:          []string{"@same"},
			ResponseFiles: file,
		}
		result, err := app.Inspect(t.Context(), request)
		if err != nil || result.Status != cli.InspectionStatusReady {
			t.Fatalf("inspect %d status=%v err=%v", i, result.Status, err)
		}
	}
	request := cli.InspectionRequest{
		Args:          []string{"@same"},
		ResponseFiles: file,
	}
	_, err := app.Inspect(t.Context(), request)
	if n != 3 || !errors.Is(err, cause) {
		t.Fatalf("load count=%d err=%v", n, err)
	}
}

func TestResponseFileBoundedReaderFaultIdentity(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	cause := errors.New("response source reader failed")
	request := cli.InspectionRequest{
		Args: []string{"@file"},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				SourceBytes: 3,
			},
		},
		ResponseFiles: responseFileAccess(func(cli.ResponseFileRequest) (cli.ResponseFile, error) { return cli.ResponseFile{}, cause }),
	}
	_, err := app.Inspect(t.Context(), request)
	if !errors.Is(err, cause) {
		t.Fatalf("source acquisition error identity: %v", err)
	}
}

func TestProcessResponseFileAcquisitionPositiveOverrides(t *testing.T) {
	t.Parallel()
	// Public operation-host loading is the supported filesystem acquisition
	// boundary.  Host loaders select their own reader; CLI enforces the selected
	// ceiling on the resulting snapshot before accepting the source.
	for _, tc := range []struct {
		name    string
		content string
		limit   int
		fail    bool
	}{
		{
			name:    "exact",
			content: "--name x",
			limit:   8,
			fail:    false,
		}, {
			name:    "one over",
			content: "--name xx",
			limit:   8,
			fail:    true,
		}, {
			name:    "over former default",
			content: "--name " + strings.Repeat("x", (8<<20)+1),
			limit:   (8 << 20) + 16,
			fail:    false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "args")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			app := responseFileApp(t)
			request := cli.InspectionRequest{Args: []string{"@" + path}, Limits: cli.AnalysisLimits{
				ResponseFiles: cli.ResponseFileLimits{
					SourceBytes: tc.limit,
				},
			}, ResponseFiles: responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				body, e := os.ReadFile(r.Path)
				if e != nil {
					return cli.ResponseFile{}, fmt.Errorf("read response source: %w", e)
				}
				return cli.ResponseFile{
					Key:     r.Path,
					Content: body,
				}, nil
			})}
			_, err := app.Inspect(t.Context(), request)
			if tc.fail {
				requireResponseLimitReason(t, err, "source-bytes")
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProcessResponseFileCancellationAndOpenErrorIdentity(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	path := filepath.Join(t.TempDir(), "missing")
	access := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		_, err := os.ReadFile(r.Path)
		return cli.ResponseFile{}, fmt.Errorf("read missing response source: %w", err)
	})
	request := cli.InspectionRequest{
		Args:          []string{"@" + path},
		ResponseFiles: access,
	}
	_, err := app.Inspect(t.Context(), request)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open error identity=%v", err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("cancel before file acquisition")
	cancel(cause)
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@" + path},
		ResponseFiles: access,
	}
	_, err = app.Inspect(ctx, inspectionRequest)
	if !errors.Is(err, cause) {
		t.Fatalf("cancellation identity=%v", err)
	}
}
