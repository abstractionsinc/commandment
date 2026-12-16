package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A projected command item carries exact CommandEntry identity resolved through
// the same application's Schema; display text alone is not that identity.
func TestCommandCompletionDeclarationIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			run := func(context.Context, *configuration) error { return nil }
			command := cli.Command[configuration]{
				Name: "serve",
				Run:  run,
			}
			root.Subcommands.Command(command)
			statusRun := func(context.Context, *configuration) error { return nil }
			statusCommand := cli.Command[configuration]{
				Name: "status",
				Run:  statusRun,
			}
			root.Subcommands.Command(statusCommand)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"se"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     2,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	serveEntry := clitest.ResolveDeclaration(t, schema, clitest.Command("serve").CanonicalEntry())
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionItemsExactly(clitest.CompletionItem("serve")),
		clitest.CompletionItem("serve").Declaration(serveEntry),
		clitest.CompletionItem("serve").DeclarationKind(cli.DeclarationKindCommandEntry),
	}
	proof.Require(t, completionExpectations...)
}

// The returned snapshot can prove the members it contains even when the
// producer truncated the operation. Complete absence and exhaustive exactness
// remain unprovable there, while a complete observation disproves a missing
// value.
func TestCompletionObservedVersusAuthoritativeCompleteness(t *testing.T) {
	t.Parallel()
	truncated := proofTruncatedCompletion(t)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionTruncated(),
		clitest.CompletionItemAt(0).Present(),
		clitest.CompletionItemAt(0).Value("alpha"),
		clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
	}
	truncated.Require(t, completionExpectations...)
	complete := groupedCompletion(t)
	complete.Require(t, clitest.CompletionItem("gamma").Absent())
}

func groupedCompletionProof(t *testing.T, limit int) clitest.CompletionResult {
	t.Helper()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:   "alpha",
						GroupID: "group",
					}, {
						Value:   "beta",
						GroupID: "group",
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "group",
						Label: "Group",
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Value)
			completion := flag.CompleteBy(complete)
			completion.Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
		Limit: limit,
	}
	result := clitest.Complete(ctx, app, request)
	return result
}

func TestIncompleteCompletionCollectionAuthority(t *testing.T) {
	t.Parallel()
	complete := groupedCompletionProof(t, 0)
	full, err := complete.Completion()
	if err != nil {
		t.Fatal("invalid complete premise (check 1): err is non-nil, want nil")
	}
	if full.Partial {
		t.Fatal("invalid complete premise (check 2): full.Partial = true, want false")
	}
	if full.Truncated {
		t.Fatal("invalid complete premise (check 3): full.Truncated = true, want false")
	}
	if len(full.Items) != 2 {
		t.Fatalf("invalid complete premise (check 4): len(full.Items) = %d, want %d", len(full.Items), 2)
	}
	if len(full.Groups) != 1 {
		t.Fatalf("invalid complete premise (check 5): len(full.Groups) = %d, want %d", len(full.Groups), 1)
	}
	if len(full.Targets) != 1 {
		t.Fatalf("invalid complete premise (check 6): len(full.Targets) = %d, want %d", len(full.Targets), 1)
	}

	partial := groupedCompletionProof(t, 1)
	observed, err := partial.Completion()
	if err != nil {
		t.Fatal("invalid truncated premise (check 1): err is non-nil, want nil")
	}
	if !observed.Truncated {
		t.Fatal("invalid truncated premise (check 2): observed.Truncated = false, want true")
	}
	if len(observed.Items) != 1 {
		t.Fatalf("invalid truncated premise (check 3): len(observed.Items) = %d, want %d", len(observed.Items), 1)
	}
	if observed.Items[0].Value != "alpha" {
		t.Fatal("invalid truncated premise (check 4): observed.Items[0].Value != \"alpha\" = true, want false")
	}
	if len(observed.Groups) != 1 {
		t.Fatalf("invalid truncated premise (check 5): len(observed.Groups) = %d, want %d", len(observed.Groups), 1)
	}
	if observed.Groups[0].ID != "group" {
		t.Fatal("invalid truncated premise (check 6): observed.Groups[0].ID != \"group\" = true, want false")
	}
	if len(observed.Targets) != 1 {
		t.Fatalf("invalid truncated premise (check 7): len(observed.Targets) = %d, want %d", len(observed.Targets), 1)
	}
	if observed.Targets[0].Kind != cli.CompletionTargetFlagValue {
		t.Fatalf("invalid truncated premise (check 8): observed.Targets[0].Kind = %v, want %v", observed.Targets[0].Kind, cli.CompletionTargetFlagValue)
	}

	item := clitest.CompletionItem("alpha")
	group := clitest.CompletionGroup("group")
	target := clitest.CompletionTarget(cli.CompletionTargetFlagValue)
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionNoRefreshOnInput(),
		item.Present(),
		group.Present(),
		target.Present(),
		clitest.CompletionMessagesExactly(),
		clitest.CompletionDelegation().Absent(),
		clitest.CompletionItemsExactly(item, clitest.CompletionItem("beta")),
		clitest.CompletionGroupsExactly(group),
		clitest.CompletionTargetsExactly(target),
	}
	complete.Require(t, expectations...)
	partialExpectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionTruncated(),
		clitest.CompletionNoRefreshOnInput(),
		clitest.CompletionItemAt(0).Value("alpha"),
		clitest.CompletionGroupAt(0).Present(),
		clitest.CompletionTargetAt(0).Present(),
		clitest.CompletionObservedItemsExactly(item),
		clitest.CompletionObservedGroupsExactly(group),
		clitest.CompletionObservedTargetsExactly(target),
	}
	partial.Require(t, partialExpectations...)
}

func TestProtectedCompletionRetainsAuthorizedMetadata(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:     "private-value",
						Kind:      cli.CompletionCandidateValue,
						Sensitive: true,
					}},
					Groups: []cli.CompletionGroup{{
						ID:        "private-id",
						Label:     "private-label",
						Sensitive: true,
					}},
				}
				return contribution, nil
			}
			flag := root.Flags.String(&root.Config.Value)
			completion := flag.CompleteBy(complete)
			completion.Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups:         true,
				CandidateKinds: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(completion.Items) != 1 {
		t.Fatalf("got %d completion items, want 1", len(completion.Items))
	}
	if !completion.Items[0].Sensitive {
		t.Fatal("completion item is not sensitive")
	}
	if completion.Items[0].Kind != cli.CompletionCandidateValue {
		t.Fatalf("protected item kind: got %v, want value", completion.Items[0].Kind)
	}
	if completion.Items[0].Declaration != (cli.DeclarationIdentity{}) {
		t.Fatal("protected value candidate has a declaration identity")
	}
	if len(completion.Groups) != 1 {
		t.Fatalf("got %d completion groups, want 1", len(completion.Groups))
	}
	if !completion.Groups[0].Sensitive {
		t.Fatal("completion group is not sensitive")
	}
	item := clitest.CompletionItemAt(0)
	metadata := []clitest.CompletionExpectation{
		item.Sensitive(),
		item.Kind(cli.CompletionCandidateValue),
	}
	proof.Require(t, metadata...)
}

func TestProtectedCompletionRetainsSensitivityAndPublicSiblings(t *testing.T) {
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
						Value:     "secret",
						Sensitive: true,
					}, {
						Value: "ordinary",
					}},
					Groups: []cli.CompletionGroup{{
						ID:        "private",
						Label:     "private-label",
						Sensitive: true,
					}, {
						ID: "public",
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
	if err != nil {
		t.Fatal(err)
	}
	if len(completion.Items) != 2 {
		t.Fatalf("got %d completion items, want 2", len(completion.Items))
	}
	if len(completion.Groups) != 2 {
		t.Fatalf("got %d completion groups, want 2", len(completion.Groups))
	}
	protectedItem, publicItem, protectedGroup, publicGroup := -1, -1, -1, -1
	for j, item := range completion.Items {
		if item.Sensitive {
			protectedItem = j
		} else if item.Value == "ordinary" {
			publicItem = j
		}
	}
	for j, group := range completion.Groups {
		if group.Sensitive {
			protectedGroup = j
		} else if group.ID == "public" {
			publicGroup = j
		}
	}
	if protectedItem < 0 {
		t.Fatal("missing protected item")
	}
	if publicItem < 0 {
		t.Fatal("missing public item")
	}
	if protectedGroup < 0 {
		t.Fatal("missing protected group")
	}
	if publicGroup < 0 {
		t.Fatal("missing public group")
	}
	item := clitest.CompletionItemAt(protectedItem)
	ordinary := clitest.CompletionItemAt(publicItem)
	group := clitest.CompletionGroupAt(protectedGroup)
	ordinaryGroup := clitest.CompletionGroupAt(publicGroup)
	publicChecks := []clitest.CompletionExpectation{
		item.Sensitive(),
		group.Sensitive(),
		ordinary.Value("ordinary"),
		ordinary.Description(""),
		ordinary.Detail(""),
		ordinary.SearchTermsExactly(),
		ordinary.CommitCharactersExactly(),
		ordinaryGroup.Label(""),
	}
	proof.Require(t, publicChecks...)
}

// A rejected native Completion request establishes no admitted result product.
// Exact content collections and partiality markers cannot be proved from its
// zero artifact; only the retained failure report remains authoritative.
func TestRejectedCompletionRequestIsNotAnAdmittedProduct(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"gr"},
		Cursor: cli.CompletionCursor{
			Argument: -1,
			Byte:     -1,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionRequest).Present()))

	// A genuine admitted empty result remains provable.
	emptyDefinition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(builder *cli.CommandBuilder[struct{}]) {
			builder.Subcommands.Command(cli.Command[struct{}]{
				Name: "only",
			})
		},
	}
	emptyApp := clitest.Compile(t, emptyDefinition)
	admittedRequest := cli.CompletionRequest{
		Args: []string{"only", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	admitted := clitest.Complete(ctx, emptyApp, admittedRequest)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionNotPartial(),
		clitest.CompletionNotTruncated(),
		clitest.CompletionItemsExactly(),
	}
	admitted.Require(t, completionExpectations...)
}

func TestProtectedDelegationRetainsOnlyAuthorizedFacts(t *testing.T) {
	t.Parallel()
	type config struct{ Rest []string }
	const argument = "protected-delegation-argument"
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			text := cli.Value.String()
			rest := root.Values.Sequence(&root.Config.Rest, text)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				delegate := func(_ context.Context, _ *config, req cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
					args := append([]string(nil), req.Args...)
					delegation := cli.CompletionDelegation{
						Args:      args,
						Cursor:    req.Cursor,
						Sensitive: true,
					}
					return delegation, nil
				}
				arity := cli.Count.ZeroOrMore()
				term := form.Remainder(rest, "rest", arity)
				term.DelegateCompletionBy(delegate)
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{argument},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     len(argument),
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Delegation: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if completion.Delegation == nil {
		t.Fatal("missing delegation")
	}
	if !completion.Delegation.Sensitive {
		t.Fatal("delegation is not sensitive")
	}
	wantArgs := []string{argument}
	if !slices.Equal(completion.Delegation.Args, wantArgs) {
		t.Fatal("unexpected delegation arguments")
	}
	if completion.Delegation.Cursor != request.Cursor {
		t.Fatalf("unexpected delegation cursor: %+v", completion.Delegation.Cursor)
	}
	if completion.Partial {
		t.Fatal("delegation is partial")
	}
	if completion.Truncated {
		t.Fatal("delegation is truncated")
	}
	if len(completion.Items) != 0 {
		t.Fatalf("delegation published %d items, want none", len(completion.Items))
	}
	if len(completion.NativeRequests) != 0 {
		t.Fatalf("delegation published %d native requests, want none", len(completion.NativeRequests))
	}
	delegation := clitest.CompletionDelegation()
	publicChecks := []clitest.CompletionExpectation{
		delegation.Present(),
		delegation.Sensitive(),
		delegation.ArgsExactly(argument),
		delegation.Cursor(request.Cursor),
		clitest.CompletionItemsExactly(),
		clitest.CompletionNativeRequestsExactly(),
	}
	proof.Require(t, publicChecks...)
}

func TestCompletionDependenciesUseDeclarationIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Profile, Item, Path string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.String(&root.Config.Profile)
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}
			root.Flags.String(&root.Config.Item).CompleteBy(complete).From(profile.OptionalDependency()).Long("item")
			root.Arguments.String(&root.Config.Path, "path").CompleteBy(complete).From(profile.OptionalDependency())
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"path"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	root := clitest.RootCommand()
	profile := root.ValueAt(0)
	flag := root.Flag("--item").Completion()
	term := root.Argument("path").Completion()
	observation, err := inspection.Inspection()
	if err != nil {
		t.Fatalf("invalid dependency fixture: %v", err)
	}
	rootRecord := observation.Commands[observation.CommandOrder[0]]
	if len(rootRecord.Values) == 0 {
		t.Fatal("missing declared completion dependency")
	}
	dependency, ok := observation.Values[rootRecord.Values[0]]
	if !ok || dependency.State != cli.ResolutionStateInactive {
		t.Fatalf("completion dependency did not retain inactive declaration identity: %+v", dependency)
	}
	correct := []clitest.DeclarationExpectation{flag.DependenciesExactly(profile), term.DependenciesExactly(profile)}
	for _, e := range correct {
		schema.Require(t, e)
		reference.Require(t, e)
		inspection.Require(t, e)
	}
}

func TestCompletionMessageDelegationAndTargetAuthority(t *testing.T) {
	t.Parallel()

	type config struct {
		Public, Secret string
		Rest           []string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageInformation,
						Text: "ordinary message",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Public).CompleteBy(complete).Long("public")
			completeForFixture := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Messages: []cli.CompletionMessage{{
						Kind:      cli.CompletionMessageInformation,
						Text:      "private-observation-canary",
						Sensitive: true,
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Secret).CompleteBy(completeForFixture).Long("secret")
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				delegateCompletion := func(_ context.Context, _ *config, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
					delegation := cli.CompletionDelegation{
						Args:   request.Args,
						Cursor: request.Cursor,
					}
					return delegation, nil
				}
				form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).DelegateCompletionBy(delegateCompletion)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--public", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Messages: true,
			},
		},
	}
	ctx := t.Context()
	ordinary := clitest.Complete(ctx, app, request)
	request.Args = []string{"--secret", ""}
	protected := clitest.Complete(ctx, app, request)
	rawOrdinary, ordinaryErr := ordinary.Completion()
	rawProtected, protectedErr := protected.Completion()
	if ordinaryErr != nil {
		t.Fatal("message projection (check 1): ordinaryErr is non-nil, want nil")
	}
	if protectedErr != nil {
		t.Fatal("message projection (check 2): protectedErr is non-nil, want nil")
	}
	if len(rawOrdinary.Messages) != 1 {
		t.Fatal("message projection (check 3): len(rawOrdinary.Messages) != 1 = true, want false")
	}
	if len(rawProtected.Messages) != 1 {
		t.Fatal("message projection (check 4): len(rawProtected.Messages) != 1 = true, want false")
	}
	if rawOrdinary.Messages[0].Text != "ordinary message" {
		t.Fatal("message projection (check 5): rawOrdinary.Messages[0].Text != \"ordinary message\" = true, want false")
	}
	if rawOrdinary.Messages[0].Sensitive {
		t.Fatal("message projection (check 6): rawOrdinary.Messages[0].Sensitive = true, want false")
	}
	if !rawProtected.Messages[0].Sensitive {
		t.Fatal("message projection (check 7): rawProtected.Messages[0].Sensitive = false, want true")
	}
	if rawProtected.Messages[0].Text != "" {
		t.Fatal("message projection (check 8): rawProtected.Messages[0].Text != \"\" = true, want false")
	}

	root := clitest.RootCommand()
	schema := clitest.Schema(app)
	rawSchema := schema.Schema()
	if len(rawSchema.Commands[rawSchema.Root].ArgumentForms) != 1 {
		t.Fatalf("delegated form inventory")
	}
	partial := partialCompletionFixture(t)
	partialRaw, partialErr := partial.Completion()
	if partialErr == nil {
		t.Fatal("partial acquisition (check 1): partialErr is nil, want non-nil")
	}
	if !partialRaw.Partial {
		t.Fatal("partial acquisition (check 2): partialRaw.Partial = false, want true")
	}
	if partialRaw.Truncated {
		t.Fatal("partial acquisition (check 3): partialRaw.Truncated = true, want false")
	}

	commandTargetDefinition := cli.Definition[struct{}]{
		Name: "syntax",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
			})
		},
	}
	commandTargetApp := clitest.Compile(t, commandTargetDefinition)
	commandProofRequest := cli.CompletionRequest{
		Args: []string{"c"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     1,
		},
	}
	commandProof := clitest.Complete(ctx, commandTargetApp, commandProofRequest)
	rawCommand, commandErr := commandProof.Completion()
	if commandErr != nil {
		t.Fatal("command target premise (check 1): commandErr is non-nil, want nil")
	}
	if len(rawCommand.Targets) != 1 {
		t.Fatalf("command target premise (check 2): len(rawCommand.Targets) = %d, want %d", len(rawCommand.Targets), 1)
	}
	if rawCommand.Targets[0].Kind != cli.CompletionTargetCommand {
		t.Fatalf("command target premise (check 3): rawCommand.Targets[0].Kind = %v, want %v", rawCommand.Targets[0].Kind, cli.CompletionTargetCommand)
	}
	if rawCommand.Targets[0].ValueID != 0 {
		t.Fatalf("command target premise (check 4): rawCommand.Targets[0].ValueID = %v, want %v", rawCommand.Targets[0].ValueID, 0)
	}
	if rawCommand.Targets[0].Command == 0 {
		t.Fatal("command target premise (check 5): rawCommand.Targets[0].Command == 0 = true, want false")
	}

	target := clitest.CompletionTargetAt(0)
	t.Run("expected-public-message", func(t *testing.T) {
		t.Parallel()
		ordinary.Require(t, clitest.CompletionObservedMessagesExactly(cli.CompletionMessage{
			Kind: cli.CompletionMessageInformation,
			Text: "ordinary message",
		}))
	})
	t.Run("redacted-message-structural", func(t *testing.T) {
		t.Parallel()
		protected.Require(t, clitest.CompletionObservedMessagesExactly(cli.CompletionMessage{
			Kind:      cli.CompletionMessageInformation,
			Sensitive: true,
		}))
	})
	t.Run("declared-delegation", func(t *testing.T) {
		t.Parallel()
		schema.Require(t, root.ArgumentFormAt(0).TermAt(0).Completion().Delegated())
	})
	t.Run("command-target-command-present", func(t *testing.T) {
		t.Parallel()
		commandProof.Require(t, target.CommandIdentityPresent())
	})
}

// A complete Completion records default selection as a real step. Selection
// answers over that step must be definite: the recorded default is selected,
// and unrecorded default or command-entry identities are not selected.
func TestCompletionDefaultAndUnrecordedEntrySelection(t *testing.T) {
	t.Parallel()

	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "completion-default",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			}).Default()
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid completion premise: partial (check 1): err is non-nil, want nil")
	}
	if completion.Partial {
		t.Fatal("invalid completion premise: partial (check 2): completion.Partial = true, want false")
	}
	if completion.Truncated {
		t.Fatal("invalid completion premise: partial (check 3): completion.Truncated = true, want false")
	}

	if len(completion.Selection.Steps) != 1 {
		t.Fatalf("invalid completion default selection premise (check 1): len(completion.Selection.Steps) = %d, want %d", len(completion.Selection.Steps), 1)
	}
	if completion.Selection.Steps[0].Kind != cli.CommandSelectionStepDefault {
		t.Fatalf("invalid completion default selection premise (check 2): completion.Selection.Steps[0].Kind = %v, want %v", completion.Selection.Steps[0].Kind, cli.CommandSelectionStepDefault)
	}
	if completion.Selection.Steps[0].Default == 0 {
		t.Fatal("invalid completion default selection premise (check 3): completion.Selection.Steps[0].Default == 0 = true, want false")
	}
	if completion.Selection.Steps[0].Input != (cli.InputOriginID{}) {
		t.Fatal("invalid completion default selection premise (check 4): completion.Selection.Steps[0].Input != (cli.InputOriginID{}) = true, want false")
	}

	selected := clitest.CommandDefaultByID(completion.Selection.Steps[0].Default)
	unrecordedDefault := clitest.CommandDefaultByID(999999)
	unrecordedEntry := clitest.CommandEntryByID(999999)

	completionExpectations := []clitest.CompletionExpectation{
		selected.Selected(),
		clitest.SelectionStepsExactly(selected.SelectionStep().Selects(clitest.CommandByID(completion.Selection.Root), clitest.CommandByID(completion.Selection.Selected))),
		unrecordedDefault.NotSelected(),
		unrecordedEntry.NotSelected(),
	}
	proof.Require(t, completionExpectations...)
}

func TestCompletionDiagnosticReason(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	var producerCalls int
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					producerCalls++
					return cli.CompletionContribution{}, nil
				}
				term := form.String(&form.Config.Value, "value")
				term.CompleteBy(complete)
			})
		},
	}
	app := clitest.Compile(t, definition)
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:      request.Path,
			Revision: cli.Revision("r1"),
			Content:  []byte(" "),
		}
		return response, nil
	}
	request := cli.CompletionRequest{
		Args: []string{"@first", "@second", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
		Limits: cli.AnalysisLimits{
			ResponseFiles: cli.ResponseFileLimits{
				TotalSourceBytes: 1,
			},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err == nil {
		t.Fatal("response-file limit did not reject completion")
	}
	if producerCalls != 0 {
		t.Fatalf("completion producer ran %d times after response-file budget rejection, want none", producerCalls)
	}
	const reason = "total-source-bytes"
	diagnosticReport := cli.Diagnostics(err)
	views := []struct {
		name        string
		diagnostics []cli.Diagnostic
	}{
		{
			name:        "completion",
			diagnostics: completion.Diagnostics,
		},
		{
			name:        "error report",
			diagnostics: diagnosticReport.Diagnostics,
		},
	}
	for _, view := range views {
		var count int
		for _, diagnostic := range view.diagnostics {
			if diagnostic.Code != cli.DiagnosticResponseFileLimitExceeded {
				continue
			}
			count++
			if diagnostic.Reason != reason {
				t.Fatalf("%s diagnostic reason: got %q, want %q", view.name, diagnostic.Reason, reason)
			}
			if diagnostic.Sensitive {
				t.Fatalf("%s public response-file limit diagnostic is sensitive", view.name)
			}
			if diagnostic.InputRedacted {
				t.Fatalf("%s public response-file limit diagnostic redacts input", view.name)
			}
		}
		if count != 1 {
			t.Fatalf("%s response-file limit diagnostic count: got %d, want 1", view.name, count)
		}
	}
	locator := clitest.Diagnostic(cli.DiagnosticResponseFileLimitExceeded)
	present := locator.Present()
	failure := clitest.FailsWith(present)
	failureChecks := []clitest.CompletionExpectation{
		failure,
		locator.Reason(reason),
	}
	proof.Require(t, failureChecks...)
	report := clitest.Diagnostics(err)
	reasonCheck := locator.Reason(reason)
	report.Require(t, reasonCheck)
}

// Completion item declarations are exact heterogeneous identities produced by
// the real completion operation. Each resolved expectation is rebound from an
// existing Schema identity; the callback candidate legitimately has no identity.
func TestCompletionDeclarationIdentity(t *testing.T) {
	t.Parallel()
	app, _ := helpGroupApplication(t)
	schema := clitest.Schema(app)
	root := clitest.RootCommand()
	childEntry := clitest.ResolveDeclaration(t, schema, root.Command("child").CanonicalEntry())
	helpEntry := clitest.ResolveDeclaration(t, schema, root.ActionEntries(cli.InvocationActionHelp).Long("--help"))
	verboseSpelling := clitest.ResolveDeclaration(t, schema, root.Flag("--verbose").Spelling("--verbose"))
	stopTerm := clitest.ResolveDeclaration(t, schema, root.ArgumentLiteral("stop"))
	prodEntry := clitest.ResolveDeclaration(t, schema, root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).Entry("prod"))

	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	positional := clitest.Complete(ctx, app, request)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionItem("child").Declaration(childEntry),
		clitest.CompletionItem("child").DeclarationKind(cli.DeclarationKindCommandEntry),
		clitest.CompletionItem("stop").Declaration(stopTerm),
		clitest.CompletionItem("stop").DeclarationKind(cli.DeclarationKindArgumentTerm),
	}
	positional.Require(t, completionExpectations...)
	flagsRequest := cli.CompletionRequest{
		Args: []string{"--"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     2,
		},
	}
	flags := clitest.Complete(ctx, app, flagsRequest)
	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionItem("--verbose").Declaration(verboseSpelling),
		clitest.CompletionItem("--verbose").DeclarationKind(cli.DeclarationKindFlagSpelling),
		clitest.CompletionItem("--help").Declaration(helpEntry),
		clitest.CompletionItem("--help").DeclarationKind(cli.DeclarationKindActionEntry),
	}
	flags.Require(t, completionExpectations2...)
	valuesRequest := cli.CompletionRequest{
		Args: []string{"--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	values := clitest.Complete(ctx, app, valuesRequest)
	completionExpectations3 := []clitest.CompletionExpectation{
		clitest.CompletionItem("prod").Declaration(prodEntry),
		clitest.CompletionItem("prod").DeclarationKind(cli.DeclarationKindValueDomainEntry),
	}
	values.Require(t, completionExpectations3...)
	freeRequest := cli.CompletionRequest{
		Args: []string{"--free", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	free := clitest.Complete(ctx, app, freeRequest)
	observed, err := free.Completion()
	if err != nil {
		t.Fatal("free-form callback completion (check 1): err is non-nil, want nil")
	}
	if len(observed.Items) != 1 {
		t.Fatalf("free-form callback completion (check 2): len(observed.Items) = %d, want %d", len(observed.Items), 1)
	}

	callback := observed.Items[0]
	if callback.Value != "callback-free" || callback.Declaration != (cli.DeclarationIdentity{}) {
		t.Fatalf("free-form callback item = %+v, want zero declaration identity", callback)
	}
}

// Completion declaration capabilities are distinct public modes. A callback
// declaration is dynamic and dependency-bearing, a native declaration retains
// its exact kind/mode, and neither is silently the other.
func TestCompletionDeclarationCapabilities(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[completionCapabilityConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[completionCapabilityConfig]) {
			seed := root.Values.String(&root.Config.Seed)
			complete := func(context.Context, *completionCapabilityConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}
			root.Flags.String(&root.Config.Free).
				CompleteBy(complete).
				From(seed).
				Long("free")
			root.Flags.String(&root.Config.Files).CompleteWith(cli.CompletionNativeFiles).Long("files")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	free := root.Flag("--free").Completion()
	files := root.Flag("--files").Completion()
	freeDeclaration := free.Dynamic()
	freeDependencies := free.DependenciesExactly(root.ValueAt(0))
	filesNative := files.Native(cli.CompletionNativeFiles, cli.CompletionNativeAlways)
	schema := clitest.Schema(app)
	schema.Require(t, freeDeclaration, freeDependencies, filesNative)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, freeDeclaration, freeDependencies, filesNative)
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection.Require(t, freeDeclaration, freeDependencies, filesNative)
}

func TestNativeCompletionComposition(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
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
			root.Flags.String(&root.Config.Item).CompleteBy(complete).FallbackTo(cli.CompletionNativeDirectories).Long("item")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--item", "b"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Native: cli.CompletionNativeCapabilities{
					Directories: true,
				},
			},
		},
	}
	ctx := t.Context()
	native := clitest.Complete(ctx, app, request)
	request.Args = []string{"--item", "a"}
	matched := clitest.Complete(ctx, app, request)
	n, err := native.Completion()
	m, matchedErr := matched.Completion()
	if err != nil {
		t.Fatal("invalid native fallback premise (check 1): err is non-nil, want nil")
	}
	if matchedErr != nil {
		t.Fatal("invalid native fallback premise (check 2): matchedErr is non-nil, want nil")
	}
	if n.Partial {
		t.Fatal("invalid native fallback premise (check 3): n.Partial = true, want false")
	}
	if n.Truncated {
		t.Fatal("invalid native fallback premise (check 4): n.Truncated = true, want false")
	}
	if m.Partial {
		t.Fatal("invalid native fallback premise (check 5): m.Partial = true, want false")
	}
	if m.Truncated {
		t.Fatal("invalid native fallback premise (check 6): m.Truncated = true, want false")
	}
	if len(n.NativeRequests) != 1 {
		t.Fatalf("invalid native fallback premise (check 7): len(n.NativeRequests) = %d, want %d", len(n.NativeRequests), 1)
	}
	if len(n.Targets) != 1 {
		t.Fatalf("invalid native fallback premise (check 8): len(n.Targets) = %d, want %d", len(n.Targets), 1)
	}
	if len(n.Items) != 0 {
		t.Fatalf("invalid native fallback premise (check 9): len(n.Items) = %d, want %d", len(n.Items), 0)
	}
	if len(m.NativeRequests) != 0 {
		t.Fatalf("invalid native fallback premise (check 10): len(m.NativeRequests) = %d, want %d", len(m.NativeRequests), 0)
	}
	if len(m.Items) != 1 {
		t.Fatalf("invalid native fallback premise (check 11): len(m.Items) = %d, want %d", len(m.Items), 1)
	}
	if m.Items[0].Value != "alpha" {
		t.Fatal("invalid native fallback premise (check 12): m.Items[0].Value != \"alpha\" = true, want false")
	}

	if n.NativeRequests[0].Required {
		t.Fatal("invalid native status/target premise (check 1): n.NativeRequests[0].Required = true, want false")
	}
	if n.NativeRequests[0].Conditional {
		t.Fatal("invalid native status/target premise (check 2): n.NativeRequests[0].Conditional = true, want false")
	}
	if n.NativeRequests[0].TargetIndex != 0 {
		t.Fatalf("invalid native status/target premise (check 3): n.NativeRequests[0].TargetIndex = %v, want %v", n.NativeRequests[0].TargetIndex, 0)
	}

	requestAt := clitest.CompletionNativeRequestAt(0)
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionNativeRequestsExactly(requestAt),
		requestAt.Kind(cli.CompletionNativeDirectories),
		requestAt.Mode(cli.CompletionNativeOnNoMatch),
		requestAt.Target().On(clitest.ValueByID(n.Targets[0].ValueID)).Spelling("--item"),
	}
	native.Require(t, expectations...)
	matched.Require(t, clitest.CompletionItemsExactly(clitest.CompletionItem("alpha")), clitest.CompletionNativeRequestsExactly())
}

// Native intent and delegation are distinct published completion facts. The
// native request keeps its target relation; the delegated result owns the
// argument vector and cursor and is exclusive with emitted items.
func TestCompletionNativeRequestAndDelegationFacts(t *testing.T) {
	t.Parallel()
	native := nativeCompletionObservation(t)
	nativeCompletion, err := native.Completion()
	if err != nil {
		t.Fatal("expected one real native request (check 1): err is non-nil, want nil")
	}
	if len(nativeCompletion.NativeRequests) != 1 {
		t.Fatalf("expected one real native request (check 2): len(nativeCompletion.NativeRequests) = %d, want %d", len(nativeCompletion.NativeRequests), 1)
	}

	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionObservedNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestAt(0).Kind(cli.CompletionNativeFiles),
		clitest.CompletionNativeRequestAt(0).Mode(cli.CompletionNativeAlways),
		clitest.CompletionNativeRequestAt(0).Target().Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionNativeRequestAt(0).Target().Spelling("--native"),
	}
	native.Require(t, completionExpectations...)

	delegated := delegatedCompletionObservation(t)
	delegatedCompletion, err := delegated.Completion()
	if err != nil {
		t.Fatal("expected one real completion delegation (check 1): err is non-nil, want nil")
	}
	if delegatedCompletion.Delegation == nil {
		t.Fatal("expected one real completion delegation (check 2): delegatedCompletion.Delegation is nil, want non-nil")
	}

	cursor := cli.CompletionCursor{
		Argument: 0,
		Byte:     1,
	}
	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionItemsExactly(),
		clitest.CompletionDelegation().Present(),
		clitest.CompletionDelegation().ArgsExactly("x"),
		clitest.CompletionDelegation().Cursor(cursor),
	}
	delegated.Require(t, completionExpectations2...)
}

func nativeCompletionObservation(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type configuration struct {
		Native string
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Native).CompleteWith(cli.CompletionNativeFiles).Long("native")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--native", ""},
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
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

func delegatedCompletionObservation(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type configuration struct {
		Rest []string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				delegateCompletion := func(_ context.Context, _ *configuration, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
					delegation := cli.CompletionDelegation{
						Args:   append([]string(nil), request.Args...),
						Cursor: request.Cursor,
					}
					return delegation, nil
				}
				form.Remainder(rest, "rest", cli.Count.ZeroOrMore()).DelegateCompletionBy(delegateCompletion)
			})
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"x"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Delegation: true,
			},
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

// A produced Completion carries the argument input source used to select the
// completion target, and the observed-source expectation is kind-scoped.
func TestCompletionObservedInputSourcesAreKindScoped(t *testing.T) {
	t.Parallel()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			command := cli.Command[config]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[config]) {
					item := child.Values.String(&child.Config.Item)
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Literal("choose")
						complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							contribution := cli.CompletionContribution{
								Candidates: []cli.CompletionCandidate{{
									Value: "alpha",
								}},
							}
							return contribution, nil
						}
						form.ValueFor(item, "item").CompleteBy(complete)
					})
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"serve", "choose", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid completion-source premise (check 1): err is non-nil, want nil")
	}
	if completion.Partial {
		t.Fatal("invalid completion-source premise (check 2): completion.Partial = true, want false")
	}
	if completion.Truncated {
		t.Fatal("invalid completion-source premise (check 3): completion.Truncated = true, want false")
	}

	var argumentsSource cli.InputSourceID
	for id, source := range completion.Sources {
		if source.Kind == cli.InputKindArguments {
			argumentsSource = id
		}
	}
	if argumentsSource == (cli.InputSourceID{}) {
		t.Fatalf("completion lacks an argument source: %+v", completion.Sources)
	}
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionObservedInputSourcesExactly(cli.InputKindArguments, clitest.InputSourceByID(argumentsSource)),
	}
	proof.Require(t, completionExpectations...)
}

// Source descriptions and examples are observed in Schema, and presented text
// in real Reference/Inspection operations. A private evaluator is not the
// authority for the correspondence between authored and localized text.
func TestPresentationTracksAuthoredAndResolvedOperationText(t *testing.T) {
	t.Parallel()
	description := cli.Description{
		Short: "source short",
		Long:  "source long",
	}
	examples := []cli.Example{{
		Description: "source example",
		CommandLine: "alienctl",
	}}
	localization := cli.Localization{
		DefaultLocale: "en",
		Bundles: []cli.TranslationBundle{{
			Locale: "fr",
			Translations: cli.Translations{
				"source short":   "court",
				"source long":    "longue",
				"source example": "exemple", //nolint:misspell // Intentional French localization fixture.
			},
		}},
	}
	definition := cli.Definition[struct{}]{
		Name:         "alienctl",
		Description:  description,
		Examples:     examples,
		Localization: localization,
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
	}
	app := clitest.Compile(t, definition)
	expectLocalization := clitest.LocalizationExactly(localization)
	localization.Bundles[0].Translations["source short"] = "mutated caller input"
	schema := clitest.Schema(app)
	expectations := []clitest.SchemaExpectation{
		expectLocalization,
		expectLocalization,
		clitest.RootCommand().SourceDescription(description),
		clitest.RootCommand().SourceExamplesExactly(examples...),
	}
	schema.Require(t, expectations...)
	presented := cli.Description{
		Short: "court",
		Long:  "longue",
	}
	translatedExamples := []cli.Example{{
		Description: "exemple", //nolint:misspell // Intentional French localization fixture.
		CommandLine: "alienctl",
	}}
	options := cli.ReferenceOptions{
		Locale: "fr",
	}
	reference := clitest.Reference(app, options)
	reference.Require(t, clitest.RootCommand().PresentedDescription(presented), clitest.RootCommand().PresentedExamplesExactly(translatedExamples...))
	ctx := t.Context()
	request := cli.InspectionRequest{
		Locale: "fr",
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspection.Require(t, clitest.RootCommand().PresentedDescription(presented), clitest.RootCommand().PresentedExamplesExactly(translatedExamples...))
}

// Completion presentation is taken from the emitted candidate, not from a
// fabricated cli.Completion or an unevaluated private candidate locator.
func TestCompletionPresentationObservesEmittedCandidate(t *testing.T) {
	t.Parallel()
	type configuration struct{ Path string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:       "serve",
						DisplayText: "Servir",
						Description: "commande",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--path", "ser"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     3,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	proof.Require(t, clitest.CompletionItem("serve").Presentation("Servir", "commande"))
}

func TestRedactedCompletionCandidateRetainsSensitiveIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Path string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:       "secret",
						DisplayText: "sensitive display",
						Description: "sensitive description",
						Sensitive:   true,
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--path", "sec"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     3,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	proof := clitest.Complete(ctx, app, request)
	proof.Require(t, clitest.CompletionItemAt(0).Sensitive())
}
