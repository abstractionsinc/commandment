package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A compound condition preserves its ordered children and is the same
// expression that activates an advisory. The conditions are authored through
// the public builder; the test never constructs a private schema record.
func TestConditionExpressionChildrenAndAdvisoryActivation(t *testing.T) {
	t.Parallel()
	type config struct {
		First  string
		Second string
		Labels map[string]string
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
			first := root.Flags.String(&root.Config.First)
			first.Long("first")
			second := root.Flags.String(&root.Config.Second)
			second.Long("second")
			root.VisibleWhen(root.When.All(root.When.Equal(first, "on"), root.When.Equal(second, "yes")))
			root.Advisory.When(root.When.Equal(first, "warn"), cli.Advisory{
				Code:     "warn",
				Severity: cli.NoticeSeverityWarning,
				Message:  "warn",
			})
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Values.EnvironmentPrefix(labels, "TOOL_LABEL_")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	first := clitest.RootCommand().Flag("--first").Value()
	second := clitest.RootCommand().Flag("--second").Value()
	condition := clitest.RootCommand().ConditionAt(0).Expression()
	advisory := clitest.RootCommand().AdvisoryAt(0).Activation()
	labels := clitest.RootCommand().Environment("TOOL_LABEL_")
	schemaExpectations := []clitest.SchemaExpectation{
		condition.Kind(cli.ConditionExpressionAll),
		condition.ChildCount(2),
		condition.ChildAt(0).Kind(cli.ConditionExpressionEqual),
		condition.ChildAt(0).Destination(first),
		condition.ChildAt(1).Destination(second),
		advisory.Kind(cli.ConditionExpressionEqual),
		advisory.Destination(first),
		labels.Exists(),
		labels.Prefix(),
	}
	schema.Require(t, schemaExpectations...)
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

// A provider-contributed shortcut preserves the lexical value count of its
// flag default, so the public count expectation is not a synthetic record.
func TestShortcutDefaultValueCount(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct{ Tags []string }
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				command := cli.Command[childConfig]{
					Name: "child",
					Declare: func(b *cli.CommandBuilder[childConfig]) {
						tags := b.Values.Sequence(&b.Config.Tags, cli.Value.String())
						b.Flags.ValueFor(tags).Long("tag")
					},
				}
				child := batch.Command(command)
				batch.Shortcut(child, cli.CommandShortcut{
					Name: "quick",
				}).DefaultFlag("--tag", []string{"a", "b"})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	def := clitest.RootCommand().Shortcut("quick").ShortcutDefaultAt(0)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	proof := clitest.Inspect(ctx, app, request)
	expectations := []clitest.InspectionExpectation{
		def.ValueCount(2),
		def.Spelling("--tag"),
		def.ValueAt(0).Text("a"),
		def.ValueAt(1).Text("b"),
	}
	proof.Require(t, expectations...)
}
