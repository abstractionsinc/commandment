package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
