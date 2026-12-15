package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type completionValueModePathConfig struct {
	Mode string
	Path string
}

type completionValuePathCancelConfig struct{ Path string }

type completionValueNameConfig struct{ Name string }

type completionValuePathConfig struct{ Path string }

type completionValuePairConfig struct{ Pair string }

func TestCompleteValueCallbackSeesOnlyPriorResolvedDependencyAndComposesFallback(t *testing.T) {
	t.Parallel()
	type config = completionValueModePathConfig
	var callbackCalls int
	var observedRequest cli.ValueCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Flags.String(&root.Config.Mode)
			mode.Long("mode")
			root.Flags.String(
				&root.Config.Path,
			).CompleteBy(func(_ context.Context, cfg *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				callbackCalls++
				observedRequest = request
				if cfg.Mode != "fast" || cfg.Path != "" {
					t.Fatalf("callback config = %#v", cfg)
				}
				if request.Locale != "en" {
					t.Fatalf("ValueCompletionRequest.Locale = %q", request.Locale)
				}
				state, ok := request.Dependencies.State(mode)
				if !ok || state.State() != cli.ResolutionStateResolved {
					t.Fatalf("dependency state = %#v, ok=%v", state, ok)
				}
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:            "primary",
							DisplayText:      "Primary",
							Description:      "primary description",
							Detail:           "detail",
							Kind:             cli.CompletionCandidateFile,
							GroupID:          "files",
							SearchTerms:      []string{"p"},
							SortText:         "0001",
							Priority:         4,
							CommitCharacters: []rune{'/'},
						},
						{
							Value:        "fallback",
							FallbackOnly: true,
							Kind:         cli.CompletionCandidateFile,
							GroupID:      "files",
						},
					},
					Groups: []cli.CompletionGroup{{
						ID:       "files",
						Label:    "Files",
						Priority: 4,
					}},
					Messages: []cli.CompletionMessage{
						{
							Kind: cli.CompletionMessageInformation,
							Text: "choose a path",
						},
					},
				}
				return contribution, nil
			}).
				From(mode).
				FallbackTo(cli.CompletionNativeFiles).Long("path")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"--mode", "fast", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Descriptions:     true,
					Details:          true,
					Groups:           true,
					CandidateKinds:   true,
					CommitCharacters: true,
					Messages:         true,
					Native: cli.CompletionNativeCapabilities{
						Files: true,
					},
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t,
			clitest.CompletionItemsExactly(clitest.CompletionItem("primary")),
			clitest.CompletionItem("primary").Kind(cli.CompletionCandidateFile),
			clitest.CompletionItem("primary").DisplayText("Primary"),
			clitest.CompletionItem("primary").Description("primary description"),
			clitest.CompletionItem("primary").Detail("detail"),
			clitest.CompletionItem("primary").SearchTermsExactly("p"),
			clitest.CompletionItem("primary").SortText("0001"),
			clitest.CompletionItem("primary").Priority(4),
			clitest.CompletionItem("primary").CommitCharactersExactly('/'),
			clitest.CompletionItem("primary").Group(clitest.CompletionGroup("files")),
			clitest.CompletionGroupsExactly(clitest.CompletionGroup("files")),
			clitest.CompletionGroup("files").Label("Files"),
			clitest.CompletionGroup("files").Priority(4),
			clitest.CompletionGroup("files").ItemsExactly(clitest.CompletionItem("primary")),
			clitest.CompletionMessagesExactly(cli.CompletionMessage{
				Kind: cli.CompletionMessageInformation,
				Text: "choose a path",
			}),
			clitest.CompletionNativeRequestsExactly(),
		)
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if callbackCalls != 1 {
		t.Fatalf("callback calls = %d", callbackCalls)
	}
	if observedRequest.Target.Kind != cli.CompletionTargetFlagValue || observedRequest.Selection.Selected == 0 ||
		observedRequest.Text != "" ||
		observedRequest.Cursor != 0 ||
		observedRequest.Replace != (cli.CompletionRange{}) {
		t.Fatalf("callback request = %#v", observedRequest)
	}
	if result.Items[0].FallbackOnly {
		t.Fatalf("primary semantic match unexpectedly remained fallback-only: %#v", result.Items[0])
	}

	t.Run("callback observes operation cancellation", func(t *testing.T) {
		t.Parallel()
		type cancelConfig = completionValuePathCancelConfig
		ctx, cancel := context.WithCancel(t.Context())
		observedCancellation := false
		definition := cli.Definition[cancelConfig]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[cancelConfig]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(callbackCtx context.Context, _ *cancelConfig, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					cancel()
					<-callbackCtx.Done()
					observedCancellation = errors.Is(callbackCtx.Err(), context.Canceled)
					return cli.CompletionContribution{}, callbackCtx.Err()
				}).
					Long("path")
			},
		}
		cancelApp, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		request := cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		}
		_, err = cancelApp.Complete(ctx, request)
		if !observedCancellation || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation observed=%v error=%v", observedCancellation, err)
		}
	})
}

// A semantic completion callback owns the ordinary Go panic contract. The exact
// application payload must cross Complete unchanged; the panic must not be
// normalized into a partial failure result. A subsequent independent
// operation must not inherit speculative state from the panicked callback.
func TestCompleteValueCallbackPanicPropagatesExactPayloadWithoutPublishingCandidates(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	payload := &struct{ Reason string }{Reason: "completion callback panic"}
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				callbackCalls++
				if callbackCalls == 1 {
					panic(payload)
				}
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{
					Value: "committed-after-panic",
				}}}, nil
			}).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--path", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = app.Complete(t.Context(), request)
	}()
	if recovered != payload {
		t.Fatalf("recovered panic = %#v, want exact payload %#v", recovered, payload)
	}
	if callbackCalls != 1 {
		t.Fatalf("panic callback calls = %d, want 1", callbackCalls)
	}
	// A second operation must not observe a speculative candidate from the
	// panicked contribution. Only the second callback's candidate is visible.
	second, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() after panic error = %v", err)
	}
	if callbackCalls != 2 {
		t.Fatalf("second callback calls = %d, want 2", callbackCalls)
	}
	if len(second.Items) != 1 || second.Items[0].Value != "committed-after-panic" {
		t.Fatalf("second completion items = %#v, want only committed-after-panic", second.Items)
	}
}

func TestCompleteValueCallbackFailureDiscardsContributionAndReturnsPartialResult(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	callbackFailure := errors.New("callback failed")
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				callbackCalls++
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "must-not-commit",
					}},
				}
				return contribution, callbackFailure
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionObservedItemsExactly(),
	)
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, callbackFailure) {
		t.Fatalf("Complete() error = %v", err)
	}
	if callbackCalls != 1 {
		t.Fatalf("first operation callback calls = %d, want 1", callbackCalls)
	}
	// A prior failed candidate is not cached for another public operation.
	completionRequest := cli.CompletionRequest{
		Args:   []string{"--path", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	second := clitest.Complete(t.Context(), app, completionRequest)
	second.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionObservedItemsExactly(),
	)
	_, secondErr := second.Completion()
	if !errors.Is(secondErr, callbackFailure) || callbackCalls != 2 {
		t.Fatalf("fresh failed operation: error=%v callback calls=%d, want cause and 2", secondErr, callbackCalls)
	}
}

func TestCompleteTokenLanguageCallbackReceivesAttachedPriorChildToken(t *testing.T) {
	t.Parallel()
	type config = struct {
		Pair    string
		Verbose bool
	}
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	tests := []struct {
		name      string
		args      []string
		joined    bool
		clustered bool
	}{
		{
			name: "assigned",
			args: []string{"--pair=left", ""},
		},
		{
			name:   "joined",
			args:   []string{"-pleft", ""},
			joined: true,
		},
		{
			name:      "cluster-joined",
			args:      []string{"-vpleft", ""},
			joined:    true,
			clustered: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var observed cli.TokenLanguageCompletionRequest
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					if test.clustered {
						root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
						root.Flags.Bool(&root.Config.Verbose).Short('v')
					}
					destination := root.Values.String(&root.Config.Pair)
					flag := root.Flags.Tokens(destination, language).
						CompleteTokensBy(func(_ context.Context, _ *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
							observed = request
							return cli.CompletionContribution{}, nil
						})
					if test.joined {
						flag.Short('p').ValueForms(cli.FlagValueFormJoined)
					} else {
						flag.Long("pair").ValueForms(cli.FlagValueFormAssigned)
					}
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{
				Args: test.args,
				Cursor: cli.CompletionCursor{
					Argument: 1,
				},
			}
			proof := clitest.Complete(t.Context(), app, request)
			if _, err := proof.Completion(); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if !slices.Equal(observed.Tokens, []string{"left"}) || observed.Text != "" || observed.Cursor != 0 {
				t.Fatalf("token-language request = %#v", observed)
			}
		})
	}
}

func TestCompleteRejectsImpossibleShortClusterValueTail(t *testing.T) {
	t.Parallel()
	type config = struct {
		Pair    string
		Verbose bool
	}
	var called bool
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Flags.Bool(&root.Config.Verbose).Short('v')
			destination := root.Values.String(&root.Config.Pair)
			root.Flags.Tokens(destination, language).
				CompleteTokensBy(func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
					called = true
					return cli.CompletionContribution{}, nil
				}).
				Short('p').
				ValueForms(cli.FlagValueFormSeparate)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"-vpleft", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMissingValue).Present()),
		clitest.CompletionPartial(),
	)
	if called {
		t.Fatal("token-language completion callback was invoked for impossible joined cluster input")
	}
}

func TestCompleteTokenLanguageCallbackReceivesOnlyOwnedPriorChildTokens(t *testing.T) {
	t.Parallel()
	type config = completionValuePairConfig
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	var request cli.TokenLanguageCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			destination := root.Values.String(&root.Config.Pair)
			root.Flags.Tokens(destination, language).CompleteTokensBy(func(_ context.Context, _ *config, observed cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
				request = observed
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "right",
						Kind:  cli.CompletionCandidateValue,
					}},
				}
				return contribution, nil
			}).
				Long("pair")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"--pair", "left", ""},
			Cursor: cli.CompletionCursor{
				Argument: 2,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItem("right").Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if request.Target.Kind != cli.CompletionTargetTokenLanguage || len(request.Tokens) != 1 ||
		request.Tokens[0] != "left" ||
		request.Text != "" ||
		request.Cursor != 0 {
		t.Fatalf("token-language request = %#v", request)
	}
	if len(result.Targets) != 1 || result.Targets[0].Kind != cli.CompletionTargetTokenLanguage ||
		len(result.Items) != 1 ||
		result.Items[0].Value != "right" {
		t.Fatalf("result = %#v", result)
	}
}

func TestCompleteNonemptyFlagValueCallbackOwnsTextRangeAndFallbackAfterClientMatch(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	var observed cli.ValueCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				observed = request
				completionRange := &cli.CompletionRange{
					Start: 1,
					End:   3,
				}
				contribution := cli.CompletionContribution{
					Replace: completionRange,
					Candidates: []cli.CompletionCandidate{
						{
							Value: "other",
							Kind:  cli.CompletionCandidateValue,
						},
						{
							Value:        "prefix-fallback",
							Kind:         cli.CompletionCandidateValue,
							FallbackOnly: true,
						},
					},
				}
				return contribution, nil
			}).FallbackTo(cli.CompletionNativeFiles).
				Long("path")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"--path", "pre"},
			Cursor: cli.CompletionCursor{
				Argument: 1,
				Byte:     3,
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
					MatchRanges:    true,
					Native: cli.CompletionNativeCapabilities{
						Files: true,
					},
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItem("prefix-fallback").Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if observed.Text != "pre" || observed.Cursor != 3 || observed.Replace != (cli.CompletionRange{
		Start: 0,
		End:   3,
	}) {
		t.Fatalf("callback request = %#v", observed)
	}
	if result.Replace != (cli.CompletionSpan{
		Argument: 1,
		Start:    1,
		End:      3,
	}) {
		t.Fatalf("result replace = %#v", result.Replace)
	}
	if len(result.Items) != 1 || result.Items[0].Value != "prefix-fallback" || !result.Items[0].FallbackOnly {
		t.Fatalf("items = %#v", result.Items)
	}
	if len(result.NativeRequests) != 0 {
		t.Fatalf("native fallback should be suppressed by matched semantic fallback: %#v", result.NativeRequests)
	}
}

func TestCompleteNonemptyTokenLanguageCallbackReceivesCurrentOwnedChild(t *testing.T) {
	t.Parallel()
	type config = completionValuePairConfig
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	var observed cli.TokenLanguageCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			destination := root.Values.String(&root.Config.Pair)
			root.Flags.Tokens(destination, language).CompleteTokensBy(func(_ context.Context, _ *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
				observed = request
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value: "right",
							Kind:  cli.CompletionCandidateValue,
						},
						{
							Value: "left",
						},
					},
				}
				return contribution, nil
			}).
				Long("pair")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"--pair", "left", "ri"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItem("right").Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(observed.Tokens) != 1 || observed.Tokens[0] != "left" || observed.Text != "ri" || observed.Cursor != 2 ||
		observed.Replace != (cli.CompletionRange{
			Start: 0,
			End:   2,
		}) {
		t.Fatalf("token-language request = %#v", observed)
	}
	if len(result.Items) != 1 || result.Items[0].Value != "right" {
		t.Fatalf("items = %#v", result.Items)
	}
}

func TestCompletePositionalValueUsesAuthoritativeArgumentOwner(t *testing.T) {
	t.Parallel()
	type config = completionValueNameConfig
	var observed cli.ValueCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Name,
					"name",
				).CompleteBy(
					func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						observed = request
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{
								{
									Value: "alpha",
									Kind:  cli.CompletionCandidateValue,
								},
							},
						}
						return contribution, nil
					},
				)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"al"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     2,
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
				Capabilities: cli.CompletionClientCapabilities{
					CandidateKinds: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionTarget(cli.CompletionTargetArgument).Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if observed.Target.Kind != cli.CompletionTargetArgument || observed.Target.Name != "name" ||
		observed.Text != "al" ||
		observed.Cursor != 2 {
		t.Fatalf("request = %#v", observed)
	}
	found := false
	for _, item := range result.Items {
		if item.Value == "alpha" {
			found = true
			if len(item.TargetIndexes) != 1 ||
				result.Targets[item.TargetIndexes[0]].Kind != cli.CompletionTargetArgument {
				t.Fatalf("argument item target = %#v targets=%#v", item, result.Targets)
			}
		}
	}
	if !found {
		t.Fatalf("positional candidate missing: %#v", result)
	}
}

func TestCompletePositionalTokenLanguageReceivesOnlyTermOwnedPriorTokens(t *testing.T) {
	t.Parallel()
	type config = completionValuePairConfig
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	var observed cli.TokenLanguageCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			destination := root.Values.String(&root.Config.Pair)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(
					destination,
					"pair",
					language,
				).CompleteTokensBy(
					func(_ context.Context, _ *config, request cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
						observed = request
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: "right",
							}},
						}
						return contribution, nil
					},
				)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"left", "ri"},
			Cursor: cli.CompletionCursor{
				Argument: 1,
				Byte:     2,
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItem("right").Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if observed.Target.Kind != cli.CompletionTargetTokenLanguage || len(observed.Tokens) != 1 ||
		observed.Tokens[0] != "left" ||
		observed.Text != "ri" ||
		observed.Cursor != 2 {
		t.Fatalf("request = %#v", observed)
	}
	if len(result.Items) != 1 || result.Items[0].Value != "right" {
		t.Fatalf("result = %#v", result)
	}
}

// A successful contribution committed before independently observed caller
// cancellation must survive, and the final unsuccessful operation must report
// partiality at the single public return boundary.
func TestCompleteCallerCancellationAfterSuccessfulContributionReconcilesPartial(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	callerCancellation := errors.New("caller cancellation after contribution")
	started := make(chan struct{})
	release := make(chan struct{})
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				callbackCalls++
				if callbackCalls == 1 {
					close(started)
				}
				<-release
				return cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{Value: "kept"}},
				}, nil
			}).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--path", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	type outcome struct {
		completion cli.Completion
		err        error
	}
	result := make(chan outcome, 1)
	go func() {
		completion, err := app.Complete(ctx, request)
		result <- outcome{completion: completion, err: err}
	}()
	<-started
	cancel(callerCancellation)
	<-ctx.Done()
	close(release)
	got := <-result
	if !errors.Is(got.err, callerCancellation) {
		t.Fatalf("Complete() error = %v, want exact caller cancellation", got.err)
	}
	if !got.completion.Partial {
		t.Fatalf("Complete() Partial = false with selected failure; completion=%#v", got.completion)
	}
	if len(got.completion.Items) != 1 || got.completion.Items[0].Value != "kept" {
		t.Fatalf("Complete() items = %#v, want committed item", got.completion.Items)
	}
	if callbackCalls != 1 {
		t.Fatalf("callback calls = %d, want 1", callbackCalls)
	}

	control, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("control Complete() error = %v", err)
	}
	if control.Partial {
		t.Fatalf("control Complete() Partial = true, want false")
	}
	if len(control.Items) != 1 || control.Items[0].Value != "kept" {
		t.Fatalf("control items = %#v, want committed item", control.Items)
	}
}
