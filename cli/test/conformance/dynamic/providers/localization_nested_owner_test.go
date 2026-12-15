package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestNestedProviderInheritsImmediateParentProviderLocalizationInsteadOfApplicationOrPeer(t *testing.T) {
	t.Parallel()
	parentCalls, childCalls, peerCalls := 0, 0, 0
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"leaf source": "wrong app"},
		}}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				parentCalls++
				batch.Localization(cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
					Locale: "fr", Translations: cli.Translations{"leaf source": "parent translation"},
				}}})
				batch.Command(cli.Command[struct{}]{Name: "parent", Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.Subcommands.CommandsFrom(func(_ context.Context, nested *cli.CommandBatch[struct{}]) error {
						childCalls++
						nested.Command(cli.Command[struct{}]{Name: "leaf", Description: cli.Description{Short: "leaf source"}})
						return nil
					})
				}})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				peerCalls++
				batch.Localization(cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
					Locale: "fr", Translations: cli.Translations{"leaf source": "wrong peer"},
				}}})
				batch.Command(cli.Command[struct{}]{Name: "peer", Description: cli.Description{Short: "leaf source"}})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"parent", "leaf"}, Locale: "fr",
	}).Require(t, clitest.InspectionReady(),
		clitest.Command("parent", "leaf").PresentedDescription(cli.Description{Short: "parent translation"}))
	if parentCalls != 1 || childCalls != 1 || peerCalls != 1 {
		t.Fatalf("provider calls after inspect parent=%d nested=%d peer=%d, want one each", parentCalls, childCalls, peerCalls)
	}
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"parent", ""}, Cursor: cli.CompletionCursor{Argument: 1}, Locale: "fr",
		Client: cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{Descriptions: true}},
	}).Require(t, clitest.CompletionItem("leaf").Presentation("leaf", "parent translation"))
	if parentCalls != 2 || childCalls != 2 || peerCalls != 2 {
		t.Fatalf("provider calls after completion parent=%d nested=%d peer=%d, want two each", parentCalls, childCalls, peerCalls)
	}
}
