package conformance

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestShortcutHiddenHelpEffectOrder(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	for _, help := range []bool{false, true} {
		for _, beyond := range []bool{false, true} {
			name := "ordinary"
			if help {
				name = "help"
			}
			if beyond {
				name += "/available-help-after-include"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				var loads, observed []string
				helpCalls := 0
				definition := cli.Definition[struct{}]{Name: "proof", Help: cli.HelpConfig{Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) { //nolint:dupl // Independent fixture shares response-help shape; route assertions differ.
					helpCalls++
					return "help", nil
				}}, Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Dialect.ResponseFiles(true)
					root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(b *cli.CommandBuilder[config]) {
						b.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"@fixed"}})
						b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Strings(&f.Config.Args, "arg", cli.Count.ZeroOrMore()) })
					}, Run: func(_ context.Context, c *config) error { observed = slices.Clone(c.Args); return nil }})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads = append(loads, r.Path)
					text := "fixed-value"
					if r.Path == "residual" {
						text = "user-value"
						if help {
							text = "--help"
						}
					}
					return cli.ResponseFile{Key: r.Path, Content: []byte(text)}, nil
				}}
				args := []string{"quick", "@residual"}
				if beyond {
					args = append(args, "--help")
				}
				request := cli.RunRequest{Args: args, ResponseFiles: access, Stdout: io.Discard}
				err = app.Run(t.Context(), request)
				want := "user-value"
				if help {
					want = "--help"
				}
				expected := []string{"fixed-value", want}
				if beyond {
					expected = append(expected, "--help")
				}
				if err != nil || !slices.Equal(loads, []string{"fixed", "residual"}) || helpCalls != 0 || !slices.Equal(observed, expected) {
					t.Fatalf("loads=%v help=%d run=%v err=%v", loads, helpCalls, observed, err)
				}
			})
		}
	}
}

func TestShortcutHelpStopsAtProviderDemand(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	var trace []string
	definition := cli.Definition[struct{}]{
		Name: "proof",
		Help: cli.HelpConfig{Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
			trace = append(trace, "help")
			return "help", nil
		}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.ResponseFiles(true)
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(b *cli.CommandBuilder[config]) {
					mode := b.Values.String(&b.Config.Mode)
					b.Values.Default(mode, "initial")
					b.Flags.ValueFor(mode).Long("mode")
					b.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"@fixed"}})
					b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						value, _ := batch.Dependencies.Get(mode)
						trace = append(trace, "provider:"+value)
						batch.Command(cli.Command[struct{}]{Name: "leaf"})
						return nil
					}, mode)
				},
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		trace = append(trace, "load:"+r.Path)
		return cli.ResponseFile{Key: r.Path, Content: []byte("--mode=fixed")}, nil
	}}
	request := cli.RunRequest{Args: []string{"quick", "leaf", "--help"}, ResponseFiles: access, Stdout: io.Discard}
	err = app.Run(t.Context(), request)
	want := []string{"load:fixed", "provider:fixed", "help"}
	if err != nil || !slices.Equal(trace, want) {
		t.Fatalf("trace=%v want=%v err=%v", trace, want, err)
	}
}
