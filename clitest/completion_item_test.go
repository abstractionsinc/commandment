package clitest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A successful by-value Completion item resolution names the observed public
// item and keeps the caller's expected property.
func TestCompletionItemByValueUsesResolvedPublicIdentity(t *testing.T) {
	t.Parallel()

	single := completionByValueSingle(t)
	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionItem("resolved-value-canary").Present(),
		clitest.CompletionItem("resolved-value-canary").DisplayText("Observed Display Canary"),
		clitest.CompletionItem("resolved-value-canary").Presentation("Observed Display Canary", "Observed Description Canary"),
	}
	single.Require(t, completionExpectations2...)
}

func completionByValueSingle(t *testing.T) clitest.CompletionResult {
	t.Helper()
	return completionByValueResult(t, []cli.CompletionCandidate{{
		Value:       "resolved-value-canary",
		DisplayText: "Observed Display Canary",
		Description: "Observed Description Canary",
	}}, nil, 0)
}

func completionByValueDuplicate(t *testing.T) clitest.CompletionResult {
	t.Helper()
	return completionByValueResult(t, []cli.CompletionCandidate{{
		Value:       "duplicate-value-canary",
		DisplayText: "First Display",
		GroupID:     "group",
	}, {
		Value:       "duplicate-value-canary",
		DisplayText: "Second Display",
		GroupID:     "group",
	}}, []cli.CompletionGroup{{
		ID:    "group",
		Label: "Group",
	}}, 0)
}

func completionByValueResult(t *testing.T, candidates []cli.CompletionCandidate, groups []cli.CompletionGroup, limit int) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Target string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: candidates,
					Groups:     groups,
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Target).CompleteBy(complete).Long("target")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--target", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
				Groups:       true,
			},
		},
		Limit: limit,
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

func TestPartialCompletionRetainsCommittedItem(t *testing.T) {
	t.Parallel()

	proof := partialCompletionFixture(t)
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure).Present())
	completionExpectations := []clitest.CompletionExpectation{
		failure,
		clitest.CompletionPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionNoRefreshOnInput(),
		clitest.CompletionItemAt(0).Present(),
		clitest.CompletionItemAt(0).Value("retained"),
		clitest.CompletionItemAt(0).Description("retained description"),
		clitest.CompletionGroupAt(0).Present(),
		clitest.CompletionGroupAt(0).Priority(3),
		clitest.CompletionItemAt(0).Group(clitest.CompletionGroupAt(0)),
		clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
	}
	proof.Require(t, completionExpectations...)
}

func partialCompletionFixture(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct {
		Dynamic string
		Peer    string
	}
	cause := errors.New("dynamic domain failed")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		// The intrinsic "completion" command would otherwise add a real
		// command-entry candidate beside the argument candidate. Disable it so
		// this observation isolates the accepted partial argument prefix.
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("uncommitted", "uncommitted")
				return cause
			})
			dynamic := root.Values.Value(&root.Config.Dynamic, domain)
			peer := root.Values.String(&root.Config.Peer)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(dynamic, "dynamic")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:       "retained",
							Description: "retained description",
							GroupID:     "peer",
						}},
						Groups: []cli.CompletionGroup{{
							ID:       "peer",
							Label:    "Peer",
							Priority: 3,
						}},
					}
					return contribution, nil
				}
				form.ValueFor(peer, "peer").CompleteBy(complete)
			})
		},
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
				Groups:       true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	observed, err := proof.Completion()
	if !errors.Is(err, cause) {
		t.Fatal("invalid partial completion premise: expected cause not retained")
	}
	if !observed.Partial {
		t.Fatal("invalid partial completion premise: partial = false, want true")
	}
	if observed.Truncated {
		t.Fatal("invalid partial completion premise: truncated = true, want false")
	}

	// The failed dynamic domain stages "uncommitted" but must not publish it.
	// The independent callback candidate "retained" is the accepted committed
	// prefix; a zero LifecycleState on a contributed candidate means Unknown,
	// not "uncommitted" (that field only describes declaration lifecycle).
	if len(observed.Items) != 1 {
		t.Fatalf("failed domain leaked or committed item was lost (check 1): len(observed.Items) = %d, want %d", len(observed.Items), 1)
	}
	if observed.Items[0].Value != "retained" {
		t.Fatal("failed domain leaked or committed item was lost (check 2): observed.Items[0].Value != \"retained\" = true, want false")
	}
	if len(observed.Items[0].TargetIndexes) == 0 {
		t.Fatal("failed domain leaked or committed item was lost (check 3): len(observed.Items[0].TargetIndexes) == 0 = true, want false")
	}
	if len(observed.Groups) != 1 {
		t.Fatalf("failed domain leaked or committed item was lost (check 4): len(observed.Groups) = %d, want %d", len(observed.Groups), 1)
	}
	if observed.Groups[0].ID != "peer" {
		t.Fatal("failed domain leaked or committed item was lost (check 5): observed.Groups[0].ID != \"peer\" = true, want false")
	}
	if observed.Items[0].GroupID != "peer" {
		t.Fatal("failed domain leaked or committed item was lost (check 6): observed.Items[0].GroupID != \"peer\" = true, want false")
	}

	for _, item := range observed.Items {
		if item.Value == "uncommitted" {
			t.Fatalf("failed domain candidate leaked: %+v", observed.Items)
		}
	}
	return proof
}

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

// A group is proven through the real emitted group, its ordered membership and
// each item's published GroupID. Free-form value candidates carry no exact
// declaration identity, so a declaration-kind claim must be disproved.
func TestGroupedCompletionTargetsItemsGroupsAndFreeFormIdentity(t *testing.T) {
	t.Parallel()
	proof := groupedCompletion(t)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("expected one target, two items and one group (check 1): err is non-nil, want nil")
	}
	if len(completion.Targets) != 1 {
		t.Fatalf("expected one target, two items and one group (check 2): len(completion.Targets) = %d, want %d", len(completion.Targets), 1)
	}
	if len(completion.Items) != 2 {
		t.Fatalf("expected one target, two items and one group (check 3): len(completion.Items) = %d, want %d", len(completion.Items), 2)
	}
	if len(completion.Groups) != 1 {
		t.Fatalf("expected one target, two items and one group (check 4): len(completion.Groups) = %d, want %d", len(completion.Groups), 1)
	}

	for index, item := range completion.Items {
		if item.Declaration != (cli.DeclarationIdentity{}) {
			t.Fatalf("free-form completion item %d unexpectedly declares %+v", index, item.Declaration)
		}
	}
	group := clitest.CompletionGroup("services")
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionTargetAt(0).Spelling("--path"),
		clitest.CompletionItemsExactly(clitest.CompletionItem("alpha"), clitest.CompletionItem("beta")),
		clitest.CompletionGroupsExactly(group),
		group.Label("Services"),
		group.Priority(2),
		clitest.CompletionItem("alpha").Group(group),
		clitest.CompletionItem("beta").Group(group),
		group.ItemsExactly(clitest.CompletionItem("alpha"), clitest.CompletionItem("beta")),
	}
	proof.Require(t, completionExpectations...)
}

func groupedCompletion(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type configuration struct {
		Path string
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:       "alpha",
							DisplayText: "Alpha Service",
							GroupID:     "services",
						},
						{
							Value:       "beta",
							DisplayText: "Beta Service",
							GroupID:     "services",
						},
					},
					Groups: []cli.CompletionGroup{{
						ID:       "services",
						Label:    "Services",
						Priority: 2,
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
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
				Descriptions: true,
				Groups:       true,
			},
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

func TestProtectedCompletionIdentityIsNotLexicalEvidence(t *testing.T) {
	t.Parallel()
	proof := proofBoundarySensitiveCompletion(t)
	item := clitest.CompletionItemAt(0)
	exact := clitest.CompletionItemsExactly(item)
	sensitive := item.Sensitive()
	proof.Require(t, exact, sensitive)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("sensitive completion request failed")
	}
	if len(completion.Items) != 1 {
		t.Fatalf("got %d completion items, want one redacted candidate", len(completion.Items))
	}
	if completion.Items[0].Value != "" {
		t.Fatal("sensitive candidate retained its spelling")
	}
}

func proofBoundarySensitiveCompletion(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Path string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:     "prefix-secret",
							Sensitive: true,
						},
					},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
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
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}
