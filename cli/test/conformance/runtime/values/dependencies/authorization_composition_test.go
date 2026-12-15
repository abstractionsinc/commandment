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

// Provider-local descendant callbacks observe only declared local configuration
// while separately authorized State and Get remain independent. Ancestor,
// transitive and zero handles confer no implicit authority.
func TestExplicitDependencyProviderLocalAncestorAndPolicySubject(t *testing.T) {
	t.Parallel()
	type config struct{ Seed, Base, Local, ChildLocal, Derived, Peer string }
	var zero cli.Destination[config, string]
	derivedCalls, ruleCalls, runCalls := 0, 0, 0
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
								child.Values.Derive(&child.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
									derivedCalls++
									if current.ChildLocal != "child-local" || current.Local != "" || current.Base != "" || current.Seed != "" || current.Peer != "" {
										t.Errorf("derived typed configuration = %+v", *current)
									}
									for name, destination := range map[string]cli.Destination[config, string]{
										"child local": childLocal,
										"local":       local,
										"root seed":   seed,
									} {
										if _, ok := dependencies.Get(destination); !ok {
											t.Errorf("%s Get missing", name)
										}
										if _, ok := dependencies.State(destination); !ok {
											t.Errorf("%s State missing", name)
										}
									}
									for _, destination := range []cli.Destination[config, string]{base, peer, zero} {
										if _, ok := dependencies.Get(destination); ok {
											t.Error("undeclared/zero Get was authorized")
										}
										if _, ok := dependencies.State(destination); ok {
											t.Error("undeclared/zero State was authorized")
										}
									}
									state, _ := dependencies.State(local)
									if producers := state.Producers(); len(producers) != 1 ||
										producers[0].Kind != cli.ValueProducerKindComputedDefault ||
										producers[0].Tier != cli.ResolutionTierComputedDefault {
										t.Errorf("local producer history = %#v", producers)
									}
									return "derived", nil
								}).From(childLocal, local, seed))
								child.Rule.Check("scope", func(_ context.Context, current *config, dependencies cli.Dependencies) (bool, error) {
									ruleCalls++
									if current.ChildLocal != "child-local" || current.Seed != "" ||
										current.Local != "" || current.Base != "" || current.Peer != "" {
										t.Errorf("rule typed configuration = %+v", *current)
									}
									if state, ok := dependencies.State(childLocal); !ok || state.State() != cli.ResolutionStateResolved {
										t.Errorf("subject child-local State = %#v, ok=%v", state, ok)
									}
									if value, ok := dependencies.Get(childLocal); !ok || value != "child-local" {
										t.Errorf("subject child-local Get = (%q, %v)", value, ok)
									}
									if value, ok := dependencies.Get(seed); !ok || value != "root-seed" {
										t.Errorf("dependency seed Get = (%q, %v)", value, ok)
									}
									if state, ok := dependencies.State(seed); !ok || state.State() != cli.ResolutionStateResolved {
										t.Errorf("dependency seed State = %#v, ok=%v", state, ok)
									}
									for _, destination := range []cli.Destination[config, string]{local, base, peer, zero} {
										if _, ok := dependencies.Get(destination); ok {
											t.Error("rule undeclared/zero Get was authorized")
										}
										if _, ok := dependencies.State(destination); ok {
											t.Error("rule undeclared/zero State was authorized")
										}
									}
									return true, nil
								}).Subject(childLocal).DependsOn(seed)
							},
							Run: func(_ context.Context, current *config) error {
								runCalls++
								if current.ChildLocal != "child-local" || current.Derived != "derived" ||
									current.Local != "" || current.Base != "" || current.Seed != "" || current.Peer != "" {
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
		"--seed", "root-seed", "parent", "--peer", "peer-value", "--base", "raw", "child", "--child-local", "child-local",
	}}
	err := app.Run(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if derivedCalls != 1 || ruleCalls != 1 || runCalls != 1 {
		t.Fatalf("calls = derived %d rule %d run %d, want one each", derivedCalls, ruleCalls, runCalls)
	}
}

// Optional inactive and absent dependencies stay distinct observations with no
// Get, and a sensitive prerequisite keeps redacted State while configuration
// receives the authorized same-command resolved value.
func TestExplicitDependencyOptionalInactiveAndSensitive(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Inactive, Absent, Derived string }
	var zero cli.Destination[config, int]
	calls, runCalls := 0, 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
			inactive := root.Values.String(&root.Config.Inactive)
			absent := root.Values.String(&root.Config.Absent)
			root.Flags.ValueFor(absent).Long("absent")
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
				calls++
				if current.Secret != "private-value" || current.Inactive != "" || current.Absent != "" || current.Derived != "" {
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
						t.Errorf("%s State missing", name)
						continue
					}
					want := cli.ResolutionStateInactive
					if name == "absent" {
						want = cli.ResolutionStateAbsent
					}
					if state.State() != want || len(state.Candidates()) != 0 {
						t.Errorf("%s State = %#v, want %v", name, state, want)
					}
				}
				secretState, ok := dependencies.State(secret)
				if !ok || secretState.State() != cli.ResolutionStateResolved || !secretState.Sensitive() {
					t.Errorf("secret State = %#v, ok=%v", secretState, ok)
				}
				if representation, ok := secretState.Representation(); !ok || !representation.Redacted {
					t.Errorf("secret representation = %#v, ok=%v", representation, ok)
				}
				if _, ok := dependencies.Get(zero); ok {
					t.Error("zero Get was authorized")
				}
				if _, ok := dependencies.State(zero); ok {
					t.Error("zero State was authorized")
				}
				return "derived", nil
			}).From(secret, inactive.OptionalDependency(), absent.OptionalDependency()))
		},
		Run: func(_ context.Context, current *config) error {
			runCalls++
			if current.Secret != "private-value" || current.Derived != "derived" || current.Inactive != "" || current.Absent != "" {
				t.Errorf("execution configuration = %+v", *current)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--secret", "private-value"}})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || runCalls != 1 {
		t.Fatalf("calls = callback %d run %d, want one each", calls, runCalls)
	}
}

// Concurrent operations must not share callback snapshots, including State,
// Get and typed configuration.
func TestExplicitDependencyConcurrentOperationSnapshots(t *testing.T) {
	t.Parallel()
	type config struct{ Seed, Derived string }
	type observation struct{ config, get string }
	var mutex sync.Mutex
	var observations []observation
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			seed := root.Values.String(&root.Config.Seed)
			root.Flags.ValueFor(seed).Long("seed")
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
				value, _ := dependencies.Get(seed)
				state, _ := dependencies.State(seed)
				mutex.Lock()
				observations = append(observations, observation{config: current.Seed, get: value})
				mutex.Unlock()
				if state.State() != cli.ResolutionStateResolved {
					return "", errors.New("seed State missing")
				}
				return value + "-derived", nil
			}).From(seed))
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
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--seed", seed}}); err != nil {
				failures <- err.Error()
			}
		})
	}
	wait.Wait()
	close(failures)
	for failure := range failures {
		t.Fatal(failure)
	}
	if len(observations) != operations {
		t.Fatalf("observations = %d, want %d", len(observations), operations)
	}
	seen := make(map[string]int)
	for _, observed := range observations {
		seen[observed.config]++
		if observed.config != observed.get {
			t.Fatalf("observation config=%q get=%q", observed.config, observed.get)
		}
	}
	for index := range operations {
		seed := fmt.Sprintf("seed-%d", index)
		if seen[seed] != 1 {
			t.Fatalf("%s observations = %d", seed, seen[seed])
		}
	}
}

// Completion retains phase-legal State but never exposes resolved Get, and the
// typed request configuration contains only authorized local values.
func TestExplicitDependencyCompletionStateWithoutGet(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Path string }
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
			root.Flags.String(&root.Config.Path).CompleteBy(func(ctx context.Context, current *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				calls++
				if current.Secret != "private-value" || current.Path != "" {
					t.Errorf("typed completion configuration = %+v", *current)
				}
				if value, ok := request.Dependencies.Get(secret); ok || value != "" {
					t.Errorf("Completion Get = (%q, %v), want empty", value, ok)
				}
				state, ok := request.Dependencies.State(secret)
				if !ok || state.State() != cli.ResolutionStateResolved || !state.Sensitive() {
					t.Errorf("Completion State = %#v, ok=%v", state, ok)
				}
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "path"}}}, ctx.Err()
			}).From(secret).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args:   []string{"--secret", "private-value", "--path", ""},
		Cursor: cli.CompletionCursor{Argument: 3},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v, diagnostics = %+v", err, result.Diagnostics)
	}
	if calls != 1 {
		t.Fatalf("completion callbacks = %d, want 1", calls)
	}
	found := false
	for _, item := range result.Items {
		found = found || item.Value == "path"
	}
	if !found {
		t.Fatalf("completion items = %+v", result.Items)
	}
}
