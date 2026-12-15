package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Acquisition decisions use the selected shortcut's actual logical prefix.
// The same profile selector must govern direct and response-owned selectors.
func TestShortcutResponseFrontierProfiles(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile string
		Args    []string
	}
	for _, enabled := range []bool{false, true} {
		name := "disable"
		target, initial := "off", "on"
		if enabled {
			name = "enable"
			target, initial = "on", "off"
		}
		for _, route := range []string{"direct", "response", "nested", "response-fixed"} {
			for _, frontend := range []string{"run", "inspect", "complete"} {
				t.Run(name+"/"+route+"/"+frontend, func(t *testing.T) {
					t.Parallel()
					var observed config
					var loads []string
					runs := 0
					fixed := []string{"--profile=" + target}
					if route == "response-fixed" {
						fixed = append(fixed, "@fixed")
					}
					definition := cli.Definition[struct{}]{
						Name: "proof",
						Help: cli.HelpConfig{Disabled: true},
						Declare: func(root *cli.CommandBuilder[struct{}]) {
							root.Dialect.ResponseFiles(true)
							root.Subcommands.Command(cli.Command[config]{
								Name: "child",
								Declare: func(b *cli.CommandBuilder[config]) {
									language := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
										d.Value("on", "on")
										d.Value("off", "off")
									})
									selector := b.Values.Value(&b.Config.Profile, language)
									b.Values.Default(selector, initial)
									b.Flags.ValueFor(selector).Occurrences(cli.Count.Optional()).Long("profile")
									b.Profiles.Switch(selector, func(cases *cli.GrammarProfileCases[config, string]) {
										cases.Case("on", func(c *cli.CommandBuilder[config]) { c.Dialect.ResponseFiles(true) })
										cases.Case("off", func(c *cli.CommandBuilder[config]) { c.Dialect.ResponseFiles(false) })
									})
									b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Strings(&f.Config.Args, "arg", cli.Count.ZeroOrMore()) })
									b.Shortcut(cli.CommandShortcut{Name: "quick", Args: fixed})
								},
								Run: func(_ context.Context, c *config) error { runs++; observed = *c; return nil },
							})
						},
					}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatalf("fixture Compile: %v", err)
					}
					access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
						loads = append(loads, r.Path)
						content := map[string]string{"root": "quick @file", "outer": "@root", "file": "leaf", "fixed": "fixed-value"}
						text, ok := content[r.Path]
						if !ok {
							t.Fatalf("unexpected response path %s", r.Path)
						}
						return cli.ResponseFile{Key: r.Path, Content: []byte(text)}, nil
					}}
					args := []string{"quick", "@file"}
					var wantLoads []string
					switch route {
					case "response", "response-fixed":
						args = []string{"@root"}
						wantLoads = []string{"root"}
					case "nested":
						args = []string{"@outer"}
						wantLoads = []string{"outer", "root"}
					}
					wantArg := "@file"
					var wantArgs []string
					if route == "response-fixed" {
						fixedArg := "@fixed"
						if enabled {
							wantLoads = append(wantLoads, "fixed")
							fixedArg = "fixed-value"
						}
						wantArgs = append(wantArgs, fixedArg)
					}
					if enabled {
						wantLoads = append(wantLoads, "file")
						wantArg = "leaf"
					}
					wantArgs = append(wantArgs, wantArg)
					switch frontend {
					case "run":
						request := cli.RunRequest{Args: args, ResponseFiles: access}
						err = app.Run(t.Context(), request)
						if runs != 1 || observed.Profile != target || !slices.Equal(observed.Args, wantArgs) {
							t.Errorf("run=%d config=%+v", runs, observed)
						}
					case "inspect":
						var in cli.Inspection
						request := cli.InspectionRequest{Args: args, ResponseFiles: access}
						in, err = app.Inspect(t.Context(), request)
						if in.Status != cli.InspectionStatusReady {
							t.Errorf("status=%v", in.Status)
						}
						command := in.Commands[in.Selection.Command.Selected]
						if command.Name != "child" || command.Dialect == nil || command.Dialect.ResponseFiles != enabled {
							t.Errorf("selected command=%+v", command)
						}
					case "complete":
						args = append(args, "")
						var result cli.Completion
						request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}, ResponseFiles: access}
						result, err = app.Complete(t.Context(), request)
						if result.Partial {
							t.Errorf("partial completion: %v", result.Diagnostics)
						}
					}
					if err != nil || !slices.Equal(loads, wantLoads) {
						t.Fatalf("loads=%v want=%v err=%v", loads, wantLoads, err)
					}
					if frontend != "run" && runs != 0 {
						t.Fatal("non-run frontend executed handler")
					}
				})
			}
		}
	}
}

func TestShortcutResponseFrontierAppendAndRollback(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	for _, route := range []string{"direct", "response"} {
		for _, failing := range []bool{false, true} {
			name := "accept"
			if failing {
				name = "discard"
			}
			t.Run(route+"/"+name, func(t *testing.T) {
				t.Parallel()
				var observed []string
				var loads []string
				cause := errors.New("fixed source failed")
				definition := cli.Definition[struct{}]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Dialect.ResponseFiles(true)
					root.Subcommands.Command(cli.Command[struct{}]{Name: "outer", Declare: func(b *cli.CommandBuilder[struct{}]) {
						b.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@outer-tail"}})
						b.Subcommands.Command(cli.Command[config]{Name: "inner", Declare: func(c *cli.CommandBuilder[config]) {
							c.Shortcut(cli.CommandShortcut{Name: "fast", Args: []string{"@fixed"}, AppendArgs: []string{"@inner-tail"}})
							c.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Strings(&f.Config.Args, "arg", cli.Count.ZeroOrMore()) })
						}, Run: func(_ context.Context, c *config) error { observed = slices.Clone(c.Args); return nil }})
					}})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads = append(loads, r.Path)
					if failing && r.Path == "fixed" {
						return cli.ResponseFile{}, cause
					}
					content := map[string]string{"root": "quick fast @@literal @residual", "fixed": "first", "residual": "middle", "inner-tail": "inner", "outer-tail": "outer"}
					text, ok := content[r.Path]
					if !ok {
						t.Fatalf("unexpected load %q", r.Path)
					}
					return cli.ResponseFile{Key: r.Path, Content: []byte(text)}, nil
				}}
				args := []string{"quick", "fast", "@@literal", "@residual"}
				var wantLoads []string
				if route == "response" {
					args = []string{"@root"}
					wantLoads = append(wantLoads, "root")
				}
				wantLoads = append(wantLoads, "fixed")
				assertRollback := func() {
					request := cli.InspectionRequest{Args: args, ResponseFiles: access}
					in, err := app.Inspect(t.Context(), request)
					if !errors.Is(err, cause) || in.Status != cli.InspectionStatusRejected {
						t.Errorf("rollback status=%v err=%v", in.Status, err)
					}
					if route == "response" {
						for _, source := range in.Sources {
							if source.Kind == cli.InputKindShortcut || source.Kind == cli.InputKindResponseFile {
								t.Errorf("discarded source published: %+v", source)
							}
						}
					}
				}
				if failing {
					assertRollback()
				} else {
					wantLoads = append(wantLoads, "residual", "inner-tail", "outer-tail")
					request := cli.RunRequest{Args: args, ResponseFiles: access}
					err = app.Run(t.Context(), request)
					want := []string{"first", "@literal", "middle", "inner", "outer"}
					if err != nil || !slices.Equal(observed, want) {
						t.Errorf("args=%v want=%v err=%v", observed, want, err)
					}
				}
				if !slices.Equal(loads, wantLoads) {
					t.Fatalf("loads=%v want=%v", loads, wantLoads)
				}
			})
		}
	}
}

func TestShortcutResponseFrontierHelp(t *testing.T) {
	t.Parallel()
	type config struct{ Args []string }
	for _, route := range []string{"direct", "response", "later-response", "end-options", "action-conflict"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			var observed []string
			var helpCalls int
			definition := cli.Definition[struct{}]{Name: "proof", Help: cli.HelpConfig{Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) { //nolint:dupl // Independent fixture shares response-help shape; route assertions differ.
				helpCalls++
				return "help", nil
			}}, Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Dialect.ResponseFiles(true)
				root.Subcommands.Command(cli.Command[config]{Name: "child", Declare: func(b *cli.CommandBuilder[config]) {
					b.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"fixed"}})
					b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Strings(&f.Config.Args, "arg", cli.Count.ZeroOrMore()) })
				}, Run: func(_ context.Context, c *config) error { observed = slices.Clone(c.Args); return nil }})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"quick", "--help"}
			content := "quick --help"
			switch route {
			case "response":
				args = []string{"@file"}
			case "later-response":
				args = []string{"quick", "@file"}
				content = "--help"
			case "end-options":
				args = []string{"quick", "--", "--help"}
			case "action-conflict":
				args = []string{"quick", "--help", "--help"}
			}
			access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: r.Path, Content: []byte(content)}, nil
			}}
			request := cli.RunRequest{Args: args, ResponseFiles: access, Stdout: io.Discard}
			err = app.Run(t.Context(), request)
			if route == "action-conflict" {
				if err == nil || helpCalls != 0 || len(observed) != 0 {
					t.Fatalf("run=%v help=%d err=%v", observed, helpCalls, err)
				}
				for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
					if diagnostic.Code != cli.DiagnosticActionConflict {
						t.Fatalf("diagnostic code=%v, want action conflict", diagnostic.Code)
					}
				}
				return
			}
			if route == "end-options" || route == "later-response" {
				if err != nil || helpCalls != 0 || !slices.Equal(observed, []string{"fixed", "--help"}) {
					t.Fatalf("run=%v help=%d err=%v", observed, helpCalls, err)
				}
				return
			}
			if err != nil || helpCalls != 1 || len(observed) != 0 {
				t.Fatalf("run=%v help=%d err=%v", observed, helpCalls, err)
			}
			inspectionRequest := cli.InspectionRequest{Args: args, ResponseFiles: access}
			in, err := app.Inspect(t.Context(), inspectionRequest)
			if err != nil {
				t.Fatal(err)
			}
			for _, source := range in.Sources {
				if source.Kind == cli.InputKindShortcut {
					t.Errorf("Help applied shortcut input: %+v", source)
				}
			}
		})
	}
}
