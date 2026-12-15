package conformance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseFileLimitsAdapterPreservesAllLimitFields(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			{
				Path: "one",
			}: {
				Key:      "one",
				Revision: cli.Revision("r1"),
				Content:  []byte("@two"),
			},
			{
				Path: "two",
			}: {
				Key:      "two",
				Revision: cli.Revision("r1"),
				Content:  []byte("--name value"),
			},
		},
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@one"},
		ResponseFiles: files.Access(),
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				Depth:             1,
				SourceBytes:       1024,
				TotalSourceBytes:  1024,
				TotalTokens:       100,
				TokenBytes:        1024,
				IncludeReferences: 10,
			},
		},
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Present()))
	inspectionRequestUnderTest := cli.InspectionRequest{
		Args:          []string{"@one"},
		ResponseFiles: files.Access(),
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				Depth:             10,
				SourceBytes:       1,
				TotalSourceBytes:  1024,
				TotalTokens:       100,
				TokenBytes:        1024,
				IncludeReferences: 10,
			},
		},
	}
	clitest.Inspect(t.Context(), app, inspectionRequestUnderTest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Present()))
}

func TestResponseFileDiagnosticFailurePreservesCauseAndLimitIdentity(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	sentinel := errors.New("load failed")
	request := cli.InspectionRequest{
		Args: []string{"@x"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{}, sentinel
			},
		},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()))
	_, err := proof.Inspection()
	if !errors.Is(err, sentinel) {
		t.Fatalf("load failure err=%v, want cause %v", err, sentinel)
	}

	files := clitest.ResponseFiles{
		Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
			{
				Path: "x",
			}: {
				Key:      "x",
				Revision: cli.Revision("r1"),
				Content:  []byte("0123456789"),
			},
		},
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@x"},
		ResponseFiles: files.Access(),
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				Depth:             10,
				SourceBytes:       2,
				TotalSourceBytes:  20,
				TotalTokens:       20,
				TokenBytes:        20,
				IncludeReferences: 20,
			},
		},
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Present()))
}

func TestExpandResponseArgumentsSharesSiblingCumulativeResponseBudgets(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	access := cli.ResponseFileAccess{
		Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
			file := cli.ResponseFile{
				Key:      r.Path,
				Revision: cli.Revision("r1"),
				Content:  []byte("1234567890"),
			}
			return file, nil
		},
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@one", "@two"},
		ResponseFiles: access,
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				Depth:             10,
				SourceBytes:       100,
				TotalSourceBytes:  15,
				TotalTokens:       100,
				TokenBytes:        100,
				IncludeReferences: 10,
			},
		},
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded).Present()))
}

func TestResponseExpansionEnforcesEveryFiniteBudget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		limits cli.ResponseFileLimits
		files  clitest.ResponseFiles
		reason string
	}{
		{
			name: "source bytes",
			limits: cli.ResponseFileLimits{
				SourceBytes: 1,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("ab"),
					},
				},
			},
			reason: "source-bytes",
		},
		{
			name: "total source bytes",
			limits: cli.ResponseFileLimits{
				TotalSourceBytes: 2,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("@a"),
					},
					{
						Path: "a",
					}: {
						Key:     "a",
						Content: []byte("xx"),
					},
				},
			},
			reason: "total-source-bytes",
		},
		{
			name: "token bytes",
			limits: cli.ResponseFileLimits{
				TokenBytes: 1,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("ab"),
					},
				},
			},
			reason: "token-bytes",
		},
		{
			name: "total tokens",
			limits: cli.ResponseFileLimits{
				TotalTokens: 1,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("a b"),
					},
				},
			},
			reason: "total-tokens",
		},
		{
			name: "include references",
			limits: cli.ResponseFileLimits{
				IncludeReferences: 1,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("@a"),
					},
					{
						Path: "a",
					}: {
						Key: "a",
					},
				},
			},
			reason: "include-references",
		},
		{
			name: "depth",
			limits: cli.ResponseFileLimits{
				Depth: 1,
			},
			files: clitest.ResponseFiles{
				Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
					{
						Path: "root",
					}: {
						Key:     "root",
						Content: []byte("@a"),
					},
					{
						Path: "a",
					}: {
						Key: "a",
					},
				},
			},
			reason: "depth",
		},
	}
	app := cutoverResponseApp(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			diagnostic := clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded)
			inspectionRequest := cli.InspectionRequest{
				Args:          []string{"@root"},
				ResponseFiles: test.files.Access(),
				Limits: cli.AnalysisLimits{
					ResponseFiles: test.limits,
				},
			}
			clitest.Inspect(t.Context(), app, inspectionRequest).Require(t, clitest.FailsWith(diagnostic.Present(), diagnostic.Reason(test.reason)))
		})
	}
}

func TestResponseFileDefaultAcceptsDeepSourceThroughPublicInspection(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	const depth = 24 // previously rejected by the implicit depth-16 quota
	var loads int
	access := cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		loads++
		n, err := strconv.Atoi(request.Path)
		if err != nil {
			return cli.ResponseFile{}, fmt.Errorf("parse response-file ordinal: %w", err)
		}
		content := "--name accepted"
		if n+1 < depth {
			content = "@" + strconv.Itoa(n+1)
		}
		return cli.ResponseFile{
			Key:     request.Path,
			Content: []byte(content),
		}, nil
	}}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@0"},
		ResponseFiles: access,
	}
	inspection, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil || inspection.Status != cli.InspectionStatusReady || loads != depth {
		t.Fatalf("default unrestricted response files: status=%v loads=%d error=%v", inspection.Status, loads, err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"@0"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			n, err := strconv.Atoi(request.Path)
			if err != nil {
				return cli.ResponseFile{}, fmt.Errorf("parse nested response-file ordinal: %w", err)
			}
			content := "--name accepted"
			if n+1 < depth {
				content = "@" + strconv.Itoa(n+1)
			}
			return cli.ResponseFile{
				Key:     request.Path,
				Content: []byte(content),
			}, nil
		}},
	}).Require(t, clitest.TokenAt(depth+1).Text("accepted"))
}

// These cases carry the former cli-package response-file session invariants
// through the public inspection boundary. No implementation session is exposed.
func TestResponseFileFiniteAndUnlimitedLimitBoundaries(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	sources := map[string]string{"root": "@child", "child": "--name ok"}
	load := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		content, ok := sources[r.Path]
		if !ok {
			return cli.ResponseFile{}, errors.New("unexpected response source")
		}
		return cli.ResponseFile{
			Key:     r.Path,
			Content: []byte(content),
		}, nil
	}}
	tests := []struct {
		name, reason string
		set          func(*cli.ResponseFileLimits, int)
		below, exact int
	}{
		{
			name:   "depth",
			reason: "depth",
			set:    func(l *cli.ResponseFileLimits, n int) { l.Depth = n },
			below:  1,
			exact:  2,
		},
		{
			name:   "source bytes",
			reason: "source-bytes",
			set:    func(l *cli.ResponseFileLimits, n int) { l.SourceBytes = n },
			below:  8,
			exact:  9,
		},
		{
			name:   "total unique source bytes",
			reason: "total-source-bytes",
			set:    func(l *cli.ResponseFileLimits, n int) { l.TotalSourceBytes = n },
			below:  14,
			exact:  15,
		},
		{
			name:   "total tokens",
			reason: "total-tokens",
			set:    func(l *cli.ResponseFileLimits, n int) { l.TotalTokens = n },
			below:  1,
			exact:  2,
		},
		{
			name:   "token bytes",
			reason: "token-bytes",
			set:    func(l *cli.ResponseFileLimits, n int) { l.TokenBytes = n },
			below:  5,
			exact:  6,
		},
		{
			name:   "include references",
			reason: "include-references",
			set:    func(l *cli.ResponseFileLimits, n int) { l.IncludeReferences = n },
			below:  1,
			exact:  2,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, setting := range []struct {
				name        string
				limit       int
				wantFailure bool
			}{{
				name:        "unlimited",
				limit:       0,
				wantFailure: false,
			}, {
				name:        "below",
				limit:       tc.below,
				wantFailure: true,
			}, {
				name:        "exact",
				limit:       tc.exact,
				wantFailure: false,
			}} {
				t.Run(setting.name, func(t *testing.T) {
					t.Parallel()
					var limits cli.ResponseFileLimits
					tc.set(&limits, setting.limit)
					request := cli.InspectionRequest{
						Args:          []string{"@root"},
						ResponseFiles: load,
						Limits: cli.AnalysisLimits{
							ResponseFiles: limits,
						},
					}
					inspected, err := app.Inspect(t.Context(), request)
					if !setting.wantFailure {
						if err != nil || inspected.Status != cli.InspectionStatusReady {
							t.Fatalf("limit=%+v: status=%v err=%v", limits, inspected.Status, err)
						}
						return
					}
					if err == nil {
						t.Fatalf("limit=%+v: expected failure", limits)
					}
					report := cli.Diagnostics(err)
					found := false
					for _, diagnostic := range report.Diagnostics {
						if diagnostic.Code == cli.DiagnosticResponseFileLimitExceeded && diagnostic.Reason == tc.reason {
							found = true
						}
					}
					if !found {
						t.Fatalf("limit=%+v error=%v report=%+v; want %s", limits, err, report, tc.reason)
					}
				})
			}
		})
	}
}

// Exceeding a response-file budget is a structured failure: no truncated
// include contribution becomes an accepted successful result.
func TestResponseFileLimitFailurePublishesNoTruncatedInclude(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	loads := 0
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@root"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			loads++
			return cli.ResponseFile{
				Key:      request.Path,
				Revision: cli.Revision("r1"),
				Content:  []byte("--name ok"),
			}, nil
		}},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{SourceBytes: 3},
		},
	}
	inspection, err := app.Inspect(t.Context(), inspectionRequest)
	if err == nil {
		t.Fatal("over-budget response source was accepted")
	}
	if loads != 1 {
		t.Fatalf("loader calls = %d, want one attempted acquisition", loads)
	}
	if inspection.Status == cli.InspectionStatusReady {
		t.Fatalf("over-budget inspection published ready status: %#v", inspection)
	}
	if len(inspection.Tokens) != 0 {
		t.Fatalf("over-budget inspection published truncated tokens: %#v", inspection.Tokens)
	}
	found := false
	for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
		if diagnostic.Code == cli.DiagnosticResponseFileLimitExceeded && diagnostic.Reason == "source-bytes" {
			found = true
		}
	}
	if !found {
		t.Fatalf("error = %v, want structured source-bytes limit diagnostic", err)
	}
}

// A zero field is unlimited, not an old finite implicit quota. Explicitly zero
// every limit and cross the former implicit depth bound.
func TestResponseFileZeroLimitsImposeNoQuota(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	const depth = 24 // previously rejected by the implicit depth-16 quota
	var loads int
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		loads++
		n, err := strconv.Atoi(request.Path)
		if err != nil {
			return cli.ResponseFile{}, fmt.Errorf("parse response-file ordinal: %w", err)
		}
		content := "--name accepted"
		if n+1 < depth {
			content = "@" + strconv.Itoa(n+1)
		}
		return cli.ResponseFile{
			Key:      request.Path,
			Revision: cli.Revision("r1"),
			Content:  []byte(content),
		}, nil
	}
	limits := cli.ResponseFileLimits{}
	if limits != (cli.ResponseFileLimits{}) {
		t.Fatalf("zero limit fixture = %#v", limits)
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@0"},
		ResponseFiles: cli.ResponseFileAccess{Load: load},
		Limits:        cli.AnalysisLimits{ResponseFiles: limits},
	}
	inspection, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil || inspection.Status != cli.InspectionStatusReady || loads != depth {
		t.Fatalf("zero limits: status=%v loads=%d error=%v, want ready after %d loads", inspection.Status, loads, err, depth)
	}
	if !slices.ContainsFunc(inspection.Tokens, func(token cli.TokenInspection) bool { return token.Text == "accepted" }) {
		t.Fatalf("zero-limit tokens = %#v, want accepted terminal token", inspection.Tokens)
	}
}

func TestResponseFileRejectsEveryNegativeLimit(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	// Establish that this fixture is a usable source and valid invocation.
	// Otherwise every negative-limit case could pass on an unrelated error.
	validLoads := 0
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@file"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			validLoads++
			return cli.ResponseFile{Key: request.Path, Revision: cli.Revision("r1"), Content: []byte("--name valid")}, nil
		}},
	}
	valid, validErr := app.Inspect(t.Context(), inspectionRequest)
	if validErr != nil || valid.Status != cli.InspectionStatusReady || validLoads != 1 {
		t.Fatalf("valid response source: status=%v err=%v loads=%d, want Ready with one Load", valid.Status, validErr, validLoads)
	}
	cases := []struct {
		name string
		set  func(*cli.ResponseFileLimits)
	}{
		{
			name: "depth",
			set:  func(l *cli.ResponseFileLimits) { l.Depth = -1 },
		},
		{
			name: "source bytes",
			set:  func(l *cli.ResponseFileLimits) { l.SourceBytes = -1 },
		},
		{
			name: "total bytes",
			set:  func(l *cli.ResponseFileLimits) { l.TotalSourceBytes = -1 },
		},
		{
			name: "tokens",
			set:  func(l *cli.ResponseFileLimits) { l.TotalTokens = -1 },
		},
		{
			name: "token bytes",
			set:  func(l *cli.ResponseFileLimits) { l.TokenBytes = -1 },
		},
		{
			name: "references",
			set:  func(l *cli.ResponseFileLimits) { l.IncludeReferences = -1 },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var limits cli.ResponseFileLimits
			tc.set(&limits)
			loads := 0
			inspectionRequest := cli.InspectionRequest{
				Args: []string{"@file"},
				ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					return cli.ResponseFile{Key: request.Path, Revision: cli.Revision("r1"), Content: []byte("--name valid")}, nil
				}},
				Limits: cli.AnalysisLimits{
					ResponseFiles: limits,
				},
			}
			_, err := app.Inspect(t.Context(), inspectionRequest)
			if err == nil {
				t.Fatalf("negative limit %+v was accepted", limits)
			}
			if loads != 0 {
				t.Fatalf("invalid limits called loader %d times, want rejection before acquisition", loads)
			}
			for _, d := range cli.Diagnostics(err).Diagnostics {
				if d.Code == cli.DiagnosticResponseFileLoadFailure {
					t.Fatalf("invalid limit was misclassified as loader failure: %#v", d)
				}
			}
		})
	}
}

func requireResponseLimitReason(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected response-file limit %q", reason)
	}
	for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
		if diagnostic.Code == cli.DiagnosticResponseFileLimitExceeded && diagnostic.Reason == reason {
			return
		}
	}
	t.Fatalf("error=%v, want response-file limit %q", err, reason)
}

func TestResponseFilePositiveTotalSourcePreReadAndReason(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	for _, tc := range []struct {
		name   string
		limits cli.ResponseFileLimits
		want   string
	}{
		{
			name: "total only",
			limits: cli.ResponseFileLimits{
				TotalSourceBytes: 3,
			},
			want: "total-source-bytes",
		},
		{
			name: "total smaller",
			limits: cli.ResponseFileLimits{
				SourceBytes:      8,
				TotalSourceBytes: 3,
			},
			want: "total-source-bytes",
		},
		{
			name: "source smaller",
			limits: cli.ResponseFileLimits{
				SourceBytes:      3,
				TotalSourceBytes: 8,
			},
			want: "source-bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			request := cli.InspectionRequest{Args: []string{"@file"}, Limits: cli.AnalysisLimits{
				ResponseFiles: tc.limits,
			}, ResponseFiles: responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{
					Key:     r.Path,
					Content: []byte("1234"),
				}, nil
			})}
			_, err := app.Inspect(t.Context(), request)
			requireResponseLimitReason(t, err, tc.want)
		})
	}
}

func TestResponseFileBoundedReaderExactAndOverrun(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	for _, tc := range []struct {
		name, content string
		limit         int
		wantError     bool
	}{
		{
			name:      "below",
			content:   "abc",
			limit:     4,
			wantError: false,
		}, {
			name:      "exact",
			content:   "abcd",
			limit:     4,
			wantError: false,
		}, {
			name:      "over",
			content:   "abcde",
			limit:     4,
			wantError: true,
		}, {
			name:      "largest positive",
			content:   "abcde",
			limit:     math.MaxInt,
			wantError: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var err error
			request := cli.InspectionRequest{Args: []string{"@file"}, Limits: cli.AnalysisLimits{
				ResponseFiles: cli.ResponseFileLimits{
					SourceBytes: tc.limit,
				},
			}, ResponseFiles: responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{
					Key:     r.Path,
					Content: []byte(tc.content),
				}, nil
			})}
			_, err = app.Inspect(t.Context(), request)
			if tc.wantError {
				requireResponseLimitReason(t, err, "source-bytes")
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResponseFileAcquisitionLimitKeepsExactPositiveSelection(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	for _, limits := range []cli.ResponseFileLimits{{}, {
		SourceBytes: 3,
	}, {
		TotalSourceBytes: 3,
	}, {
		SourceBytes:      8,
		TotalSourceBytes: 3,
	}, {
		SourceBytes:      3,
		TotalSourceBytes: 8,
	}, {
		SourceBytes: math.MaxInt,
	}, {
		TotalSourceBytes: math.MaxInt,
	}} {
		content := "abcde"
		want := ""
		switch {
		case limits.SourceBytes > 0 && limits.SourceBytes < len(content):
			want = "source-bytes"
		case limits.TotalSourceBytes > 0 && limits.TotalSourceBytes < len(content):
			want = "total-source-bytes"
		}
		request := cli.InspectionRequest{Args: []string{"@file"}, Limits: cli.AnalysisLimits{
			ResponseFiles: limits,
		}, ResponseFiles: responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{
				Key:     r.Path,
				Content: []byte(content),
			}, nil
		})}
		_, err := app.Inspect(t.Context(), request)
		if want != "" {
			requireResponseLimitReason(t, err, want)
		} else if err != nil {
			t.Fatalf("limits=%+v: %v", limits, err)
		}
	}
}

func TestResponseFileCustomLoaderPositiveBudgetBeforeCopy(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	payload := []byte("abcdef")
	calls := 0
	file := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls++
		if r.Path != "file" {
			t.Errorf("request path=%q", r.Path)
		}
		return cli.ResponseFile{
			Key:       "logical",
			Revision:  cli.Revision("rev"),
			Content:   payload,
			Sensitive: true,
		}, nil
	})
	request := cli.InspectionRequest{
		Args: []string{"@file"},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				SourceBytes: 5,
			},
		},
		ResponseFiles: file,
	}
	_, err := app.Inspect(t.Context(), request)
	requireResponseLimitReason(t, err, "source-bytes")
	payload = payload[:5]
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@file"},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				SourceBytes: 5,
			},
		},
		ResponseFiles: file,
	}
	result, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil || result.Status != cli.InspectionStatusReady || calls != 2 {
		t.Fatalf("accepted callback calls=%d status=%v err=%v", calls, result.Status, err)
	}
	payload[0] = 'X'
	for _, token := range result.Tokens {
		if token.Text == "Xbcde" {
			t.Fatal("accepted token aliases host buffer")
		}
	}
}

func TestResponseFileRepeatedSourceDoesNotConsumeUniqueBudgetTwice(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	file := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		if r.Path == "root" {
			return cli.ResponseFile{
				Key:     r.Path,
				Content: []byte("@same @same"),
			}, nil
		}
		return cli.ResponseFile{
			Key:      "same",
			Revision: cli.Revision("r1"),
			Content:  []byte("ab"),
		}, nil
	})
	request := cli.InspectionRequest{
		Args: []string{"@root"},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				TotalSourceBytes:  len("@same @same") + len("ab"),
				IncludeReferences: 3,
			},
		},
		ResponseFiles: file,
	}
	result, err := app.Inspect(t.Context(), request)
	if err != nil || result.Status != cli.InspectionStatusReady {
		t.Fatalf("deduplicated source count status=%v err=%v", result.Status, err)
	}
}

func TestResponseFilePositiveBudgetThroughPublicFrontends(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	ran := false
	app := responseFileMustCompilePublic(t, cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		root.Dialect.ResponseFiles(true)
		root.Flags.String(&root.Config.Name).Long("name")
	}, Run: func(context.Context, *config) error { ran = true; return nil }})
	body := "--name leaf"
	load := responseFileAccess(func(r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{
			Key:     r.Path,
			Content: []byte(body),
		}, nil
	})
	limits := cli.AnalysisLimits{
		ResponseFiles: cli.ResponseFileLimits{
			SourceBytes: len(body) - 1,
		},
	}
	request := cli.InspectionRequest{
		Args:          []string{"@file"},
		ResponseFiles: load,
		Limits:        limits,
	}
	_, err := app.Inspect(t.Context(), request)
	requireResponseLimitReason(t, err, "source-bytes")
	runRequest := cli.RunRequest{
		Args:          []string{"@file"},
		ResponseFiles: load,
		Limits:        limits,
	}
	err = app.Run(t.Context(), runRequest)
	requireResponseLimitReason(t, err, "source-bytes")
	if ran {
		t.Fatal("Run after failed response stage")
	}
	completionRequest := cli.CompletionRequest{
		Args: []string{"@file", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		ResponseFiles: load,
		Limits:        limits,
	}
	_, err = app.Complete(t.Context(), completionRequest)
	requireResponseLimitReason(t, err, "source-bytes")
	limits.ResponseFiles.SourceBytes = len(body)
	if err := app.Run(t.Context(), cli.RunRequest{
		Args:          []string{"@file"},
		ResponseFiles: load,
		Limits:        limits,
	}); err != nil || !ran {
		t.Fatalf("exact positive run error=%v ran=%v", err, ran)
	}
}
