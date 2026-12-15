package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestShortcutHelpRequiresResponseAdmission(t *testing.T) {
	t.Parallel()
	cause := errors.New("fixed response failure")
	for _, tc := range []struct {
		name       string
		limits     cli.ResponseFileLimits
		fail, help bool
		nested     bool
	}{
		{name: "exact", limits: cli.ResponseFileLimits{TotalTokens: 2, TokenBytes: 6}, help: true},
		{name: "total", limits: cli.ResponseFileLimits{TotalTokens: 1}},
		{name: "total-failure", limits: cli.ResponseFileLimits{TotalTokens: 1}, fail: true},
		{name: "bytes-failure", limits: cli.ResponseFileLimits{TokenBytes: 5}, fail: true},
		{name: "nested-exact", limits: cli.ResponseFileLimits{TotalTokens: 2}, help: true, nested: true},
		{name: "nested-exhausted", limits: cli.ResponseFileLimits{TotalTokens: 1}, fail: true, nested: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var loads []string
			help, runs := 0, 0
			definition := cli.Definition[struct{}]{Name: "proof", Help: cli.HelpConfig{Renderer: func(context.Context, cli.HelpPage, cli.TextFormat) (string, error) { help++; return "help", nil }}, Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.ResponseFiles(true)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child", Declare: func(b *cli.CommandBuilder[struct{}]) {
					b.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"@fixed"}})
				}, Run: func(context.Context, *struct{}) error { runs++; return nil }})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, r.Path)
				if r.Path == "outer" {
					if tc.nested {
						return cli.ResponseFile{Key: r.Path, Content: []byte("@inner --help")}, nil
					}
					return cli.ResponseFile{Key: r.Path, Content: []byte("quick --help")}, nil
				}
				if r.Path == "inner" {
					return cli.ResponseFile{Key: r.Path, Content: []byte("quick")}, nil
				}
				if tc.fail {
					return cli.ResponseFile{}, cause
				}
				return cli.ResponseFile{Key: r.Path}, nil
			}}
			request := cli.RunRequest{Args: []string{"@outer"}, Limits: cli.AnalysisLimits{ResponseFiles: tc.limits}, ResponseFiles: access, Stdout: io.Discard}
			err = app.Run(t.Context(), request)
			wantLoads := []string{"outer"}
			if tc.nested {
				wantLoads = append(wantLoads, "inner")
			}
			if tc.help {
				if err != nil || help != 1 || runs != 0 || !slices.Equal(loads, wantLoads) {
					t.Fatalf("loads=%v help=%d runs=%d err=%v", loads, help, runs, err)
				}
				return
			}
			if err == nil || help != 0 || runs != 0 || !slices.Equal(loads, append(wantLoads, "fixed")) || errors.Is(err, cause) != tc.fail {
				t.Fatalf("loads=%v help=%d runs=%d err=%v", loads, help, runs, err)
			}
		})
	}
}
