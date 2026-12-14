package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
