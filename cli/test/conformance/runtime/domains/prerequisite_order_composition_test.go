package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A profile-selected producer for a domain prerequisite settles before the
// dynamic domain and its dependent observation under each active profile.
func TestDomainPrerequisiteProfileDependentProducerOrder(t *testing.T) {
	t.Parallel()
	type config struct{ Profile, A, Mode, Derived string }
	for _, profileValue := range []string{"left", "right"} {
		t.Run(profileValue, func(t *testing.T) {
			t.Parallel()
			var events []string
			runs := 0
			profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
				values.Value("left", "left")
				values.Value("right", "right")
			})
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					profile := root.Values.Value(&root.Config.Profile, profileDomain)
					root.Values.Default(profile, "left")
					root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
					a := root.Values.String(&root.Config.A)
					root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
						cases.Case("left", func(active *cli.CommandBuilder[config]) {
							active.Values.ComputedDefault(a, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
								return "left-seed", nil
							}))
						})
						cases.Case("right", func(active *cli.CommandBuilder[config]) {
							active.Values.Default(a, "right-seed")
						})
					})
					domain := root.Values.Domain(func(_ context.Context, current *config, dependencies cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
						value, ok := dependencies.Get(a)
						if !ok {
							return errors.New("profile producer did not settle")
						}
						events = append(events, "domain:"+value)
						if current.A != value || current.Mode != "" {
							t.Errorf("domain configuration = %+v", *current)
						}
						out.Value("yes", "yes")
						return nil
					}, a)
					mode := root.Values.Value(&root.Config.Mode, domain)
					root.Flags.ValueFor(mode).Long("mode")
					root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
						value, ok := dependencies.Get(mode)
						events = append(events, "derived:"+value)
						if !ok || current.A != "" {
							t.Errorf("derived configuration = %+v", *current)
						}
						return value, nil
					}).From(mode))
				},
				Run: func(_ context.Context, current *config) error {
					runs++
					if current.Mode != "yes" || current.Derived != "yes" {
						t.Errorf("execution configuration = %+v", *current)
					}
					events = append(events, "run")
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			args := []string{"--mode", "yes"}
			wantSeed := "left-seed"
			if profileValue == "right" {
				args = []string{"--profile", "right", "--mode", "yes"}
				wantSeed = "right-seed"
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
				t.Fatal(err)
			}
			if runs != 1 {
				t.Fatalf("Run() calls = %d, want 1", runs)
			}
			want := []string{"domain:" + wantSeed, "derived:yes", "run"}
			if !slices.Equal(events, want) {
				t.Fatalf("events = %v, want %v", events, want)
			}
		})
	}
}

// A provider-local computed prerequisite settles before a provider-local
// dynamic domain, and a dependent computation observes the accepted domain
// only after that prerequisite has resolved.
func TestDomainPrerequisiteProviderLocalComputedOrder(t *testing.T) {
	t.Parallel()
	type config struct{ Base, Local, Mode, Derived string }
	var events []string
	runs := 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(command *cli.CommandBuilder[config]) {
						base := command.Values.String(&command.Config.Base)
						command.Flags.ValueFor(base).Long("base")
						local := command.Values.String(&command.Config.Local)
						command.Values.ComputedDefault(local, cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
							value, ok := dependencies.Get(base)
							if !ok {
								return "", errors.New("base unavailable")
							}
							return value + "-local", nil
						}).From(base))
						domain := command.Values.Domain(func(_ context.Context, current *config, dependencies cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
							value, ok := dependencies.Get(local)
							if !ok || value != "raw-local" {
								return errors.New("provider-local prerequisite did not settle")
							}
							if current.Local != "raw-local" || current.Base != "" || current.Mode != "" {
								t.Errorf("domain configuration = %+v", *current)
							}
							events = append(events, "domain:"+current.Local)
							out.Value("yes", "yes")
							return nil
						}, local)
						mode := command.Values.Value(&command.Config.Mode, domain)
						command.Flags.ValueFor(mode).Long("mode")
						command.Values.Derive(&command.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
							value, _ := dependencies.Get(mode)
							events = append(events, "derived:"+value)
							if current.Mode != "yes" || current.Local != "" || current.Base != "" {
								t.Errorf("derived configuration = %+v", *current)
							}
							return value, nil
						}).From(mode))
					},
					Run: func(_ context.Context, current *config) error {
						runs++
						if current.Mode != "yes" || current.Derived != "yes" || current.Local != "raw-local" {
							t.Errorf("execution configuration = %+v", *current)
						}
						events = append(events, "run")
						return nil
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"remote", "--base", "raw", "--mode", "yes"}}); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("Run() calls = %d, want 1", runs)
	}
	want := []string{"domain:raw-local", "derived:yes", "run"}
	if !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

// One failed domain prerequisite shared by a direct computation and a typed
// domain-backed destination publishes one failure; independently declared
// domains returning the same cause remain distinct publications subject to the
// exact diagnostic capacity.
func TestDomainPrerequisiteSharedAndDistinctFailurePublication(t *testing.T) {
	t.Parallel()
	cause := errors.New("domain prerequisite failure")
	for _, test := range []struct {
		name        string
		independent bool
		fail        bool
		limit       int
		wantCount   int
		wantTrunc   bool
	}{
		{name: "success", limit: 1},
		{name: "shared failure exact capacity", fail: true, limit: 1, wantCount: 1},
		{name: "shared failure spare capacity", fail: true, limit: 4, wantCount: 1},
		{name: "distinct same cause exact capacity", fail: true, independent: true, limit: 2, wantCount: 2},
		{name: "distinct same cause truncated", fail: true, independent: true, limit: 1, wantCount: 1, wantTrunc: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, Other, Direct, Typed string }
			var events []string
			domainCalls, independentCalls, directCalls, runs := 0, 0, 0, 0
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seedDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						events = append(events, "seed")
						if test.fail {
							return cause
						}
						out.Value("base", "base")
						return nil
					})
					seed := root.Values.Value(&root.Config.Seed, seedDomain)
					root.Flags.ValueFor(seed).Long("seed")
					root.Values.Derive(&root.Config.Direct, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
						directCalls++
						return "direct", nil
					}).From(seed))
					typed := root.Values.Value(&root.Config.Typed, seedDomain)
					root.Flags.ValueFor(typed).Long("typed")
					if test.independent {
						otherDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
							independentCalls++
							events = append(events, "other")
							if test.fail {
								return cause
							}
							out.Value("other", "other")
							return nil
						})
						other := root.Values.Value(&root.Config.Other, otherDomain)
						root.Flags.ValueFor(other).Long("other")
					}
				},
				Run: func(context.Context, *config) error {
					runs++
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			args := []string{"--seed", "base", "--typed", "base"}
			if test.independent {
				args = append(args, "--other", "other")
			}
			request := cli.InspectionRequest{
				Args:   args,
				Limits: cli.AnalysisLimits{Diagnostics: test.limit},
			}
			in, err := app.Inspect(t.Context(), request)
			wantDisabled := test.fail
			if wantDisabled {
				if err == nil || !errors.Is(err, cause) {
					t.Fatalf("Inspect() error = %v, want domain cause", err)
				}
			} else if err != nil {
				t.Fatalf("Inspect() error = %v, want success", err)
			}
			if len(in.Diagnostics) != test.wantCount || in.Truncated != test.wantTrunc {
				t.Fatalf("diagnostics = %d truncated=%t, want %d/%t: %+v", len(in.Diagnostics), in.Truncated, test.wantCount, test.wantTrunc, in.Diagnostics)
			}
			for _, diagnostic := range in.Diagnostics {
				if diagnostic.Code != cli.DiagnosticValueDomainProvisionFailure {
					t.Errorf("diagnostic = %s, want domain provision failure", diagnostic.Code)
				}
			}
			if !test.fail {
				if domainCalls != 1 || directCalls != 1 || runs != 0 {
					t.Fatalf("success calls = domain %d direct %d inspect-run %d", domainCalls, directCalls, runs)
				}
				if !slices.Equal(events, []string{"seed"}) {
					t.Fatalf("events = %v", events)
				}
				runErr := app.Run(t.Context(), cli.RunRequest{Args: args})
				if runErr != nil || runs != 1 || directCalls != 2 {
					t.Fatalf("Run() error=%v runs=%d direct=%d", runErr, runs, directCalls)
				}
				return
			}
			if domainCalls != 1 || directCalls != 0 || runs != 0 {
				t.Fatalf("failed shared publication calls = domain %d direct %d run %d", domainCalls, directCalls, runs)
			}
			if test.independent && independentCalls != 1 {
				t.Fatalf("independent domain calls = %d, want 1", independentCalls)
			}
			if !test.independent && independentCalls != 0 {
				t.Fatalf("unexpected independent domain calls = %d", independentCalls)
			}
			// One invocation-scoped blueprint may back several destinations;
			// the inspection retains one failed materialization per blueprint
			// and a separate static blueprint record.
			wantDomains := 1
			if test.independent {
				wantDomains = 2
			}
			if len(in.ValueDomains) < wantDomains {
				t.Fatalf("domain records = %d, want at least %d", len(in.ValueDomains), wantDomains)
			}
			invocationFailures := 0
			for _, domain := range in.ValueDomains {
				if !domain.InvocationScoped {
					continue
				}
				invocationFailures++
				if domain.Outcome != cli.ValueDomainOutcomeFailed || len(domain.Entries) != 0 {
					t.Errorf("failed invocation domain = %+v", domain)
				}
			}
			if invocationFailures != wantDomains {
				t.Errorf("failed invocation domains = %d, want %d", invocationFailures, wantDomains)
			}
		})
	}
}
