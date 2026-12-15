package conformance

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A dynamic-domain callback on a provider-local descendant sees only its
// authorized local configuration; provider-local ancestors and accepted root
// destinations remain available through Get/State and retain exact provenance.
func TestDomainCallbackProviderLocalAncestorAuthorization(t *testing.T) {
	t.Parallel()
	type config struct{ Seed, Base, Local, ChildLocal, Mode, Peer string }
	domainCalls, runCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.String(&root.Config.Seed)
			root.Flags.ValueFor(seed).Long("seed")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "parent",
					Declare: func(parent *cli.CommandBuilder[config]) {
						peer := parent.Values.String(&parent.Config.Peer)
						parent.Flags.ValueFor(peer).Long("peer")
						base := parent.Values.String(&parent.Config.Base)
						parent.Flags.ValueFor(base).Long("base")
						local := parent.Values.String(&parent.Config.Local)
						parent.Values.ComputedDefault(local, cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
							value, ok := dependencies.Get(base)
							if !ok {
								return "", errors.New("base unavailable")
							}
							return value + "-local", nil
						}).From(base))
						parent.Subcommands.Command(cli.Command[config]{
							Name: "child",
							Declare: func(child *cli.CommandBuilder[config]) {
								childLocal := child.Values.String(&child.Config.ChildLocal)
								child.Flags.ValueFor(childLocal).Long("child-local")
								domain := child.Values.Domain(func(_ context.Context, current *config, dependencies cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
									domainCalls++
									if current.ChildLocal != "child-local" || current.Local != "" || current.Base != "" || current.Seed != "" || current.Peer != "" || current.Mode != "" {
										t.Errorf("typed configuration = %+v", *current)
									}
									if value, ok := dependencies.Get(childLocal); !ok || value != "child-local" {
										t.Errorf("child-local Get = (%q, %v)", value, ok)
									}
									if value, ok := dependencies.Get(local); !ok || value != "raw-local" {
										t.Errorf("local Get = (%q, %v)", value, ok)
									}
									if value, ok := dependencies.Get(seed); !ok || value != "root-seed" {
										t.Errorf("ancestor root Get = (%q, %v)", value, ok)
									}
									for _, destination := range []cli.Destination[config, string]{base, peer} {
										if _, ok := dependencies.Get(destination); ok {
											t.Error("undeclared local/ancestor Get was authorized")
										}
										if _, ok := dependencies.State(destination); ok {
											t.Error("undeclared local/ancestor State was authorized")
										}
									}
									localState, ok := dependencies.State(local)
									if !ok || localState.State() != cli.ResolutionStateResolved {
										t.Errorf("local State = %#v, ok=%v", localState, ok)
									}
									if producers := localState.Producers(); len(producers) != 1 ||
										producers[0].Kind != cli.ValueProducerKindComputedDefault ||
										producers[0].Tier != cli.ResolutionTierComputedDefault ||
										producers[0].Outcome != cli.ValueProducerOutcomeContributed {
										t.Errorf("local producers = %#v", producers)
									}
									if representation, ok := localState.Representation(); !ok || representation.Text != "raw-local" {
										t.Errorf("local representation = %#v, ok=%v", representation, ok)
									}
									seedState, ok := dependencies.State(seed)
									if !ok || seedState.State() != cli.ResolutionStateResolved {
										t.Errorf("root seed State = %#v, ok=%v", seedState, ok)
									}
									if producers := seedState.Producers(); len(producers) != 1 ||
										producers[0].Kind != cli.ValueProducerKindFlag ||
										producers[0].Tier != cli.ResolutionTierExplicit {
										t.Errorf("root seed producers = %#v", producers)
									}
									out.Value("yes", "yes")
									return nil
								}, childLocal, local, seed)
								mode := child.Values.Value(&child.Config.Mode, domain)
								child.Flags.ValueFor(mode).Long("mode")
							},
							Run: func(_ context.Context, current *config) error {
								runCalls++
								if current.Mode != "yes" || current.ChildLocal != "child-local" ||
									current.Seed != "" || current.Base != "" || current.Local != "" || current.Peer != "" {
									t.Errorf("execution configuration = %+v", *current)
								}
								return nil
							},
						})
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Args: []string{
		"--seed", "root-seed", "parent", "--peer", "peer-value", "--base", "raw", "child", "--mode", "yes", "--child-local", "child-local",
	}}
	err := app.Run(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if domainCalls != 1 || runCalls != 1 {
		t.Fatalf("calls = domain %d run %d, want one each", domainCalls, runCalls)
	}
}

// Optional dependency observation distinguishes inactive from absent while
// withholding Get, and a sensitive prerequisite keeps redacted State history
// without leaking through the typed callback configuration.
func TestDomainCallbackOptionalInactiveAbsentAndSensitive(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Inactive, Absent, Mode string }
	domainCalls, runCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
			inactive := root.Values.String(&root.Config.Inactive)
			absent := root.Values.String(&root.Config.Absent)
			root.Flags.ValueFor(absent).Long("absent")
			domain := root.Values.Domain(func(_ context.Context, current *config, dependencies cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
				domainCalls++
				if current.Secret != "private-value" || current.Inactive != "" || current.Absent != "" || current.Mode != "" {
					t.Errorf("typed configuration = %+v", *current)
				}
				if value, ok := dependencies.Get(secret); !ok || value != "private-value" {
					t.Errorf("secret Get = (%q, %v)", value, ok)
				}
				for name, destination := range map[string]cli.Destination[config, string]{
					"inactive": inactive,
					"absent":   absent,
				} {
					if value, ok := dependencies.Get(destination); ok || value != "" {
						t.Errorf("%s Get = (%q, %v), want withheld", name, value, ok)
					}
					state, ok := dependencies.State(destination)
					if !ok {
						t.Fatalf("%s State missing", name)
					}
					want := cli.ResolutionStateInactive
					if name == "absent" {
						want = cli.ResolutionStateAbsent
					}
					if state.State() != want || len(state.Candidates()) != 0 || len(state.Contributors()) != 0 {
						t.Errorf("%s State = %#v, want %v with no candidates", name, state, want)
					}
				}
				secretState, ok := dependencies.State(secret)
				if !ok || secretState.State() != cli.ResolutionStateResolved || !secretState.Sensitive() {
					t.Errorf("secret State = %#v, ok=%v", secretState, ok)
				}
				if candidates := secretState.Candidates(); len(candidates) != 1 ||
					!candidates[0].Sensitive() || !candidates[0].InputRedacted() || candidates[0].ProducerKind() != cli.ValueProducerKindFlag {
					t.Errorf("secret candidate history = %#v", candidates)
				} else if value, visible := candidates[0].Input(); visible || value != "" {
					t.Errorf("secret input leaked = (%q, %v)", value, visible)
				}
				if representation, ok := secretState.Representation(); !ok || !representation.Redacted || representation.Text != "" {
					t.Errorf("secret representation = %#v, ok=%v", representation, ok)
				}
				out.Value("yes", "yes")
				return nil
			}, secret, inactive.OptionalDependency(), absent.OptionalDependency())
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
		Run: func(_ context.Context, current *config) error {
			runCalls++
			if current.Secret != "private-value" || current.Mode != "yes" || current.Inactive != "" || current.Absent != "" {
				t.Errorf("execution configuration = %+v", *current)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--secret", "private-value", "--mode", "yes"}})
	if err != nil {
		t.Fatal(err)
	}
	if domainCalls != 1 || runCalls != 1 {
		t.Fatalf("calls = domain %d run %d, want one each", domainCalls, runCalls)
	}
}

// Concurrent operations each compose one independent domain snapshot; no
// observation may inherit a peer operation's seed or typed configuration.
func TestDomainCallbackConcurrentOperationSnapshots(t *testing.T) {
	t.Parallel()
	type config struct{ Seed, Mode string }
	type observation struct{ config, get string }
	var mutex sync.Mutex
	var observations []observation
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.String(&root.Config.Seed)
			root.Flags.ValueFor(seed).Long("seed")
			domain := root.Values.Domain(func(_ context.Context, current *config, dependencies cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
				value, _ := dependencies.Get(seed)
				mutex.Lock()
				observations = append(observations, observation{config: current.Seed, get: value})
				mutex.Unlock()
				out.Value("yes", "yes")
				return nil
			}, seed)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	const operations = 8
	var wait sync.WaitGroup
	failures := make(chan string, operations)
	for index := range operations {
		wait.Go(func() {
			seed := fmt.Sprintf("seed-%d", index)
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--seed", seed, "--mode", "yes"}}); err != nil {
				failures <- err.Error()
				return
			}
		})
	}
	wait.Wait()
	close(failures)
	for failure := range failures {
		t.Fatal(failure)
	}
	if len(observations) != operations {
		t.Fatalf("domain snapshots = %d, want %d", len(observations), operations)
	}
	seen := make(map[string]int)
	for _, observed := range observations {
		seen[observed.config]++
	}
	for index := range operations {
		if seen[fmt.Sprintf("seed-%d", index)] != 1 {
			t.Fatalf("seed-%d observations = %d", index, seen[fmt.Sprintf("seed-%d", index)])
		}
	}
}
