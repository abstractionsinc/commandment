package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Every typed Completion request grants finalized declared State, not resolved
// Get, and retains the original caller context and effective locale.
func TestExplicitCompletionInputsAcrossAllCallbackKinds(t *testing.T) {
	t.Parallel()
	type config struct {
		Source string
		Peer   string
		Target string
		Pair   string
		Rest   []string
	}
	type callerKey struct{}
	const callerValue = "caller-context-preserved"
	for _, kind := range []string{"value", "token", "argument-value", "argument-token", "delegation"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			callbackCalls := 0
			observe := func(ctx context.Context, c *config, locale cli.Locale, dependencies cli.Dependencies, source, target cli.Destination[config, string]) {
				callbackCalls++
				if c.Source != "ready" || c.Peer != "" || c.Target != "" || c.Pair != "" || c.Rest != nil {
					t.Errorf("callback configuration = %+v", *c)
				}
				if ctx.Value(callerKey{}) != callerValue {
					t.Fatal("Completion callback lost original caller metadata")
				}
				if locale != "en" {
					t.Fatalf("Completion locale = %q, want en", locale)
				}
				state, ok := dependencies.State(source)
				if !ok || state.State() != cli.ResolutionStateResolved {
					t.Fatalf("declared finalized State = %#v, ok=%v", state, ok)
				}
				if _, ok := dependencies.Get(source); ok {
					t.Fatal("Completion unexpectedly acquired resolved Get authority")
				}
				if _, ok := dependencies.State(target); ok {
					t.Fatal("unfinished callback target gained State observation")
				}
			}
			language := cli.TokenLanguage[string]{
				Name:   "pair",
				Count:  cli.Count.Exactly(2),
				Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
				Format: func(string) []string { return []string{"left", "right"} },
			}
			definition := cli.Definition[config]{
				Name: "alienctl",
				Localization: cli.Localization{
					DefaultLocale: "en",
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					source := root.Values.String(&root.Config.Source)
					root.Flags.ValueFor(source).Long("source")
					peer := root.Values.String(&root.Config.Peer)
					root.Flags.ValueFor(peer).Long("peer")
					target := root.Values.String(&root.Config.Target)
					switch kind {
					case "value":
						root.Flags.ValueFor(target).CompleteBy(func(ctx context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							observe(ctx, c, request.Locale, request.Dependencies, source, target)
							return cli.CompletionContribution{}, nil
						}).From(source).Long("target")
					case "token":
						root.Flags.Tokens(target, language).CompleteTokensBy(func(ctx context.Context, c *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
							observe(ctx, c, request.Locale, request.Dependencies, source, target)
							return cli.CompletionContribution{}, nil
						}).From(source).Long("pair")
					case "argument-value":
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.ValueFor(target, "target").CompleteBy(func(ctx context.Context, c *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								observe(ctx, c, request.Locale, request.Dependencies, source, target)
								return cli.CompletionContribution{}, nil
							}).From(source)
						})
					case "argument-token":
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.Tokens(target, "pair", language).CompleteTokensBy(func(ctx context.Context, c *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
								observe(ctx, c, request.Locale, request.Dependencies, source, target)
								return cli.CompletionContribution{}, nil
							}).From(source)
						})
					case "delegation":
						rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
						root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
							form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).DelegateCompletionBy(func(ctx context.Context, c *config, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
								observe(ctx, c, request.Locale, request.Dependencies, source, target)
								if state, ok := request.Dependencies.State(rest); ok {
									t.Fatalf("unfinished delegated remainder gained State: %#v", state)
								}
								result := cli.CompletionDelegation{
									Args:   append([]string(nil), request.Args...),
									Cursor: request.Cursor,
								}
								return result, nil
							}).From(source)
						})
					}
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			var args []string
			var cursor cli.CompletionCursor
			switch kind {
			case "value":
				args = []string{"--source", "ready", "--peer", "decoy", "--target", ""}
				cursor = cli.CompletionCursor{
					Argument: 5,
				}
			case "token":
				args = []string{"--source", "ready", "--peer", "decoy", "--pair", ""}
				cursor = cli.CompletionCursor{
					Argument: 5,
				}
			case "argument-value", "argument-token":
				args = []string{"--source", "ready", "--peer", "decoy", ""}
				cursor = cli.CompletionCursor{Argument: 4}
			case "delegation":
				args = []string{"--source", "ready", "--peer", "decoy", "tail"}
				cursor = cli.CompletionCursor{
					Argument: 4,
					Byte:     4,
				}
			}
			ctx := context.WithValue(t.Context(), callerKey{}, callerValue)
			request := cli.CompletionRequest{
				Args:   args,
				Cursor: cursor,
			}
			if _, err := app.Complete(ctx, request); err != nil {
				t.Fatal(err)
			}
			if callbackCalls != 1 {
				t.Fatalf("Completion callback count = %d, want 1", callbackCalls)
			}
		})
	}
}

// Two applications can accept the same numeric destination ID. No callback
// in the first application may read the second application's accepted state.
func TestCompletionStateRejectsForeignAcceptedDestinationWithCollidingID(t *testing.T) {
	t.Parallel()
	type config struct{ Source, Target string }
	var foreign cli.Destination[config, string]
	foreignDefinition := cli.Definition[config]{
		Name: "alienctl-foreign",
		Declare: func(root *cli.CommandBuilder[config]) {
			foreign = root.Values.String(&root.Config.Source)
			root.Flags.ValueFor(foreign).Long("source")
		},
	}
	_, err := cli.Compile(foreignDefinition)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	currentDefinition := cli.Definition[config]{
		Name: "alienctl-current",
		Declare: func(root *cli.CommandBuilder[config]) {
			local := root.Values.String(&root.Config.Source)
			root.Flags.ValueFor(local).Long("source")
			root.Flags.String(&root.Config.Target).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				called = true
				if state, ok := request.Dependencies.State(local); !ok || state.State() != cli.ResolutionStateResolved {
					t.Fatalf("local declared state = %#v, ok=%v", state, ok)
				}
				if state, ok := request.Dependencies.State(foreign); ok {
					t.Fatalf("foreign accepted state disclosed by coinciding ID: %#v", state)
				}
				return cli.CompletionContribution{}, nil
			}).From(local).Long("target")
		},
	}
	app, err := cli.Compile(currentDefinition)
	if err != nil {
		t.Fatal(err)
	}
	request := cli.CompletionRequest{
		Args: []string{"--source", "ready", "--target", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}
	if _, err := app.Complete(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("callback was not called")
	}
}
