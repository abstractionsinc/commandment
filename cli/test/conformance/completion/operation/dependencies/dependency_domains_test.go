package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// All typed callback routes share the prerequisite frontier, but retain their
// exact State-only read authority and incomplete cursor ownership.
func TestCompletionDomainPrerequisites(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"flag-value", "flag-tokens", "argument-value", "argument-tokens", "delegation"} {
		for _, dynamic := range []bool{false, true} {
			source := "static"
			if dynamic {
				source = "dynamic"
			}
			for _, raw := range []string{"a,b", "a,unknown"} {
				t.Run(kind+"/"+source+"/"+raw, func(t *testing.T) {
					t.Parallel()
					checkCompletionDomainPrerequisite(t, kind, dynamic, raw)
				})
			}
		}
	}
}

func checkCompletionDomainPrerequisite(t *testing.T, kind string, dynamic bool, raw string) {
	t.Helper()
	type config struct {
		Prior  []string
		Peer   string
		Target string
		Rest   []string
	}
	var events []string
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Run: func(context.Context, *config) error {
			t.Error("Completion invoked Run")
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			entries := func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("a", "a")
				domain.Value("b", "b")
			}
			var language cli.ValueLanguage[string]
			if dynamic {
				language = root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
					events = append(events, "domain")
					entries(domain)
					return nil
				})
			} else {
				language = cli.Value.Domain(cli.Value.Assign[string](), entries)
			}
			prior := root.Values.Sequence(&root.Config.Prior, language)
			root.Flags.Sequence(prior).DelimitedBy(",").Long("prior")
			peer := root.Values.String(&root.Config.Peer)
			root.Flags.ValueFor(peer).Long("peer")
			target := root.Values.String(&root.Config.Target)
			observe := func(c *config, dependencies cli.Dependencies) error {
				events = append(events, "callback")
				if !slices.Equal(c.Prior, []string{"a", "b"}) || c.Peer != "" || c.Target != "" || c.Rest != nil {
					return fmt.Errorf("callback configuration = %+v", *c)
				}
				if state, ok := dependencies.State(prior); !ok || state.State() != cli.ResolutionStateResolved {
					return fmt.Errorf("declared State = %v, present=%t", state, ok)
				}
				if _, ok := dependencies.Get(prior); ok {
					return errors.New("Completion Get exposed prior")
				}
				if _, ok := dependencies.State(peer); ok {
					return errors.New("peer State exposed")
				}
				if _, ok := dependencies.State(target); ok {
					return errors.New("pending target State exposed")
				}
				return nil
			}
			contribution := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{{Value: "suggestion"}},
			}
			value := func(_ context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return contribution, observe(c, request.Dependencies)
			}
			tokens := func(_ context.Context, c *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
				return contribution, observe(c, request.Dependencies)
			}
			pair := cli.TokenLanguage[string]{
				Name:   "pair",
				Count:  cli.Count.Exactly(2),
				Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
				Format: func(string) []string { return []string{"left", "right"} },
			}
			switch kind {
			case "flag-value":
				root.Flags.ValueFor(target).CompleteBy(value).From(prior).Long("target")
			case "flag-tokens":
				root.Flags.Tokens(target, pair).CompleteTokensBy(tokens).From(prior).Long("target")
			case "argument-value":
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.ValueFor(target, "target").CompleteBy(value).From(prior)
				})
			case "argument-tokens":
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Tokens(target, "target", pair).CompleteTokensBy(tokens).From(prior)
				})
			case "delegation":
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).DelegateCompletionBy(func(_ context.Context, c *config, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
						if err := observe(c, request.Dependencies); err != nil {
							return cli.CompletionDelegation{}, err
						}
						if _, ok := request.Dependencies.State(rest); ok {
							t.Error("pending remainder State exposed")
						}
						delegation := cli.CompletionDelegation{Args: slices.Clone(request.Args), Cursor: request.Cursor}
						return delegation, nil
					}).From(prior)
				})
			}
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--prior=" + raw, "--peer=decoy"}
	cursorByte := 0
	switch kind {
	case "flag-value", "flag-tokens":
		args = append(args, "--target", "")
	case "delegation":
		args = append(args, "tail")
		cursorByte = len("tail")
	default:
		args = append(args, "")
	}
	request := cli.CompletionRequest{
		Args:   args,
		Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: cursorByte},
	}
	result, err := app.Complete(t.Context(), request)
	var want []string
	if dynamic {
		want = append(want, "domain")
	}
	if raw != "a,b" {
		requireCompletionDependencyFailure(t, result, err, cli.DiagnosticInvalidValue, "unknown", nil)
		if !slices.Equal(events, want) {
			t.Errorf("events = %v, want %v", events, want)
		}
		return
	}
	want = append(want, "callback")
	if err != nil || result.Partial {
		t.Errorf("valid dependency: partial=%t error=%v", result.Partial, err)
	}
	if kind == "delegation" {
		if result.Delegation == nil || !slices.Equal(result.Delegation.Args, []string{"tail"}) {
			t.Errorf("delegation = %+v", result.Delegation)
		}
	} else if !slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == "suggestion" }) {
		t.Errorf("callback contribution missing: %+v", result.Items)
	}
	if !slices.Equal(events, want) {
		t.Errorf("events = %v, want %v", events, want)
	}
}

func requireCompletionDependencyFailure(t *testing.T, result cli.Completion, err error, code cli.DiagnosticCode, input string, cause error) {
	t.Helper()
	if err == nil || !result.Partial {
		t.Errorf("Complete() partial=%t, error=%v; want partial failure", result.Partial, err)
	}
	if cause != nil && !errors.Is(err, cause) {
		t.Errorf("error %v lost exact cause %v", err, cause)
	}
	for _, diagnostics := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(diagnostics) != 1 || diagnostics[0].Code != code || diagnostics[0].Input != input {
			t.Errorf("diagnostics = %+v, want %s input %q", diagnostics, code, input)
		}
	}
}

// A declared optional prerequisite may be absent, but a demanded failure
// cannot be treated as absence. An undeclared prior input grants no demand.
func TestCompletionDomainPrerequisiteOutcomes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		args       []string
		optional   bool
		undeclared bool
		fail       bool
		cancel     bool
		code       cli.DiagnosticCode
		input      string
		events     []string
	}{
		{name: "optional absent", optional: true, events: []string{"domain", "completion"}},
		{name: "required absent", code: cli.DiagnosticMissingValue, events: []string{"domain"}},
		{name: "optional invalid", args: []string{"--prior=unknown"}, optional: true, code: cli.DiagnosticInvalidValue, input: "unknown", events: []string{"domain"}},
		{name: "optional failed", args: []string{"--prior=a"}, optional: true, fail: true, code: cli.DiagnosticValueDomainProvisionFailure, events: []string{"domain"}},
		{name: "required failed", args: []string{"--prior=a"}, fail: true, code: cli.DiagnosticValueDomainProvisionFailure, events: []string{"domain"}},
		{name: "canceled", args: []string{"--prior=a"}, cancel: true, code: cli.DiagnosticValueDomainProvisionCancellation, events: []string{"domain"}},
		{name: "undemanded prior", args: []string{"--prior=a"}, undeclared: true, fail: true, events: []string{"completion"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Prior, Target string }
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("domain failure")
			var events []string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						events = append(events, "domain")
						builder.Value("a", "a")
						if test.cancel {
							cancel(cause)
							return cause
						}
						if test.fail {
							return cause
						}
						return nil
					})
					prior := root.Values.Value(&root.Config.Prior, domain)
					root.Flags.ValueFor(prior).Long("prior")
					target := root.Flags.String(&root.Config.Target).CompleteBy(func(_ context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						events = append(events, "completion")
						if c.Prior != "" || c.Target != "" {
							t.Errorf("unexpected configuration %+v", *c)
						}
						state, present := request.Dependencies.State(prior)
						if test.undeclared && present || !test.undeclared && (!present || state.State() != cli.ResolutionStateAbsent) {
							t.Errorf("State = %v, present=%t", state, present)
						}
						if _, ok := request.Dependencies.Get(prior); ok {
							t.Error("Completion Get exposed prior")
						}
						return cli.CompletionContribution{}, nil
					})
					var requirements []cli.Dependency
					if test.optional {
						requirements = append(requirements, prior.OptionalDependency())
					} else if !test.undeclared {
						requirements = append(requirements, prior)
					}
					target.From(requirements...).Long("target")
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := append(slices.Clone(test.args), "--target", "")
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1}}
			result, err := app.Complete(ctx, request)
			if test.code == "" {
				if err != nil || result.Partial {
					t.Errorf("partial=%t error=%v", result.Partial, err)
				}
			} else {
				var wantCause error
				if test.fail || test.cancel {
					wantCause = cause
				}
				requireCompletionDependencyFailure(t, result, err, test.code, test.input, wantCause)
			}
			if !slices.Equal(events, test.events) {
				t.Errorf("events=%v, want %v", events, test.events)
			}
		})
	}
}

// A prerequisite domain may itself depend on another domain-backed value.
// The complete chain is demanded once, but only the direct dependency enters
// the Completion configuration. Exercise both explicit input and response
// acquisition, and a domain-backed keyed contribution.
func TestCompletionTransitiveDomainPrerequisites(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		seed     string
		keyed    string
		fail     bool
		response bool
		code     cli.DiagnosticCode
		input    string
		events   []string
	}{
		{name: "valid", seed: "base", keyed: "key=allowed", events: []string{"seed", "compute", "keyed", "completion"}},
		{name: "invalid predecessor", seed: "unknown", keyed: "key=allowed", code: cli.DiagnosticInvalidValue, input: "unknown", events: []string{"seed"}},
		{name: "failed predecessor", seed: "base", keyed: "key=allowed", fail: true, code: cli.DiagnosticValueDomainProvisionFailure, events: []string{"seed"}},
		{name: "invalid keyed", seed: "base", keyed: "key=unknown", code: cli.DiagnosticInvalidValue, input: "unknown", events: []string{"seed", "compute", "keyed"}},
		{name: "response", seed: "base", keyed: "key=allowed", response: true, events: []string{"load", "seed", "compute", "keyed", "completion"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Seed     string
				Computed string
				Keyed    map[string]string
				Target   string
				Peer     string
			}
			cause := errors.New("seed domain failed")
			var events []string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.ResponseFiles(true)
					seedDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "seed")
						if test.fail {
							return cause
						}
						domain.Value("base", "base")
						return nil
					})
					seed := root.Values.Value(&root.Config.Seed, seedDomain)
					root.Flags.ValueFor(seed).Long("seed")
					computed := root.Values.String(&root.Config.Computed)
					root.Values.ComputedDefault(computed, cli.Value.ComputedBy(func(_ context.Context, c *config, dependencies cli.Dependencies) (string, error) {
						events = append(events, "compute")
						if c.Seed != "base" {
							t.Errorf("computed seed=%q", c.Seed)
						}
						if got, ok := dependencies.Get(seed); !ok || got != "base" {
							t.Errorf("seed Get=%v, present=%t", got, ok)
						}
						return "allowed", nil
					}).From(seed))
					keyedDomain := root.Values.Domain(func(_ context.Context, c *config, dependencies cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "keyed")
						if c.Computed != "allowed" || c.Seed != "" {
							t.Errorf("domain configuration=%+v", *c)
						}
						if _, ok := dependencies.State(seed); ok {
							t.Error("domain exposed transitive State")
						}
						if value, ok := dependencies.Get(computed); !ok || value != "allowed" {
							t.Errorf("computed Get=%v, present=%t", value, ok)
						}
						domain.Value("allowed", "allowed")
						return nil
					}, computed)
					keyed := root.Values.Keyed(&root.Config.Keyed, cli.Value.Keyed(cli.Value.String(), keyedDomain))
					root.Flags.Keyed(keyed).Long("keyed")
					peerDomain := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
						t.Error("unrelated domain demanded")
						return errors.New("unrelated domain")
					})
					peer := root.Values.Value(&root.Config.Peer, peerDomain)
					root.Flags.ValueFor(peer).Long("peer")
					root.Flags.String(&root.Config.Target).CompleteBy(func(_ context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						events = append(events, "completion")
						if len(c.Keyed) != 1 || c.Keyed["key"] != "allowed" || c.Computed != "" || c.Seed != "" || c.Peer != "" || c.Target != "" {
							t.Errorf("configuration=%+v", *c)
						}
						if state, ok := request.Dependencies.State(keyed); !ok || state.State() != cli.ResolutionStateResolved {
							t.Errorf("keyed State=%v present=%t", state, ok)
						}
						if _, ok := request.Dependencies.Get(keyed); ok {
							t.Error("Completion Get exposed keyed value")
						}
						if _, ok := request.Dependencies.State(computed); ok {
							t.Error("Completion exposed computed prerequisite")
						}
						if _, ok := request.Dependencies.State(seed); ok {
							t.Error("Completion exposed transitive seed")
						}
						return cli.CompletionContribution{}, nil
					}).From(keyed).Long("target")
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--seed=" + test.seed, "--keyed=" + test.keyed, "--peer=unrelated", "--target", ""}
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: 4}}
			if test.response {
				request.Args = []string{"@prior", "--target", ""}
				request.Cursor.Argument = 2
				request.ResponseFiles = cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
					events = append(events, "load")
					if request.Path != "prior" {
						t.Errorf("response path=%q", request.Path)
					}
					file := cli.ResponseFile{Key: "prior", Revision: cli.Revision("r1"), Content: []byte("--seed=base --keyed=key=allowed --peer=unrelated")}
					return file, nil
				}}
			}
			result, err := app.Complete(t.Context(), request)
			if test.code == "" {
				if err != nil || result.Partial {
					t.Errorf("partial=%t error=%v", result.Partial, err)
				}
			} else {
				var wantCause error
				if test.fail {
					wantCause = cause
				}
				requireCompletionDependencyFailure(t, result, err, test.code, test.input, wantCause)
			}
			if !slices.Equal(events, test.events) {
				t.Errorf("events=%v, want %v", events, test.events)
			}
		})
	}
}

// The directly completed domain has no typed completion callback, but its
// prerequisite failure must be reported from the same demand closure.
func TestCompletionTargetDomainPrerequisites(t *testing.T) {
	t.Parallel()
	for _, fail := range []bool{false, true} {
		name := "valid"
		if fail {
			name = "failed predecessor"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, Target string }
			cause := errors.New("domain predecessor failed")
			var events []string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					seedDomain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "seed")
						if fail {
							return cause
						}
						domain.Value("base", "base")
						return nil
					})
					seed := root.Values.Value(&root.Config.Seed, seedDomain)
					root.Flags.ValueFor(seed).Long("seed")
					targetDomain := root.Values.Domain(func(_ context.Context, c *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
						events = append(events, "target")
						if c.Seed != "base" {
							t.Errorf("seed=%q", c.Seed)
						}
						domain.Value("choice", "choice")
						return nil
					}, seed)
					target := root.Values.Value(&root.Config.Target, targetDomain)
					root.Flags.ValueFor(target).Long("target")
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			request := cli.CompletionRequest{Args: []string{"--seed=base", "--target", ""}, Cursor: cli.CompletionCursor{Argument: 2}}
			result, err := app.Complete(t.Context(), request)
			if fail {
				requireCompletionDependencyFailure(t, result, err, cli.DiagnosticValueDomainProvisionFailure, "", cause)
				if !slices.Equal(events, []string{"seed"}) {
					t.Errorf("events=%v", events)
				}
				return
			}
			if err != nil || result.Partial || !slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == "choice" }) {
				t.Errorf("partial=%t error=%v items=%+v", result.Partial, err, result.Items)
			}
			if !slices.Equal(events, []string{"seed", "target"}) {
				t.Errorf("events=%v", events)
			}
		})
	}
}

// Two viable targets share an operation, not a callback's mutable snapshot.
// A failed prerequisite must not suppress an independent target's result.
func TestCompletionDomainPrerequisiteTargetIsolation(t *testing.T) {
	t.Parallel()
	for _, fail := range []bool{false, true} {
		name := "shared success"
		if fail {
			name = "independent survivor"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Prior  []string
				First  string
				Second string
			}
			cause := errors.New("domain failure")
			var events []string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
						events = append(events, "domain")
						if fail {
							return cause
						}
						builder.Value("a", "a")
						return nil
					})
					prior := root.Values.Sequence(&root.Config.Prior, domain)
					root.Flags.Sequence(prior).Long("prior")
					first := root.Values.String(&root.Config.First)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(first, "first").CompleteBy(func(_ context.Context, c *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							events = append(events, "first")
							if !slices.Equal(c.Prior, []string{"a"}) {
								t.Fatalf("first prior=%v", c.Prior)
							}
							c.Prior[0] = "mutated"
							contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "first"}}}
							return contribution, nil
						}).From(prior)
					})
					second := root.Values.String(&root.Config.Second)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						callback := form.ValueFor(second, "second").CompleteBy(func(_ context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							events = append(events, "second")
							if fail {
								if c.Prior != nil {
									t.Errorf("unrelated configuration=%+v", *c)
								}
								if _, ok := request.Dependencies.State(prior); ok {
									t.Error("unrelated State exposed")
								}
							} else if !slices.Equal(c.Prior, []string{"a"}) {
								t.Errorf("second prior=%v", c.Prior)
							}
							contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "second"}}}
							return contribution, nil
						})
						if !fail {
							callback.From(prior)
						}
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			request := cli.CompletionRequest{Args: []string{"--prior=a", ""}, Cursor: cli.CompletionCursor{Argument: 1}}
			for range 2 {
				events = nil
				result, err := app.Complete(t.Context(), request)
				wantEvents := []string{"domain", "first", "second"}
				wantItems := []string{"first", "second"}
				if fail {
					wantEvents = []string{"domain", "second"}
					wantItems = []string{"second"}
					requireCompletionDependencyFailure(t, result, err, cli.DiagnosticValueDomainProvisionFailure, "", cause)
				} else if err != nil || result.Partial {
					t.Errorf("partial=%t error=%v", result.Partial, err)
				}
				if !slices.Equal(events, wantEvents) {
					t.Errorf("events=%v want %v", events, wantEvents)
				}
				var items []string
				for _, item := range result.Items {
					if item.Value == "first" || item.Value == "second" {
						items = append(items, item.Value)
					}
				}
				slices.Sort(items)
				if !slices.Equal(items, wantItems) {
					t.Errorf("items=%v want %v", items, wantItems)
				}
			}
		})
	}
}
