package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestLocalizationAuditDoesNotExecuteDynamicCommandProvider(t *testing.T) {
	t.Parallel()
	calls := 0
	definition := cli.Definition[struct{}]{
		Name:         "tool",
		Localization: cli.Localization{DefaultLocale: "en"},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{Name: "remote", Description: cli.Description{Short: "runtime only"}})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.RequireLocalization(t, app, clitest.LocalizationPolicy{RejectSharedSources: true})
	if calls != 0 {
		t.Fatalf("localization static audit executed dynamic provider %d times", calls)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"remote"}}).Require(t,
		clitest.InspectionReady(), clitest.Command("remote").PresentedDescription(cli.Description{Short: "runtime only"}))
	if calls != 1 {
		t.Fatalf("inspection provider calls=%d want 1", calls)
	}
}
