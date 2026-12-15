package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Client matching and capabilities may omit valid presentation, but cannot
// make an invalid callback result legal. All five authored contribution routes
// must reject the entire invalid draft, not just its offending member.
func TestCompletionContributionAdmissionPrecedesClientProjection(t *testing.T) {
	t.Parallel()
	for _, route := range []string{"flag", "flag tokens", "argument", "argument tokens", "response"} {
		for _, tc := range []struct {
			name         string
			candidate    cli.CompletionCandidate
			messages     []cli.CompletionMessage
			capabilities bool
			invalid      bool
			filtered     bool
		}{
			{
				name: "ordinary",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
			},
			{
				name: "one empty entry",
				candidate: cli.CompletionCandidate{
					Value:       "prefix",
					Replacement: []string{""},
				},
			},
			{
				name: "multiple entries",
				candidate: cli.CompletionCandidate{
					Value:       "prefix",
					Replacement: []string{"one", "two"},
				},
			},
			{
				name: "present zero entries",
				candidate: cli.CompletionCandidate{
					Value:       "prefix",
					Replacement: []string{},
				},
				invalid: true,
			},
			{
				name: "unmatched zero entries",
				candidate: cli.CompletionCandidate{
					Value:       "other",
					Replacement: []string{},
				},
				invalid: true,
			},
			{
				name: "matching invalid kind",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
					Kind:  "invalid-kind",
				},
				invalid:      true,
				capabilities: true,
			},
			{
				name: "unmatched invalid kind",
				candidate: cli.CompletionCandidate{
					Value: "other",
					Kind:  "invalid-kind",
				},
				invalid: true,
			},
			{
				name: "unmatched invalid spacing",
				candidate: cli.CompletionCandidate{
					Value:   "other",
					Spacing: cli.CompletionSpacing(255),
				},
				invalid: true,
			},
			{
				name: "unmatched unknown group",
				candidate: cli.CompletionCandidate{
					Value:   "other",
					GroupID: "undeclared",
				},
				invalid: true,
			},
			{
				name: "unmatched valid",
				candidate: cli.CompletionCandidate{
					Value: "other",
				},
				filtered: true,
			},
			{
				name: "invalid message exposed",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
				messages: []cli.CompletionMessage{{
					Kind: cli.CompletionMessageKind(99),
				}},
				invalid:      true,
				capabilities: true,
			},
			{
				name: "invalid message hidden",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
				messages: []cli.CompletionMessage{{
					Kind: cli.CompletionMessageKind(99),
				}},
				invalid: true,
			},
			{
				name: "valid message hidden",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
				messages: []cli.CompletionMessage{{
					Kind: cli.CompletionMessageInformation,
					Text: "information",
				}},
			},
			{
				name: "valid message exposed",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
				messages: []cli.CompletionMessage{{
					Kind: cli.CompletionMessageInformation,
					Text: "information",
				}},
				capabilities: true,
			},
			{
				name: "protected message exposed",
				candidate: cli.CompletionCandidate{
					Value: "prefix",
				},
				messages: []cli.CompletionMessage{{
					Kind:      cli.CompletionMessageInformation,
					Text:      "protected",
					Sensitive: true,
				}},
				capabilities: true,
			},
		} {
			t.Run(route+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				type config struct{ Path string }
				calls := 0
				contribute := func() cli.CompletionContribution {
					calls++
					return cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:   "pre-control",
							GroupID: "group",
						}, tc.candidate},
						Groups: []cli.CompletionGroup{{
							ID:    "group",
							Label: "group",
						}},
						Messages: tc.messages,
						Spacing:  cli.CompletionSpacingNoSpace,
						Native: &cli.CompletionNativeIntent{
							Kind: cli.CompletionNativeFiles,
							Mode: cli.CompletionNativeAlways,
						},
						Truncated:      true,
						RefreshOnInput: true,
					}
				}
				definition := cli.Definition[config]{
					Name: "tool",
					Help: cli.HelpConfig{
						Disabled: true,
					},
					Declare: func(root *cli.CommandBuilder[config]) {
						root.Dialect.ResponseFiles(true)
						target := root.Values.String(&root.Config.Path)
						value := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							return contribute(), nil
						}
						tokens := func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
							return contribute(), nil
						}
						pair := cli.TokenLanguage[string]{
							Name:   "pair",
							Count:  cli.Count.Exactly(2),
							Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
							Format: func(string) []string { return []string{"a", "b"} },
						}
						switch route {
						case "flag", "response":
							root.Flags.ValueFor(target).CompleteBy(value).Long("path")
						case "flag tokens":
							root.Flags.Tokens(target, pair).CompleteTokensBy(tokens).Long("path")
						case "argument":
							root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.ValueFor(target, "path").CompleteBy(value) })
						case "argument tokens":
							root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Tokens(target, "path", pair).CompleteTokensBy(tokens) })
						}
					},
				}
				app := clitest.Compile(t, definition)
				request := cli.CompletionRequest{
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
							Messages:       tc.capabilities,
							Groups:         tc.capabilities,
							CandidateKinds: tc.capabilities,
							RefreshOnInput: true,
							Native: cli.CompletionNativeCapabilities{
								Files: true,
							},
						},
					},
				}
				if route == "argument" || route == "argument tokens" {
					request.Args = []string{"pre"}
					request.Cursor = cli.CompletionCursor{
						Byte: 3,
					}
				}
				if route == "response" {
					request.Args = []string{"@pre"}
					request.Cursor = cli.CompletionCursor{
						Byte: 4,
					}
					request.ResponseFiles = cli.ResponseFileAccess{
						Complete: func(context.Context, cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
							return contribute(), nil
						},
					}
				}
				proof := clitest.Complete(t.Context(), app, request)
				got, err := proof.Completion()
				if calls != 1 {
					t.Fatalf("callback calls = %d, want 1", calls)
				}
				if tc.invalid {
					proof.Require(t,
						clitest.FailsWith(clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution))),
						clitest.CompletionPartial(), clitest.CompletionNotTruncated(), clitest.CompletionNoRefreshOnInput(),
						clitest.CompletionObservedItemsExactly(), clitest.CompletionObservedGroupsExactly(),
						clitest.CompletionObservedMessagesExactly(), clitest.CompletionObservedNativeRequestsExactly(),
						clitest.CompletionSpacing(cli.CompletionSpacingDefault))
					if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution || got.DiagnosticsTruncated {
						t.Fatalf("artifact diagnostic = %+v, truncated=%t", got.Diagnostics, got.DiagnosticsTruncated)
					}
					return
				}
				if err != nil || got.Partial || !got.Truncated || !got.RefreshOnInput || got.DiagnosticsTruncated || len(got.Diagnostics) != 0 {
					t.Fatalf("valid contribution rejected or lost metadata: %+v, err=%v", got, err)
				}
				if len(got.NativeRequests) != 1 || got.Spacing != cli.CompletionSpacingNoSpace {
					t.Fatalf("valid native or spacing missing: %+v", got)
				}
				wantItems := []clitest.CompletionItemLocator{clitest.CompletionItem("pre-control")}
				if !tc.filtered {
					wantItems = append(wantItems, clitest.CompletionItem(tc.candidate.Value))
				}
				proof.Require(t, clitest.CompletionObservedItemsExactly(wantItems...))
				if !tc.filtered {
					item := got.Items[1]
					if !slices.Equal(item.Replacement, tc.candidate.Replacement) || (item.Replacement == nil) != (tc.candidate.Replacement == nil) {
						t.Errorf("replacement = %#v, want %#v", item.Replacement, tc.candidate.Replacement)
					}
				}
				if tc.capabilities {
					proof.Require(t, clitest.CompletionObservedGroupsExactly(clitest.CompletionGroup("group")))
					wantMessages := slices.Clone(tc.messages)
					for i := range wantMessages {
						if wantMessages[i].Sensitive {
							wantMessages[i].Text = ""
						}
					}
					proof.Require(t, clitest.CompletionObservedMessagesExactly(wantMessages...))
				} else {
					proof.Require(t, clitest.CompletionObservedGroupsExactly(), clitest.CompletionObservedMessagesExactly())
				}
			})
		}
	}
}
