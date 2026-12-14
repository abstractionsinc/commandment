package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompletionTargetResolvesObservedSubjects(t *testing.T) {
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
		Args: []string{"--item", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if completion.Partial {
		t.Fatal("completion is partial")
	}
	if completion.Truncated {
		t.Fatal("completion is truncated")
	}
	if len(completion.Targets) != 1 {
		t.Fatalf("got %d completion targets, want 1", len(completion.Targets))
	}
	if completion.Targets[0].Command == 0 {
		t.Fatal("target lacks command identity")
	}
	if completion.Targets[0].ValueID == 0 {
		t.Fatal("target lacks value identity")
	}
	root := clitest.RootCommand()
	target := clitest.CompletionTargetAt(0)
	missing := clitest.CompletionTargetAt(3)
	command := clitest.CommandByID(completion.Targets[0].Command)
	value := clitest.ValueByID(completion.Targets[0].ValueID)
	rootTarget := target.On(root)
	commandTarget := target.On(command)
	valueTarget := target.On(value)
	missingRoot := missing.On(root)
	missingItem := clitest.CompletionItemAt(3)
	missingItemTarget := missingItem.TargetAt(0)
	item := clitest.CompletionItemAt(0)
	missingTarget := item.TargetAt(3)
	native := clitest.CompletionNativeRequestAt(0)
	nativeTarget := native.Target()
	positive := []clitest.CompletionExpectation{
		rootTarget.Present(),
		commandTarget.Present(),
		valueTarget.Present(),
		missingRoot.Absent(),
		missingItemTarget.Absent(),
		missingTarget.Absent(),
		nativeTarget.Absent(),
	}
	proof.Require(t, positive...)
}

func TestCompletionIndexedTargetsResolveUnderDuplicateValues(t *testing.T) {
	t.Parallel()
	proof := completionByValueDuplicate(t)
	c, err := proof.Completion()
	if err != nil {
		t.Fatal("invalid ambiguous parent premise (check 1): err is non-nil, want nil")
	}
	if c.Partial {
		t.Fatal("invalid ambiguous parent premise (check 2): c.Partial = true, want false")
	}
	if c.Truncated {
		t.Fatal("invalid ambiguous parent premise (check 3): c.Truncated = true, want false")
	}
	if len(c.Items) != 2 {
		t.Fatalf("invalid ambiguous parent premise (check 4): len(c.Items) = %d, want %d", len(c.Items), 2)
	}
	if c.Items[0].Value != "duplicate-value-canary" {
		t.Fatal("invalid ambiguous parent premise (check 5): c.Items[0].Value != the authored duplicate candidate canary = true, want false")
	}
	if c.Items[1].Value != "duplicate-value-canary" {
		t.Fatal("invalid ambiguous parent premise (check 6): c.Items[1].Value != the authored duplicate candidate canary = true, want false")
	}
	if len(c.Groups) != 1 {
		t.Fatalf("invalid ambiguous parent premise (check 7): len(c.Groups) = %d, want %d", len(c.Groups), 1)
	}
	if c.Groups[0].ID != "group" {
		t.Fatal("invalid ambiguous parent premise (check 8): c.Groups[0].ID != \"group\" = true, want false")
	}

	group := clitest.CompletionGroup("group")
	expectations := []clitest.CompletionExpectation{
		clitest.CompletionItemAt(0).TargetAt(0).Present(),
		clitest.CompletionItemAt(1).TargetAt(0).Present(),
		group.ItemsExactly(clitest.CompletionItemAt(0), clitest.CompletionItemAt(1)),
		clitest.CompletionItemAt(0).Group(group),
		clitest.CompletionItemAt(1).Group(group),
	}
	proof.Require(t, expectations...)
}

func TestCompletionTargetKindRefinementByValueIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.String(&root.Config.First)
			second := root.Values.String(&root.Config.Second)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:       "first",
							Description: "first description",
							GroupID:     "group",
							Recommended: true,
						}},
						Groups: []cli.CompletionGroup{{
							ID:    "group",
							Label: "Group",
						}},
					}
					return contribution, nil
				}
				term := form.ValueFor(first, "first")
				term.CompleteBy(complete)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value:        "second",
							Description:  "second description",
							GroupID:      "group",
							FallbackOnly: true,
						}},
						Groups: []cli.CompletionGroup{{
							ID:    "group",
							Label: "Group",
						}},
					}
					return contribution, nil
				}
				term := form.ValueFor(second, "second")
				term.CompleteBy(complete)
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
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
	if completion.Partial {
		t.Fatal("completion is partial")
	}
	if completion.Truncated {
		t.Fatal("completion is truncated")
	}
	if len(completion.Targets) != 2 {
		t.Fatalf("got %d completion targets, want 2", len(completion.Targets))
	}
	if completion.Targets[0].Kind != cli.CompletionTargetArgument {
		t.Fatalf("first target kind: got %v, want argument", completion.Targets[0].Kind)
	}
	if completion.Targets[1].Kind != cli.CompletionTargetArgument {
		t.Fatalf("second target kind: got %v, want argument", completion.Targets[1].Kind)
	}
	if completion.Targets[0].ValueID == completion.Targets[1].ValueID {
		t.Fatalf("targets share value identity %v", completion.Targets[0].ValueID)
	}
	if len(completion.Groups) != 1 {
		t.Fatalf("got %d completion groups, want 1", len(completion.Groups))
	}
	if completion.Groups[0].ID != "group" {
		t.Fatalf("completion group ID: got %q, want group", completion.Groups[0].ID)
	}
	kind := clitest.CompletionTarget(cli.CompletionTargetArgument)
	firstValue := clitest.ValueByID(completion.Targets[0].ValueID)
	first := kind.On(firstValue)
	secondValue := clitest.ValueByID(completion.Targets[1].ValueID)
	second := kind.On(secondValue)
	firstItem := clitest.CompletionItem(completion.Targets[0].Name)
	secondItem := clitest.CompletionItem(completion.Targets[1].Name)
	recommended := clitest.CompletionItem("first")
	fallback := clitest.CompletionItem("second")
	group := clitest.CompletionGroup("group")
	positive := []clitest.CompletionExpectation{
		clitest.CompletionTargetsExactly(first, second),
		first.Name(completion.Targets[0].Name),
		second.Name(completion.Targets[1].Name),
		recommended.Present(),
		fallback.Present(),
		firstItem.TargetsExactly(first),
		secondItem.TargetsExactly(second),
		recommended.Recommended(),
		fallback.FallbackOnly(),
		clitest.CompletionGroupsExactly(group),
		recommended.Group(group),
		fallback.Group(group),
	}
	proof.Require(t, positive...)
}
