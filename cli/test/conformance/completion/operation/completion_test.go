package conformance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringCompletionNamePairConfig struct {
	Name string
	Pair string
}

type authoringCompletionABCDEFGConfig struct{ A, B, C, D, E, F, G string }

func TestCompleteArgumentFormPrunesRejectedPriorAllocationBeforeDependencies(t *testing.T) {
	t.Parallel()
	type config struct {
		Resource  string
		Names     []string
		Qualified []string
	}
	resourceLanguage := cli.ValueCodec[string]{
		Name: "resource-type",
		Parse: func(text string) (string, error) {
			if strings.Contains(text, "/") {
				return "", cli.Rejection.Message("resource-type", "resource type must be unqualified", cli.Rejection.At(0, 0, len(text)))
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	qualifiedLanguage := cli.ValueCodec[string]{
		Name: "qualified-resource",
		Parse: func(text string) (string, error) {
			if strings.Contains(text, "/") {
				return text, nil
			}
			return "", cli.Rejection.Message("qualified-resource", "qualified resource requires a slash", cli.Rejection.At(0, 0, len(text)))
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	qualifiedCalls := 0
	resourceCalls := 0
	var resourceState cli.ResolutionState
	var resourceStateOK bool
	var observedResource string
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			resource := root.Values.Value(&root.Config.Resource, resourceLanguage)
			names := root.Values.Sequence(&root.Config.Names, cli.Value.String())
			qualified := root.Values.Sequence(&root.Config.Qualified, qualifiedLanguage)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(resource, "TYPE")
				form.Sequence(names, "NAME", cli.Count.ZeroOrMore()).CompleteBy(func(_ context.Context, cfg *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					resourceCalls++
					state, ok := request.Dependencies.State(resource)
					resourceStateOK = ok
					if ok {
						resourceState = state.State()
					}
					observedResource = cfg.Resource
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "pod-a",
						}},
					}
					return contribution, nil
				}).From(resource)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Sequence(qualified, "TYPE/NAME", cli.Count.OneOrMore()).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					qualifiedCalls++
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "pods/pod-a",
						}},
					}
					return contribution, nil
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"pods", "po"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.DiagnosticsExactly(), clitest.CompletionItem("pod-a").Present())
	if resourceCalls != 1 || !resourceStateOK || resourceState != cli.ResolutionStateResolved || observedResource != "pods" {
		t.Fatalf("resource dependency = calls %d state %v ok=%v resource=%q", resourceCalls, resourceState, resourceStateOK, observedResource)
	}
	if qualifiedCalls != 0 {
		t.Fatalf("qualified completion calls = %d, want 0", qualifiedCalls)
	}
}

func TestCompleteArgumentFormPreservesPriorParserFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Kind, Name string }
	parserFailure := errors.New("parser exploded")
	kindLanguage := cli.ValueCodec[string]{
		Name: "kind",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", parserFailure
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			kind := root.Values.Value(&root.Config.Kind, kindLanguage)
			name := root.Values.String(&root.Config.Name)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(kind, "KIND")
				form.ValueFor(name, "NAME").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					callbackCalls++
					return cli.CompletionContribution{}, nil
				}).From(kind)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"boom", "ca"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInputParserFailure).Present()), clitest.CompletionPartial())
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, parserFailure) {
		t.Fatalf("Complete() error = %v, want parser failure", err)
	}
	if callbackCalls != 0 {
		t.Fatalf("completion callback calls = %d, want 0", callbackCalls)
	}
}

func TestCompleteArgumentFormPreservesViablePeerWhenPriorEvaluationFails(t *testing.T) {
	t.Parallel()
	type config struct{ Kind, FailedTarget, ViableTarget string }
	parserFailure := errors.New("parser exploded")
	kindLanguage := cli.ValueCodec[string]{
		Name: "kind",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", parserFailure
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	failedCalls := 0
	viableCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			kind := root.Values.Value(&root.Config.Kind, kindLanguage)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(kind, "KIND")
				form.String(&form.Config.FailedTarget, "FAILED").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					failedCalls++
					return cli.CompletionContribution{}, nil
				})
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("boom")
				form.String(&form.Config.ViableTarget, "VIABLE").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					viableCalls++
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "candidate",
						}},
					}
					return contribution, nil
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"boom", "ca"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInputParserFailure).Present()),
		clitest.CompletionPartial(),
	)
	completion, err := proof.Completion()
	if err == nil || !errors.Is(err, parserFailure) {
		t.Fatalf("Complete() error = %v, want parser failure", err)
	}
	if !slices.ContainsFunc(completion.Items, func(item cli.CompletionItem) bool {
		return item.Value == "candidate"
	}) {
		t.Fatalf("Completion.Items = %#v, want viable candidate", completion.Items)
	}
	if failedCalls != 0 {
		t.Fatalf("failed-target completion calls = %d, want 0", failedCalls)
	}
	if viableCalls != 1 {
		t.Fatalf("viable-target completion calls = %d, want 1", viableCalls)
	}
}

func TestCompleteArgumentFormPrunesRejectedPriorAllocationWithTrailingInput(t *testing.T) {
	t.Parallel()
	type config struct {
		Resource  string
		Name      string
		Qualified []string
	}
	resourceLanguage := cli.ValueCodec[string]{
		Name: "resource-type",
		Parse: func(text string) (string, error) {
			if strings.Contains(text, "/") {
				return "", cli.Rejection.Message("resource-type", "resource type must be unqualified", cli.Rejection.At(0, 0, len(text)))
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	qualifiedLanguage := cli.ValueCodec[string]{
		Name: "qualified-resource",
		Parse: func(text string) (string, error) {
			if strings.Contains(text, "/") {
				return text, nil
			}
			return "", cli.Rejection.Message("qualified-resource", "qualified resource requires a slash", cli.Rejection.At(0, 0, len(text)))
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	qualifiedCalls := 0
	resourceCalls := 0
	var resourceState cli.ResolutionState
	var resourceStateOK bool
	var observedResource string
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			resource := root.Values.Value(&root.Config.Resource, resourceLanguage)
			name := root.Values.String(&root.Config.Name)
			qualified := root.Values.Sequence(&root.Config.Qualified, qualifiedLanguage)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(resource, "TYPE")
				form.ValueFor(name, "NAME").CompleteBy(func(_ context.Context, cfg *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					resourceCalls++
					state, ok := request.Dependencies.State(resource)
					resourceStateOK = ok
					if ok {
						resourceState = state.State()
					}
					observedResource = cfg.Resource
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "pod-a",
						}},
					}
					return contribution, nil
				}).From(resource)
				form.Literal("end")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Sequence(qualified, "TYPE/NAME", cli.Count.OneOrMore()).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					qualifiedCalls++
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "pods/pod-a",
						}},
					}
					return contribution, nil
				})
				form.Literal("end")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"pods", "po", "end"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.DiagnosticsExactly(), clitest.CompletionItem("pod-a").Present())
	if resourceCalls != 1 || !resourceStateOK || resourceState != cli.ResolutionStateResolved || observedResource != "pods" {
		t.Fatalf("resource dependency = calls %d state %v ok=%v resource=%q", resourceCalls, resourceState, resourceStateOK, observedResource)
	}
	if qualifiedCalls != 0 {
		t.Fatalf("qualified completion calls = %d, want 0", qualifiedCalls)
	}
}

func TestCompleteArgumentFormDoesNotValidateIncompleteCursorValue(t *testing.T) {
	t.Parallel()
	type config struct{ Kind, Name string }
	cursorFailure := errors.New("cursor parser must not run")
	nameLanguage := cli.ValueCodec[string]{
		Name: "name",
		Parse: func(string) (string, error) {
			return "", cursorFailure
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			kind := root.Values.String(&root.Config.Kind)
			name := root.Values.Value(&root.Config.Name, nameLanguage)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(kind, "KIND")
				form.ValueFor(name, "NAME").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					callbackCalls++
					contribution := cli.CompletionContribution{
						Candidates: []cli.CompletionCandidate{{
							Value: "candidate",
						}},
					}
					return contribution, nil
				}).From(kind)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"kind", "ca"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.DiagnosticsExactly(), clitest.CompletionItem("candidate").Present())
	_, err := proof.Completion()
	if errors.Is(err, cursorFailure) {
		t.Fatalf("Complete() evaluated incomplete cursor value: %v", err)
	}
	if callbackCalls != 1 {
		t.Fatalf("completion callback calls = %d, want 1", callbackCalls)
	}
}

func TestCompleteRetainsDistinctArgumentFormAllocationsAsAmbiguous(t *testing.T) {
	t.Parallel()
	type config struct{ Left, Right, Target string }
	callbackCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.Left, "left").Optional()
				form.String(&form.Config.Right, "right").Optional()
				form.String(&form.Config.Target, "target").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					callbackCalls++
					return cli.CompletionContribution{}, nil
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"owned", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousCompletionTarget).Present()), clitest.CompletionPartial())
	if callbackCalls != 0 {
		t.Fatalf("completion callback calls = %d, want 0", callbackCalls)
	}
}

func TestFlagCompletionContinuationPreservesValueType(t *testing.T) {
	t.Parallel()
	type config struct {
		Direct   string
		Composed string
	}
	complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		return cli.CompletionContribution{}, nil
	}

	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			_ = root.Flags.String(&root.Config.Direct).
				CompleteBy(complete).
				Long("direct")
			_ = root.Flags.String(&root.Config.Composed).
				CompleteBy(complete).
				FallbackTo(cli.CompletionNativeFiles).
				Long("composed")
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("--direct").Completion().Dynamic(),
		root.Flag("--composed").Completion().Dynamic(),
		root.Flag("--composed").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeOnNoMatch),
		root.Flag("--direct").Value().Type(cli.ValueType{Kind: cli.ValueKindString}),
		root.Flag("--composed").Value().Type(cli.ValueType{Kind: cli.ValueKindString}),
	)
}

func TestCompletionAuthoringProjectsDeclaredSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringCompletionNamePairConfig
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			pair := root.Values.String(&root.Config.Pair)
			root.Flags.ValueFor(name).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}).FallbackTo(cli.CompletionNativeFiles).
				Long("name")
			root.Flags.ValueFor(pair).CompleteTokensBy(func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}).CombineWith(cli.CompletionNativeDirectories).
				Long("pair")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(
					name,
					"name",
				).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{}, nil
				}).
					CombineWith(cli.CompletionNativePaths)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(
					pair,
					"pair",
					language,
				).CompleteTokensBy(func(context.Context, *config, cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{}, nil
				}).
					FallbackTo(cli.CompletionNativeExecutables)
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("--name").Completion().Dynamic(),
		root.Flag("--name").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeOnNoMatch),
		root.Flag("--pair").Completion().Dynamic(),
		root.Flag("--pair").Completion().Native(cli.CompletionNativeDirectories, cli.CompletionNativeAlways),
		root.ArgumentFormAt(0).TermAt(0).Completion().Dynamic(),
		root.ArgumentFormAt(0).TermAt(0).Completion().Native(cli.CompletionNativePaths, cli.CompletionNativeAlways),
		root.ArgumentFormAt(1).TermAt(0).Completion().Dynamic(),
		root.ArgumentFormAt(1).
			TermAt(0).
			Completion().
			Native(cli.CompletionNativeExecutables, cli.CompletionNativeOnNoMatch),
	)
}

func TestCompletionAuthoringProjectsExactNativeKindsAndModes(t *testing.T) {
	t.Parallel()
	type config = authoringCompletionABCDEFGConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			a := root.Values.String(&root.Config.A)
			b := root.Values.String(&root.Config.B)
			c := root.Values.String(&root.Config.C)
			d := root.Values.String(&root.Config.D)
			e := root.Values.String(&root.Config.E)
			f := root.Values.String(&root.Config.F)
			g := root.Values.String(&root.Config.G)
			root.Flags.ValueFor(a).CompleteWith(cli.CompletionNativePaths).Long("paths")
			root.Flags.ValueFor(b).CompleteWith(cli.CompletionNativeDirectories).Long("directories")
			root.Flags.ValueFor(c).CompleteWith(cli.CompletionNativeExecutables).Long("executables")
			root.Flags.ValueFor(d).CompleteWith(cli.CompletionNativeUsers).Long("users")
			root.Flags.ValueFor(e).CompleteWith(cli.CompletionNativeHosts).Long("hosts")
			root.Flags.ValueFor(f).CompleteWith(cli.CompletionNativeEnvironmentVariables).Long("environment")
			root.Flags.ValueFor(g).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{}, nil
			}).FallbackTo(cli.CompletionNativeFiles).
				Long("fallback")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(
					g,
					"combine",
				).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{}, nil
				}).
					CombineWith(cli.CompletionNativeDirectories)
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("--paths").Completion().Native(cli.CompletionNativePaths, cli.CompletionNativeAlways),
		root.Flag("--directories").Completion().Native(cli.CompletionNativeDirectories, cli.CompletionNativeAlways),
		root.Flag("--executables").Completion().Native(cli.CompletionNativeExecutables, cli.CompletionNativeAlways),
		root.Flag("--users").Completion().Native(cli.CompletionNativeUsers, cli.CompletionNativeAlways),
		root.Flag("--hosts").Completion().Native(cli.CompletionNativeHosts, cli.CompletionNativeAlways),
		root.Flag("--environment").
			Completion().
			Native(cli.CompletionNativeEnvironmentVariables, cli.CompletionNativeAlways),
		root.Flag("--fallback").Completion().Dynamic(),
		root.Flag("--fallback").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeOnNoMatch),
		root.ArgumentFormAt(0).TermAt(0).Completion().Dynamic(),
		root.ArgumentFormAt(0).
			TermAt(0).
			Completion().
			Native(cli.CompletionNativeDirectories, cli.CompletionNativeAlways),
	)
}

type completionStaticClassificationVerboseConfig struct {
	Verbose bool
}

func TestInheritedStaticFlagCompletionRetainsOwningClassification(t *testing.T) {
	t.Parallel()

	type config = completionStaticClassificationVerboseConfig

	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.HelpGroup("Global", func(flags *cli.Flags[config]) {
				flags.
					Bool(
						&root.Config.Verbose,
					).Placement(cli.FlagPlacementSubtree).
					Long("verbose")
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)

	groupID := func(args []string, cursor int) string {
		completionRequest := cli.CompletionRequest{
			Args: args,
			Cursor: cli.CompletionCursor{
				Argument: cursor,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Groups: true,
				},
			},
		}
		result, err := app.Complete(t.Context(), completionRequest)
		if err != nil {
			t.Fatalf("Complete(%v) error = %v", args, err)
		}
		for _, item := range result.Items {
			if item.Value != "--verbose" {
				continue
			}
			if item.GroupID == "" {
				t.Fatalf("--verbose group ID empty in %#v", result)
			}
			return item.GroupID
		}
		t.Fatalf("--verbose absent from %#v", result.Items)
		return ""
	}

	rootID := groupID([]string{""}, 0)
	childID := groupID([]string{"child", ""}, 1)
	if rootID != childID {
		t.Fatalf(
			"inherited static flag classification changed by presentation scope: root %q, child %q",
			rootID,
			childID,
		)
	}
}

func TestStandardHelpFlagCompletionRemainsAvailableInDescendants(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "fleet",
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"fleet", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
			},
		},
	}

	long := clitest.CompletionItem("--help")
	short := clitest.CompletionItem("-h")
	clitest.Complete(t.Context(), app, request).Require(t,
		clitest.CompletionItemsExactly(long, short),
		long.Kind(cli.CompletionCandidateAction),
		short.Kind(cli.CompletionCandidateAction),
		long.DeclarationKind(cli.DeclarationKindActionEntry),
		short.DeclarationKind(cli.DeclarationKindActionEntry),
	)
}

type completionVerboseRootConfig struct{ Verbose bool }

type completionChildConfig struct{}

type completionSecretConfig struct{ Secret string }

type completionRestConfig struct{ Rest []string }

type completionLeftRightConfig struct{ Left, Right string }

type completionConfig struct{}

type completionPathConfig struct{ Path string }

type completionVerboseConfig struct{ Verbose bool }

type completionValueConfig struct{ Value string }

func TestCompleteFreshTokenUsesCompiledStaticSyntaxWithoutExecution(t *testing.T) {
	t.Parallel()
	type rootConfig = completionVerboseRootConfig
	type childConfig = completionChildConfig

	runs := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"child description": "description enfant",
				},
			}},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.Bool(&root.Config.Verbose).Description("verbose description").Long("verbose")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Description: cli.Description{
					Short: "child description",
				},
				Run: func(context.Context, *childConfig) error { runs++; return nil },
			})
			root.Subcommands.Command(cli.Command[childConfig]{
				Name:   "hidden",
				Hidden: true,
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     0,
			},
			Locale: "fr",
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Descriptions:   true,
					CandidateKinds: true,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t,
			clitest.CompletionTargetAt(0).Present(),
			clitest.CompletionReplace(cli.CompletionSpan{
				Argument: 0,
				Start:    0,
				End:      0,
			}),
			clitest.CompletionItem("child").Kind(cli.CompletionCandidateCommand),
			clitest.CompletionItem("child").DisplayText("child"),
			clitest.CompletionItem("child").Description("description enfant"),
			clitest.CompletionItem("--verbose").Kind(cli.CompletionCandidateFlag),
			clitest.CompletionItem("--verbose").DisplayText("--verbose"),
			clitest.CompletionItem("--verbose").Description("verbose description"),
			clitest.CompletionItem("hidden").Absent(),
			clitest.CompletionRankingAlgorithm(cli.CompletionRankingAlgorithmRelevance),
		)
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if runs != 0 {
		t.Fatalf("completion executed handler %d times", runs)
	}
	if result.Locale != "fr" || result.Selection.Selected != result.Selection.Root {
		t.Fatalf("result locale/selection = %#v", result)
	}
	for _, item := range result.Items {
		if item.Value == "child" &&
			(item.Declaration.Kind != cli.DeclarationKindCommandEntry || item.Declaration.CommandEntry == 0) {
			t.Fatalf("child declaration identity = %#v", item.Declaration)
		}
	}

	result.Items[0].TargetIndexes[0] = 99
	result.Targets[0].CommandPath = append(result.Targets[0].CommandPath, "mutated")
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	again, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("second Complete() error = %v", err)
	}
	for _, item := range again.Items {
		for _, index := range item.TargetIndexes {
			if index == 99 {
				t.Fatalf("second result retained caller mutation: %#v", again.Items)
			}
		}
	}
}

func TestCompleteRejectsInvalidCursor(t *testing.T) {
	t.Parallel()
	type config = completionConfig
	definition := cli.Definition[config]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	requests := []cli.CompletionRequest{
		{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 1,
			},
		},
		{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
			},
			Client: cli.CompletionClient{
				Ranking: cli.CompletionRankingMode(255),
			},
		},
		{
			Args: []string{""},
			Cursor: cli.CompletionCursor{
				Argument: 0,
			},
			Limit: -1,
		},
	}
	for _, request := range requests {
		proof := clitest.Complete(t.Context(), app, request)
		proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionRequest).Present()))
		completion, err := proof.Completion()
		if err == nil {
			t.Fatalf("Complete() error = nil, want invalid request")
		}
		if completion.Partial || completion.Truncated || len(completion.Items) != 0 || len(completion.Targets) != 0 || len(completion.Diagnostics) != 0 {
			t.Fatalf("rejected native input published a result product: %#v", completion)
		}
	}
}

func TestCompleteAppliesDeterministicLimitAfterRanking(t *testing.T) {
	t.Parallel()
	type config = completionConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "zeta",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "alpha",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "gamma",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "beta",
			})
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Limit: 1,
		Client: cli.CompletionClient{
			Ranking: cli.CompletionRankingModeLexical,
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionObservedItemsExactly(clitest.CompletionItem("alpha")), clitest.CompletionTruncated())

	// A multi-entry limit exercises heap ordering rather than only picking the
	// single lexical minimum. Truncating source order before ranking is wrong.
	completionRequest.Limit = 2
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionObservedItemsExactly(clitest.CompletionItem("alpha"), clitest.CompletionItem("beta")),
		clitest.CompletionTruncated(),
	)
}

func TestCompleteAllInvocableIncludesHiddenEntriesWithoutChangingPublicVisibility(t *testing.T) {
	t.Parallel()
	type config = completionConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name:   "hidden",
				Hidden: true,
			})
		},
	}
	app := clitest.Compile(t, definition)
	public := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, public).Require(t, clitest.CompletionItem("hidden").Absent())
	all := public
	all.Visibility = cli.CompletionVisibilityAllInvocable
	clitest.Complete(t.Context(), app, all).Require(t, clitest.CompletionItem("hidden").Present())
}

func TestCompleteNativeIntentHonorsClientCapability(t *testing.T) {
	t.Parallel()
	type config = completionPathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteWith(cli.CompletionNativeFiles).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	target := clitest.CompletionTargetAt(0)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}).Require(t,
		clitest.CompletionTargetsExactly(target), clitest.CompletionNativeRequestsExactly(),
	)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Native: cli.CompletionNativeCapabilities{Files: true},
			},
		},
	}).Require(t,
		clitest.CompletionTargetsExactly(target),
		clitest.CompletionNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestAt(0).Kind(cli.CompletionNativeFiles),
		clitest.CompletionNativeRequestAt(0).Target().Kind(cli.CompletionTargetFlagValue),
	)
}

func TestCompleteNonemptyCursorAppliesClientPrefixAfterSemanticGeneration(t *testing.T) {
	t.Parallel()
	type config = completionVerboseConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "serve",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "status",
			})
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
		},
	}
	app := clitest.Compile(t, definition)
	client := cli.CompletionClient{
		Match: cli.CompletionMatchOptions{
			Mode:   cli.CompletionMatchModePrefix,
			Case:   cli.CompletionCaseSensitive,
			Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldValue},
		},
		Capabilities: cli.CompletionClientCapabilities{
			CandidateKinds: true,
			MatchRanges:    true,
		},
	}
	serve := clitest.CompletionItem("serve")
	completionRequest := cli.CompletionRequest{
		Args: []string{"se"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     2,
		},
		Client: client,
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 0,
			Start:    0,
			End:      2,
		}),
		clitest.CompletionItemsExactly(serve),
		serve.Match(cli.CompletionMatchKindPrefix),
		serve.MatchField(cli.CompletionMatchFieldValue), serve.MatchRangesExactly(cli.CompletionRange{
			Start: 0,
			End:   2,
		}),
	)
	verbose := clitest.CompletionItem("--verbose")
	completionRequestUnderTest := cli.CompletionRequest{
		Args: []string{"--v"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     3,
		},
		Client: client,
	}
	clitest.Complete(t.Context(), app, completionRequestUnderTest).Require(t,
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 0,
			Start:    0,
			End:      3,
		}),
		clitest.CompletionItemsExactly(verbose),
		verbose.Kind(cli.CompletionCandidateFlag),
		verbose.Match(cli.CompletionMatchKindPrefix),
		verbose.MatchField(cli.CompletionMatchFieldValue), verbose.MatchRangesExactly(cli.CompletionRange{
			Start: 0,
			End:   3,
		}),
	)
}

func TestCompleteClientMatchingDoesNotExposeSensitiveCandidateText(t *testing.T) {
	t.Parallel()
	type config = completionSecretConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Secret).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:       "prefix-secret",
							DisplayText: "prefix-secret",
							Sensitive:   true,
						},
					},
				}
				return contribution, nil
			}).
				Long("secret")
		},
	}
	app := clitest.Compile(t, definition)
	item := clitest.CompletionItemAt(0)
	completionRequest := cli.CompletionRequest{
		Args: []string{"--secret", "pre"},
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
				MatchRanges: true,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, completionRequest)
	proof.Require(t,
		clitest.CompletionItemsExactly(item),
		item.Sensitive(),
		item.Match(cli.CompletionMatchKindPrefix), item.MatchRangesExactly(cli.CompletionRange{
			Start: 0,
			End:   3,
		}),
	)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(completion.Items) != 1 || completion.Items[0].Value != "" || completion.Items[0].DisplayText != "" {
		t.Fatal("sensitive completion item text was published")
	}
}

func TestCompleteRejectsCallbackReplacementOutsideCurrentArgument(t *testing.T) {
	t.Parallel()
	type config = completionPathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				completionRange := &cli.CompletionRange{
					Start: 0,
					End:   4,
				}
				contribution := cli.CompletionContribution{
					Replace: completionRange,
				}
				return contribution, nil
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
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
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionObservedItemsExactly(),
	)
}

func TestCompleteRejectsLateInvalidValueContributionAtomically(t *testing.T) {
	t.Parallel()
	type config = completionPathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				replace := cli.CompletionRange{
					Start: 1,
					End:   2,
				}
				contribution := cli.CompletionContribution{
					Replace: &replace,
					Candidates: []cli.CompletionCandidate{{
						Value:   "prefix",
						GroupID: "group",
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "group",
						Label: "Group",
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageKind(99),
						Text: "invalid",
					}},
					Spacing:   cli.CompletionSpacingNoSpace,
					Truncated: true,
				}
				return contribution, nil
			}).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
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
				Groups:   true,
				Messages: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCompletionContribution).Present()),
		clitest.CompletionPartial(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 1,
			Start:    0,
			End:      3,
		}), clitest.CompletionSpacing(cli.CompletionSpacingDefault),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionObservedItemsExactly(),
		clitest.CompletionObservedGroupsExactly(),
		clitest.CompletionObservedMessagesExactly(),
		clitest.CompletionObservedNativeRequestsExactly(),
		clitest.CompletionNotTruncated(), clitest.CompletionNoRefreshOnInput(),
	)
}

func TestCompleteDelegatesOnlyAfterAuthoritativeRemainderOwnership(t *testing.T) {
	t.Parallel()
	type config = completionRestConfig
	var observed cli.CompletionDelegationRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			destination := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Remainder(
					destination,
					"rest",
					cli.Count.ZeroOrMore(),
				).DelegateCompletionBy(
					func(_ context.Context, _ *config, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) {
						observed = request
						delegation := cli.CompletionDelegation{
							Args:   append([]string(nil), request.Args...),
							Cursor: request.Cursor,
						}
						return delegation, nil
					},
				)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	result, err := func() (cli.Completion, error) {
		request := cli.CompletionRequest{
			Args: []string{"left", "ri"},
			Cursor: cli.CompletionCursor{
				Argument: 1,
				Byte:     2,
			},
		}
		proof := clitest.Complete(t.Context(), app, request)
		proof.Require(t, clitest.CompletionTarget(cli.CompletionTargetRemainder).Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if observed.Target.Kind != cli.CompletionTargetRemainder || len(observed.Args) != 2 || observed.Args[0] != "left" ||
		observed.Args[1] != "ri" ||
		observed.Cursor != (cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		}) {
		t.Fatalf("delegation request = %#v", observed)
	}
	if result.Delegation == nil || len(result.Delegation.Args) != 2 || len(result.Items) != 0 ||
		len(result.NativeRequests) != 0 {
		t.Fatalf("delegated result = %#v", result)
	}
	if len(result.Targets) != 1 || result.Targets[0].Kind != cli.CompletionTargetRemainder {
		t.Fatalf("delegation targets = %#v", result.Targets)
	}
}

func TestCompletePositionalTargetFailurePreservesValidPeerAsPartial(t *testing.T) {
	t.Parallel()
	type config = completionLeftRightConfig
	failed := errors.New("left completion failed")
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Left,
					"left",
				).CompleteBy(
					func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: "discarded",
							}},
						}
						return contribution, failed
					},
				)
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(
					&form.Config.Right,
					"right",
				).CompleteBy(
					func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{{
								Value: "retained",
							}},
						}
						return contribution, nil
					},
				)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCompletionFailure).Present()),
		clitest.CompletionPartial(),
	)
	completion, err := proof.Completion()
	if err == nil || !errors.Is(err, failed) {
		t.Fatalf("Complete() error = %v", err)
	}
	if !slices.ContainsFunc(completion.Items, func(item cli.CompletionItem) bool {
		return item.Value == "retained"
	}) {
		t.Fatalf("Completion.Items = %#v, want retained peer", completion.Items)
	}
}

func TestCompleteDefaultChildOwnsUnknownCursorWhileParentCommandCandidateRemainsViable(t *testing.T) {
	t.Parallel()
	type config = completionValueConfig
	var observed cli.ValueCompletionRequest
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "visible",
			})
			root.Subcommands.Command(cli.Command[config]{
				Name: "default",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(
							&form.Config.Value,
							"value",
						).CompleteBy(
							func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								observed = request
								contribution := cli.CompletionContribution{
									Candidates: []cli.CompletionCandidate{{
										Value: "value",
									}},
								}
								return contribution, nil
							},
						)
					})
				},
			}).Default()
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	result, err := func() (cli.Completion, error) {
		completionRequest := cli.CompletionRequest{
			Args: []string{"v"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     1,
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode: cli.CompletionMatchModePrefix,
					Case: cli.CompletionCaseSensitive,
				},
			},
		}
		proof := clitest.Complete(t.Context(), app, completionRequest)
		proof.Require(t, clitest.CompletionTargetAt(0).Present())
		return proof.Completion()
	}()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if result.Selection.Selected == result.Selection.Root || observed.Selection.Selected != result.Selection.Selected ||
		observed.Target.Kind != cli.CompletionTargetArgument {
		t.Fatalf("default selection/request = selection=%#v request=%#v", result.Selection, observed)
	}
	var commandCandidate, argumentCandidate bool
	for _, item := range result.Items {
		switch item.Value {
		case "visible":
			commandCandidate = true
		case "value":
			argumentCandidate = true
		}
	}
	if !commandCandidate || !argumentCandidate {
		t.Fatalf(
			"parent/child completion composition missing command=%v argument=%v result=%#v",
			commandCandidate,
			argumentCandidate,
			result,
		)
	}
}

func TestCompleteHelpPathUsesCanonicalCommandRoute(t *testing.T) {
	t.Parallel()
	type config = completionVerboseConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"help", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}).Require(t,
		clitest.CompletionItem("child").Present(),
		clitest.CompletionItem("child").DeclarationKind(cli.DeclarationKindCommandEntry),
		clitest.CompletionItem("--verbose").Absent(),
	)
}

// Later observed words, even when individually marked exact, cannot become
// execution arguments after the first uncertain value or argv boundary.
func TestCompletionObservedFrontierNeverSettlesLaterExactLookingWords(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type childConfig struct{ Value string }
	callbackCalls := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Flags.String(&child.Config.Value).CompleteBy(func(_ context.Context, _ *childConfig, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						callbackCalls++
						if request.Text != "" || request.Cursor != 0 {
							t.Fatalf("settled callback coordinates = %q/%d, want empty/0", request.Text, request.Cursor)
						}
						return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "settled-value"}}}, nil
					}).Long("value")
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	words := []cli.CompletionObservedWord{
		{Value: "serve", Fidelity: cli.CompletionInputFidelityExact},
		{Value: "--value", Fidelity: cli.CompletionInputFidelityExact},
		{Value: "", Fidelity: cli.CompletionInputFidelityExact},
	}
	complete := func(input cli.CompletionInputObservation) cli.Completion {
		t.Helper()
		request := cli.CompletionRequest{
			ObservedInput: &input,
			Client:        cli.CompletionClient{Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModeUnfiltered}},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete(%#v): %v", input, err)
		}
		return result
	}
	control := complete(cli.CompletionInputObservation{
		Words: words, Topology: cli.CompletionArgvTopologyExact,
		Cursor: cli.CompletionObservedCursor{Word: 2, Byte: 0, Space: cli.CompletionCursorSpaceArgumentBytes},
	})
	if callbackCalls != 1 || !slices.ContainsFunc(control.Items, func(item cli.CompletionItem) bool { return item.Value == "settled-value" }) {
		t.Fatalf("exact control: callback calls=%d items=%#v", callbackCalls, control.Items)
	}
	// Preserve an exact value only after a lexical first word; this must not
	// authorize the later exact-looking flag to call the child's completer.
	lexical := append([]cli.CompletionObservedWord(nil), words...)
	lexical[0].Fidelity = cli.CompletionInputFidelityLexical
	for _, tc := range []struct {
		name  string
		input cli.CompletionInputObservation
	}{
		{"uncertain first value", cli.CompletionInputObservation{
			Words: lexical, Topology: cli.CompletionArgvTopologyExact,
			Cursor: cli.CompletionObservedCursor{Word: 2, Byte: 0, Space: cli.CompletionCursorSpaceObservedWordBytes},
		}},
		{"uncertain later argv topology", cli.CompletionInputObservation{
			Words: words, Topology: cli.CompletionArgvTopologyPrefixExact, ExactArgvPrefix: 1,
			Cursor: cli.CompletionObservedCursor{Word: 2, Byte: 0, Space: cli.CompletionCursorSpaceObservedWordBytes},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result := complete(tc.input)
			if callbackCalls != 1 || slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == "settled-value" }) {
				t.Fatalf("crossed unsettled input frontier: callback calls=%d items=%#v", callbackCalls, result.Items)
			}
			if result.Partial {
				t.Fatalf("input uncertainty alone incorrectly marked output partial: %#v", result)
			}
		})
	}
}

// The exact-argv lane and the shell/editor observation lane are mutually
// exclusive truthful inputs to one semantic engine. An exact control and an
// exact observed projection must produce the same completion; mixing either
// lane marker must be rejected rather than silently preferred.
func TestCompletionInputLanesRemainMutuallyExclusive(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var calls int
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				calls++
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{
					Value:       "lane-candidate",
					DisplayText: "Lane Candidate",
				}}}, nil
			}).Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args:   []string{"--value", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	exact, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("exact lane Complete() error = %v", err)
	}
	observedInput := &cli.CompletionInputObservation{
		Topology: cli.CompletionArgvTopologyExact,
		Words: []cli.CompletionObservedWord{
			{Value: "--value", Fidelity: cli.CompletionInputFidelityExact},
			{Value: "", Fidelity: cli.CompletionInputFidelityExact},
		},
		Cursor: cli.CompletionObservedCursor{Word: 1, Byte: 0, Space: cli.CompletionCursorSpaceArgumentBytes},
	}
	observed, err := app.Complete(t.Context(), cli.CompletionRequest{ObservedInput: observedInput})
	if err != nil {
		t.Fatalf("observed lane Complete() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("exact/observed callback calls = %d, want 2", calls)
	}
	signature := func(result cli.Completion) []string {
		t.Helper()
		values := make([]string, 0, len(result.Items))
		for _, item := range result.Items {
			values = append(values, item.Value+"\x00"+item.DisplayText)
		}
		return values
	}
	if got, want := signature(observed), signature(exact); !slices.Equal(got, want) {
		t.Fatalf("observed lane items = %v, exact lane items = %v", got, want)
	}
	if len(exact.Items) != 1 || exact.Items[0].Value != "lane-candidate" || exact.Partial {
		t.Fatalf("exact lane control = %#v", exact)
	}

	for _, tc := range []struct {
		name    string
		request cli.CompletionRequest
	}{
		{
			name: "observed input with exact arguments",
			request: cli.CompletionRequest{
				ObservedInput: observedInput,
				Args:          []string{"--value", ""},
			},
		},
		{
			name: "observed input with exact cursor",
			request: cli.CompletionRequest{
				ObservedInput: observedInput,
				Cursor:        cli.CompletionCursor{Argument: 1},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mixed, err := app.Complete(t.Context(), tc.request)
			if err == nil {
				t.Fatalf("mixed lane input was accepted: %#v", mixed)
			}
			if len(mixed.Items) != 0 || len(mixed.Targets) != 0 {
				t.Fatalf("mixed lane input published a result: %#v", mixed)
			}
		})
	}
	if calls != 2 {
		t.Fatalf("mixed lane attempts invoked a completion callback: calls=%d", calls)
	}
}

// Value fidelity, argv-topology fidelity, and cursor coordinate space are
// independent facts. Exactness in one axis may not promote another axis.
func TestCompletionFidelityAxesRemainIndependent(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	words := func(value string, fidelity cli.CompletionInputFidelity) []cli.CompletionObservedWord {
		return []cli.CompletionObservedWord{
			{Value: "--value", Fidelity: cli.CompletionInputFidelityExact},
			{Value: value, Fidelity: fidelity},
		}
	}
	for _, tc := range []struct {
		name    string
		input   *cli.CompletionInputObservation
		wantErr bool
		text    string
		cursor  int
	}{
		{
			name: "exact value does not establish uncertain argv position for decoded coordinates",
			input: &cli.CompletionInputObservation{
				Words:           words("abc", cli.CompletionInputFidelityExact),
				Topology:        cli.CompletionArgvTopologyPrefixExact,
				ExactArgvPrefix: 1,
				Cursor:          cli.CompletionObservedCursor{Word: 1, Byte: 1, Space: cli.CompletionCursorSpaceArgumentBytes},
			},
			wantErr: true,
		},
		{
			name: "uncertain frontier cannot hide an invalid original byte offset",
			input: &cli.CompletionInputObservation{
				Words:           append(words("abc", cli.CompletionInputFidelityExact), cli.CompletionObservedWord{Value: "z", Fidelity: cli.CompletionInputFidelityLexical}),
				Topology:        cli.CompletionArgvTopologyPrefixExact,
				ExactArgvPrefix: 1,
				Cursor:          cli.CompletionObservedCursor{Word: 2, Byte: 2, Space: cli.CompletionCursorSpaceObservedWordBytes},
			},
			wantErr: true,
		},
		{
			name: "uncertain frontier remains representable observed match text",
			input: &cli.CompletionInputObservation{
				Words:           words("abc", cli.CompletionInputFidelityExact),
				Topology:        cli.CompletionArgvTopologyPrefixExact,
				ExactArgvPrefix: 1,
				Cursor:          cli.CompletionObservedCursor{Word: 1, Byte: 0, Space: cli.CompletionCursorSpaceObservedWordBytes},
			},
			text:   "abc",
			cursor: 0,
		},
		{
			name: "exact topology does not decode a mid-word source coordinate",
			input: &cli.CompletionInputObservation{
				Words:    words("abc", cli.CompletionInputFidelityExact),
				Topology: cli.CompletionArgvTopologyExact,
				Cursor:   cli.CompletionObservedCursor{Word: 1, Byte: 1, Space: cli.CompletionCursorSpaceSourceBytes},
			},
			wantErr: true,
		},
		{
			name: "exact topology admits source coordinates only at the owned word end",
			input: &cli.CompletionInputObservation{
				Words:    words("abc", cli.CompletionInputFidelityExact),
				Topology: cli.CompletionArgvTopologyExact,
				Cursor:   cli.CompletionObservedCursor{Word: 1, Byte: 3, Space: cli.CompletionCursorSpaceSourceBytes},
			},
			text:   "abc",
			cursor: 3,
		},
		{
			name: "argument coordinates require exact value fidelity",
			input: &cli.CompletionInputObservation{
				Words:    words("abc", cli.CompletionInputFidelityLexical),
				Topology: cli.CompletionArgvTopologyExact,
				Cursor:   cli.CompletionObservedCursor{Word: 1, Byte: 1, Space: cli.CompletionCursorSpaceArgumentBytes},
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls int
			var observed cli.ValueCompletionRequest
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Flags.String(&root.Config.Value).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						calls++
						observed = request
						return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{
							Value: "abc-value",
						}}}, nil
					}).Long("value")
				},
			}
			app := clitest.Compile(t, definition)
			before := calls
			result, err := app.Complete(t.Context(), cli.CompletionRequest{ObservedInput: tc.input})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("input was accepted: %#v", result)
				}
				if calls != before {
					t.Fatalf("rejected input invoked callback: calls=%d want=%d", calls, before)
				}
				if len(result.Items) != 0 || result.Partial {
					t.Fatalf("rejected input published partial result: %#v", result)
				}
				return
			}
			if err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
			if calls != before+1 {
				t.Fatalf("callback calls = %d, want %d", calls, before+1)
			}
			if observed.Text != tc.text || observed.Cursor != tc.cursor {
				t.Fatalf("callback text/cursor = %q/%d, want %q/%d", observed.Text, observed.Cursor, tc.text, tc.cursor)
			}
			if len(result.Items) != 1 || result.Items[0].Value != "abc-value" || result.Partial {
				t.Fatalf("settled result = %#v", result)
			}
		})
	}
}

// Input uncertainty is not output incompleteness. A complete semantic result
// with no failed demanded work remains non-partial.
func TestCompletionInputUncertaintyDoesNotMarkCompleteResultPartial(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	uncertain := &cli.CompletionInputObservation{
		Topology: cli.CompletionArgvTopologyUncertain,
		Words:    []cli.CompletionObservedWord{{Value: "", Fidelity: cli.CompletionInputFidelityLexical}},
		Cursor:   cli.CompletionObservedCursor{Word: 0, Byte: 0, Space: cli.CompletionCursorSpaceObservedWordBytes},
	}
	result, err := app.Complete(t.Context(), cli.CompletionRequest{ObservedInput: uncertain})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if result.Partial {
		t.Fatalf("uncertain input alone marked complete result partial: %#v", result)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("uncertain input produced failed demanded work: %#v", result.Diagnostics)
	}
	if !slices.ContainsFunc(result.Items, func(item cli.CompletionItem) bool { return item.Value == "--value" }) {
		t.Fatalf("complete static candidates = %#v, want --value", result.Items)
	}
}

func TestFlagCompletionSpellingAndOptionalDependencyChaining(t *testing.T) {
	t.Parallel()
	type config struct{ Short, Literal, Dependency string }
	var got config
	complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		return cli.CompletionContribution{}, nil
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			short := root.Flags.String(&root.Config.Short).CompleteBy(complete)
			short.Short('s')
			root.Flags.String(&root.Config.Literal).CompleteWith(cli.CompletionNativeFiles).Literal("--literal")
			dependency := root.Values.String(&root.Config.Dependency)
			root.Flags.ValueFor(dependency).Long("dependency")
			root.Values.ComputedDefault(dependency, cli.Value.ComputedBy(
				func(context.Context, *config, cli.Dependencies) (string, error) { return "derived", nil },
			).From(short.OptionalDependency()))
		},
		Run: func(_ context.Context, c *config) error { got = *c; return nil },
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("-s").Exists(),
		root.Flag("-s").Completion().Dynamic(),
		root.Flag("--literal").Exists(),
		root.Flag("--literal").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeAlways),
	)
	schema := clitest.Schema(app).Schema()
	var computed cli.ValueID
	for _, id := range schema.Commands[schema.Root].Values {
		if schema.Values[id].HasComputedDefault {
			computed = id
			break
		}
	}
	if computed == 0 {
		t.Fatal("computed dependency value is absent from Schema")
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		clitest.ValueByID(computed).Text("derived"),
	)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got.Dependency != "derived" {
		t.Fatalf("computed dependency value = %q, want derived", got.Dependency)
	}
}

func TestCompletionDeclarationIdentityCoversEveryRepresentableKind(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		Mode    string
		Free    string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
			root.Arguments.Literal("stop")
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("prod", "production")
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Free).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "callback-free"}}}, nil
			}).Long("free")
		},
	}
	app := clitest.Compile(t, definition)
	complete := func(args []string, argument, byteOffset int) []cli.CompletionItem {
		t.Helper()
		request := cli.CompletionRequest{
			Args:   args,
			Cursor: cli.CompletionCursor{Argument: argument, Byte: byteOffset},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete(%v) error = %v", args, err)
		}
		return result.Items
	}
	item := func(items []cli.CompletionItem, value string) cli.CompletionItem {
		t.Helper()
		for _, candidate := range items {
			if candidate.Value == value {
				return candidate
			}
		}
		t.Fatalf("completion item %q absent from %#v", value, items)
		return cli.CompletionItem{}
	}

	positional := complete([]string{""}, 0, 0)
	if child := item(positional, "child"); child.Declaration.Kind != cli.DeclarationKindCommandEntry || child.Declaration.CommandEntry == 0 {
		t.Fatalf("child declaration = %#v, want nonzero CommandEntry", child.Declaration)
	}
	if stop := item(positional, "stop"); stop.Declaration.Kind != cli.DeclarationKindArgumentTerm || stop.Declaration.ArgumentTerm == 0 {
		t.Fatalf("stop declaration = %#v, want nonzero ArgumentTerm", stop.Declaration)
	}

	flags := complete([]string{"--"}, 0, 2)
	if verbose := item(flags, "--verbose"); verbose.Declaration.Kind != cli.DeclarationKindFlagSpelling || verbose.Declaration.FlagSpelling == 0 {
		t.Fatalf("--verbose declaration = %#v, want nonzero FlagSpelling", verbose.Declaration)
	}
	if help := item(flags, "--help"); help.Declaration.Kind != cli.DeclarationKindActionEntry || help.Declaration.ActionEntry == 0 {
		t.Fatalf("--help declaration = %#v, want nonzero ActionEntry", help.Declaration)
	}

	values := complete([]string{"--mode", ""}, 1, 0)
	if prod := item(values, "prod"); prod.Declaration.Kind != cli.DeclarationKindValueDomainEntry || prod.Declaration.ValueDomainEntry == 0 {
		t.Fatalf("prod declaration = %#v, want nonzero ValueDomainEntry", prod.Declaration)
	}

	free := complete([]string{"--free", ""}, 1, 0)
	callback := item(free, "callback-free")
	if callback.Declaration != (cli.DeclarationIdentity{}) {
		t.Fatalf("free-form callback declaration = %#v, want zero identity", callback.Declaration)
	}
}

func TestCompletionKeepsDistinctDeclarationIdentitiesDespiteIdenticalCandidateText(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			// Two distinct literal terms declare the same visible spelling.
			// Text equality must not collapse them into one semantic item.
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("same")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("same")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"sam"},
		Cursor: cli.CompletionCursor{Argument: 0, Byte: len("sam")},
	}
	result, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(result.Items) != 2 {
		t.Fatalf("completion items = %#v, want both same-text declarations", result.Items)
	}
	declarations := make([]cli.DeclarationIdentity, 0, len(result.Items))
	targets := make([]int, 0, len(result.Items))
	for _, item := range result.Items {
		if item.Value != "same" || item.DisplayText != "same" {
			t.Fatalf("candidate = %#v, want identical insertion/display text", item)
		}
		if item.Declaration.Kind != cli.DeclarationKindArgumentTerm || item.Declaration.ArgumentTerm == 0 {
			t.Fatalf("declaration = %#v, want nonzero ArgumentTerm identity", item.Declaration)
		}
		if len(item.TargetIndexes) != 1 {
			t.Fatalf("target indexes = %v, want exactly one", item.TargetIndexes)
		}
		declarations = append(declarations, item.Declaration)
		targets = append(targets, item.TargetIndexes[0])
	}
	if declarations[0] == declarations[1] {
		t.Fatalf("same-text declarations collapsed to identity %#v", declarations[0])
	}
	if targets[0] == targets[1] {
		t.Fatalf("same-text declarations share one target: %v", targets)
	}
	if result.Partial {
		t.Fatalf("complete same-text declarations marked partial: %#v", result)
	}
}

func TestCompletionAbsentGroupsCapabilityKeepsCandidateUngrouped(t *testing.T) {
	t.Parallel()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{Value: "grouped", GroupID: "group"}},
					Groups:     []cli.CompletionGroup{{ID: "group", Label: "Group"}},
				}, nil
			}).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--path", "group"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 5},
		Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{
			Mode: cli.CompletionMatchModePrefix,
			Case: cli.CompletionCaseSensitive,
		}},
	}
	completion, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(completion.Items) != 1 || completion.Items[0].Value != "grouped" || completion.Items[0].GroupID != "" {
		t.Fatalf("absent Groups items = %#v, want one ungrouped candidate", completion.Items)
	}
	if len(completion.Groups) != 0 {
		t.Fatalf("absent Groups published groups = %#v", completion.Groups)
	}
	request.Client.Capabilities.Groups = true
	completion, err = app.Complete(t.Context(), request)
	if err != nil {
		t.Fatalf("Complete(Groups) error = %v", err)
	}
	if len(completion.Items) != 1 || completion.Items[0].GroupID != "group" || len(completion.Groups) != 1 {
		t.Fatalf("enabled Groups items=%#v groups=%#v, want exact group projection", completion.Items, completion.Groups)
	}
}

func TestCompletedFlagDeclarationFluentVariantsRemainAuthorable(t *testing.T) {
	t.Parallel()
	type config struct{ Short, Literal string }
	definition := cli.Definition[config]{
		Name: "completed-flag-variants",
		Declare: func(root *cli.CommandBuilder[config]) {
			short := root.Flags.String(&root.Config.Short).CompleteWith(cli.CompletionNativeFiles).Short('s')
			literal := root.Flags.String(&root.Config.Literal).CompleteWith(cli.CompletionNativeFiles).Literal("--literal")
			_ = short
			_ = literal
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("-s").Exists(),
		root.Flag("-s").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeAlways),
		root.Flag("--literal").Exists(),
		root.Flag("--literal").Completion().Native(cli.CompletionNativeFiles, cli.CompletionNativeAlways),
	)
}

func TestCompletionAndArgumentOptionalDependencyFluentFormsForward(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C, D, E, Target string }
	complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		return cli.CompletionContribution{}, nil
	}
	definition := cli.Definition[config]{
		Name: "completion-fluent-forwarding",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.A).CompleteBy(complete).Literal("--a")
			root.Flags.String(&root.Config.B).CompleteWith(cli.CompletionNativeFiles).Short('b')
			root.Flags.String(&root.Config.C).CompleteWith(cli.CompletionNativeFiles).Literal("--c")
			depFlag := root.Flags.String(&root.Config.D)
			depFlag.Long("d")
			flagDep := depFlag.CompleteWith(cli.CompletionNativeFiles).OptionalDependency()
			argDep := root.Arguments.String(&root.Config.E, "e").OptionalDependency()
			target := root.Values.String(&root.Config.Target)
			root.Flags.ValueFor(target).Long("target")
			root.Values.ComputedDefault(target, cli.Value.ComputedBy(
				func(context.Context, *config, cli.Dependencies) (string, error) { return "forwarded", nil },
			).From(flagDep))
			root.Rule.Check("arg-dependency", func(context.Context, *config, cli.Dependencies) (bool, error) {
				return true, nil
			}).DependsOn(argDep)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("--a").Exists(),
		root.Flag("-b").Exists(),
		root.Flag("--c").Exists(),
		root.Flag("--target").Exists(),
	)
}

func TestCompletedFlagDeclarationContinuationsForwardSpellingAndOptionalDependency(t *testing.T) {
	t.Parallel()
	type config struct{ A, B, C, Target string }
	complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		return cli.CompletionContribution{}, nil
	}
	definition := cli.Definition[config]{
		Name: "completed-declaration-continuations",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.A).CompleteBy(complete).FallbackTo(cli.CompletionNativeFiles).Short('a')
			root.Flags.String(&root.Config.B).CompleteBy(complete).CombineWith(cli.CompletionNativeFiles).Literal("--b")
			flag := root.Flags.String(&root.Config.C)
			flag.Long("c")
			dependency := flag.CompleteBy(complete).CombineWith(cli.CompletionNativeFiles).OptionalDependency()
			target := root.Values.String(&root.Config.Target)
			root.Flags.ValueFor(target).Long("target")
			root.Values.ComputedDefault(target, cli.Value.ComputedBy(
				func(context.Context, *config, cli.Dependencies) (string, error) { return "forwarded", nil },
			).From(dependency))
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.Flag("-a").Exists(),
		root.Flag("--b").Exists(),
		root.Flag("--c").Exists(),
		root.Flag("--target").Exists(),
	)
}

func TestShortShadowCompletionUsesEffectiveSpelling(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbosity int }
	type childConfig struct{ Verbose bool }
	status := cli.Command[childConfig]{
		Name: "status",
		Declare: func(cb *cli.CommandBuilder[childConfig]) {
			cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementCommand).
				Description("Display user details").Short('v').FixedValue(true).ShadowInherited()
		},
		Run: func(context.Context, *childConfig) error { return nil },
	}
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(cb *cli.CommandBuilder[rootConfig]) {
			cb.Flags.Int(&cb.Config.Verbosity).Placement(cli.FlagPlacementSubtree).Description("Logging verbosity").Short('v')
			cb.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)
	client := cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{Descriptions: true}}
	item := clitest.CompletionItem("-v")
	root := cli.CompletionRequest{
		Args:   []string{"-v"},
		Cursor: cli.CompletionCursor{Argument: 0, Byte: 2},
		Client: client,
	}
	clitest.Complete(t.Context(), app, root).Require(t,
		clitest.DiagnosticsExactly(),
		clitest.CompletionItemsExactly(item),
		item.Description("Logging verbosity"),
	)
	local := cli.CompletionRequest{
		Args:   []string{"status", "-v"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 2},
		Client: client,
	}
	clitest.Complete(t.Context(), app, local).Require(t,
		clitest.DiagnosticsExactly(),
		clitest.CompletionItemsExactly(item),
		item.Description("Display user details"),
	)
}
