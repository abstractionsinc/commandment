package conformance

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestProviderRejectedOutputLocator(t *testing.T) {
	t.Parallel()
	cause := errors.New("callback failure")
	type build func(*cli.CommandBatch[struct{}]) error
	cases := []struct {
		name            string
		builds          []build
		want            []*cli.CommandProviderOutputLocator
		callbackFailure bool
	}{
		{name: "missing alias", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"}, cli.Source.Key("source-key"), cli.Source.Location("source-location"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryAlias, Key: "source-key", Location: "source-location"}}},
		{name: "protected shortcut", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Shortcut(cli.CommandPath{"absent"}, cli.CommandShortcut{Name: "broken", Args: []string{"--help"}}, cli.Source.Key("secret"), cli.Source.Location("protected"), cli.Source.Sensitive())
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Kind: cli.CommandEntryShortcut, Redacted: true}}},
		{name: "multiple missing", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Alias(cli.CommandPath{"absent-one"}, cli.CommandAlias{Name: "broken-one"})
			b.Alias(cli.CommandPath{"absent-two"}, cli.CommandAlias{Name: "broken-two"})
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{nil}},
		{name: "static collision", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[struct{}]{Name: "static"}, cli.Source.Key("conflict"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "conflict"}}},
		{name: "peer collision", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[struct{}]{Name: "collide"}, cli.Source.Key("first"))
			return nil
		}, func(b *cli.CommandBatch[struct{}]) error {
			b.Alias(cli.CommandPath{"static"}, cli.CommandAlias{Name: "collide"}, cli.Source.Key("second"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "first"}, {Kind: cli.CommandEntryAlias, Key: "second"}}},
		{name: "supplier loss", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "lost"})
			b.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "broken"})
			return nil
		}, func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Alias(cli.CommandPath{"lost"}, cli.CommandAlias{Name: "dependent"}, cli.Source.Location("target-edge"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryAlias}, {Index: 1, Kind: cli.CommandEntryAlias, Location: "target-edge"}}},
		{name: "callback failure", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"}, cli.Source.Key("not-subject"))
			return cause
		}}, want: []*cli.CommandProviderOutputLocator{nil}, callbackFailure: true},
		{name: "invalid command", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "valid"})
			b.Command(cli.Command[struct{}]{}, cli.Source.Key("invalid-command"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "invalid-command"}}},
		{name: "invalid alias target", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Alias(cli.CommandPath{}, cli.CommandAlias{Name: "broken"}, cli.Source.Location("invalid-target"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Kind: cli.CommandEntryAlias, Location: "invalid-target"}}},
		{name: "invalid shortcut target", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "valid"})
			b.Shortcut(cli.CommandPath{}, cli.CommandShortcut{Name: "broken"}, cli.Source.Key("secret"), cli.Source.Sensitive())
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryShortcut, Redacted: true}}},
		{name: "late repeated default", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			first := b.Command(cli.Command[struct{}]{Name: "first"}, cli.Source.Key("late-default"))
			b.Command(cli.Command[struct{}]{Name: "second"})
			first.Default().Default()
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Kind: cli.CommandEntryCanonical, Key: "late-default"}}},
		{name: "multiple draft rejections", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Alias(cli.CommandPath{}, cli.CommandAlias{Name: "one"})
			b.Shortcut(cli.CommandPath{}, cli.CommandShortcut{Name: "two"})
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{nil}},
		{name: "callback outranks draft rejection", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Alias(cli.CommandPath{}, cli.CommandAlias{Name: "one"})
			return cause
		}}, want: []*cli.CommandProviderOutputLocator{nil}, callbackFailure: true},
		{name: "nested grammar conflict", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			type config struct{ A, B bool }
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[config]{Name: "bad", Declare: func(c *cli.CommandBuilder[config]) {
				c.Flags.Bool(&c.Config.A).Long("dup")
				c.Flags.Bool(&c.Config.B).Long("dup")
			}}, cli.Source.Key("grammar"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "grammar"}}},
		{name: "duplicate profile case", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			type config struct{ Profile string }
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[config]{Name: "bad", Declare: func(c *cli.CommandBuilder[config]) {
				profile := c.Values.String(&c.Config.Profile)
				c.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("same", func(*cli.CommandBuilder[config]) {})
					cases.Case("same", func(*cli.CommandBuilder[config]) {})
				})
			}}, cli.Source.Key("profile"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "profile"}}},
		{name: "conflicting help groups", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			type config struct{ A, B bool }
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[config]{Name: "bad", Declare: func(c *cli.CommandBuilder[config]) {
				c.Flags.HelpGroup("Options", func(f *cli.Flags[config]) { f.Bool(&c.Config.A).Long("alpha") })
				c.Flags.HelpGroup("Options", func(f *cli.Flags[config]) { f.Bool(&c.Config.B).Long("beta") }).OrderByName()
			}}, cli.Source.Key("groups"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "groups"}}},
		{name: "empty nested shortcut", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[struct{}]{Name: "bad", Declare: func(c *cli.CommandBuilder[struct{}]) {
				c.Shortcut(cli.CommandShortcut{Name: "empty"})
			}}, cli.Source.Key("shortcut"))
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "shortcut"}}},
		{name: "multiple nested grammar conflicts", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			type config struct{ A, B bool }
			for _, name := range []string{"bad-one", "bad-two"} {
				b.Command(cli.Command[config]{Name: name, Declare: func(c *cli.CommandBuilder[config]) {
					c.Flags.Bool(&c.Config.A).Long("dup")
					c.Flags.Bool(&c.Config.B).Long("dup")
				}})
			}
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{nil}},
		{name: "peer default conflict", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "discarded"})
			b.Command(cli.Command[struct{}]{Name: "first"}, cli.Source.Key("first-default")).Default()
			return nil
		}, func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "second"}, cli.Source.Key("second-default")).Default()
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{{Index: 1, Kind: cli.CommandEntryCanonical, Key: "first-default"}, {Kind: cli.CommandEntryCanonical, Key: "second-default"}}},
		{name: "intrinsic default conflict", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "first"}).Default()
			b.Command(cli.Command[struct{}]{Name: "second"}).Default()
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{nil}},
		{name: "intrinsic collision", builds: []build{func(b *cli.CommandBatch[struct{}]) error {
			b.Command(cli.Command[struct{}]{Name: "duplicate"})
			b.Command(cli.Command[struct{}]{Name: "duplicate"})
			return nil
		}}, want: []*cli.CommandProviderOutputLocator{nil}},
	}
	for _, tc := range cases {
		for _, operation := range []string{"Run", "Inspect", "Complete"} {
			t.Run(tc.name+"/"+operation, func(t *testing.T) {
				t.Parallel()
				calls := make([]int, len(tc.builds)+1)
				definition := cli.Definition[struct{}]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.Command(cli.Command[struct{}]{Name: "static"})
					for index, authored := range tc.builds {
						root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[struct{}]) error { calls[index]++; return authored(b) })
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[struct{}]) error {
						calls[len(tc.builds)]++
						b.Command(cli.Command[struct{}]{Name: "peer", Run: func(context.Context, *struct{}) error { t.Error("handler ran"); return nil }})
						return nil
					})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				var embedded []cli.Diagnostic
				switch operation {
				case "Run":
					err = app.Run(t.Context(), cli.RunRequest{Args: []string{"peer"}})
				case "Inspect":
					var r cli.Inspection
					r, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"peer"}})
					embedded = r.Diagnostics
					if r.Status != cli.InspectionStatusRejected || r.Truncated {
						t.Errorf("status=%v truncated=%t", r.Status, r.Truncated)
					}
				case "Complete":
					var r cli.Completion
					request := cli.CompletionRequest{Args: []string{"peer"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 4}}
					r, err = app.Complete(t.Context(), request)
					embedded = r.Diagnostics
					if !r.Partial || r.DiagnosticsTruncated {
						t.Errorf("partial=%t diagnostic truncation=%t", r.Partial, r.DiagnosticsTruncated)
					}
				}
				if err == nil || errors.Is(err, cause) != tc.callbackFailure {
					t.Errorf("err=%v", err)
				}
				for index, count := range calls {
					if count != 1 {
						t.Errorf("provider %d calls=%d", index, count)
					}
				}
				check := func(diagnostics []cli.Diagnostic) {
					t.Helper()
					if len(diagnostics) != len(tc.want) {
						t.Fatalf("diagnostics=%#v, want %d", diagnostics, len(tc.want))
					}
					for index, want := range tc.want {
						d := diagnostics[index]
						code := cli.DiagnosticInvalidCommandBatch
						if tc.callbackFailure {
							code = cli.DiagnosticCommandProviderFailure
						}
						if d.Code != code || d.Provider == 0 || !reflect.DeepEqual(d.ProviderOutput, want) || d.Declaration != (cli.DeclarationIdentity{}) {
							t.Errorf("diagnostic %d code=%v provider=%v output=%+v declaration=%+v; want output=%+v", index, d.Code, d.Provider, d.ProviderOutput, d.Declaration, want)
						}
					}
				}
				check(cli.Diagnostics(err).Diagnostics)
				if operation != "Run" {
					check(embedded)
				}
			})
		}
	}
}

func TestProviderValidationRetainsOutputLocator(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, kind := range []string{"shortcut default", "nested default", "nested valid default", "nested resolution", "signal policy"} {
		for _, operation := range []string{"Run", "Inspect", "Complete"} {
			t.Run(kind+"/"+operation, func(t *testing.T) {
				t.Parallel()
				calls := 0
				want := &cli.CommandProviderOutputLocator{Index: 1, Kind: cli.CommandEntryCanonical, Key: kind}
				if kind == "shortcut default" {
					want.Kind = cli.CommandEntryShortcut
				}
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
					domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("known", "known") })
					value := root.Values.Value(&root.Config.Value, domain)
					root.Subcommands.Command(cli.Command[struct{}]{Name: "peer"})
					var plain cli.Signal
					if kind == "signal policy" {
						source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "plain", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
							t.Error("source opened")
							return cli.SignalStream[string]{}, errors.New("unexpected open")
						}}
						registered := root.Signals.Source(source)
						plain = registered.Signal("plain")
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[config]) error {
						calls++
						b.Command(cli.Command[struct{}]{Name: "discarded"})
						if kind == "shortcut default" {
							b.Shortcut(cli.CommandPath{"peer"}, cli.CommandShortcut{Name: "bad"}, cli.Source.Key(kind)).Default(value, "unknown")
							return nil
						}
						b.Command(cli.Command[config]{Name: "bad", Declare: func(c *cli.CommandBuilder[config]) {
							switch kind {
							case "nested default":
								c.Values.Default(value, "unknown")
							case "nested valid default":
								c.Values.Default(value, "known")
							case "nested resolution":
								c.Values.ResolveWith(value, cli.Value.KeepFirst())
							case "signal policy":
								c.Signals.Policy(c.Signals.Match.On(plain).Each(), c.Signals.Action.Reraise())
							}
						}}, cli.Source.Key(kind))
						return nil
					})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				var embedded []cli.Diagnostic
				switch operation {
				case "Run":
					err = app.Run(t.Context(), cli.RunRequest{Args: []string{"peer"}})
				case "Inspect":
					var result cli.Inspection
					result, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"peer"}})
					embedded = result.Diagnostics
				case "Complete":
					var result cli.Completion
					request := cli.CompletionRequest{Args: []string{"peer"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 4}}
					result, err = app.Complete(t.Context(), request)
					embedded = result.Diagnostics
				}
				if err == nil || calls != 1 {
					t.Fatalf("err=%v calls=%d", err, calls)
				}
				check := func(diagnostics []cli.Diagnostic) {
					t.Helper()
					if len(diagnostics) != 1 || diagnostics[0].Code != cli.DiagnosticInvalidCommandBatch || !reflect.DeepEqual(diagnostics[0].ProviderOutput, want) {
						t.Errorf("diagnostics=%+v want output=%+v", diagnostics, want)
					}
				}
				check(cli.Diagnostics(err).Diagnostics)
				if operation != "Run" {
					check(embedded)
				}
			})
		}
	}
}

func TestProviderValueDirectiveOwnership(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, mode := range []string{"local", "ancestor shortcut"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.String(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "peer", Run: func(context.Context, *struct{}) error { return nil }})
				root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[config]) error {
					calls++
					if mode == "ancestor shortcut" {
						b.Shortcut(cli.CommandPath{"peer"}, cli.CommandShortcut{Name: "quick"}).Default(value, "fallback")
						return nil
					}
					b.Command(cli.Command[config]{Name: "local", Declare: func(c *cli.CommandBuilder[config]) {
						local := c.Values.String(&c.Config.Value)
						c.Values.Default(local, "local-value")
						c.Values.ResolveWith(local, cli.Value.KeepFirst())
					}, Run: func(_ context.Context, got *config) error {
						if got.Value != "local-value" {
							t.Errorf("local value=%q", got.Value)
						}
						return nil
					}})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			arg := "local"
			if mode == "ancestor shortcut" {
				arg = "quick"
			}
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{arg}})
			if err != nil || inspection.Status != cli.InspectionStatusReady || len(inspection.Diagnostics) != 0 || calls != 1 {
				t.Fatalf("inspection status=%v diagnostics=%v err=%v calls=%d", inspection.Status, inspection.Diagnostics, err, calls)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{arg}}); err != nil || calls != 2 {
				t.Fatalf("run err=%v calls=%d", err, calls)
			}
		})
	}
}
