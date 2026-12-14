package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
