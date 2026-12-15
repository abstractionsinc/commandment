package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type completionContributionModePathConfig struct {
	Mode int
	Path string
}

type completionContributionModePathConfig2 struct{ Mode, Path string }

type completionContributionPathConfig struct{ Path string }

func declareCompletionContributionFixture(root *cli.CommandBuilder[struct{}]) {
	root.Dialect.ResponseFiles(true)
}

func TestApplyValueCompletionContribution(t *testing.T) {
	t.Parallel()

	t.Run("invalid spacing", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Spacing: cli.CompletionSpacing(255),
					}
					return contribution, nil
				}).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		}).Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
			clitest.CompletionPartial())
	})

	t.Run("duplicate native owner", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					intent := &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					}
					contribution := cli.CompletionContribution{
						Native: intent,
					}
					return contribution, nil
				}).FallbackTo(cli.CompletionNativeFiles).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		completionRequest := cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Native: cli.CompletionNativeCapabilities{
						Files: true,
					},
				},
			},
		}
		clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()), clitest.CompletionPartial())
	})

	t.Run("callback native request", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					intent := &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					}
					contribution := cli.CompletionContribution{
						Native: intent,
					}
					return contribution, nil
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
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Native: cli.CompletionNativeCapabilities{
						Files: true,
					},
				},
			},
		}
		native := clitest.CompletionNativeRequestAt(0)
		clitest.Complete(t.Context(), app, request).Require(t,
			clitest.CompletionNativeRequestsExactly(native),
			native.Kind(cli.CompletionNativeFiles), native.Mode(cli.CompletionNativeAlways))
	})

	t.Run("declared native fallback", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{}, nil
				}).FallbackTo(cli.CompletionNativeFiles).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Native: cli.CompletionNativeCapabilities{
						Files: true,
					},
				},
			},
		}
		native := clitest.CompletionNativeRequestAt(0)
		clitest.Complete(t.Context(), app, request).Require(t,
			clitest.CompletionNativeRequestsExactly(native),
			native.Kind(cli.CompletionNativeFiles), native.Mode(cli.CompletionNativeOnNoMatch))
	})
}

func TestApplyResponseFileCompletionContribution(t *testing.T) {
	t.Parallel()

	t.Run("invalid replacement", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Declare: declareCompletionContributionFixture,
		}
		app := clitest.Compile(t, definition)
		completionRequest := cli.CompletionRequest{
			Args: []string{"@pre"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     4,
			},
			ResponseFiles: cli.ResponseFileAccess{
				Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
					completionRange := &cli.CompletionRange{
						Start: 0,
						End:   4,
					}
					contribution := cli.CompletionContribution{
						Replace: completionRange,
					}
					return contribution, nil
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(
			t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
			clitest.CompletionPartial(),
		)
	})

	t.Run("invalid spacing", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Declare: declareCompletionContributionFixture,
		}
		app := clitest.Compile(t, definition)
		completionRequest := cli.CompletionRequest{
			Args: []string{"@pre"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     4,
			},
			ResponseFiles: cli.ResponseFileAccess{
				Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Spacing: cli.CompletionSpacing(255),
					}
					return contribution, nil
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(
			t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
			clitest.CompletionPartial(),
		)
	})

	t.Run("unmatched candidate", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Declare: declareCompletionContributionFixture,
		}
		app := clitest.Compile(t, definition)
		completionRequest := cli.CompletionRequest{
			Args: []string{"@pre"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     4,
			},
			ResponseFiles: cli.ResponseFileAccess{
				Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "other",
							Kind:  cli.CompletionCandidateFile,
						}},
					}
					return contribution, nil
				},
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionItemsExactly())
	})

	t.Run("fallback messages and refresh", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name:    "tool",
			Declare: declareCompletionContributionFixture,
		}
		app := clitest.Compile(t, definition)
		completionRequest := cli.CompletionRequest{
			Args: []string{"@pre"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     4,
			},
			ResponseFiles: cli.ResponseFileAccess{
				Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{
							{
								Value:        "prefix",
								Kind:         cli.CompletionCandidateFile,
								FallbackOnly: true,
							},
						},
						Messages: []cli.CompletionMessage{
							{
								Kind: cli.CompletionMessageInformation,
								Text: "choose",
							},
						},
						RefreshOnInput: true,
					}
					return contribution, nil
				},
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
				Capabilities: cli.CompletionClientCapabilities{
					Messages:       true,
					RefreshOnInput: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		item := clitest.CompletionItem("prefix")
		proof.Require(t,
			clitest.CompletionItemsExactly(item), item.FallbackOnly(),
			clitest.CompletionMessagesExactly(cli.CompletionMessage{
				Kind: cli.CompletionMessageInformation,
				Text: "choose",
			}),
			clitest.CompletionRefreshOnInput(),
		)
	})
}

func TestNormalizeCompletionGroups(t *testing.T) {
	t.Parallel()

	for _, groups := range [][]cli.CompletionGroup{
		{{}},
		{{
			ID: "same",
		}, {
			ID: "same",
		}},
	} {
		t.Run("reject invalid group set", func(t *testing.T) {
			t.Parallel()
			type config = completionContributionPathConfig
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Groups: groups,
						}
						return contribution, nil
					}).
						Long("path")
				},
			}
			app := clitest.Compile(t, definition)
			completionRequest := cli.CompletionRequest{
				Args: []string{"--path", ""},
				Cursor: cli.CompletionCursor{
					Argument: 1,
				},
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						Groups: true,
					},
				},
			}
			proof := clitest.Complete(t.Context(), app, completionRequest)
			proof.Require(
				t,
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
				clitest.CompletionPartial(),
			)
		})
	}

	t.Run("redact sensitive group label", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Groups: []cli.CompletionGroup{{
							ID:        "secret",
							Label:     "classified",
							Sensitive: true,
						}},
					}
					return contribution, nil
				}).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		group := clitest.CompletionGroup("secret")
		completionRequest := cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Groups: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionGroupsExactly(group), group.Sensitive())
		completion, err := proof.Completion()
		if err != nil {
			t.Fatal(err)
		}
		if len(completion.Groups) != 1 || completion.Groups[0].Label != "" {
			t.Fatal("sensitive completion group label was published")
		}
	})
}

func TestNormalizeValueCompletionCandidate(t *testing.T) {
	t.Parallel()

	t.Run("reject invalid candidate", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{
							{
								Value: "bad",
								Kind:  cli.CompletionCandidateKind("invalid"),
							},
						},
					}
					return contribution, nil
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
		proof.Require(
			t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
			clitest.CompletionPartial(),
		)
	})

	t.Run("hide unsupported group", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionPathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Groups: []cli.CompletionGroup{{
							ID:    "paths",
							Label: "Paths",
						}},
						Candidates: []cli.CompletionCandidate{
							{
								Value:   "alpha",
								Kind:    cli.CompletionCandidateValue,
								GroupID: "paths",
							},
						},
					}
					return contribution, nil
				}).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		item := clitest.CompletionItem("alpha")
		clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		}).Require(t,
			clitest.CompletionItemsExactly(item), item.Ungrouped(),
		)
	})
}

func TestNormalizeCompletionMessages(t *testing.T) {
	t.Parallel()
	type config = completionContributionPathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Messages: []cli.CompletionMessage{
						{
							Kind:      cli.CompletionMessageInformation,
							Text:      "secret",
							Sensitive: true,
						},
					},
				}
				return contribution, nil
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Messages: true,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionObservedMessagesExactly(cli.CompletionMessage{
			Kind:      cli.CompletionMessageInformation,
			Text:      "",
			Sensitive: true,
		}),
	)
}

func completionRejectingString() cli.ValueCodec[string] {
	codec := cli.ValueCodec[string]{
		Name: "source",
		Parse: func(text string) (string, error) {
			if text == "bad" {
				return "", cli.Rejection.Message(
					"source",
					"bad source",
					cli.Rejection.At(0, 0, len(text)),
				)
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	return codec
}

func TestCompletionCallbackContext(t *testing.T) {
	t.Parallel()

	t.Run("invalid dependency value", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionModePathConfig
		called := false
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				mode := root.Flags.Int(&root.Config.Mode)
				mode.Long("mode")
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					called = true
					return cli.CompletionContribution{}, nil
				}).From(mode).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		_, err := clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args: []string{"--mode", "not-an-int", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
		}).Completion()
		if err == nil {
			t.Fatal("Complete() unexpectedly succeeded with an invalid required dependency")
		}
		if called {
			t.Fatal("completion callback ran with an invalid required dependency")
		}
	})

	t.Run("failed optional value dependency", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source string
			Path   string
		}
		called := false
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, completionRejectingString())
				root.Flags.ValueFor(source).Long("source")
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					called = true
					return cli.CompletionContribution{}, nil
				}).From(source.OptionalDependency()).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--source", "bad", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
		}
		_, err := clitest.Complete(t.Context(), app, request).Completion()
		if err == nil {
			t.Fatal("Complete() unexpectedly succeeded with a failed optional dependency")
		}
		if called {
			t.Fatal("completion callback ran with a failed optional dependency")
		}
	})

	t.Run("failed optional token-language dependency", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source string
			Pair   string
		}
		called := false
		language := cli.TokenLanguage[string]{
			Name:   "pair",
			Count:  cli.Count.Exactly(2),
			Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
			Format: func(string) []string { return []string{"left", "right"} },
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, completionRejectingString())
				root.Flags.ValueFor(source).Long("source")
				pair := root.Values.String(&root.Config.Pair)
				root.Flags.Tokens(pair, language).
					CompleteTokensBy(func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
						called = true
						return cli.CompletionContribution{}, nil
					}).
					From(source.OptionalDependency()).
					Long("pair")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--source", "bad", "--pair", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
		}
		_, err := clitest.Complete(t.Context(), app, request).Completion()
		if err == nil {
			t.Fatal("Complete() unexpectedly succeeded with a failed optional token-language dependency")
		}
		if called {
			t.Fatal("token-language completion callback ran with a failed optional dependency")
		}
	})

	t.Run("failed optional delegation dependency", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Source string
			Rest   []string
		}
		called := false
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				source := root.Values.Value(&root.Config.Source, completionRejectingString())
				root.Flags.ValueFor(source).Long("source")
				rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
				root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
					form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).
						DelegateCompletionBy(func(context.Context, *config, cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
							called = true
							return cli.CompletionDelegation{}, nil
						}).
						From(source.OptionalDependency())
				})
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--source", "bad", "tail"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     4,
			},
		}
		_, err := clitest.Complete(t.Context(), app, request).Completion()
		if err == nil {
			t.Fatal("Complete() unexpectedly succeeded with a failed optional delegation dependency")
		}
		if called {
			t.Fatal("delegation callback ran with a failed optional dependency")
		}
	})

	t.Run("inactive optional dependency", func(t *testing.T) {
		t.Parallel()
		type config struct {
			Profile string
			Source  string
			Target  string
		}
		called := false
		observedPresent := false
		observed := cli.ResolutionStateUnknown
		profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
			values.Value("active", "active")
			values.Value("inactive", "inactive")
		})
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				profile := root.Values.Value(&root.Config.Profile, profileDomain)
				root.Values.Default(profile, "active")
				source := root.Values.String(&root.Config.Source)
				root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
					cases.Case("inactive", func(profile *cli.CommandBuilder[config]) {
						profile.Flags.ValueFor(source).Long("source")
					})
					cases.Default(func(*cli.CommandBuilder[config]) {})
				})
				root.Flags.String(&root.Config.Target).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					called = true
					state, ok := request.Dependencies.State(source)
					observedPresent = ok
					if ok {
						observed = state.State()
					}
					return cli.CompletionContribution{}, nil
				}).From(source.OptionalDependency()).
					Long("target")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--target", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		}
		clitest.Complete(t.Context(), app, request).Require(t, clitest.DiagnosticsExactly())
		if !called || !observedPresent || observed != cli.ResolutionStateInactive {
			t.Fatalf(
				"callback called = %v, state present = %v, observed = %v, want called and present with inactive state",
				called,
				observedPresent,
				observed,
			)
		}
	})

	t.Run("unresolved required dependency", func(t *testing.T) {
		t.Parallel()
		type config = completionContributionModePathConfig2
		called := false
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				mode := root.Flags.String(&root.Config.Mode)
				mode.Long("mode")
				root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					called = true
					return cli.CompletionContribution{}, nil
				}).From(mode).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		_, err := clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args: []string{"--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		}).Completion()
		if err == nil {
			t.Fatal("Complete() unexpectedly succeeded with an unresolved required dependency")
		}
		if called {
			t.Fatal("completion callback ran with an unresolved required dependency")
		}
	})
}
