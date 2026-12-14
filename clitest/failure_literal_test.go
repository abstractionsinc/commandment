package clitest_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

const reasonSecret = "EXPECTED_PROTECTED_REASON_4175"

func TestHelpDescriptionPreservesMultilineAndMultibyteLiterals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		actual string
	}{
		{
			name:   "newline",
			actual: "line\nnext",
		},
		{
			name:   "multibyte",
			actual: strings.Repeat("界", 300), //nolint:gosmopolitan // Multibyte localization fixture is the semantic subject.
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type C struct{ V string }
			var page cli.HelpPage
			render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
			run := func(context.Context, *C) error { return nil }
			definition := cli.Definition[C]{
				Name: "tool",
				Help: cli.HelpConfig{
					Renderer: render,
				},
				Declare: func(b *cli.CommandBuilder[C]) {
					b.Flags.HelpGroup("Options", func(flags *cli.Flags[C]) { flags.String(&b.Config.V).Description(tc.actual).Long("value") })
				},
				Run: run,
			}
			app := clitest.Compile(t, definition)
			ctx := t.Context()
			request := cli.RunRequest{
				Args:   []string{"--help"},
				Stdout: io.Discard,
			}
			if err := app.Run(ctx, request); err != nil {
				t.Fatal(err)
			}
			var count int
			for _, g := range page.FlagGroups {
				if g.Title != "Options" {
					continue
				}
				for _, f := range g.Flags {
					count++
					if f.Description != tc.actual {
						t.Fatalf("fixture producer changed description: %q", f.Description)
					}
				}
			}
			if count != 1 {
				t.Fatal("bad premise")
			}
			locator := clitest.HelpFlagGroup("Options").Flag("--value")
			clitest.RequireHelpPresentation(t, page, locator.Description(tc.actual))
		})
	}
}

func TestHelpDescriptionPreservesUnicodeControlLiteral(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{{
				Description:   "\u0080",
				FlagSpellings: []cli.FlagSpellingID{1},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--value",
			},
		}},
	}
	locator := clitest.HelpFlagGroup("Options").Flag("--value")
	clitest.RequireHelpPresentation(t, page, locator.Description("\u0080"))
}

func TestDiagnosticReasonSensitivityAndPublicEquality(t *testing.T) {
	t.Parallel()
	for _, sensitive := range []bool{false, true} {
		name := "public"
		if sensitive {
			name = "sensitive"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type C struct{ Code string }
			parse := func(context.Context, []string) (string, error) {
				if sensitive {
					rejectionSpan := cli.Rejection.At(0, 0, 1)
					sensitivity := cli.Rejection.Sensitive()
					message := cli.Rejection.Message("code", "protected actual", rejectionSpan, sensitivity)
					return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
				}
				rejectionSpan := cli.Rejection.At(0, 0, 1)
				message := cli.Rejection.Message("code", "ordinary actual", rejectionSpan)
				return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
			}
			format := func(v string) []string { return []string{v} }
			language := cli.TokenLanguage[string]{
				Name:   "code",
				Count:  cli.Count.Exactly(1),
				Parse:  parse,
				Format: format,
			}
			run := func(context.Context, *C) error { return nil }
			definition := cli.Definition[C]{
				Name:    "tool",
				Declare: func(b *cli.CommandBuilder[C]) { b.Flags.Tokens(b.Values.String(&b.Config.Code), language).Long("code") },
				Run:     run,
			}
			app := clitest.Compile(t, definition)
			ctx := t.Context()
			request := cli.InspectionRequest{
				Args: []string{"--code", "x"},
			}
			res := clitest.Inspect(ctx, app, request)
			i, err := res.Inspection()
			if err == nil {
				t.Fatal("invalid real rejection premise (check 1): err is nil, want non-nil")
			}
			if len(i.Diagnostics) != 1 {
				t.Fatalf("invalid real rejection premise (check 2): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
			}
			if i.Diagnostics[0].Sensitive != sensitive {
				t.Fatal("invalid real rejection premise (check 3): i.Diagnostics[0].Sensitive != sensitive = true, want false")
			}
			if i.Diagnostics[0].InputRedacted != sensitive {
				t.Fatal("invalid real rejection premise (check 4): i.Diagnostics[0].InputRedacted != sensitive = true, want false")
			}
			if i.Diagnostics[0].Reason == reasonSecret {
				t.Fatal("invalid real rejection premise (check 5): i.Diagnostics[0].Reason == reasonSecret = true, want false")
			}

			locator := clitest.DiagnosticAt(0)
			res.Require(t, clitest.FailsWith(locator.Present()))
			if !sensitive {
				res.Require(t, clitest.FailsWith(locator.Reason(i.Diagnostics[0].Reason)))
			}
		})
	}
}

func TestCompletionDiagnosticReason(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	var producerCalls int
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					producerCalls++
					return cli.CompletionContribution{}, nil
				}
				term := form.String(&form.Config.Value, "value")
				term.CompleteBy(complete)
			})
		},
	}
	app := clitest.Compile(t, definition)
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:      request.Path,
			Revision: cli.Revision("r1"),
			Content:  []byte(" "),
		}
		return response, nil
	}
	request := cli.CompletionRequest{
		Args: []string{"@first", "@second", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				TotalSourceBytes: 1,
			},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err == nil {
		t.Fatal("response-file limit did not reject completion")
	}
	if producerCalls != 0 {
		t.Fatalf("completion producer ran %d times after response-file budget rejection, want none", producerCalls)
	}
	const reason = "total-source-bytes"
	diagnosticReport := cli.Diagnostics(err)
	views := []struct {
		name        string
		diagnostics []cli.Diagnostic
	}{
		{
			name:        "completion",
			diagnostics: completion.Diagnostics,
		},
		{
			name:        "error report",
			diagnostics: diagnosticReport.Diagnostics,
		},
	}
	for _, view := range views {
		var count int
		for _, diagnostic := range view.diagnostics {
			if diagnostic.Code != cli.DiagnosticResponseFileLimitExceeded {
				continue
			}
			count++
			if diagnostic.Reason != reason {
				t.Fatalf("%s diagnostic reason: got %q, want %q", view.name, diagnostic.Reason, reason)
			}
			if diagnostic.Sensitive {
				t.Fatalf("%s public response-file limit diagnostic is sensitive", view.name)
			}
			if diagnostic.InputRedacted {
				t.Fatalf("%s public response-file limit diagnostic redacts input", view.name)
			}
		}
		if count != 1 {
			t.Fatalf("%s response-file limit diagnostic count: got %d, want 1", view.name, count)
		}
	}
	locator := clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded)
	present := locator.Present()
	failure := clitest.FailsWith(present)
	failureChecks := []clitest.CompletionExpectation{
		failure,
		locator.Reason(reason),
	}
	proof.Require(t, failureChecks...)
	report := clitest.Diagnostics(err)
	reasonCheck := locator.Reason(reason)
	report.Require(t, reasonCheck)
}
