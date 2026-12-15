package conformance

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestResponseFilePortableTextLanguageIndependentOfHostShell(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	// Comments apply only at physical-line start. There is no shell expansion;
	// adjacent quoted fragments join, and quoted empty text is a real token.
	content := []byte("  # comment\r\n'foo bar'\"baz\" $HOME ~/*.txt word#literal \"\" \\#escaped")
	request := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{Key: r.Path, Content: content}, nil
	}}}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("portable response text status=%v err=%v", in.Status, err)
	}
	got := []string{}
	for _, token := range in.Tokens {
		if token.Role == cli.TokenRolePositional {
			got = append(got, token.Text)
		}
	}
	want := []string{"foo barbaz", "$HOME", "~/*.txt", "word#literal", "", "#escaped"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded argument tokens=%q want=%q; all=%#v", got, want, in.Tokens)
	}

	// A removed backslash-newline is not an empty quoted token. Both the
	// decoded token sequence and its exact positive token budget must agree.
	t.Run("line continuations do not create or charge a token", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name, ending string
		}{
			{name: "LF", ending: "\n"},
			{name: "CR", ending: "\r"},
			{name: "CRLF", ending: "\r\n"},
		} {
			for _, budget := range []struct {
				name  string
				limit int
			}{
				{name: "unlimited", limit: 0},
				{name: "exactly two", limit: 2},
			} {
				t.Run(tc.name+"/"+budget.name, func(t *testing.T) {
					t.Parallel()
					content := []byte("alpha \\" + tc.ending + " beta")
					request := cli.InspectionRequest{
						Args: []string{"@file"},
						Limits: cli.AnalysisLimits{ResponseFiles: cli.ResponseFileLimits{
							TotalTokens: budget.limit,
						}},
						ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
							return cli.ResponseFile{Key: r.Path, Content: content}, nil
						}},
					}
					in, err := app.Inspect(t.Context(), request)
					if err != nil || in.Status != cli.InspectionStatusReady {
						t.Fatalf("continuation %s/%s: status=%v err=%v", tc.name, budget.name, in.Status, err)
					}
					var decoded []string
					for _, token := range in.Tokens {
						if token.Role == cli.TokenRolePositional {
							decoded = append(decoded, token.Text)
						}
					}
					if want := []string{"alpha", "beta"}; !reflect.DeepEqual(decoded, want) {
						t.Fatalf("continuation %s/%s: tokens=%q want=%q", tc.name, budget.name, decoded, want)
					}
				})
			}
		}
	})
}

func TestResponseFileQuotedIncludeMarkerStillSelectsSource(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	calls := []string{}
	request := cli.InspectionRequest{Args: []string{"@outer"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls = append(calls, r.Path)
		switch r.Path {
		case "outer":
			return cli.ResponseFile{Key: "outer", Content: []byte("'@inner' @@literal \\@escaped")}, nil
		case "inner":
			return cli.ResponseFile{Key: "inner", Content: []byte("resolved")}, nil
		default:
			return cli.ResponseFile{}, errors.New("unexpected include")
		}
	}}}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("quoted marker status=%v err=%v", in.Status, err)
	}
	if !reflect.DeepEqual(calls, []string{"outer", "inner"}) {
		t.Fatalf("loader paths=%q", calls)
	}
	got := []string{}
	for _, tok := range in.Tokens {
		if tok.Role == cli.TokenRolePositional {
			got = append(got, tok.Text)
		}
	}
	if !reflect.DeepEqual(got, []string{"resolved", "@literal", "@escaped"}) {
		t.Fatalf("literal versus include tokens=%q, all=%#v", got, in.Tokens)
	}
}

// The response-file text grammar accepts a single leading UTF-8 BOM but
// never publishes an invalid include's successfully decoded prefix.
func TestResponseFileTextRejectsInvalidBOMNULAndUTF8WithoutPublishingTokens(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	inspect := func(content []byte) (cli.Inspection, error) {
		request := cli.InspectionRequest{
			Args: []string{"@file"},
			ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: r.Path, Content: content}, nil
			}},
		}
		return app.Inspect(t.Context(), request)
	}
	const bom = "\xef\xbb\xbf"
	valid, err := inspect([]byte(bom + "alpha beta"))
	if err != nil || valid.Status != cli.InspectionStatusReady {
		t.Fatalf("single leading BOM: status=%v err=%v", valid.Status, err)
	}
	var decoded []string
	for _, tok := range valid.Tokens {
		if tok.Role == cli.TokenRolePositional {
			decoded = append(decoded, tok.Text)
		}
	}
	if want := []string{"alpha", "beta"}; !reflect.DeepEqual(decoded, want) {
		t.Fatalf("leading BOM tokens=%q, want %q", decoded, want)
	}

	for _, tc := range []struct {
		name    string
		content []byte
	}{
		{name: "embedded BOM", content: []byte("alpha " + bom + " beta")},
		{name: "repeated leading BOM", content: []byte(bom + bom + "alpha")},
		{name: "NUL outside quotes", content: []byte("alpha \x00 beta")},
		{name: "NUL inside quotes", content: []byte("alpha \"be\x00ta\"")},
		{name: "invalid UTF-8", content: []byte{'a', 'l', 'p', 'h', 'a', ' ', 0xff}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result, err := inspect(tc.content)
			if err == nil {
				t.Fatalf("invalid response content accepted: %q", tc.content)
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != cli.DiagnosticInvalidResponseFile {
				t.Fatalf("invalid response content diagnostic = %#v", report)
			}
			for _, tok := range result.Tokens {
				if tok.Role == cli.TokenRolePositional {
					t.Fatalf("invalid include published positional token %q: %#v", tok.Text, result.Tokens)
				}
			}
		})
	}
}
