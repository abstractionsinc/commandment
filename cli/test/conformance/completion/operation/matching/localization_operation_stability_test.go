package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestEachDynamicCompletionOperationPublishesOneLocaleToCallbackAndResult(t *testing.T) {
	t.Parallel()
	type config struct {
		Locale string
		Path   string
	}
	providerCalls, completionCalls := 0, 0
	var callbackLocales []cli.Locale
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"remote command": "commande distante"},
		}}},
		Declare: func(root *cli.CommandBuilder[config]) {
			locale := root.Values.String(&root.Config.Locale)
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote", Description: cli.Description{Short: "remote command"},
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Flags.String(&child.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
							completionCalls++
							callbackLocales = append(callbackLocales, request.Locale)
							return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: string(request.Locale)}}}, nil
						}).Long("path")
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for i, selected := range []cli.Locale{"fr", "de"} {
		request := cli.CompletionRequest{
			Args:   []string{"--locale", string(selected), "remote", "--path", ""},
			Cursor: cli.CompletionCursor{Argument: 4},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("%s Complete: %v", selected, err)
		}
		if result.Locale != selected || len(result.Items) != 1 || result.Items[0].Value != string(selected) {
			t.Fatalf("%s completion locale=%q items=%#v", selected, result.Locale, result.Items)
		}
		if providerCalls != i+1 || completionCalls != i+1 || len(callbackLocales) != i+1 || callbackLocales[i] != selected {
			t.Fatalf("%s callback publication provider=%d completer=%d locales=%v", selected, providerCalls, completionCalls, callbackLocales)
		}
	}
}
