package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Source mapping and the exact failing component remain distinct for every
// input domain that can own a structured rejection.
func TestRejectionSourceMappingKeepsExactFailingComponent(t *testing.T) {
	t.Parallel()
	leaf := cli.Rejection.Message("invalid", "invalid input", cli.Rejection.At(0, 0, 1))
	reject := func() error { return &leaf }
	for _, test := range []struct {
		name     string
		route    string
		wantKind cli.InputKind
		wantDecl cli.DeclarationKind
	}{
		{name: "flag", route: "scalar", wantKind: cli.InputKindArguments, wantDecl: cli.DeclarationKindFlagSpelling},
		{name: "environment", route: "environment", wantKind: cli.InputKindEnvironment, wantDecl: cli.DeclarationKindEnvironmentInput},
		{name: "argument", route: "tokens", wantKind: cli.InputKindArguments, wantDecl: cli.DeclarationKindArgumentTerm},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			app := rejectionProofApplication(t, test.route, reject)
			in, err := app.Inspect(t.Context(), rejectionProofRequest(test.route))
			if err == nil || len(in.Diagnostics) != 1 {
				t.Fatalf("inspection = %v diagnostics=%+v", err, in.Diagnostics)
			}
			diagnostic := in.Diagnostics[0]
			source, ok := in.Sources[diagnostic.InputSource]
			if !ok || source.Kind != test.wantKind {
				t.Fatalf("source = %+v, want kind %v", source, test.wantKind)
			}
			if diagnostic.Span == nil || diagnostic.Span.Source != diagnostic.InputSource {
				t.Fatalf("primary span = %+v source=%v", diagnostic.Span, diagnostic.InputSource)
			}
			if diagnostic.Rejection == nil || len(diagnostic.Rejection.Spans) != 1 ||
				diagnostic.Rejection.Spans[0].Source != diagnostic.InputSource ||
				diagnostic.Rejection.Code != "invalid" {
				t.Fatalf("rejection = %+v", diagnostic.Rejection)
			}
			if diagnostic.Declaration.Kind != test.wantDecl {
				t.Fatalf("declaration = %+v, want %v", diagnostic.Declaration, test.wantDecl)
			}
			if diagnostic.Input != "x" || diagnostic.InputRedacted {
				t.Fatalf("input = %q redacted=%t", diagnostic.Input, diagnostic.InputRedacted)
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != 1 || report.Diagnostics[0].InputSource == diagnostic.InputSource && len(report.Sources) == 0 {
				t.Fatalf("standalone report lost source mapping: %+v", report)
			}
		})
	}

	t.Run("response", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value string }
		definition := cli.Definition[config]{
			Name: "response-mapping",
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				value := b.Values.String(&b.Config.Value)
				b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Tokens(value, "value", cli.TokenLanguage[string]{
						Name:   "value",
						Count:  cli.Count.Exactly(1),
						Parse:  func(context.Context, []string) (string, error) { return "", &leaf },
						Format: func(string) []string { return []string{"x"} },
					})
				})
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{
			Args: []string{"@source"},
			ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "source", Content: []byte("x")}, nil
			}},
		}
		in, err := app.Inspect(t.Context(), request)
		if err == nil || len(in.Diagnostics) != 1 {
			t.Fatalf("response inspection = %v diagnostics=%+v", err, in.Diagnostics)
		}
		diagnostic := in.Diagnostics[0]
		source := in.Sources[diagnostic.InputSource]
		if source.Kind != cli.InputKindResponseFile || source.Key != "source" {
			t.Fatalf("response source = %+v", source)
		}
		if diagnostic.Declaration.Kind != cli.DeclarationKindArgumentTerm ||
			diagnostic.Rejection == nil || len(diagnostic.Rejection.Spans) != 1 ||
			diagnostic.Rejection.Spans[0].Source != diagnostic.InputSource {
			t.Fatalf("response participant = %+v rejection=%+v", diagnostic, diagnostic.Rejection)
		}
	})
}

// A nested response range maps each selected span to its own source while the
// inner occurrence retains include ancestry; an unsound cross-source repair is
// not published.
func TestRejectionNestedResponseRangesKeepPerSourceSpans(t *testing.T) {
	t.Parallel()
	type config struct{ Pair string }
	definition := cli.Definition[config]{
		Name: "nested-response-range",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.ResponseFiles(true)
			value := b.Values.String(&b.Config.Pair)
			b.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(value, "pair", cli.TokenLanguage[string]{
					Name:  "pair",
					Count: cli.Count.Exactly(2),
					Parse: func(context.Context, []string) (string, error) {
						return "", cli.Rejection.Message("bad-pair", "pair invalid",
							cli.Rejection.Across(0, 1, 1, 1),
							cli.Rejection.ReplaceWith("A", "B"))
					},
					Format: func(string) []string { return []string{"A", "B"} },
				})
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	loads := 0
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@outer"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
			loads++
			switch request.Path {
			case "outer":
				return cli.ResponseFile{Key: "outer", IncludeBase: "virtual:dir", Content: []byte("alpha @inner")}, nil
			case "inner":
				if request.Base != "virtual:dir" {
					t.Errorf("inner base = %q, want virtual:dir", request.Base)
				}
				return cli.ResponseFile{Key: "inner", Content: []byte("beta")}, nil
			default:
				return cli.ResponseFile{}, errors.New("unexpected include")
			}
		}},
	}
	in, err := app.Inspect(t.Context(), inspectionRequest)
	if err == nil || len(in.Diagnostics) != 1 || loads != 2 {
		t.Fatalf("inspection = %v diagnostics=%+v loads=%d", err, in.Diagnostics, loads)
	}
	diagnostic := in.Diagnostics[0]
	if diagnostic.Rejection == nil || len(diagnostic.Rejection.Spans) != 2 {
		t.Fatalf("rejection spans = %+v", diagnostic.Rejection)
	}
	spans := diagnostic.Rejection.Spans
	if spans[0].Source == spans[1].Source {
		t.Fatalf("nested range flattened to one source: %+v", spans)
	}
	keys := map[string]bool{}
	for _, span := range spans {
		source := in.Sources[span.Source]
		keys[source.Key] = true
		if source.Kind != cli.InputKindResponseFile {
			t.Fatalf("span source = %+v", source)
		}
	}
	if !keys["outer"] || !keys["inner"] {
		t.Fatalf("span sources = %v, want outer and inner", keys)
	}
	if len(diagnostic.RepairIndexes) != 0 || len(in.Repairs) != 0 {
		t.Fatalf("cross-source range published unsound repair: diag=%+v repairs=%+v", diagnostic, in.Repairs)
	}
	innerToken := false
	for _, token := range in.Tokens {
		origin := in.Origins[token.Origin]
		if in.Sources[origin.Span.Source].Key != "inner" {
			continue
		}
		innerToken = true
		if len(origin.Parents) == 0 {
			t.Fatalf("inner range lost include ancestry: %+v", token)
		}
		parent := in.Origins[origin.Parents[0]]
		if in.Sources[parent.Span.Source].Key != "outer" {
			t.Fatalf("inner parent source = %+v", in.Sources[parent.Span.Source])
		}
	}
	if !innerToken {
		t.Fatalf("no inner-range token: %+v", in.Tokens)
	}
}

// A rejection mixed with cancellation is not a proven pure rejection tree; it
// remains operational parser failure with the cancellation cause preserved and
// no partial rejection diagnostics.
func TestRejectionClassificationComposesCancellation(t *testing.T) {
	t.Parallel()
	leaf := cli.Rejection.Message("invalid", "invalid", cli.Rejection.At(0, 0, 1))
	in, err := diagnosticTokenLanguageInspection(t.Context(), t, func(context.Context, []string) (string, error) {
		return "", errors.Join(context.Canceled, &leaf)
	}, "x")
	if err == nil || !errors.Is(err, context.Canceled) || !errors.Is(err, &leaf) {
		t.Fatalf("mixed cancellation cause = %v", err)
	}
	if len(in.Diagnostics) != 1 || in.Diagnostics[0].Code != cli.DiagnosticInputParserFailure || in.Diagnostics[0].Rejection != nil {
		t.Fatalf("mixed classification = %+v", in.Diagnostics)
	}
}
