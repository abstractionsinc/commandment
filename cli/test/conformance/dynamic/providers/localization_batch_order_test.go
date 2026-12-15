package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderLocalizationSourceOnlyAndContributionOrderDoNotChangeOwnership(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                      string
		localizeFirst, sourceOnly bool
		want                      string
	}{
		{name: "localized domain before command", localizeFirst: true, want: "provider target"},
		{name: "localized domain after command", localizeFirst: false, want: "provider target"},
		{name: "source only domain before command", localizeFirst: true, sourceOnly: true, want: "word"},
		{name: "source only domain after command", localizeFirst: false, sourceOnly: true, want: "word"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
					Locale: "fr", Translations: cli.Translations{"word": "application target"},
				}}},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						calls++
						localize := func() {
							cfg := cli.Localization{DefaultLocale: "en"}
							if !tt.sourceOnly {
								cfg.Bundles = []cli.TranslationBundle{{Locale: "fr", Translations: cli.Translations{"word": "provider target"}}}
							}
							batch.Localization(cfg)
						}
						contribute := func() {
							batch.Command(cli.Command[struct{}]{Name: "remote", Description: cli.Description{Short: "word"}})
						}
						if tt.localizeFirst {
							localize()
							contribute()
						} else {
							contribute()
							localize()
						}
						return nil
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"remote"}, Locale: "fr"}).Require(t,
				clitest.InspectionReady(), clitest.Command("remote").PresentedDescription(cli.Description{Short: tt.want}))
			if calls != 1 {
				t.Fatalf("provider calls after Inspection=%d, want=1", calls)
			}
			clitest.Complete(t.Context(), app, cli.CompletionRequest{
				Args: []string{""}, Cursor: cli.CompletionCursor{Argument: 0}, Locale: "fr",
				Client: cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{Descriptions: true}},
			}).Require(t, clitest.CompletionItem("remote").Presentation("remote", tt.want))
			if calls != 2 {
				t.Fatalf("provider calls after Completion=%d, want=2", calls)
			}
		})
	}
}
