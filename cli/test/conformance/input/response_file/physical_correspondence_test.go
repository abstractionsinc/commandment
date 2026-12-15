package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseCoordinates(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	for _, tc := range []struct {
		name, raw, decoded, replacement string
		start, end                      int
		wantEdit                        bool
	}{
		{"plain", "ZZ", "ZZ", "A1", 0, 2, true},
		{"empty double quote", `""`, "", "A1", 1, 1, true},
		{"empty single quote", `''`, "", "A1", 1, 1, true},
		{"empty concatenation", `""''`, "", "A1", 1, 1, true},
		{"quoted", "\"ZZ\"", "ZZ", "A1", 1, 3, true},
		{"escaped", "Z\\Z", "ZZ", "A1", 0, 3, true},
		{"single quote", "'ZZ'", "ZZ", "A1", 1, 3, true},
		{"continuation", "Z\\\nZ", "ZZ", "A1", 0, 4, true},
		{"mixed quotes", "Z\"Z\"", "ZZ", "A1", 0, 3, false},
		{"utf8", "\"é\"", "é", "A1", 1, 3, true},
		{"unsafe replacement", "ZZ", "ZZ", "A 1", 0, 2, false},
		{"include marker", "ZZ", "ZZ", "@file", 0, 2, false},
		{"marker escape", "@@ZZ", "@ZZ", "A1", 1, 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parses := 0
			definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				v := b.Values.String(&b.Config.V)
				b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
					f.Tokens(v, "value", cli.TokenLanguage[string]{Name: "proof", Count: cli.Count.Exactly(1), Parse: func(_ context.Context, text []string) (string, error) {
						parses++
						if text[0] == tc.replacement {
							return text[0], nil
						}
						if text[0] != tc.decoded {
							t.Errorf("decoded %q want %q", text[0], tc.decoded)
						}
						return "", cli.Rejection.Message("bad", "bad", cli.Rejection.At(0, 0, len(text[0])), cli.Rejection.ReplaceWith(tc.replacement))
					}, Format: func(s string) []string { return []string{s} }})
				})
			}}
			app := clitest.Compile(t, definition)
			raw := tc.raw
			req := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "file", Location: "virtual:file", Content: []byte(raw)}, nil
			}}}
			in, err := app.Inspect(t.Context(), req)
			if err == nil || parses != 1 || len(in.Diagnostics) != 1 {
				t.Fatalf("err=%v parses=%d diagnostics=%+v", err, parses, in.Diagnostics)
			}
			rep := cli.Diagnostics(err)
			if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].Code != cli.DiagnosticInvalidValue || rep.Diagnostics[0].Rejection == nil {
				t.Fatalf("report=%+v", rep)
			}
			spans := rep.Diagnostics[0].Rejection.Spans
			if len(spans) != 1 || spans[0].Start.Offset != tc.start || spans[0].End.Offset != tc.end {
				t.Errorf("spans=%+v want %d..%d", spans, tc.start, tc.end)
			}
			if !tc.wantEdit {
				if len(rep.Repairs) != 0 {
					t.Errorf("unsound edit: %+v", rep.Repairs)
				}
				return
			}
			if len(rep.Repairs) != 1 || len(rep.Repairs[0].Sources) != 1 || len(rep.Repairs[0].Sources[0].TextEdits) != 1 {
				t.Fatalf("repairs=%+v", rep.Repairs)
			}
			edit := rep.Repairs[0].Sources[0].TextEdits[0]
			if edit.Span.Entry != -1 || edit.Span.Start.Offset != tc.start || edit.Span.End.Offset != tc.end {
				t.Errorf("edit=%+v", edit)
			}
			if src := rep.Sources[edit.Span.Source]; src.Revision == (cli.InputRevision{}) || src.Kind != cli.InputKindResponseFile {
				t.Errorf("source=%+v", src)
			}
			var replacement strings.Builder
			for _, part := range edit.Replacement {
				if part.Copy != nil {
					t.Fatal("unexpected copy")
				}
				replacement.WriteString(part.Literal)
			}
			raw = raw[:edit.Span.Start.Offset] + replacement.String() + raw[edit.Span.End.Offset:]
			parses = 0
			_, err = app.Inspect(t.Context(), req)
			if err != nil || parses != 1 {
				t.Errorf("reparse %q err=%v calls=%d", raw, err, parses)
			}
		})
	}
}
