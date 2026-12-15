package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/cli/test/conformance/projection/help/testdata/localepartalpha"
	"github.com/abstractionsinc/commandment/cli/test/conformance/projection/help/testdata/localepartbeta"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestStaticContributionsFromIndependentGoPackagesShareApplicationTranslationDomain(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"shared source": "shared target"},
		}}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			localepartalpha.Declare(root)
			localepartbeta.Declare(root)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Schema(app).Require(t,
		clitest.Command("alpha").SourceDescription(cli.Description{Short: "shared source"}),
		clitest.Command("beta").SourceDescription(cli.Description{Short: "shared source"}))
	clitest.Reference(app, cli.ReferenceOptions{Locale: "fr"}).Require(t,
		clitest.Command("alpha").PresentedDescription(cli.Description{Short: "shared target"}),
		clitest.Command("beta").PresentedDescription(cli.Description{Short: "shared target"}))
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Locale: "fr"}).Require(t,
		clitest.InspectionReady(),
		clitest.Command("alpha").PresentedDescription(cli.Description{Short: "shared target"}),
		clitest.Command("beta").PresentedDescription(cli.Description{Short: "shared target"}))
}
