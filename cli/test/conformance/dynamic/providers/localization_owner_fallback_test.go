package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderMissingLocalTranslationFallsBackOnlyToOwnerSource(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name            string
		ownLocalization bool
		want            string
	}{
		{name: "independent provider source terminates fallback", ownLocalization: true, want: "remote command"},
		{name: "provider without independent localization inherits application owner", ownLocalization: false, want: "incorrect application fallback"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
					Locale: "fr", Translations: cli.Translations{"remote command": "incorrect application fallback"},
				}}},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
						calls++
						if tt.ownLocalization {
							batch.Localization(cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
								Locale: "fr", Translations: cli.Translations{"unrelated": "inaccessible"},
							}}})
						}
						batch.Command(cli.Command[struct{}]{Name: "remote", Description: cli.Description{Short: "remote command"}})
						return nil
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"remote"}, Locale: "fr"}).Require(t,
				clitest.InspectionReady(),
				clitest.Command("remote").PresentedDescription(cli.Description{Short: tt.want}),
			)
			if calls != 1 {
				t.Fatalf("inspection provider calls=%d want=1", calls)
			}
			clitest.Complete(t.Context(), app, cli.CompletionRequest{
				Args: []string{""}, Cursor: cli.CompletionCursor{Argument: 0}, Locale: "fr",
				Client: cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{Descriptions: true}},
			}).Require(t, clitest.CompletionItem("remote").Presentation("remote", tt.want))
			if calls != 2 {
				t.Fatalf("completion+inspection provider calls=%d want=2", calls)
			}
		})
	}
}
