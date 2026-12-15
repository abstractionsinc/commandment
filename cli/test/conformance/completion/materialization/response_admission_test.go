package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompleteResponseBudgetAcrossContinuations(t *testing.T) {
	t.Parallel()
	type root struct{}
	type parent struct{}
	type child struct{ Values []string }
	definition := cli.Definition[root]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(r *cli.CommandBuilder[root]) {
			r.Subcommands.Command(cli.Command[parent]{
				Name: "serve",
				Declare: func(p *cli.CommandBuilder[parent]) {
					p.Dialect.ResponseFiles(false)
					for _, name := range []string{"alpha", "alpine"} {
						p.Subcommands.Command(cli.Command[child]{
							Name: name,
							Declare: func(c *cli.CommandBuilder[child]) {
								c.Dialect.ResponseFiles(true)
								values := c.Values.Sequence(&c.Config.Values, cli.Value.String())
								c.Arguments.Form(func(f *cli.ArgumentFormBuilder[child]) {
									f.Sequence(values, "value", cli.Count.ZeroOrMore())
								})
							},
						})
					}
					p.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						AppendArgs: []string{"@a"},
					})
					p.Shortcut(cli.CommandShortcut{
						Name:       "twice",
						AppendArgs: []string{"@a", "@a"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name    string
		limits  cli.ResponseFileLimits
		content string
		nested  bool
		repeat  bool
		reason  string
	}{
		{
			name: "shared-token-exact",
			limits: cli.ResponseFileLimits{
				TotalTokens: 1,
			},
			content: "one",
		},
		{
			name: "shared-include-exact",
			limits: cli.ResponseFileLimits{
				IncludeReferences: 1,
			},
			content: "one",
		},
		{name: "tokens-rejected", limits: cli.ResponseFileLimits{TotalTokens: 1}, content: "one two", reason: "total-tokens"},
		{name: "tokens-exact", limits: cli.ResponseFileLimits{TotalTokens: 2}, content: "one two"},
		{name: "tokens-unlimited", content: "one two"},
		{name: "source-bytes-rejected", limits: cli.ResponseFileLimits{TotalSourceBytes: 5}, content: "@b", nested: true, reason: "total-source-bytes"},
		{name: "source-bytes-exact", limits: cli.ResponseFileLimits{TotalSourceBytes: 6}, content: "@b", nested: true},
		{name: "source-bytes-unlimited", content: "@b", nested: true},
		{name: "include-rejected", limits: cli.ResponseFileLimits{IncludeReferences: 1}, content: "@b", nested: true, reason: "include-references"},
		{name: "include-exact", limits: cli.ResponseFileLimits{IncludeReferences: 2}, content: "@b", nested: true},
		{name: "token-bytes-rejected", limits: cli.ResponseFileLimits{TokenBytes: 2}, content: "one", reason: "token-bytes"},
		{name: "token-bytes-exact", limits: cli.ResponseFileLimits{TokenBytes: 3}, content: "one"},
		{name: "distinct-token-rejected", limits: cli.ResponseFileLimits{TotalTokens: 1}, content: "one", repeat: true, reason: "total-tokens"},
		{name: "distinct-token-exact", limits: cli.ResponseFileLimits{TotalTokens: 2}, content: "one", repeat: true},
		{name: "distinct-include-rejected", limits: cli.ResponseFileLimits{IncludeReferences: 1}, content: "one", repeat: true, reason: "include-references"},
		{name: "distinct-include-exact", limits: cli.ResponseFileLimits{IncludeReferences: 2}, content: "one", repeat: true},
		{name: "same-source-exact", limits: cli.ResponseFileLimits{TotalSourceBytes: 3}, content: "one", repeat: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var loads []string
			shortcut := "quick"
			if tc.repeat {
				shortcut = "twice"
			}
			load := func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, r.Path)
				text := tc.content
				if tc.nested && r.Path == "b" {
					text = "long"
				}
				response := cli.ResponseFile{
					Key:     r.Path,
					Content: []byte(text),
				}
				return response, nil
			}
			cursor := cli.CompletionCursor{
				Argument: 1,
				Byte:     1,
			}
			limits := cli.AnalysisLimits{
				ResponseFiles: tc.limits,
			}
			access := cli.ResponseFileAccess{
				Load: load,
			}
			request := cli.CompletionRequest{
				Args:          []string{shortcut, "a"},
				Cursor:        cursor,
				Limits:        limits,
				ResponseFiles: access,
			}
			result, err := app.Complete(t.Context(), request)
			wantLoads := []string{"a"}
			if tc.nested && tc.reason != "include-references" {
				wantLoads = append(wantLoads, "b")
			}
			if tc.repeat && tc.reason != "include-references" {
				wantLoads = append(wantLoads, "a")
			}
			if !slices.Equal(loads, wantLoads) {
				t.Fatalf("loads = %v, want %v", loads, wantLoads)
			}
			if tc.reason == "" {
				if err != nil || result.Partial || len(result.Items) != 2 || result.Items[0].Value != "alpha" || result.Items[1].Value != "alpine" {
					t.Fatalf("items = %+v, partial = %t, error = %v; want both candidates", result.Items, result.Partial, err)
				}
				return
			}
			if err == nil || !result.Partial || len(result.Items) != 0 {
				t.Fatalf("budget-rejected continuation offered: items = %+v, partial = %t, error = %v", result.Items, result.Partial, err)
			}
			if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticResponseFileLimitExceeded || result.Diagnostics[0].Reason != tc.reason {
				t.Fatalf("diagnostics = %+v, want one %s failure", result.Diagnostics, tc.reason)
			}
		})
	}
}

// The first continuation expands @b to no tokens. The second interprets the
// same lexeme literally. A charge for the frame or its first token is not a
// charge for the new ordinary-token occurrence.
func TestCompleteResponseTokenChargesFollowRecognition(t *testing.T) {
	t.Parallel()
	type root struct{}
	type parent struct{}
	type child struct{}
	type leaf struct{ Values []string }
	for _, tc := range []struct {
		name         string
		includeFirst bool
		limits       cli.ResponseFileLimits
		nested       string
		reason       string
		loads        []string
	}{
		{name: "new-literal-rejected", includeFirst: true, limits: cli.ResponseFileLimits{TotalTokens: 1}, reason: "total-tokens", loads: []string{"a", "b"}},
		{name: "new-literal-admitted", includeFirst: true, limits: cli.ResponseFileLimits{TotalTokens: 2}, loads: []string{"a", "b"}},
		{name: "independent-token-rejection", limits: cli.ResponseFileLimits{TotalTokens: 2}, nested: "three", reason: "total-tokens", loads: []string{"a", "b"}},
		{name: "independent-include-rejection", limits: cli.ResponseFileLimits{IncludeReferences: 1}, nested: "three", reason: "include-references", loads: []string{"a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[root]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(r *cli.CommandBuilder[root]) {
					r.Subcommands.Command(cli.Command[parent]{
						Name: "serve",
						Declare: func(p *cli.CommandBuilder[parent]) {
							p.Dialect.ResponseFiles(false)
							for _, name := range []string{"alpha", "alpine", "alps"} {
								p.Subcommands.Command(cli.Command[child]{
									Name: name,
									Declare: func(c *cli.CommandBuilder[child]) {
										c.Dialect.ResponseFiles(true)
										c.Subcommands.Command(cli.Command[leaf]{
											Name: "sub",
											Declare: func(l *cli.CommandBuilder[leaf]) {
												l.Dialect.ResponseFiles((name != "alpine") == tc.includeFirst)
												values := l.Values.Sequence(&l.Config.Values, cli.Value.String())
												l.Arguments.Form(func(f *cli.ArgumentFormBuilder[leaf]) {
													f.Sequence(values, "value", cli.Count.ZeroOrMore())
												})
											},
										})
									},
								})
							}
							p.Shortcut(cli.CommandShortcut{
								Name:       "quick",
								AppendArgs: []string{"@a"},
							})
						},
					})
				},
			}
			app := clitest.Compile(t, definition)
			var loads []string
			request := cli.CompletionRequest{
				Args:   []string{"quick", "a"},
				Cursor: cli.CompletionCursor{Argument: 1, Byte: 1},
				Limits: cli.AnalysisLimits{ResponseFiles: tc.limits},
				ResponseFiles: cli.ResponseFileAccess{
					Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
						loads = append(loads, r.Path)
						file := cli.ResponseFile{Key: r.Path}
						if r.Path == "a" {
							file.Content = []byte("sub @b")
						} else {
							file.Content = []byte(tc.nested)
						}
						return file, nil
					},
				},
			}
			result, err := app.Complete(t.Context(), request)
			if !slices.Equal(loads, tc.loads) {
				t.Fatalf("loads = %v, want %v", loads, tc.loads)
			}
			want := []string{"alpha", "alps"}
			if tc.reason == "" {
				want = []string{"alpha", "alpine", "alps"}
			}
			var actual []string
			for _, item := range result.Items {
				actual = append(actual, item.Value)
			}
			if !slices.Equal(actual, want) {
				t.Fatalf("items = %v, want %v", actual, want)
			}
			if tc.reason == "" {
				if err != nil || result.Partial {
					t.Fatalf("partial = %t, error = %v; want complete success", result.Partial, err)
				}
				return
			}
			if err == nil || !result.Partial || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticResponseFileLimitExceeded || result.Diagnostics[0].Reason != tc.reason {
				t.Fatalf("partial = %t, error = %v, diagnostics = %+v; want one %s failure", result.Partial, err, result.Diagnostics, tc.reason)
			}
		})
	}
}

// Independently explored continuations may demand different include occurrences
// that resolve to the same logical key. The shared ledger, not a branch's
// accepted source map, must enforce snapshot equality and unique bytes.
func TestCompleteResponseSnapshotAcrossIndependentContinuations(t *testing.T) {
	t.Parallel()
	type root struct{}
	type parent struct{}
	type child struct{}
	type sub struct{}
	type leaf struct{ Values []string }
	definition := cli.Definition[root]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(r *cli.CommandBuilder[root]) {
			r.Subcommands.Command(cli.Command[parent]{
				Name: "serve",
				Declare: func(p *cli.CommandBuilder[parent]) {
					p.Dialect.ResponseFiles(false)
					for _, name := range []string{"alpha", "alpine"} {
						p.Subcommands.Command(cli.Command[child]{
							Name: name,
							Declare: func(c *cli.CommandBuilder[child]) {
								c.Dialect.ResponseFiles(true)
								c.Subcommands.Command(cli.Command[sub]{
									Name: "sub",
									Declare: func(s *cli.CommandBuilder[sub]) {
										first := name == "alpha"
										s.Dialect.ResponseFiles(first)
										leafName := "@b"
										if first {
											leafName = "leaf"
										}
										s.Subcommands.Command(cli.Command[leaf]{
											Name: leafName,
											Declare: func(l *cli.CommandBuilder[leaf]) {
												l.Dialect.ResponseFiles(!first)
												values := l.Values.Sequence(&l.Config.Values, cli.Value.String())
												l.Arguments.Form(func(f *cli.ArgumentFormBuilder[leaf]) {
													f.Sequence(values, "value", cli.Count.ZeroOrMore())
												})
											},
										})
									},
								})
							},
						})
					}
					p.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						AppendArgs: []string{"@a"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name    string
		content string
		limit   int
		invalid bool
	}{
		{name: "equal", content: "leaf"},
		{name: "exact unique bytes", content: "leaf", limit: len("sub @b @c") + len("leaf")},
		{name: "contradictory", content: "else", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var loads []string
			completionRequest := cli.CompletionRequest{
				Args:   []string{"quick", "a"},
				Cursor: cli.CompletionCursor{Argument: 1, Byte: 1},
				Limits: cli.AnalysisLimits{ResponseFiles: cli.ResponseFileLimits{TotalSourceBytes: tc.limit}},
				ResponseFiles: cli.ResponseFileAccess{
					Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
						loads = append(loads, request.Path)
						switch request.Path {
						case "a":
							return cli.ResponseFile{Key: "a", Content: []byte("sub @b @c")}, nil
						case "b":
							return cli.ResponseFile{Key: "shared", Content: []byte("leaf")}, nil
						case "c":
							return cli.ResponseFile{Key: "shared", Content: []byte(tc.content)}, nil
						default:
							t.Fatalf("unexpected load: %s", request.Path)
							return cli.ResponseFile{}, nil
						}
					},
				},
			}
			result, err := app.Complete(t.Context(), completionRequest)
			if !slices.Equal(loads, []string{"a", "b", "c"}) {
				t.Fatalf("loads = %v, want a, b, c", loads)
			}
			want := []string{"alpha", "alpine"}
			if tc.invalid {
				want = []string{"alpha"}
			}
			var actual []string
			for _, item := range result.Items {
				actual = append(actual, item.Value)
			}
			if !slices.Equal(actual, want) {
				t.Fatalf("items = %v, want %v, error = %v", actual, want, err)
			}
			if tc.invalid {
				if err == nil || !result.Partial || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidResponseFileSource {
					t.Fatalf("partial = %t, diagnostics = %+v, error = %v; want invalid source", result.Partial, result.Diagnostics, err)
				}
			} else if err != nil || result.Partial {
				t.Fatalf("partial = %t, error = %v; want complete success", result.Partial, err)
			}
		})
	}
}
