package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
