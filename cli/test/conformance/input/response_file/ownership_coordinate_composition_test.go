package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestResponseAttachedPartialRange(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	for _, sensitive := range []bool{false, true} {
		name := "public"
		if sensitive {
			name = "sensitive"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			parses := 0
			codec := cli.ValueCodec[string]{Name: "partial", Parse: func(s string) (string, error) {
				parses++
				if s == "preA1post" {
					return s, nil
				}
				if s != "preZZpost" {
					t.Errorf("input=%q", s)
				}
				return "", cli.Rejection.Message("bad", "private bad", cli.Rejection.At(0, 3, 5), cli.Rejection.ReplaceWith("A1"))
			}, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()}
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				v := b.Values.Value(&b.Config.V, codec)
				if sensitive {
					v.Sensitive()
				}
				b.Flags.ValueFor(v).Long("out")
			}}
			app := clitest.Compile(t, definition)
			inner := "--out=\"preZZpost\""
			request := cli.InspectionRequest{Args: []string{"@outer"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				if r.Path == "outer" {
					return cli.ResponseFile{Key: "outer", Content: []byte("@inner")}, nil
				}
				return cli.ResponseFile{Key: "inner", Content: []byte(inner)}, nil
			}}}
			in, err := app.Inspect(t.Context(), request)
			if err == nil || parses != 1 || len(in.Diagnostics) != 1 {
				t.Fatalf("err=%v calls=%d diagnostics=%+v", err, parses, in.Diagnostics)
			}
			rep := cli.Diagnostics(err)
			if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].Code != cli.DiagnosticInvalidValue || rep.Diagnostics[0].Rejection == nil {
				t.Fatalf("report=%+v", rep)
			}
			d := rep.Diagnostics[0]
			if sensitive {
				if !d.Sensitive || !d.InputRedacted || d.Input != "" || len(rep.Repairs) != 0 {
					t.Errorf("redaction=%+v repairs=%+v", d, rep.Repairs)
				}
				return
			}
			if len(d.Rejection.Spans) != 1 {
				t.Fatalf("spans=%v", d.Rejection.Spans)
			}
			span := d.Rejection.Spans[0]
			if span.Entry != -1 || span.Start.Offset != 10 || span.End.Offset != 12 || rep.Sources[span.Source].Key != "inner" {
				t.Errorf("span=%+v source=%+v", span, rep.Sources[span.Source])
			}
			if len(rep.Repairs) != 1 || len(rep.Repairs[0].Sources) != 1 || len(rep.Repairs[0].Sources[0].TextEdits) != 1 {
				t.Fatalf("repairs=%+v", rep.Repairs)
			}
			edit := rep.Repairs[0].Sources[0].TextEdits[0]
			var replacement strings.Builder
			for _, p := range edit.Replacement {
				if p.Copy != nil {
					t.Fatal("unexpected copy")
				}
				replacement.WriteString(p.Literal)
			}
			inner = inner[:edit.Span.Start.Offset] + replacement.String() + inner[edit.Span.End.Offset:]
			parses = 0
			_, err = app.Inspect(t.Context(), request)
			if err != nil || parses != 1 {
				t.Errorf("edited=%q err=%v parses=%d", inner, err, parses)
			}
		})
	}
}

func TestResponseCrossSourceRepairOmitted(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	calls := 0
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.ResponseFiles(true)
		v := b.Values.String(&b.Config.V)
		b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
			f.Tokens(v, "value", cli.TokenLanguage[string]{Name: "cross", Count: cli.Count.Exactly(2), Parse: func(_ context.Context, ts []string) (string, error) {
				calls++
				return "", cli.Rejection.Message("cross", "bad", cli.Rejection.Across(0, 0, 1, len(ts[1])), cli.Rejection.ReplaceWith("A1"))
			}, Format: func(s string) []string { return []string{s, "B"} }})
		})
	}}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{Args: []string{"@one", "@two"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{Key: r.Path, Content: []byte("ZZ")}, nil
	}}}
	_, err := app.Inspect(t.Context(), request)
	if err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	rep := cli.Diagnostics(err)
	if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].Rejection == nil || len(rep.Diagnostics[0].Rejection.Spans) != 2 || len(rep.Repairs) != 0 {
		t.Fatalf("report=%+v", rep)
	}
	spans := rep.Diagnostics[0].Rejection.Spans
	if spans[0].Source == spans[1].Source {
		t.Fatalf("spans=%v", spans)
	}
}
