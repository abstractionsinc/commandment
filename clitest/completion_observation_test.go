package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
