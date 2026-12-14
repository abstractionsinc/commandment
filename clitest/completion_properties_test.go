package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompletionPropertiesFromAuthoredContribution(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	messages := []cli.CompletionMessage{{
		Kind: cli.CompletionMessageInformation,
		Text: "choose",
	}}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				candidate := cli.CompletionCandidate{
					Value:            "alpha",
					Replacement:      []string{"alpha"},
					DisplayText:      "Alpha Service",
					Description:      "first service",
					Detail:           "service details",
					Kind:             cli.CompletionCandidateValue,
					GroupID:          "services",
					SearchTerms:      []string{"other", "chosen"},
					SortText:         "01",
					Priority:         17,
					Recommended:      true,
					FallbackOnly:     true,
					LifecycleState:   cli.LifecycleStateDeprecated,
					Spacing:          cli.CompletionSpacingNoSpace,
					CommitCharacters: []rune{'/', ':'},
				}
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{candidate},
					Groups: []cli.CompletionGroup{{
						ID:       "services",
						Label:    "Services",
						Priority: 3,
					}},
					Messages:       messages,
					RefreshOnInput: true,
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Item).CompleteBy(complete).Long("item")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--item", "cho"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     3,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			},
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions:     true,
				Details:          true,
				Groups:           true,
				CandidateKinds:   true,
				MatchRanges:      true,
				CommitCharacters: true,
				Messages:         true,
				RefreshOnInput:   true,
			},
		},
	}
	ctx := t.Context()
	proof := clitest.Complete(ctx, app, request)
	observed, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid producer premise (check 1): err is non-nil, want nil")
	}
	if len(observed.Items) != 1 {
		t.Fatalf("invalid producer premise (check 2): len(observed.Items) = %d, want %d", len(observed.Items), 1)
	}
	if len(observed.Targets) != 1 {
		t.Fatalf("invalid producer premise (check 3): len(observed.Targets) = %d, want %d", len(observed.Targets), 1)
	}
	if len(observed.Groups) != 1 {
		t.Fatalf("invalid producer premise (check 4): len(observed.Groups) = %d, want %d", len(observed.Groups), 1)
	}

	item := clitest.CompletionItem("alpha")
	group := clitest.CompletionGroup("services")
	target := clitest.CompletionTargetAt(0)
	// The producer owns ranking. This expectation verifies transport of its score.
	score := observed.Items[0].Match.Score
	span := cli.CompletionSpan{
		Argument: 1,
		Start:    0,
		End:      3,
	}
	terms := []string{"other", "chosen"}
	characters := []rune{'/', ':'}
	ranges := []cli.CompletionRange{{
		Start: 0,
		End:   3,
	}}
	expectedMessages := []cli.CompletionMessage{{
		Kind: cli.CompletionMessageInformation,
		Text: "choose",
	}}
	members := []clitest.CompletionItemLocator{item}
	targets := []clitest.CompletionTargetLocator{target}
	good := []clitest.CompletionExpectation{
		item.Present(),
		item.Value("alpha"),
		item.ReplacementExactly("alpha"),
		clitest.CompletionGroupAt(0).ID("services"),
		clitest.CompletionGroupAt(0).Present(),
		clitest.CompletionItem("absent").Absent(),
		item.DisplayText("Alpha Service"),
		item.Description("first service"),
		item.Detail("service details"),
		item.SearchTermsExactly(terms...),
		item.SortText("01"),
		item.CommitCharactersExactly(characters...),
		item.Kind(cli.CompletionCandidateValue),
		item.Recommended(),
		item.FallbackOnly(),
		item.Lifecycle(cli.LifecycleStateDeprecated),
		item.Priority(17),
		item.Spacing(cli.CompletionSpacingNoSpace),
		item.Match(cli.CompletionMatchKindPrefix),
		item.MatchField(cli.CompletionMatchFieldSearchTerm),
		item.MatchFieldIndex(1),
		item.MatchRangesExactly(ranges...),
		item.MatchScore(score),
		item.MatchEdits(0),
		item.Group(group),
		group.ItemsExactly(members...),
		group.Label("Services"),
		group.Priority(3),
		clitest.CompletionGroup("absent").Absent(),
		target.CommandIdentityPresent(),
		target.ValueIdentityPresent(),
		target.Kind(cli.CompletionTargetFlagValue),
		target.Occurrence(0),
		target.FlagValueForm(cli.FlagValueFormSeparate),
		target.Spelling("--item"),
		item.TargetAt(0).Kind(cli.CompletionTargetFlagValue),
		item.TargetsExactly(targets...),
		clitest.CompletionTargetAt(1).Absent(),
		clitest.CompletionItemAt(1).Absent(),
		clitest.CompletionGroupAt(1).Absent(),
		clitest.CompletionTargetsExactly(target),
		clitest.CompletionObservedMessagesExactly(expectedMessages...),
		clitest.CompletionMessagesExactly(expectedMessages...),
		clitest.CompletionReplace(span),
		clitest.CompletionRefreshOnInput(),
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
	}
	// The caller owns these slices. Mutating them after construction must not
	// change the expectation or the observed artifact, even on reuse.
	terms[0] = "mutated"
	characters[0] = '!'
	ranges[0].End = 99
	expectedMessages[0].Text = "mutated"
	members[0] = clitest.CompletionItemAt(99)
	targets[0] = clitest.CompletionTargetAt(99)
	proof.Require(t, good...)
	proof.Require(t, good...)
	after, err := proof.Completion()
	if err != nil {
		t.Fatal("evaluation changed the retained completion observation (check 1): err is non-nil, want nil")
	}
	if !slices.Equal(after.Items[0].SearchTerms, []string{"other", "chosen"}) {
		t.Fatal("evaluation changed the retained completion observation (check 2): !slices.Equal(after.Items[0].SearchTerms, []string{\"other\", \"chosen\"}) = true, want false")
	}
	if !slices.Equal(after.Items[0].CommitCharacters, []rune{'/', ':'}) {
		t.Fatal("evaluation changed the retained completion observation (check 3): !slices.Equal(after.Items[0].CommitCharacters, []rune{'/', ':'}) = true, want false")
	}
	if !slices.Equal(after.Items[0].Match.Ranges, []cli.CompletionRange{{
		Start: 0,
		End:   3,
	}}) {
		t.Fatal("evaluation changed the retained completion observation (check 4): !slices.Equal(after.Items[0].Match.Ranges, []cli.CompletionRange{{   Start: 0,   End:   3,  }}) = true, want false")
	}
	if !slices.Equal(after.Messages, messages) {
		t.Fatal("evaluation changed the retained completion observation (check 5): !slices.Equal(after.Messages, messages) = true, want false")
	}
}

func TestCompletionRejectsInvalidGroupIdentity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		groups []cli.CompletionGroup
	}{
		{
			name: "duplicate identity",
			groups: []cli.CompletionGroup{
				{
					ID:    "same",
					Label: "one",
				},
				{
					ID:    "same",
					Label: "two",
				},
			},
		},
		{
			name: "empty identity",
			groups: []cli.CompletionGroup{
				{
					Label: "empty identity",
				},
			},
		},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Item string }
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Groups: scenario.groups,
						}
						return contribution, nil
					}
					flag := root.Flags.String(&root.Config.Item)
					completion := flag.CompleteBy(complete)
					completion.Long("item")
				},
			}
			app := clitest.Compile(t, definition)
			ctx := t.Context()
			request := cli.CompletionRequest{
				Args: []string{"--item", ""},
				Cursor: cli.CompletionCursor{
					Argument: 1,
				},
				Client: cli.CompletionClient{
					Capabilities: cli.CompletionClientCapabilities{
						Groups: true,
					},
				},
			}
			proof := clitest.Complete(ctx, app, request)
			completion, err := proof.Completion()
			if err == nil {
				t.Fatal("invalid group identity was accepted")
			}
			if len(completion.Groups) != 0 {
				t.Fatalf("published %d invalid groups, want none: %+v", len(completion.Groups), completion.Groups)
			}
			diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution)
			present := diagnostic.Present()
			failure := clitest.FailsWith(present)
			proof.Require(t, failure)
		})
	}
}

// Approximate matching publishes nonzero edits. The prefix control alone
// cannot distinguish a correct expectation from one that always reads zero.
func TestCompletionNonzeroMatchEdits(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "alpha",
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Item)
			completion := flag.CompleteBy(complete)
			completion.Long("item")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--item", "alphax"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     6,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeApproximate,
				Case: cli.CompletionCaseSensitive,
			},
			Capabilities: cli.CompletionClientCapabilities{
				MatchRanges: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	observed, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(observed.Items) != 1 {
		t.Fatalf("got %d completion items, want 1", len(observed.Items))
	}
	if observed.Items[0].Match.Edits != 1 {
		t.Fatalf("got %d edits, want 1", observed.Items[0].Match.Edits)
	}
	item := clitest.CompletionItem("alpha")
	matchRange := cli.CompletionRange{
		Start: 0,
		End:   5,
	}
	matchChecks := []clitest.CompletionExpectation{
		clitest.CompletionItemsExactly(item),
		item.Match(cli.CompletionMatchKindApproximate),
		item.MatchEdits(1),
		item.MatchRangesExactly(matchRange),
	}
	proof.Require(t, matchChecks...)
}
