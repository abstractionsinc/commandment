package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type helpGroupConfig struct {
	Verbose bool
	Color   bool
	Mode    string
	Free    string
}

// helpGroupApplication authors both static Help group families and the
// declaration population used by real Completion observations. The renderer
// retains the actual HelpPage produced by the application, not a fabricated one.
func helpGroupApplication(t *testing.T) (cli.Application, func() cli.HelpPage) {
	t.Helper()
	var pages []cli.HelpPage
	render := func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
		pages = append(pages, page)
		return "help", nil
	}
	definition := cli.Definition[helpGroupConfig]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(root *cli.CommandBuilder[helpGroupConfig]) {
			root.Flags.HelpGroup("Global", func(flags *cli.Flags[helpGroupConfig]) {
				verbose := flags.Bool(&root.Config.Verbose).Description("verbose output")
				verbose.Long("verbose")
				verbose.Short('v')
				flags.Bool(&root.Config.Color).Long("color")
			})
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("prod", "production").Description("Production environment")
				builder.Value("dev", "development").Description("Development environment")
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.HelpGroup("Output", func(flags *cli.Flags[helpGroupConfig]) {
				flags.ValueFor(mode).Long("mode")
			})
			complete := func(context.Context, *helpGroupConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "callback-free",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Free).CompleteBy(complete).Long("free")
			root.Arguments.Literal("stop")
			root.Subcommands.HelpGroup("Main", func(commands *cli.Subcommands[helpGroupConfig]) {
				command := cli.Command[struct{}]{
					Name: "child",
					Description: cli.Description{
						Short: "child short",
					},
				}
				commands.Command(command)
				commands.Command(cli.Command[struct{}]{
					Name: "status",
				})
			})
			root.Subcommands.HelpGroup("Admin", func(commands *cli.Subcommands[helpGroupConfig]) {
				commands.Command(cli.Command[struct{}]{
					Name: "reset",
				})
			}).OrderByName()
		},
	}
	app := clitest.Compile(t, definition)
	return app, func() cli.HelpPage {
		t.Helper()
		if len(pages) == 0 {
			t.Fatal("application did not render a HelpPage")
		}
		return pages[len(pages)-1]
	}
}

// Static Help group membership is proved from the compiled Schema and the
// detached Reference observation, including complete ordered relationships and
// exact non-membership. The HelpPage checks use the same authored application
// and prove only presentation facts of the page actually rendered.
func TestHelpGroupStaticSchemaReference(t *testing.T) {
	t.Parallel()
	app, page := helpGroupApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	root := clitest.RootCommand()
	child := root.Command("child")
	status := root.Command("status")
	reset := root.Command("reset")
	domain := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	static := []clitest.StaticDeclarationExpectation{
		root.HelpCommandGroup("Main").Exists(),
		root.HelpCommandGroup("Main").Kind(cli.HelpGroupDeclared),
		root.HelpCommandGroup("Main").Title("Main"),
		root.HelpCommandGroup("Main").Order(cli.HelpGroupOrderDeclaration),
		root.HelpCommandGroup("Main").EntriesExactly(child.CanonicalEntry(), status.CanonicalEntry()),
		root.HelpCommandGroup("Admin").Order(cli.HelpGroupOrderName),
		root.HelpCommandGroup("Admin").EntriesExactly(reset.CanonicalEntry()),
		root.HelpCommandGroup("Missing").DoesNotExist(),
		root.HelpCommandGroupAt(99).DoesNotExist(),
		root.HelpFlagGroup("Global").Exists(),
		root.HelpFlagGroup("Global").Kind(cli.HelpGroupDeclared),
		root.HelpFlagGroup("Global").Title("Global"),
		root.HelpFlagGroup("Global").Order(cli.HelpGroupOrderDeclaration),
		root.HelpFlagGroup("Global").FlagsExactly(root.Flag("--verbose"), root.Flag("--color")),
		root.HelpFlagGroup("Output").FlagsExactly(root.Flag("--mode")),
		root.HelpFlagGroup("Missing").DoesNotExist(),
		root.HelpFlagGroupAt(99).DoesNotExist(),
		root.Flag("--verbose").Spelling("--verbose").Exists(),
		root.Flag("--verbose").Spelling("-v").Exists(),
		root.Flag("--verbose").Spelling("--quiet").DoesNotExist(),
		domain.Entry("prod").Exists(),
		domain.Entry("prod").Kind(cli.ValueDomainEntryCanonical),
		domain.EntriesExactly(domain.Entry("prod"), domain.Entry("dev")),
		domain.Entry("missing").DoesNotExist(),
	}
	schemaExpectations := make([]clitest.SchemaExpectation, len(static))
	referenceExpectations := make([]clitest.ReferenceExpectation, len(static))
	for index, expectation := range static {
		schemaExpectations[index] = expectation
		referenceExpectations[index] = expectation
	}
	schema.Require(t, schemaExpectations...)
	reference.Require(t, referenceExpectations...)
	referenceExpectations2 := []clitest.ReferenceExpectation{
		root.Flag("--verbose").Spelling("--verbose").Visible(),
		root.Flag("--verbose").Spelling("-v").Visible(),
	}
	reference.Require(t, referenceExpectations2...)

	var output strings.Builder
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	presentation := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroup("Main").CommandCount(2),
		clitest.HelpCommandGroup("Main").Command("child").Description(cli.Description{
			Short: "child short",
		}),
		clitest.HelpCommandGroup("Main").Command("reset").DoesNotExist(),
		clitest.HelpCommandGroup("Admin").CommandCount(1),
		clitest.HelpCommandGroup("Missing").DoesNotExist(),
		clitest.HelpFlagGroup("Global").FlagCount(2),
		clitest.HelpFlagGroup("Global").Flag("--verbose").SpellingCount(2),
		clitest.HelpFlagGroup("Global").Flag("--verbose").SpellingAt(0).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--verbose",
			ValueMode: cli.FlagValueModeNone,
			FixedValue: &cli.ValueDefault{
				HasRepresentation: true,
				Scalar: &cli.ValueLiteral{
					Type: cli.ValueType{
						Kind: cli.ValueKindBool,
					},
					Text: "true",
				},
			},
		}),
		clitest.HelpFlagGroup("Global").Flag("--color").Visible(),
		clitest.HelpFlagGroup("Global").Flag("--quiet").DoesNotExist(),
		clitest.HelpFlagSpelling("--verbose").Exists(),
		clitest.HelpFlagSpelling("--quiet").DoesNotExist(),
		clitest.HelpFlagGroup("Output").Flag("--mode").ValueDomainEntryCount(cli.ValueDomainUseDestination, 2),
		clitest.HelpFlagGroup("Output").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("prod"),
		clitest.HelpValueDomainEntry("prod").Name("prod"),
		clitest.HelpValueDomainEntry("prod").Description("Production environment"),
		clitest.HelpValueDomainEntry("prod").Kind(cli.ValueDomainEntryCanonical),
		clitest.HelpValueDomainEntry("dev").Exists(),
		clitest.HelpValueDomainEntry("missing").DoesNotExist(),
	}
	testPage := page()
	clitest.RequireHelpPresentation(t, testPage, presentation...)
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

type completionCapabilityConfig struct {
	Seed  string
	Free  string
	Files string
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

// Static Help groups project into real Completion groups, and item, target and
// observed-snapshot relations retain exact public identity. Observed-snapshot
// exactness remains valid when the producer truncates later candidates.
func TestCompletionDeclarationTargetGroupSnapshots(t *testing.T) {
	t.Parallel()
	app, _ := helpGroupApplication(t)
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
	ctx := t.Context()
	proof := clitest.Complete(ctx, app, request)
	completion, err := proof.Completion()
	if err != nil {
		t.Fatal("completion snapshot (check 1): err is non-nil, want nil")
	}
	if len(completion.Items) != 13 {
		t.Fatalf("completion snapshot (check 2): len(completion.Items) = %d, want %d", len(completion.Items), 13)
	}
	if len(completion.Groups) != 6 {
		t.Fatalf("completion snapshot (check 3): len(completion.Groups) = %d, want %d", len(completion.Groups), 6)
	}
	if len(completion.Targets) != 3 {
		t.Fatalf("completion snapshot (check 4): len(completion.Targets) = %d, want %d", len(completion.Targets), 3)
	}

	item := func(value string) cli.CompletionItem {
		t.Helper()
		for _, candidate := range completion.Items {
			if candidate.Value == value {
				return candidate
			}
		}
		t.Fatalf("completion item %q is absent", value)
		return cli.CompletionItem{}
	}
	mainGroup := clitest.CompletionGroup(item("child").GroupID)
	adminGroup := clitest.CompletionGroup(item("reset").GroupID)
	globalGroup := clitest.CompletionGroup(item("--verbose").GroupID)
	outputGroup := clitest.CompletionGroup(item("--mode").GroupID)
	defaultCommandGroup := clitest.CompletionGroup(item("completion").GroupID)
	defaultFlagGroup := clitest.CompletionGroup(item("--free").GroupID)
	seen := map[string]bool{}
	for _, group := range completion.Groups {
		seen[group.ID] = true
	}
	if len(seen) != 6 {
		t.Fatalf("completion group identities (check 1): len(seen) = %d, want %d", len(seen), 6)
	}
	if item("child").GroupID == "" {
		t.Fatal("completion group identities (check 2): item(\"child\").GroupID == \"\" = true, want false")
	}
	if item("stop").GroupID != "" {
		t.Fatal("completion group identities (check 3): item(\"stop\").GroupID != \"\" = true, want false")
	}

	locators := make([]clitest.CompletionItemLocator, 0, len(completion.Items))
	for _, candidate := range completion.Items {
		locators = append(locators, clitest.CompletionItem(candidate.Value))
	}
	snapshots := []clitest.CompletionExpectation{
		mainGroup.ItemsExactly(clitest.CompletionItem("child"), clitest.CompletionItem("status")),
		adminGroup.ItemsExactly(clitest.CompletionItem("reset")),
		globalGroup.ItemsExactly(clitest.CompletionItem("--color"), clitest.CompletionItem("--verbose"), clitest.CompletionItem("-v")),
		outputGroup.ItemsExactly(clitest.CompletionItem("--mode")),
		defaultCommandGroup.ItemsExactly(clitest.CompletionItem("completion"), clitest.CompletionItem("help")),
		defaultFlagGroup.ItemsExactly(clitest.CompletionItem("--free"), clitest.CompletionItem("--help"), clitest.CompletionItem("-h")),
		clitest.CompletionGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
		clitest.CompletionItem("child").Group(mainGroup),
		clitest.CompletionItem("stop").Ungrouped(),
		clitest.CompletionObservedItemsExactly(locators...),
		clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
		clitest.CompletionTargetAt(0).Present(),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetCommand),
		clitest.CompletionTargetAt(1).Kind(cli.CompletionTargetFlag),
		clitest.CompletionTargetAt(2).Kind(cli.CompletionTargetLiteral),
		clitest.CompletionTargetAt(2).Spelling("stop"),
		clitest.CompletionTargetAt(2).CommandPathExactly(),
		clitest.CompletionTargetAt(0).OnSelectedCommand(),
		clitest.CompletionTarget(cli.CompletionTargetCommand).On(clitest.RootCommand()).Present(),
		clitest.CompletionItem("child").TargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionItem("stop").TargetsExactly(clitest.CompletionTargetAt(2)),
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0), clitest.CompletionTargetAt(1), clitest.CompletionTargetAt(2)),
		clitest.CompletionObservedTargetsExactly(clitest.CompletionTargetAt(0), clitest.CompletionTargetAt(1), clitest.CompletionTargetAt(2)),
	}
	proof.Require(t, snapshots...)

	valueProofRequest := cli.CompletionRequest{
		Args: []string{"--mode", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	valueProof := clitest.Complete(ctx, app, valueProofRequest)
	completionExpectations := []clitest.CompletionExpectation{
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionTargetAt(0).Spelling("--mode"),
		clitest.CompletionTargetAt(0).FlagValueForm(cli.FlagValueFormSeparate),
		clitest.CompletionTargetAt(0).ValueIdentityPresent(),
	}
	valueProof.Require(t, completionExpectations...)

	truncatedProofRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Limit: 1,
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	truncatedProof := clitest.Complete(ctx, app, truncatedProofRequest)
	truncated, err := truncatedProof.Completion()
	if err != nil {
		t.Fatal("truncated completion (check 1): err is non-nil, want nil")
	}
	if !truncated.Truncated {
		t.Fatal("truncated completion (check 2): truncated.Truncated = false, want true")
	}
	if len(truncated.Items) != 1 {
		t.Fatalf("truncated completion (check 3): len(truncated.Items) = %d, want %d", len(truncated.Items), 1)
	}

	completionExpectations2 := []clitest.CompletionExpectation{
		clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
		clitest.CompletionItemAt(0).Value("--color"),
		clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0), clitest.CompletionGroupAt(1), clitest.CompletionGroupAt(2), clitest.CompletionGroupAt(3), clitest.CompletionGroupAt(4), clitest.CompletionGroupAt(5)),
	}
	truncatedProof.Require(t, completionExpectations2...)
}
