package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type completionDessertConfig struct{ Dessert string }

type completionValueConfig struct{ Value string }

func TestCompleteAdvancedMatchingModesThroughPublicCompletion(t *testing.T) {
	t.Parallel()
	type config = completionDessertConfig
	candidate := cli.CompletionCandidate{
		Value:       "CrèmeBrulee",
		DisplayText: "Crème Brûlée",
		SearchTerms: []string{"dessert", "brulee"},
		Description: "French dessert",
		Detail:      "custard with caramelized top",
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Dessert).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{candidate},
				}
				return contribution, nil
			}).
				Long("dessert")
		},
	}
	app := clitest.Compile(t, definition)

	tests := []struct {
		name   string
		query  string
		match  cli.CompletionMatchOptions
		kind   cli.CompletionMatchKind
		field  cli.CompletionMatchField
		index  int
		edits  int
		ranges []cli.CompletionRange
	}{
		{
			name:  "smart insensitive diacritic prefix",
			query: "creme",
			match: cli.CompletionMatchOptions{
				Mode:             cli.CompletionMatchModeApproximate,
				Case:             cli.CompletionCaseSmart,
				IgnoreDiacritics: true,
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldValue,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   6,
			}},
		},
		{
			name:  "display text fallback",
			query: "Crème ",
			match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldDisplayText,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   7,
			}},
		},
		{
			name:  "description field",
			query: "French",
			match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldDescription},
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldDescription,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   6,
			}},
		},
		{
			name:  "detail field",
			query: "custard",
			match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldDetail},
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldDetail,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   7,
			}},
		},
		{
			name:  "nonzero search term index",
			query: "brul",
			match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldSearchTerm,
			index: 1,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   4,
			}},
		},
		{
			name:  "explicit field preference",
			query: "dess",
			match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModeFuzzy,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm, cli.CompletionMatchFieldValue},
			},
			kind:  cli.CompletionMatchKindPrefix,
			field: cli.CompletionMatchFieldSearchTerm,
			index: 0,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   4,
			}},
		},
		{
			name:  "substring before fuzzy",
			query: "Brul",
			match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeFuzzy,
				Case: cli.CompletionCaseSensitive,
			},
			kind:  cli.CompletionMatchKindSubstring,
			field: cli.CompletionMatchFieldValue,
			ranges: []cli.CompletionRange{{
				Start: 6,
				End:   10,
			}},
		},
		{
			name:  "fuzzy leftmost",
			query: "CBl",
			match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeFuzzy,
				Case: cli.CompletionCaseSensitive,
			},
			kind:  cli.CompletionMatchKindFuzzy,
			field: cli.CompletionMatchFieldValue,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   1,
			}, {
				Start: 6,
				End:   7,
			}, {
				Start: 9,
				End:   10,
			}},
		},
		{
			name:  "fuzzy outranks candidate insertion",
			query: "CrèmeBulee", // One omitted interior candidate unit is still an ordered subsequence.
			match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeApproximate,
				Case: cli.CompletionCaseSensitive,
			},
			kind:  cli.CompletionMatchKindFuzzy,
			field: cli.CompletionMatchFieldValue,
			edits: 0,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   7,
			}, {
				Start: 8,
				End:   len(candidate.Value),
			}},
		},
		{
			name:  "approximate transposition",
			query: "Crmèe",
			match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeApproximate,
				Case: cli.CompletionCaseSensitive,
			},
			kind:  cli.CompletionMatchKindApproximate,
			field: cli.CompletionMatchFieldValue,
			edits: 1,
			ranges: []cli.CompletionRange{{
				Start: 0,
				End:   6,
			}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			item := clitest.CompletionItem("CrèmeBrulee")
			completionRequest := cli.CompletionRequest{
				Args: []string{"--dessert", test.query},
				Cursor: cli.CompletionCursor{
					Argument: 1,
					Byte:     len(test.query),
				},
				Client: cli.CompletionClient{
					Match: test.match,
					Capabilities: cli.CompletionClientCapabilities{
						MatchRanges: true,
					},
				},
			}
			clitest.Complete(t.Context(), app, completionRequest).Require(t,
				clitest.CompletionItemsExactly(item),
				item.Match(test.kind),
				item.MatchField(test.field),
				item.MatchFieldIndex(test.index),
				item.MatchEdits(test.edits),
				item.MatchRangesExactly(test.ranges...),
			)
		})
	}

	t.Run("smart uppercase is sensitive", func(t *testing.T) {
		t.Parallel()
		completionRequest := cli.CompletionRequest{
			Args: []string{"--dessert", "CREME"},
			Cursor: cli.CompletionCursor{
				Argument: 1,
				Byte:     len("CREME"),
			},
			Client: cli.CompletionClient{
				Match: cli.CompletionMatchOptions{
					Mode:             cli.CompletionMatchModePrefix,
					Case:             cli.CompletionCaseSmart,
					IgnoreDiacritics: true,
				},
			},
		}
		clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionItemsExactly())
	})
}

// Search terms are inspected in increasing slice index and the first matching
// term wins even when a later term has a stronger class. Only the SearchTerm
// field publishes a FieldIndex.
func TestCompletionSelectsEarliestSimultaneouslyMatchingSearchTerm(t *testing.T) {
	t.Parallel()
	type config = completionDessertConfig
	candidate := cli.CompletionCandidate{
		Value:       "Dessert",
		DisplayText: "Dessert Menu",
		// "brul" is a Prefix of term 0 and an Exact match of term 1.
		SearchTerms: []string{"brulee", "brul"},
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Dessert).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{candidate}}, nil
			}).Long("dessert")
		},
	}
	app := clitest.Compile(t, definition)
	item := clitest.CompletionItem("Dessert")
	completionRequest := cli.CompletionRequest{
		Args:   []string{"--dessert", "brul"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: len("brul")},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModeApproximate,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldSearchTerm},
			},
			Capabilities: cli.CompletionClientCapabilities{MatchRanges: true},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionItemsExactly(item),
		item.Match(cli.CompletionMatchKindPrefix),
		item.MatchField(cli.CompletionMatchFieldSearchTerm),
		item.MatchFieldIndex(0),
		item.MatchRangesExactly(cli.CompletionRange{Start: 0, End: 4}),
	)

	// When an earlier field wins, the later matching search term's index is
	// not leaked into CompletionMatch.FieldIndex.
	candidate.Value = "brul"
	candidate.SearchTerms = []string{"other", "brul"}
	appDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Dessert).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{candidate}}, nil
			}).Long("dessert")
		},
	}
	app = clitest.Compile(t, appDefinition)
	item = clitest.CompletionItem("brul")
	completionRequest.Client.Match.Fields = []cli.CompletionMatchField{cli.CompletionMatchFieldValue, cli.CompletionMatchFieldSearchTerm}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionItemsExactly(item),
		item.Match(cli.CompletionMatchKindExact),
		item.MatchField(cli.CompletionMatchFieldValue),
		item.MatchFieldIndex(0),
		item.MatchRangesExactly(cli.CompletionRange{Start: 0, End: 4}),
	)
}

// Canonical diacritic folding must not imply compatibility folding: NFKD
// would turn the ligature in "ﬁle" into the ASCII prefix "fi".
func TestCompletionIgnoreDiacriticsDoesNotEnableCompatibilityFolding(t *testing.T) {
	t.Parallel()
	type config struct{ Target string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Target).
				CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{
						{Value: "café"},
						{Value: "ﬁle"},
					}}, nil
				}).Long("target")
		},
	}
	app := clitest.Compile(t, definition)
	match := cli.CompletionMatchOptions{
		Mode: cli.CompletionMatchModePrefix, Case: cli.CompletionCaseInsensitive, IgnoreDiacritics: true,
	}
	for _, tc := range []struct {
		name, query string
		want        []string
	}{
		{name: "canonical accent removal", query: "cafe", want: []string{"café"}},
		{name: "no compatibility ligature expansion", query: "file"},
		{name: "original ligature remains comparable", query: "ﬁ", want: []string{"ﬁle"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			request := cli.CompletionRequest{
				Args:   []string{"--target", tc.query},
				Cursor: cli.CompletionCursor{Argument: 1, Byte: len(tc.query)},
				Client: cli.CompletionClient{Match: match},
			}
			result, err := app.Complete(t.Context(), request)
			if err != nil {
				t.Fatalf("Complete(%q): %v", tc.query, err)
			}
			got := make([]string, 0, len(result.Items))
			for _, item := range result.Items {
				got = append(got, item.Value)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("Complete(%q) = %q, want %q", tc.query, got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("Complete(%q) = %q, want %q", tc.query, got, tc.want)
				}
			}
		})
	}
}

func TestCompleteMatchingUnfilteredRangeCapabilityAndOpaqueBytes(t *testing.T) {
	t.Parallel()
	type config = completionValueConfig
	candidate := cli.CompletionCandidate{
		Value: "alpha",
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{candidate},
				}
				return contribution, nil
			}).
				Long("value")
		},
	}
	app := clitest.Compile(t, definition)

	for _, test := range []struct {
		name  string
		query string
		mode  cli.CompletionMatchMode
	}{
		{
			name: "empty",
			mode: cli.CompletionMatchModeApproximate,
		},
		{
			name:  "unfiltered",
			query: "zzz",
			mode:  cli.CompletionMatchModeUnfiltered,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			item := clitest.CompletionItem("alpha")
			completionRequest := cli.CompletionRequest{
				Args: []string{"--value", test.query},
				Cursor: cli.CompletionCursor{
					Argument: 1,
					Byte:     len(test.query),
				},
				Client: cli.CompletionClient{
					Match: cli.CompletionMatchOptions{
						Mode: test.mode,
						Case: cli.CompletionCaseSensitive,
					},
					Capabilities: cli.CompletionClientCapabilities{
						MatchRanges: true,
					},
				},
			}
			clitest.Complete(t.Context(), app, completionRequest).Require(t,
				clitest.CompletionItemsExactly(item),
				item.Match(cli.CompletionMatchKindUnknown),
				item.MatchField(cli.CompletionMatchFieldUnknown), item.MatchRangesExactly(), item.MatchEdits(0),
			)
		})
	}

	item := clitest.CompletionItem("alpha")
	completionRequest := cli.CompletionRequest{
		Args: []string{"--value", "al"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     2,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t, clitest.CompletionItemsExactly(item), item.Match(cli.CompletionMatchKindPrefix), item.MatchRangesExactly())

	appDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "héllo"}}}, nil
			}).Long("value")
		},
	}
	multibyteApp := clitest.Compile(t, appDefinition)
	multibyte := clitest.CompletionItem("héllo")
	multibyteBase := cli.CompletionRequest{
		Args:   []string{"--value", "hé"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: len("hé")},
		Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{
			Mode: cli.CompletionMatchModePrefix,
			Case: cli.CompletionCaseSensitive,
		}},
	}
	clitest.Complete(t.Context(), multibyteApp, multibyteBase).Require(t,
		clitest.CompletionItemsExactly(multibyte),
		multibyte.Match(cli.CompletionMatchKindPrefix),
		multibyte.MatchField(cli.CompletionMatchFieldValue),
		multibyte.MatchRangesExactly(),
		multibyte.MatchEdits(0),
	)
	multibyteBase.Client.Capabilities.MatchRanges = true
	clitest.Complete(t.Context(), multibyteApp, multibyteBase).Require(t,
		clitest.CompletionItemsExactly(multibyte),
		multibyte.Match(cli.CompletionMatchKindPrefix),
		multibyte.MatchField(cli.CompletionMatchFieldValue),
		multibyte.MatchRangesExactly(cli.CompletionRange{Start: 0, End: 3}),
		multibyte.MatchEdits(0),
	)

	invalid := string([]byte{'x', 0xff, 'y'})
	invalidAppDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: invalid,
					}},
				}
				return contribution, nil
			}).
				Long("value")
		},
	}
	invalidApp := clitest.Compile(t, invalidAppDefinition)
	invalidItem := clitest.CompletionItem(invalid)
	completionRequestUnderTest := cli.CompletionRequest{
		Args: []string{"--value", invalid},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     len(invalid),
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeExact,
				Case: cli.CompletionCaseInsensitive,
			},
		},
	}
	clitest.Complete(t.Context(), invalidApp, completionRequestUnderTest).Require(t, clitest.CompletionItemsExactly(invalidItem), invalidItem.Match(cli.CompletionMatchKindExact))

	other := string([]byte{'x', 0xfe, 'y'})
	completionRequestUnderTest2 := cli.CompletionRequest{
		Args: []string{"--value", other},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     len(other),
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModeExact,
				Case: cli.CompletionCaseInsensitive,
			},
		},
	}
	clitest.Complete(t.Context(), invalidApp, completionRequestUnderTest2).Require(t, clitest.CompletionItemsExactly())

	completionRequestUnderTest3 := cli.CompletionRequest{
		Args: []string{"--value", "\u0301"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     len("\u0301"),
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode:             cli.CompletionMatchModeExact,
				Case:             cli.CompletionCaseInsensitive,
				IgnoreDiacritics: true,
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequestUnderTest3).Require(t, clitest.CompletionItemsExactly())
}

func TestCompletionPreservesExplicitCapabilitiesForBuiltInShellFamily(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
				Description: cli.Description{
					Short: "Serve requests",
				},
			})
		},
	}
	app := clitest.Compile(t, definition)

	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Shell: cli.CompletionShell{
				Family:  cli.ShellFamilyBash,
				Version: "5.2",
			},
			Capabilities: cli.CompletionClientCapabilities{
				Descriptions: true,
			},
		},
	}
	result, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	for _, item := range result.Items {
		if item.Value != "serve" {
			continue
		}
		if item.Description != "Serve requests" {
			t.Fatalf(
				"built-in shell family description = %q, want %q",
				item.Description,
				"Serve requests",
			)
		}
		return
	}
	t.Fatalf("serve absent from %#v", result.Items)
}

func TestCompletionRejectsShellVersionWithoutFamily(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Shell: cli.CompletionShell{
				Version: "1",
			},
		},
	}
	_, err := app.Complete(t.Context(), completionRequest)
	if err == nil {
		t.Fatal("Complete() error = nil, want invalid shell client facts")
	}
}

type completionValuePathConfig struct{ Path string }

func TestCompleteTrailingRequiredFlagValueProjectsNativeTarget(t *testing.T) {
	t.Parallel()
	type config = completionValuePathConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Path).CompleteWith(cli.CompletionNativeFiles).ValueName("path").Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	target := clitest.CompletionTarget(cli.CompletionTargetFlagValue)
	completionRequest := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
				Native: cli.CompletionNativeCapabilities{
					Files: true,
				},
			},
		},
	}
	clitest.Complete(t.Context(), app, completionRequest).Require(t,
		clitest.CompletionTargetsExactly(clitest.CompletionTargetAt(0)),
		clitest.CompletionTargetAt(0).Kind(cli.CompletionTargetFlagValue),
		clitest.CompletionTargetAt(0).Name("path"),
		clitest.CompletionTargetAt(0).Spelling("--path"),
		clitest.CompletionTargetAt(0).CommandPathExactly(),
		clitest.CompletionTargetAt(0).FlagValueForm(cli.FlagValueFormSeparate),
		clitest.CompletionTargetAt(0).Occurrence(0),
		target.CommandIdentityPresent(),
		target.ValueIdentityPresent(),
		clitest.CompletionReplace(cli.CompletionSpan{
			Argument: 1,
			Start:    0,
			End:      0,
		}),
		clitest.CompletionItemsExactly(),
		clitest.CompletionNativeRequestsExactly(clitest.CompletionNativeRequestAt(0)),
		clitest.CompletionNativeRequestAt(0).Kind(cli.CompletionNativeFiles),
		clitest.CompletionNativeRequestAt(0).Mode(cli.CompletionNativeAlways),
		clitest.CompletionNativeRequestAt(0).Target().Kind(cli.CompletionTargetFlagValue),
	)
}

func TestCompletionHonorsApplicationLocaleSelectorPrecedence(t *testing.T) {
	t.Parallel()
	type config struct {
		Locale string
		Path   string
	}
	cause := errors.New("locale selector failure")
	localeLanguage := cli.ValueCodec[string]{
		Name: "locale",
		Parse: func(text string) (string, error) {
			switch text {
			case "boom":
				return "", cause
			case "reject":
				return "", cli.Rejection.Message(
					"locale",
					"rejected locale",
					cli.Rejection.At(0, 0, len(text)),
				)
			default:
				return text, nil
			}
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	compileApp := func(t *testing.T) cli.Application {
		t.Helper()

		definition := cli.Definition[config]{
			Name: "tool",
			Localization: cli.Localization{
				DefaultLocale: "en",
				Bundles: []cli.TranslationBundle{
					{
						Locale: "fr",
						Translations: cli.Translations{
							"scan command": "commande scan",
						},
					},
				},
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				locale := root.Values.Value(&root.Config.Locale, localeLanguage)
				root.Flags.ValueFor(locale).
					LocaleSelector().
					Occurrences(cli.Count.Optional()).
					Long("locale")
				root.Flags.String(&root.Config.Path).
					CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						contribution := cli.CompletionContribution{
							Candidates: []cli.CompletionCandidate{
								{
									Value: string(request.Locale),
								},
							},
						}
						return contribution, nil
					}).
					Long("path")
				command := cli.Command[struct{}]{
					Name: "scan",
					Description: cli.Description{
						Short: "scan command",
					},
				}
				root.Subcommands.Command(command)
			},
		}
		return clitest.Compile(t, definition)
	}

	t.Run("selector drives callbacks", func(t *testing.T) {
		t.Parallel()

		app := compileApp(t)
		request := cli.CompletionRequest{
			Args: []string{"--locale", "fr", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		if result.Locale != "fr" {
			t.Fatalf("Completion.Locale = %q, want fr", result.Locale)
		}
		if len(result.Items) != 1 || result.Items[0].Value != "fr" {
			t.Fatalf("Completion.Items = %#v, want callback locale fr", result.Items)
		}
	})

	t.Run("selector drives static presentation", func(t *testing.T) {
		t.Parallel()

		app := compileApp(t)
		request := cli.CompletionRequest{
			Args: []string{"--locale", "fr", "sc"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
			Client: cli.CompletionClient{
				Capabilities: cli.CompletionClientCapabilities{
					Descriptions: true,
				},
			},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		if result.Locale != "fr" {
			t.Fatalf("Completion.Locale = %q, want fr", result.Locale)
		}
		for _, item := range result.Items {
			if item.Value == "scan" {
				if item.Description != "commande scan" {
					t.Fatalf("scan description = %q, want translated description", item.Description)
				}
				return
			}
		}
		t.Fatalf("Completion.Items = %#v, want scan", result.Items)
	})

	t.Run("host locale overrides selector", func(t *testing.T) {
		t.Parallel()

		app := compileApp(t)
		request := cli.CompletionRequest{
			Args: []string{"--locale", "fr", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 3,
			},
			Locale: "de",
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		if result.Locale != "de" {
			t.Fatalf("Completion.Locale = %q, want de", result.Locale)
		}
		if len(result.Items) != 1 || result.Items[0].Value != "de" {
			t.Fatalf("Completion.Items = %#v, want callback locale de", result.Items)
		}
	})

	t.Run("selector operational failure", func(t *testing.T) {
		t.Parallel()

		app := compileApp(t)
		request := cli.CompletionRequest{
			Args: []string{"--locale", "boom", "sc"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if err == nil || !errors.Is(err, cause) {
			t.Fatalf("Complete() error = %v, want selector cause", err)
		}
		if !result.Partial {
			t.Fatal("Completion.Partial = false, want true")
		}
	})

	t.Run("selector rejection", func(t *testing.T) {
		t.Parallel()

		app := compileApp(t)
		request := cli.CompletionRequest{
			Args: []string{"--locale", "reject", "sc"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if err == nil || len(cli.Diagnostics(err).Diagnostics) == 0 {
			t.Fatalf("Complete() error = %v diagnostics=%#v, want selector rejection", err, cli.Diagnostics(err))
		}
		if !result.Partial {
			t.Fatal("Completion.Partial = false, want true")
		}
	})
}
