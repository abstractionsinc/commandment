package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestEffectiveSpellingRepresentation(t *testing.T) {
	t.Parallel()
	type configuration struct{ Mode string }
	for _, early := range []bool{false, true} {
		for _, selected := range []bool{false, true} {
			for _, allowed := range []bool{false, true} {
				name := "late"
				if early {
					name = "early"
				}
				if selected {
					name += "/selected"
				} else {
					name += "/unselected"
				}
				if allowed {
					name += "/valid"
				} else {
					name += "/invalid"
				}
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					calls, providerCalls := 0, 0
					fixed := "outside"
					if allowed {
						fixed = "accepted"
					}
					definition := cli.Definition[configuration]{
						Name: "proof",
						Help: cli.HelpConfig{
							Disabled: true,
						},
						Declare: func(b *cli.CommandBuilder[configuration]) {
							domain := b.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
								calls++
								d.Value("canonical", "accepted")
								return nil
							})
							dest := b.Values.Value(&b.Config.Mode, domain)
							b.Flags.ValueFor(dest).Long("fixed").FixedValue(fixed)
							b.Flags.ValueFor(dest).Long("value")
							if early {
								b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[configuration]) error {
									providerCalls++
									batch.Command(cli.Command[struct{}]{
										Name: "child",
										Run:  func(context.Context, *struct{}) error { return nil },
									})
									return nil
								}, dest)
							}
						},
						Run: func(context.Context, *configuration) error { return nil },
					}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatal(err)
					}
					args := []string{"--value", "canonical"}
					if selected {
						args = []string{"--fixed"}
					}
					if early {
						args = append(args, "child")
					}
					request := cli.InspectionRequest{
						Args: args,
					}
					inspection, err := app.Inspect(t.Context(), request)
					wantFailure := selected && !allowed
					if wantFailure {
						if err == nil || inspection.Status != cli.InspectionStatusRejected {
							t.Errorf("want rejected artifact, status=%v err=%v", inspection.Status, err)
						}
					} else if err != nil || inspection.Status != cli.InspectionStatusReady {
						t.Errorf("want ready artifact, status=%v err=%v", inspection.Status, err)
					}
					if calls != 1 {
						t.Errorf("domain calls=%d want 1", calls)
					}
					if early && !wantFailure && providerCalls != 1 {
						t.Errorf("provider calls=%d want 1", providerCalls)
					}
					var actual *cli.ValueDefault
					for _, s := range inspection.FlagSpellings {
						if s.Spelling.Text == "--fixed" {
							actual = s.Spelling.FixedValue
						}
					}
					if actual == nil {
						t.Fatal("missing declared fixed contribution")
					}
					if allowed {
						if !actual.HasRepresentation || actual.Scalar == nil || actual.Scalar.Text != "canonical" {
							t.Errorf("missing effective representation: %+v", actual)
						}
					} else if actual.HasRepresentation || actual.Scalar != nil || actual.Redacted {
						t.Errorf("fabricated unavailable representation: %+v", actual)
					}
				})
			}
		}
	}
}

func TestBlockedDomainRetainsIndependentDemand(t *testing.T) {
	t.Parallel()
	type configuration struct{ First, Dependent, Independent string }
	cause := errors.New("first domain failed")
	for _, fail := range []bool{false, true} {
		name := "ready"
		if fail {
			name = "blocked"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			firstCalls, dependentCalls, independentCalls := 0, 0, 0
			definition := cli.Definition[configuration]{
				Name: "proof",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[configuration]) {
					first := b.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						firstCalls++
						d.Value("one", "one")
						if fail {
							return cause
						}
						return nil
					})
					v := b.Values.Value(&b.Config.First, first)
					b.Flags.ValueFor(v).Long("first")
					dependent := b.Values.Domain(func(_ context.Context, c *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						dependentCalls++
						if c.First != "one" {
							t.Errorf("dependency=%q", c.First)
						}
						d.Value("two", "two")
						return nil
					}, v)
					b.Flags.Value(&b.Config.Dependent, dependent).Long("dependent")
					independent := b.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						independentCalls++
						d.Value("three", "three")
						return nil
					})
					b.Flags.Value(&b.Config.Independent, independent).Long("independent")
				},
				Run: func(context.Context, *configuration) error { return nil },
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			request := cli.InspectionRequest{
				Args: []string{"--dependent", "two", "--first", "one", "--independent", "three"},
			}
			inspection, err := app.Inspect(t.Context(), request)
			if firstCalls != 1 || independentCalls != 1 {
				t.Fatalf("first=%d independent=%d", firstCalls, independentCalls)
			}
			if fail {
				if !errors.Is(err, cause) || dependentCalls != 0 || inspection.Status != cli.InspectionStatusRejected {
					t.Fatalf("err=%v dependent=%d status=%v", err, dependentCalls, inspection.Status)
				}
				ready, blocked, failed := 0, 0, 0
				for _, d := range inspection.ValueDomains {
					if !d.InvocationScoped {
						continue
					}
					switch d.Outcome {
					case cli.ValueDomainOutcomeReady:
						ready++
					case cli.ValueDomainOutcomeBlocked:
						blocked++
					case cli.ValueDomainOutcomeFailed:
						failed++
					default:
						t.Fatalf("unexpected invocation-scoped domain outcome %v: %#v", d.Outcome, d)
					}
				}
				if ready != 1 || blocked != 1 || failed != 1 {
					t.Errorf("ready=%d blocked=%d failed=%d", ready, blocked, failed)
				}
			} else if err != nil || dependentCalls != 1 || inspection.Status != cli.InspectionStatusReady {
				t.Fatalf("err=%v dependent=%d status=%v", err, dependentCalls, inspection.Status)
			}
		})
	}
}

func TestProviderDomainFailureRetainsCause(t *testing.T) {
	t.Parallel()
	type configuration struct{ Mode string }
	cause := errors.New("domain failure before provider")
	providerCalls := 0
	definition := cli.Definition[configuration]{
		Name: "proof",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(b *cli.CommandBuilder[configuration]) {
			domain := b.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
				d.Value("one", "one")
				return cause
			})
			dest := b.Values.Value(&b.Config.Mode, domain)
			b.Flags.ValueFor(dest).Long("mode")
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[configuration]) error {
				providerCalls++
				batch.Command(cli.Command[struct{}]{
					Name: "child",
					Run:  func(context.Context, *struct{}) error { return nil },
				})
				return nil
			}, dest)
		},
		Run: func(context.Context, *configuration) error { return nil },
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--mode", "one", "child"}
	runRequest := cli.RunRequest{
		Args: args,
	}
	if err := app.Run(t.Context(), runRequest); !errors.Is(err, cause) {
		t.Errorf("Run did not preserve cause: %v", err)
	}
	request := cli.InspectionRequest{
		Args: args,
	}
	inspection, err := app.Inspect(t.Context(), request)
	if !errors.Is(err, cause) || inspection.Status != cli.InspectionStatusRejected || providerCalls != 0 {
		t.Fatalf("Inspect cause=%v status=%v provider calls=%d", err, inspection.Status, providerCalls)
	}
	failed := 0
	for _, d := range inspection.ValueDomains {
		if d.InvocationScoped && d.Outcome == cli.ValueDomainOutcomeFailed {
			failed++
			if len(d.Entries) != 0 {
				t.Errorf("failed domain published entries: %v", d.Entries)
			}
		}
	}
	if failed != 1 {
		t.Errorf("failed dynamic domains=%d", failed)
	}
}

func TestEffectiveAggregateSpellingAndShortcutRepresentation(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Sequence []string
		Keyed    map[string]string
	}
	for _, sensitive := range []bool{false, true} {
		name := "public"
		if sensitive {
			name = "protected"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			definition := cli.Definition[configuration]{
				Name: "proof",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[configuration]) {
					domain := b.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						calls++
						d.Value("yes", "accepted")
						return nil
					})
					sequence := b.Values.Sequence(&b.Config.Sequence, domain)
					keyed := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), domain))
					var source []cli.SourceOption
					if sensitive {
						source = append(source, cli.Source.Sensitive())
					}
					b.Flags.Sequence(sequence).Long("sequence").FixedValue([]string{"accepted", "accepted"}, source...)
					b.Flags.Keyed(keyed).Long("keyed").ImplicitValue(map[string]string{"key": "accepted"}, source...)
					b.Subcommands.Command(cli.Command[struct{}]{
						Name: "child",
						Declare: func(child *cli.CommandBuilder[struct{}]) {
							child.Shortcut(cli.CommandShortcut{
								Name: "quick",
							}).Default(sequence, []string{"accepted"}, source...)
						},
						Run: func(context.Context, *struct{}) error { return nil },
					})
				},
				Run: func(context.Context, *configuration) error { return nil },
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			request := cli.InspectionRequest{
				Args: []string{"--sequence", "--keyed", "quick"},
			}
			inspection, err := app.Inspect(t.Context(), request)
			if err != nil || inspection.Status != cli.InspectionStatusReady || calls != 1 {
				t.Fatalf("err=%v status=%v calls=%d", err, inspection.Status, calls)
			}
			check := func(value *cli.ValueDefault) {
				t.Helper()
				if value == nil || !value.HasRepresentation || value.Sensitive != sensitive || value.Redacted != sensitive {
					t.Fatalf("wrong structural representation: %+v", value)
				}
			}
			spellings := 0
			for _, record := range inspection.FlagSpellings {
				switch record.Spelling.Text {
				case "--sequence":
					spellings++
					value := record.Spelling.FixedValue
					check(value)
					if value.Sequence == nil {
						t.Fatal("missing sequence branch")
					}
					if sensitive {
						if len(value.Sequence.Elements) != 0 {
							t.Fatal("protected sequence cardinality exposed")
						}
					} else if len(value.Sequence.Elements) != 2 || value.Sequence.Elements[0].Text != "yes" || value.Sequence.Elements[1].Text != "yes" {
						t.Fatalf("wrong sequence: %+v", value.Sequence)
					}
				case "--keyed":
					spellings++
					value := record.Spelling.ImplicitValue
					check(value)
					if value.Keyed == nil {
						t.Fatal("missing keyed branch")
					}
					if sensitive {
						if len(value.Keyed.Entries) != 0 {
							t.Fatal("protected keyed cardinality exposed")
						}
					} else if len(value.Keyed.Entries) != 1 || value.Keyed.Entries[0].Value.Text != "yes" {
						t.Fatalf("wrong keyed value: %+v", value.Keyed)
					}
				}
			}
			if spellings != 2 {
				t.Fatalf("missing spellings: %d", spellings)
			}
			found := 0
			for _, entry := range inspection.CommandEntries {
				for _, item := range entry.Defaults {
					found++
					check(&item.Value)
					if item.Value.Sequence == nil {
						t.Fatal("missing shortcut sequence branch")
					}
					if sensitive {
						if len(item.Value.Sequence.Elements) != 0 {
							t.Fatal("protected shortcut cardinality exposed")
						}
					} else if len(item.Value.Sequence.Elements) != 1 || item.Value.Sequence.Elements[0].Text != "yes" {
						t.Fatalf("wrong shortcut value: %+v", item.Value)
					}
				}
			}
			if found != 1 {
				t.Fatalf("shortcut defaults=%d", found)
			}
		})
	}
}
