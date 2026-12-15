package conformance

import (
	"context"
	"errors"
	"slices"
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
		clitest.Complete(t.Context(), app, completionRequest).Require(t,
			clitest.CompletionGroupsExactly(group), group.Sensitive(),
		)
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
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(result.Messages) != 1 || result.Messages[0].Kind != cli.CompletionMessageInformation || !result.Messages[0].Sensitive {
		t.Fatalf("sensitive message metadata = %#v", result.Messages)
	}
	// A sensitive message remains classified in the public result; rendering owns suppression.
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
				"callback called = %v, state present = %v, observed = %v, want called=true, present=true, observed=inactive",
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

func TestCompleteRejectsCallbackReplacementOutsideCurrentArgument(t *testing.T) {
	t.Parallel()
	type config = struct{ Path string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				completionRange := &cli.CompletionRange{
					Start: 0,
					End:   4,
				}
				contribution := cli.CompletionContribution{
					Replace: completionRange,
				}
				return contribution, nil
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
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
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionObservedItemsExactly(),
	)
}

func TestCompleteRejectsLateInvalidValueContributionAtomically(t *testing.T) {
	t.Parallel()
	type config = struct{ Path string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				replace := cli.CompletionRange{
					Start: 1,
					End:   2,
				}
				contribution := cli.CompletionContribution{
					Replace: &replace,
					Candidates: []cli.CompletionCandidate{{
						Value:   "prefix",
						GroupID: "group",
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "group",
						Label: "Group",
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageKind(99),
						Text: "invalid",
					}},
					Spacing:   cli.CompletionSpacingNoSpace,
					Truncated: true,
				}
				return contribution, nil
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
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
				Groups:   true,
				Messages: true,
			},
		},
	}
	check := func() {
		t.Helper()
		clitest.Complete(t.Context(), app, completionRequest).Require(t,
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
			clitest.CompletionPartial(),
			clitest.CompletionReplace(cli.CompletionSpan{
				Argument: 1,
				Start:    0,
				End:      3,
			}), clitest.CompletionSpacing(cli.CompletionSpacingDefault),
			clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
			clitest.CompletionObservedItemsExactly(),
			clitest.CompletionObservedGroupsExactly(),
			clitest.CompletionObservedMessagesExactly(),
			clitest.CompletionObservedNativeRequestsExactly(),
			clitest.CompletionNotTruncated(), clitest.CompletionNoRefreshOnInput(),
		)
	}
	check()
	check() // No staged candidate, group or message survives a separate operation.
}

type completionValueModePathConfig struct {
	Mode string
	Path string
}

type completionValuePathCancelConfig struct{ Path string }

type completionValuePathConfig struct{ Path string }

type completionValuePairConfig struct{ Pair string }

func TestCompleteTrailingRequiredFlagValueProjectsNativeTarget(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteWith(cli.CompletionNativeFiles).ValueName("path").Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	target := clitest.CompletionTarget(cli.CompletionTargetFlagValue)
	completionRequest := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
				Native: cli.CompletionNativeCapabilities{
					Files: true,
				},
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionTargetAt(0).Name("path"),
		clitest.CompletionTargetAt(0).Spelling("--path"),
		clitest.CompletionTargetAt(0).CommandPathExactly(),
		clitest.CompletionTargetAt(0).FlagValueForm(cli.FlagValueFormSeparate),
		clitest.CompletionTargetAt(0).Occurrence(0),
		target.CommandIdentityPresent(),
		target.ValueIdentityPresent(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 1,
			Start:    0,
			End:      0,
		}),
		clitest.CompletionItemsExactly(),
		clitest.CompletionNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestAt(0).Kind(cli.CompletionNativeFiles),
		clitest.CompletionNativeRequestAt(0).Mode(cli.CompletionNativeAlways),
		clitest.CompletionNativeRequestAt(0).Target().Kind(cli.CompletionTargetFlagValue),
	)
}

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
					t.Fatalf("completion locale = %q", request.Locale)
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

func TestCompleteValueCallbackFailureDiscardsContributionAndReturnsPartialResult(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	callbackFailure := errors.New("callback failed")
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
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
